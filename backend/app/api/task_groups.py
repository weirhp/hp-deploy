from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy import select
from sqlalchemy.orm import Session

from app.api.deps import require_admin
from app.db.models import TaskGroup, User
from app.db.session import get_db
from app.schemas import TaskGroupCreate, TaskGroupOut, TaskGroupUpdate
from app.services.audit import audit

router = APIRouter(prefix="/task-groups", tags=["task-groups"])


@router.get("", response_model=list[TaskGroupOut])
def list_groups(_: User = Depends(require_admin), db: Session = Depends(get_db)) -> list[TaskGroup]:
    return list(db.scalars(select(TaskGroup).order_by(TaskGroup.id.desc())))


@router.post("", response_model=TaskGroupOut)
def create_group(payload: TaskGroupCreate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> TaskGroup:
    if db.scalar(select(TaskGroup).where(TaskGroup.name == payload.name)):
        raise HTTPException(status_code=409, detail="Task group name already exists")
    group = TaskGroup(name=payload.name, description=payload.description)
    db.add(group)
    audit(db, admin, "create_task_group", "task_groups", {"name": group.name})
    db.commit()
    db.refresh(group)
    return group


@router.put("/{group_id}", response_model=TaskGroupOut)
def update_group(group_id: int, payload: TaskGroupUpdate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> TaskGroup:
    group = db.get(TaskGroup, group_id)
    if not group:
        raise HTTPException(status_code=404, detail="Task group not found")
    if payload.name is not None:
        exists = db.scalar(select(TaskGroup).where(TaskGroup.name == payload.name, TaskGroup.id != group_id))
        if exists:
            raise HTTPException(status_code=409, detail="Task group name already exists")
        group.name = payload.name
    if payload.description is not None:
        group.description = payload.description
    audit(db, admin, "update_task_group", "task_groups", {"group_id": group.id})
    db.commit()
    db.refresh(group)
    return group


@router.delete("/{group_id}")
def delete_group(group_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    group = db.get(TaskGroup, group_id)
    if not group:
        raise HTTPException(status_code=404, detail="Task group not found")
    db.delete(group)
    audit(db, admin, "delete_task_group", "task_groups", {"group_id": group_id})
    db.commit()
    return {"ok": True}
