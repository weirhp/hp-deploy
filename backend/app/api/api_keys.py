from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy import select
from sqlalchemy.orm import Session

from app.api.deps import require_admin
from app.core.security import generate_api_key, hash_api_key
from app.db.models import ApiKey, Task, User
from app.db.session import get_db
from app.schemas import ApiKeyCreate, ApiKeyCreateOut, ApiKeyOut, ApiKeyUpdate
from app.services.audit import audit

router = APIRouter(prefix="/api-keys", tags=["api-keys"])


def _load_tasks(db: Session, ids: list[int]) -> list[Task]:
    tasks = list(db.scalars(select(Task).where(Task.id.in_(ids)))) if ids else []
    if len(tasks) != len(set(ids)):
        raise HTTPException(status_code=400, detail="Some tasks do not exist")
    return tasks


@router.get("", response_model=list[ApiKeyOut])
def list_api_keys(admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> list[ApiKey]:
    return list(db.scalars(select(ApiKey).order_by(ApiKey.id.desc())))


@router.post("", response_model=ApiKeyCreateOut)
def create_api_key(payload: ApiKeyCreate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict:
    if db.scalar(select(ApiKey).where(ApiKey.name == payload.name)):
        raise HTTPException(status_code=409, detail="API key name already exists")
    raw_key = generate_api_key()
    api_key = ApiKey(
        name=payload.name,
        key_hash=hash_api_key(raw_key),
        key_prefix=raw_key[:12],
        is_active=payload.is_active,
        description=payload.description,
    )
    api_key.tasks = _load_tasks(db, payload.task_ids)
    db.add(api_key)
    audit(db, admin, "create_api_key", "api_keys", {"name": api_key.name, "task_ids": payload.task_ids})
    db.commit()
    db.refresh(api_key)
    return {"api_key": api_key, "key": raw_key}


@router.put("/{api_key_id}", response_model=ApiKeyOut)
def update_api_key(api_key_id: int, payload: ApiKeyUpdate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> ApiKey:
    api_key = db.get(ApiKey, api_key_id)
    if not api_key:
        raise HTTPException(status_code=404, detail="API key not found")
    if payload.name is not None and payload.name != api_key.name:
        if db.scalar(select(ApiKey).where(ApiKey.name == payload.name, ApiKey.id != api_key_id)):
            raise HTTPException(status_code=409, detail="API key name already exists")
        api_key.name = payload.name
    if payload.is_active is not None:
        api_key.is_active = payload.is_active
    if payload.description is not None:
        api_key.description = payload.description
    if payload.task_ids is not None:
        api_key.tasks = _load_tasks(db, payload.task_ids)
    audit(db, admin, "update_api_key", "api_keys", {"api_key_id": api_key_id})
    db.commit()
    db.refresh(api_key)
    return api_key


@router.delete("/{api_key_id}")
def delete_api_key(api_key_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    api_key = db.get(ApiKey, api_key_id)
    if not api_key:
        raise HTTPException(status_code=404, detail="API key not found")
    db.delete(api_key)
    audit(db, admin, "delete_api_key", "api_keys", {"api_key_id": api_key_id})
    db.commit()
    return {"ok": True}
