from __future__ import annotations

import os
import shlex
import stat

from fastapi import APIRouter, Depends, HTTPException, Query
from fastapi.responses import PlainTextResponse, StreamingResponse
from sqlalchemy.orm import Session

from app.api.deps import get_current_actor, require_admin
from app.core.config import settings
from app.db.models import ApiKey, TaskLogPath, User
from app.db.session import get_db
from app.api.tasks import ensure_task_visible
from app.services.audit import audit
from app.services.ssh import ssh_client

router = APIRouter(prefix="/tasks", tags=["logs"])


def _ensure_log_path(db: Session, task_id: int, lp_id: int, actor: User | ApiKey) -> TaskLogPath:
    task = ensure_task_visible(db, actor, task_id)
    for lp in task.log_paths:
        if lp.id == lp_id:
            return lp
    raise HTTPException(status_code=404, detail="Log path not found")


def _safe_join(base: str, name: str) -> str:
    normalized = os.path.normpath(name).replace("\\", "/")
    if normalized == ".":
        return base.rstrip("/") or "/"
    if normalized.startswith("../") or normalized == ".." or normalized.startswith("/"):
        raise HTTPException(status_code=400, detail="Invalid path")
    return base.rstrip("/") + "/" + normalized


def _relative_parts(name: str) -> list[str]:
    normalized = os.path.normpath(name).replace("\\", "/")
    if normalized == ".":
        return []
    if normalized.startswith("../") or normalized == ".." or normalized.startswith("/"):
        raise HTTPException(status_code=400, detail="Invalid path")
    return [part for part in normalized.split("/") if part]


def _join_remote(parent: str, child: str) -> str:
    parent = parent.rstrip("/")
    if parent in {"", "/"}:
        return "/" + child
    return parent + "/" + child


def _ensure_no_symlink(sftp, base: str, name: str) -> None:
    current = base.rstrip("/") or "/"
    if stat.S_ISLNK(sftp.lstat(current).st_mode):
        raise HTTPException(status_code=400, detail="Symlink log paths are not allowed")
    for part in _relative_parts(name):
        current = _join_remote(current, part)
        if stat.S_ISLNK(sftp.lstat(current).st_mode):
            raise HTTPException(status_code=400, detail="Symlink log paths are not allowed")


def _host_for_log_path(lp: TaskLogPath):
    host = lp.host or (lp.task.hosts[0] if lp.task.hosts else None)
    if not host:
        raise HTTPException(status_code=400, detail="No host available")
    return host


@router.get("/{task_id}/log-paths/{lp_id}/list")
def list_remote_logs(task_id: int, lp_id: int, path: str = Query(default="."), current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)):
    lp = _ensure_log_path(db, task_id, lp_id, current_actor)
    host = _host_for_log_path(lp)
    remote_dir = _safe_join(lp.path, path)
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            _ensure_no_symlink(sftp, lp.path, path)
            items = []
            for attr in sftp.listdir_attr(remote_dir):
                is_symlink = stat.S_ISLNK(attr.st_mode)
                is_dir = stat.S_ISDIR(attr.st_mode)
                rel = attr.filename if path == "." else f"{path.rstrip('/')}/{attr.filename}"
                item_type = "symlink" if is_symlink else "dir" if is_dir else "file"
                items.append({"name": attr.filename, "path": rel, "size": attr.st_size, "mtime": attr.st_mtime, "type": item_type})
            return items
        finally:
            sftp.close()


