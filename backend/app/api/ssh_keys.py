from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException, Query
from sqlalchemy import select
from sqlalchemy.orm import Session

from app.api.deps import require_admin
from app.core.security import encrypt_text
from app.db.models import Host, SshKey, User
from app.db.session import get_db
from app.schemas import SshKeyCreate, SshKeyOut, SshKeyUpdate
from app.services.audit import audit
from app.services.ssh_keys import generate_key_pair, public_key_from_private

router = APIRouter(prefix="/ssh-keys", tags=["ssh-keys"])


@router.get("", response_model=list[SshKeyOut])
def list_ssh_keys(_: User = Depends(require_admin), db: Session = Depends(get_db)) -> list[SshKey]:
    return list(db.scalars(select(SshKey).order_by(SshKey.id.desc())))


@router.post("", response_model=SshKeyOut)
def create_ssh_key(payload: SshKeyCreate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> SshKey:
    if db.scalar(select(SshKey).where(SshKey.name == payload.name)):
        raise HTTPException(status_code=409, detail="SSH key name already exists")
    try:
        public_key, fingerprint = public_key_from_private(payload.private_key, payload.passphrase)
    except Exception as exc:
        raise HTTPException(status_code=400, detail=f"Invalid private key: {exc}") from exc
    row = SshKey(
        name=payload.name,
        private_key_enc=encrypt_text(payload.private_key) or "",
        passphrase_enc=encrypt_text(payload.passphrase),
        public_key=public_key,
        fingerprint=fingerprint,
        description=payload.description,
    )
    db.add(row)
    audit(db, admin, "create_ssh_key", "ssh_keys", {"name": row.name})
    db.commit()
    db.refresh(row)
    return row


@router.post("/generate")
def generate_ssh_key(
    key_type: str = Query(default="ed25519", pattern="^(rsa|ed25519)$"),
    _: User = Depends(require_admin),
) -> dict[str, str]:
    private_key, public_key, fingerprint = generate_key_pair(key_type=key_type)
    return {"type": key_type, "private_key": private_key, "public_key": public_key, "fingerprint": fingerprint}


@router.put("/{key_id}", response_model=SshKeyOut)
def update_ssh_key(key_id: int, payload: SshKeyUpdate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> SshKey:
    row = db.get(SshKey, key_id)
    if not row:
        raise HTTPException(status_code=404, detail="SSH key not found")
    if payload.name is not None:
        exists = db.scalar(select(SshKey).where(SshKey.name == payload.name, SshKey.id != key_id))
        if exists:
            raise HTTPException(status_code=409, detail="SSH key name already exists")
        row.name = payload.name
    if payload.description is not None:
        row.description = payload.description
    if payload.private_key is not None:
        try:
            public_key, fingerprint = public_key_from_private(payload.private_key, payload.passphrase)
        except Exception as exc:
            raise HTTPException(status_code=400, detail=f"Invalid private key: {exc}") from exc
        row.private_key_enc = encrypt_text(payload.private_key) or ""
        row.passphrase_enc = encrypt_text(payload.passphrase)
        row.public_key = public_key
        row.fingerprint = fingerprint
    elif payload.passphrase is not None:
        row.passphrase_enc = encrypt_text(payload.passphrase)
    audit(db, admin, "update_ssh_key", "ssh_keys", {"key_id": row.id})
    db.commit()
    db.refresh(row)
    return row


@router.delete("/{key_id}")
def delete_ssh_key(key_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    row = db.get(SshKey, key_id)
    if not row:
        raise HTTPException(status_code=404, detail="SSH key not found")
    if db.scalar(select(Host).where(Host.credential_id == key_id)):
        raise HTTPException(status_code=400, detail="SSH key is referenced by hosts")
    db.delete(row)
    audit(db, admin, "delete_ssh_key", "ssh_keys", {"key_id": key_id})
    db.commit()
    return {"ok": True}
