from __future__ import annotations

import os
import stat

from fastapi import APIRouter, Depends, File, HTTPException, UploadFile
from fastapi.responses import Response
from pydantic import BaseModel
from sqlalchemy import select
from sqlalchemy.orm import Session

from app.api.deps import require_admin
from app.core.security import encrypt_text
from app.db.models import Host, SshKey, TaskHost, User
from app.db.session import get_db
from app.schemas import HostCreate, HostOut, HostUpdate
from app.services.audit import audit
from app.services.ssh import ssh_client, test_connection

router = APIRouter(prefix="/hosts", tags=["hosts"])


class HostFileSaveIn(BaseModel):
    content: str


MAX_TEXT_FILE_BYTES = 2 * 1024 * 1024
MAX_IMAGE_PREVIEW_BYTES = 20 * 1024 * 1024
IMAGE_CONTENT_TYPES = {
    ".apng": "image/apng",
    ".avif": "image/avif",
    ".bmp": "image/bmp",
    ".gif": "image/gif",
    ".ico": "image/x-icon",
    ".jpeg": "image/jpeg",
    ".jpg": "image/jpeg",
    ".png": "image/png",
    ".svg": "image/svg+xml",
    ".webp": "image/webp",
}


def _get_host_or_404(db: Session, host_id: int) -> Host:
    host = db.get(Host, host_id)
    if not host:
        raise HTTPException(status_code=404, detail="Host not found")
    return host


def _normalize_remote_path(path: str) -> str:
    if not path:
        return "/"
    normalized = os.path.normpath(path).replace("\\", "/")
    if not normalized.startswith("/"):
        normalized = "/" + normalized
    return normalized


def _image_content_type(path: str) -> str | None:
    return IMAGE_CONTENT_TYPES.get(os.path.splitext(path.lower())[1])


def _validate_bastion_settings(db: Session, host: Host) -> None:
    if host.is_bastion and host.bastion_host_id:
        raise HTTPException(status_code=400, detail="Bastion hosts cannot use another bastion")
    if not host.bastion_host_id:
        return
    if host.id and host.bastion_host_id == host.id:
        raise HTTPException(status_code=400, detail="Host cannot use itself as bastion")
    bastion = db.get(Host, host.bastion_host_id)
    if not bastion:
        raise HTTPException(status_code=400, detail="Bastion host not found")
    if not bastion.is_bastion:
        raise HTTPException(status_code=400, detail="Selected host is not marked as bastion")
    if bastion.bastion_host_id:
        raise HTTPException(status_code=400, detail="Nested bastion hosts are not supported")


@router.get("", response_model=list[HostOut])
def list_hosts(_: User = Depends(require_admin), db: Session = Depends(get_db)) -> list[Host]:
    return list(db.scalars(select(Host).order_by(Host.id.desc())))