@router.get("/{task_id}/log-paths/{lp_id}/preview")
def preview_remote_log(
    task_id: int,
    lp_id: int,
    file: str = Query(...),
    lines: int = Query(default=settings.log_preview_default_lines),
    start: int | None = Query(default=None),
    end: int | None = Query(default=None),
    current_actor: User | ApiKey = Depends(get_current_actor),
    db: Session = Depends(get_db),
):
    lp = _ensure_log_path(db, task_id, lp_id, current_actor)
    host = _host_for_log_path(lp)
    remote_file = _safe_join(lp.path, file)
    if start is not None and end is not None:
        if start < 1 or end < start or end - start > 5000:
            raise HTTPException(status_code=400, detail="Invalid line range")
        cmd = f"sed -n {int(start)},{int(end)}p {shlex.quote(remote_file)}"
    else:
        cmd = f"tail -n {int(lines)} {shlex.quote(remote_file)}"
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            _ensure_no_symlink(sftp, lp.path, file)
        finally:
            sftp.close()
        _, stdout, stderr = client.exec_command(cmd, timeout=30)
        out = stdout.read().decode(errors="replace")
        err = stderr.read().decode(errors="replace")
        if err:
            raise HTTPException(status_code=400, detail=err)
        return PlainTextResponse(out)


@router.get("/{task_id}/log-paths/{lp_id}/stat")
def stat_remote_log(task_id: int, lp_id: int, file: str = Query(...), current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)):
    lp = _ensure_log_path(db, task_id, lp_id, current_actor)
    host = _host_for_log_path(lp)
    remote_file = _safe_join(lp.path, file)
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            _ensure_no_symlink(sftp, lp.path, file)
            attr = sftp.stat(remote_file)
            return {"size": attr.st_size, "mtime": attr.st_mtime, "type": "dir" if stat.S_ISDIR(attr.st_mode) else "file"}
        finally:
            sftp.close()


@router.post("/{task_id}/log-paths/{lp_id}/clear")
def clear_remote_log(task_id: int, lp_id: int, file: str = Query(...), admin: User = Depends(require_admin), db: Session = Depends(get_db)):
    lp = _ensure_log_path(db, task_id, lp_id, admin)
    host = _host_for_log_path(lp)
    remote_file = _safe_join(lp.path, file)
    cmd = f": > {shlex.quote(remote_file)}"
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            _ensure_no_symlink(sftp, lp.path, file)
        finally:
            sftp.close()
        _, _, stderr = client.exec_command(cmd, timeout=30)
        err = stderr.read().decode(errors="replace")
        if err:
            raise HTTPException(status_code=400, detail=err)
    audit(db, admin, "clear_log_file", "logs", {"task_id": task_id, "log_path_id": lp_id, "file": file})
    db.commit()
    return {"ok": True}


@router.delete("/{task_id}/log-paths/{lp_id}/file")
def delete_remote_log(task_id: int, lp_id: int, file: str = Query(...), admin: User = Depends(require_admin), db: Session = Depends(get_db)):
    lp = _ensure_log_path(db, task_id, lp_id, admin)
    host = _host_for_log_path(lp)
    remote_file = _safe_join(lp.path, file)
    with ssh_client(host) as client:
        sftp = client.open_sftp()
        try:
            _ensure_no_symlink(sftp, lp.path, file)
            attr = sftp.lstat(remote_file)
            if stat.S_ISDIR(attr.st_mode):
                raise HTTPException(status_code=400, detail="Cannot delete directory")
            sftp.remove(remote_file)
        finally:
            sftp.close()
    audit(db, admin, "delete_log_file", "logs", {"task_id": task_id, "log_path_id": lp_id, "file": file})
    db.commit()
    return {"ok": True}


@router.get("/{task_id}/log-paths/{lp_id}/download")
def download_remote_log(task_id: int, lp_id: int, file: str, current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)):
    lp = _ensure_log_path(db, task_id, lp_id, current_actor)
    host = _host_for_log_path(lp)
    remote_file = _safe_join(lp.path, file)

    def iter_file():
        with ssh_client(host) as client:
            sftp = client.open_sftp()
            try:
                _ensure_no_symlink(sftp, lp.path, file)
                if sftp.stat(remote_file).st_size > settings.log_max_download_bytes:
                    raise RuntimeError("file too large")
                with sftp.file(remote_file, "rb") as f:
                    while True:
                        chunk = f.read(65536)
                        if not chunk:
                            break
                        yield chunk
            finally:
                sftp.close()

    return StreamingResponse(iter_file(), media_type="application/octet-stream", headers={"Content-Disposition": f"attachment; filename={os.path.basename(file)}"})
