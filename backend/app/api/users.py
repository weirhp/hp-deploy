from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException, Query, status
from sqlalchemy import func, select
from sqlalchemy.orm import Session

from app.api.deps import require_admin
from app.core.security import hash_password
from app.db.models import TaskGroup, User
from app.db.session import get_db
from app.schemas import ResetPasswordIn, UserCreate, UserOut, UserUpdate
from app.services.audit import audit

router = APIRouter(prefix="/users", tags=["users"])


def _load_groups(db: Session, ids: list[int]) -> list[TaskGroup]:
    if not ids:
        return []
    groups = list(db.scalars(select(TaskGroup).where(TaskGroup.id.in_(ids))))
    if len(groups) != len(set(ids)):
        raise HTTPException(status_code=400, detail="Some task groups do not exist")
    return groups


@router.get("", response_model=list[UserOut])
def list_users(
    q: str | None = Query(default=None),
    role: str | None = Query(default=None),
    offset: int = 0,
    limit: int = 100,
    _: User = Depends(require_admin),
    db: Session = Depends(get_db),
) -> list[User]:
    stmt = select(User).order_by(User.id.desc()).offset(offset).limit(limit)
    if q:
        stmt = stmt.where(User.username.like(f"%{q}%"))
    if role:
        stmt = stmt.where(User.role == role)
    return list(db.scalars(stmt))


@router.post("", response_model=UserOut)
def create_user(payload: UserCreate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> User:
    if db.scalar(select(User).where(User.username == payload.username)):
        raise HTTPException(status_code=409, detail="Username already exists")
    user = User(
        username=payload.username,
        password_hash=hash_password(payload.password),
        role=payload.role,
        is_active=payload.is_active,
        must_change_password=True,
    )
    user.task_groups = _load_groups(db, payload.task_group_ids)
    db.add(user)
    audit(db, admin, "create_user", "users", {"username": user.username})
    db.commit()
    db.refresh(user)
    return user


@router.put("/{user_id}", response_model=UserOut)
def update_user(user_id: int, payload: UserUpdate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> User:
    user = db.get(User, user_id)
    if not user:
        raise HTTPException(status_code=404, detail="User not found")
    if payload.role is not None:
        if user.id == admin.id and payload.role != "admin":
            raise HTTPException(status_code=400, detail="Cannot downgrade yourself")
        if user.role == "admin" and payload.role != "admin":
            admin_count = db.scalar(select(func.count()).select_from(User).where(User.role == "admin", User.is_active == True))
            if admin_count <= 1:
                raise HTTPException(status_code=400, detail="At least one admin is required")
        user.role = payload.role
    if payload.is_active is not None:
        user.is_active = payload.is_active
    if payload.task_group_ids is not None:
        user.task_groups = _load_groups(db, payload.task_group_ids)
    audit(db, admin, "update_user", "users", {"user_id": user.id})
    db.commit()
    db.refresh(user)
    return user


@router.post("/{user_id}/reset-password")
def reset_password(user_id: int, payload: ResetPasswordIn, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    user = db.get(User, user_id)
    if not user:
        raise HTTPException(status_code=404, detail="User not found")
    user.password_hash = hash_password(payload.password)
    user.must_change_password = True
    audit(db, admin, "reset_password", "users", {"user_id": user.id})
    db.commit()
    return {"ok": True}


@router.delete("/{user_id}")
def delete_user(user_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    user = db.get(User, user_id)
    if not user:
        raise HTTPException(status_code=404, detail="User not found")
    if user.id == admin.id:
        raise HTTPException(status_code=400, detail="Cannot delete yourself")
    if user.role == "admin":
        admin_count = db.scalar(select(func.count()).select_from(User).where(User.role == "admin", User.is_active == True))
        if admin_count <= 1:
            raise HTTPException(status_code=400, detail="At least one admin is required")
    db.delete(user)
    audit(db, admin, "delete_user", "users", {"user_id": user_id})
    db.commit()
    return {"ok": True}