@router.post("", response_model=HostOut)
def create_host(payload: HostCreate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> Host:
    if db.scalar(select(Host).where(Host.name == payload.name)):
        raise HTTPException(status_code=409, detail="Host name already exists")
    if payload.auth_type == "key":
        if not payload.credential_id and not payload.private_key:
            raise HTTPException(status_code=400, detail="SSH key is required")
        if payload.credential_id and not db.get(SshKey, payload.credential_id):
            raise HTTPException(status_code=400, detail="SSH key not found")
    host = Host(
        name=payload.name,
        address=payload.address,
        port=payload.port,
        username=payload.username,
        auth_type=payload.auth_type,
        credential_id=payload.credential_id if payload.auth_type == "key" else None,
        password_enc=encrypt_text(payload.password),
        private_key_enc=encrypt_text(payload.private_key),
        is_bastion=payload.is_bastion,
        bastion_host_id=None if payload.is_bastion else payload.bastion_host_id,
        description=payload.description,
    )
    _validate_bastion_settings(db, host)
    db.add(host)
    audit(db, admin, "create_host", "hosts", {"name": host.name})
    db.commit()
    db.refresh(host)
    return host


@router.put("/{host_id}", response_model=HostOut)
def update_host(host_id: int, payload: HostUpdate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> Host:
    host = db.get(Host, host_id)
    if not host:
        raise HTTPException(status_code=404, detail="Host not found")
    fields_set = payload.model_fields_set
    for field in ["name", "address", "port", "username", "auth_type", "is_bastion", "description"]:
        value = getattr(payload, field)
        if value is not None:
            setattr(host, field, value)
    if "bastion_host_id" in fields_set:
        host.bastion_host_id = payload.bastion_host_id
    if host.is_bastion:
        host.bastion_host_id = None
    if "credential_id" in fields_set:
        if payload.credential_id and not db.get(SshKey, payload.credential_id):
            raise HTTPException(status_code=400, detail="SSH key not found")
        host.credential_id = payload.credential_id
    if host.auth_type != "key":
        host.credential_id = None
    elif not host.credential_id and not (payload.private_key or host.private_key_enc):
        raise HTTPException(status_code=400, detail="SSH key is required")
    if payload.password is not None:
        host.password_enc = encrypt_text(payload.password)
    if payload.private_key is not None:
        host.private_key_enc = encrypt_text(payload.private_key)
    _validate_bastion_settings(db, host)
    audit(db, admin, "update_host", "hosts", {"host_id": host.id})
    db.commit()
    db.refresh(host)
    return host


@router.delete("/{host_id}")
def delete_host(host_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    host = db.get(Host, host_id)
    if not host:
        raise HTTPException(status_code=404, detail="Host not found")
    if db.scalar(select(TaskHost).where(TaskHost.host_id == host_id)):
        raise HTTPException(status_code=400, detail="Host is referenced by tasks")
    if db.scalar(select(Host).where(Host.bastion_host_id == host_id)):
        raise HTTPException(status_code=400, detail="Host is referenced as bastion")
    db.delete(host)
    audit(db, admin, "delete_host", "hosts", {"host_id": host_id})
    db.commit()
    return {"ok": True}


@router.post("/{host_id}/test")
def test_host(host_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, str | bool]:
    host = db.get(Host, host_id)
    if not host:
        raise HTTPException(status_code=404, detail="Host not found")
    result = test_connection(host)
    audit(db, admin, "test_host", "hosts", {"host_id": host_id, "ok": result.get("ok")})
    db.commit()
    return result


@router.get("/{host_id}/files/list")
def list_host_files(host_id: int, path: str = "/", _: User = Depends(require_admin), db: Session = Depends(get_db)) -> list[dict]:
    host = _get_host_or_404(db, host_id)
    remote_dir = _normalize_remote_path(path)
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            items = []
            for attr in sftp.listdir_attr(remote_dir):
                item_path = (remote_dir.rstrip("/") + "/" + attr.filename) if remote_dir != "/" else "/" + attr.filename
                mode = attr.st_mode
                is_dir = stat.S_ISDIR(mode)
                is_file = stat.S_ISREG(mode)
                items.append({
                    "name": attr.filename,
                    "path": item_path,
                    "type": "dir" if is_dir else "file" if is_file else "other",
                    "size": attr.st_size,
                    "mtime": attr.st_mtime,
                })
            return sorted(items, key=lambda x: (x["type"] != "dir", x["name"].lower()))
        finally:
            sftp.close()


@router.get("/{host_id}/files/read")
def read_host_file(host_id: int, path: str, _: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict:
    host = _get_host_or_404(db, host_id)
    remote_file = _normalize_remote_path(path)
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            attr = sftp.stat(remote_file)
            if stat.S_ISDIR(attr.st_mode):
                raise HTTPException(status_code=400, detail="Cannot read directory")
            if attr.st_size > MAX_TEXT_FILE_BYTES:
                raise HTTPException(status_code=400, detail="File too large to edit online")
            with sftp.file(remote_file, "rb") as f:
                raw = f.read()
            if b"\x00" in raw[:4096]:
                raise HTTPException(status_code=400, detail="Binary file is not supported")
            return {"path": remote_file, "size": attr.st_size, "content": raw.decode(errors="replace")}
        finally:
            sftp.close()


@router.get("/{host_id}/files/image")
def preview_host_image(host_id: int, path: str, _: User = Depends(require_admin), db: Session = Depends(get_db)) -> Response:
    host = _get_host_or_404(db, host_id)
    remote_file = _normalize_remote_path(path)
    content_type = _image_content_type(remote_file)
    if not content_type:
        raise HTTPException(status_code=400, detail="Unsupported image type")
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            attr = sftp.stat(remote_file)
            if stat.S_ISDIR(attr.st_mode):
                raise HTTPException(status_code=400, detail="Cannot preview directory")
            if attr.st_size > MAX_IMAGE_PREVIEW_BYTES:
                raise HTTPException(status_code=400, detail="Image too large to preview online")
            with sftp.file(remote_file, "rb") as f:
                data = f.read()
            return Response(
                content=data,
                media_type=content_type,
                headers={"Cache-Control": "no-store", "Content-Disposition": "inline"},
            )
        finally:
            sftp.close()


@router.put("/{host_id}/files/write")
def write_host_file(host_id: int, path: str, payload: HostFileSaveIn, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    host = _get_host_or_404(db, host_id)
    remote_file = _normalize_remote_path(path)
    data = payload.content.encode()
    if len(data) > MAX_TEXT_FILE_BYTES:
        raise HTTPException(status_code=400, detail="Content too large")
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            with sftp.file(remote_file, "wb") as f:
                f.write(data)
        finally:
            sftp.close()
    audit(db, admin, "write_host_file", "hosts", {"host_id": host_id, "path": remote_file})
    db.commit()
    return {"ok": True}


@router.post("/{host_id}/files/upload")
def upload_host_files(
    host_id: int,
    path: str,
    files: list[UploadFile] = File(...),
    admin: User = Depends(require_admin),
    db: Session = Depends(get_db),
) -> dict:
    host = _get_host_or_404(db, host_id)
    remote_dir = _normalize_remote_path(path)
    if not files:
        raise HTTPException(status_code=400, detail="No files uploaded")

    uploaded: list[dict] = []
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            try:
                attr = sftp.stat(remote_dir)
            except OSError as exc:
                raise HTTPException(status_code=404, detail="Target directory not found") from exc
            if not stat.S_ISDIR(attr.st_mode):
                raise HTTPException(status_code=400, detail="Target path is not a directory")

            for upload in files:
                filename = os.path.basename((upload.filename or "").replace("\\", "/"))
                if not filename or filename in {".", ".."} or "\x00" in filename:
                    raise HTTPException(status_code=400, detail="Invalid upload filename")
                remote_file = (remote_dir.rstrip("/") + "/" + filename) if remote_dir != "/" else "/" + filename
                size = 0
                upload.file.seek(0)
                with sftp.file(remote_file, "wb") as target:
                    while True:
                        chunk = upload.file.read(1024 * 1024)
                        if not chunk:
                            break
                        size += len(chunk)
                        target.write(chunk)
                uploaded.append({"name": filename, "path": remote_file, "size": size})
        finally:
            sftp.close()
            for upload in files:
                upload.file.close()
    audit(db, admin, "upload_host_files", "hosts", {"host_id": host_id, "path": remote_dir, "count": len(uploaded)})
    db.commit()
    return {"ok": True, "files": uploaded}


@router.delete("/{host_id}/files")
def delete_host_file(host_id: int, path: str, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    host = _get_host_or_404(db, host_id)
    remote_path = _normalize_remote_path(path)
    if remote_path in {"/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/proc", "/root", "/sbin", "/sys", "/usr", "/var"}:
        raise HTTPException(status_code=400, detail="Refuse to delete critical system directory")
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            attr = sftp.stat(remote_path)
            if stat.S_ISDIR(attr.st_mode):
                sftp.rmdir(remote_path)
            else:
                sftp.remove(remote_path)
        finally:
            sftp.close()
    audit(db, admin, "delete_host_file", "hosts", {"host_id": host_id, "path": remote_path})
    db.commit()
    return {"ok": True}
