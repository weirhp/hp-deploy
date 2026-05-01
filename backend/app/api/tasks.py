from __future__ import annotations

import json

from fastapi import APIRouter, Depends, HTTPException, Query
from sqlalchemy import func, select
from sqlalchemy.orm import Session

from app.api.deps import get_current_actor, get_current_user, require_admin
from app.db.models import ApiKey, ApiKeyTaskRel, Execution, Task, TaskGroupRel, User, UserTaskGroup
from app.db.session import get_db
from app.schemas import RunTaskIn, TaskCreate, TaskOut, TaskParamIn, TaskParamOut, TaskUpdate
from app.services.audit import audit
from app.services.task_utils import load_groups, load_hosts, param_from_schema, set_task_children, task_param_to_out

router = APIRouter(prefix="/tasks", tags=["tasks"])


def visible_tasks_stmt(actor: User | ApiKey):
    stmt = select(Task).distinct().order_by(Task.id.desc())
    if isinstance(actor, ApiKey):
        return stmt.join(ApiKeyTaskRel, ApiKeyTaskRel.task_id == Task.id).where(ApiKeyTaskRel.api_key_id == actor.id)
    if actor.role == "admin":
        return stmt
    return stmt.join(TaskGroupRel, TaskGroupRel.task_id == Task.id).join(
        UserTaskGroup, UserTaskGroup.task_group_id == TaskGroupRel.task_group_id
    ).where(UserTaskGroup.user_id == actor.id)


def ensure_task_visible(db: Session, actor: User | ApiKey, task_id: int) -> Task:
    task = db.scalar(visible_tasks_stmt(actor).where(Task.id == task_id))
    if not task:
        raise HTTPException(status_code=404, detail="Task not found")
    return task


@router.get("")
def list_tasks(
    q: str | None = Query(default=None),
    group_id: int | None = Query(default=None),
    page: int = Query(default=1, ge=1),
    page_size: int = Query(default=10, ge=1, le=100),
    current_actor: User | ApiKey = Depends(get_current_actor),
    db: Session = Depends(get_db),
) -> dict:
    stmt = visible_tasks_stmt(current_actor)
    if q:
        stmt = stmt.where((Task.name.like(f"%{q}%")) | (Task.description.like(f"%{q}%")))
    if group_id:
        stmt = stmt.join(TaskGroupRel, TaskGroupRel.task_id == Task.id).where(TaskGroupRel.task_group_id == group_id)
    all_rows = list(db.scalars(stmt).unique())
    total = len(all_rows)
    rows = all_rows[(page - 1) * page_size : page * page_size]
    active = db.scalars(select(Execution).where(Execution.status.in_(("queued", "pending", "running"))).order_by(Execution.id.desc())).all()
    active_by_task = {}
    for row in active:
        active_by_task.setdefault(row.task_id, row)
    latest_by_task = {}
    if rows:
        latest_rows = db.scalars(
            select(Execution)
            .where(Execution.task_id.in_([task.id for task in rows]))
            .order_by(Execution.task_id.asc(), Execution.id.desc())
        ).all()
        for row in latest_rows:
            latest_by_task.setdefault(row.task_id, row)
    items = []
    for task in rows:
        running = active_by_task.get(task.id)
        latest = latest_by_task.get(task.id)
        item = TaskOut.model_validate(task).model_dump(mode="json")
        item["active_execution"] = {"id": running.id, "status": running.status} if running else None
        item["last_execution"] = {"id": latest.id, "status": latest.status, "started_at": latest.started_at, "finished_at": latest.finished_at} if latest else None
        items.append(item)
    if isinstance(current_actor, ApiKey):
        db.commit()
    return {"items": items, "total": total, "page": page, "page_size": page_size}


@router.get("/{task_id}", response_model=TaskOut)
def get_task(task_id: int, current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)) -> Task:
    task = ensure_task_visible(db, current_actor, task_id)
    if isinstance(current_actor, ApiKey):
        db.commit()
    return task


@router.post("", response_model=TaskOut)
def create_task(payload: TaskCreate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> Task:
    if not payload.host_ids:
        raise HTTPException(status_code=400, detail="Hosts are required")
    if db.scalar(select(Task).where(Task.name == payload.name)):
        raise HTTPException(status_code=409, detail="Task name already exists")
    task = Task(
        name=payload.name,
        description=payload.description,
        script=payload.script,
        work_dir=payload.work_dir,
        timeout_sec=payload.timeout_sec,
        run_mode=payload.run_mode,
        history_keep_count=payload.history_keep_count,
        created_by=admin.id,
    )
    set_task_children(db, task, payload)
    db.add(task)
    audit(db, admin, "create_task", "tasks", {"name": task.name})
    db.commit()
    db.refresh(task)
    return task


@router.put("/{task_id}", response_model=TaskOut)
def update_task(task_id: int, payload: TaskUpdate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> Task:
    task = db.get(Task, task_id)
    if not task:
        raise HTTPException(status_code=404, detail="Task not found")
    if payload.name is not None and payload.name != task.name:
        if db.scalar(select(Task).where(Task.name == payload.name, Task.id != task_id)):
            raise HTTPException(status_code=409, detail="Task name already exists")
    for field in ["name", "description", "script", "work_dir", "timeout_sec", "run_mode", "history_keep_count"]:
        value = getattr(payload, field)
        if value is not None:
            setattr(task, field, value)
    set_task_children(db, task, payload)
    audit(db, admin, "update_task", "tasks", {"task_id": task.id})
    db.commit()
    db.refresh(task)
    return task


@router.delete("/{task_id}")
def delete_task(task_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    task = db.get(Task, task_id)
    if not task:
        raise HTTPException(status_code=404, detail="Task not found")
    db.delete(task)
    audit(db, admin, "delete_task", "tasks", {"task_id": task_id})
    db.commit()
    return {"ok": True}


@router.post("/{task_id}/copy", response_model=TaskOut)
def copy_task(task_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> Task:
    task = db.get(Task, task_id)
    if not task:
        raise HTTPException(status_code=404, detail="Task not found")
    base_name = f"{task.name} - Copy"
    name = base_name
    i = 2
    while db.scalar(select(Task).where(Task.name == name)):
        name = f"{base_name} {i}"
        i += 1
    new_task = Task(
        name=name,
        description=task.description,
        script=task.script,
        work_dir=task.work_dir,
        timeout_sec=task.timeout_sec,
        run_mode=task.run_mode,
        history_keep_count=task.history_keep_count,
        created_by=admin.id,
    )
    new_task.hosts = list(task.hosts)
    new_task.task_groups = list(task.task_groups)
    new_task.notification_configs = list(task.notification_configs)
    for lp in task.log_paths:
        new_task.log_paths.append(type(lp)(host_id=lp.host_id, path=lp.path, alias=lp.alias))
    for p in task.params:
        new_task.params.append(type(p)(key=p.key, label=p.label, type=p.type, source_task_id=p.source_task_id, required=p.required, default_value=p.default_value, options_json=p.options_json, multiple=p.multiple, sort_order=p.sort_order))
    db.add(new_task)
    audit(db, admin, "copy_task", "tasks", {"source_task_id": task_id, "new_name": name})
    db.commit()
    db.refresh(new_task)
    return new_task


@router.get("/{task_id}/params", response_model=list[TaskParamOut])
def list_params(task_id: int, current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)) -> list[dict]:
    task = ensure_task_visible(db, current_actor, task_id)
    if isinstance(current_actor, ApiKey):
        db.commit()
    return [task_param_to_out(p) for p in task.params]


@router.put("/{task_id}/params", response_model=list[TaskParamOut])
def save_params(task_id: int, payload: list[TaskParamIn], admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> list[dict]:
    task = db.get(Task, task_id)
    if not task:
        raise HTTPException(status_code=404, detail="Task not found")
    task.params = [param_from_schema(p) for p in payload]
    audit(db, admin, "save_task_params", "tasks", {"task_id": task_id})
    db.commit()
    db.refresh(task)
    return [task_param_to_out(p) for p in task.params]


@router.post("/{task_id}/run")
def run_task(task_id: int, payload: RunTaskIn, current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)) -> dict:
    from app.services.runner import launch_execution, start_execution

    task = ensure_task_visible(db, current_actor, task_id)
    user = current_actor if isinstance(current_actor, User) else None
    execution = start_execution(db, task, user, payload.params)
    audit(db, user, "run_task", "tasks", {"task_id": task_id, "execution_id": execution.id, "api_key_id": getattr(current_actor, "id", None) if isinstance(current_actor, ApiKey) else None})
    db.commit()
    if execution.status == "pending" and execution.started_at is None:
        launch_execution(execution.id)
    return {"execution_id": execution.id, "status": execution.status}


@router.get("/{task_id}/executions")
def list_task_executions(task_id: int, page: int = Query(default=1, ge=1), page_size: int = Query(default=20, ge=1, le=100), current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)) -> dict:
    ensure_task_visible(db, current_actor, task_id)
    total = db.scalar(select(func.count()).select_from(Execution).where(Execution.task_id == task_id)) or 0
    rows = db.scalars(select(Execution).where(Execution.task_id == task_id).order_by(Execution.id.desc()).offset((page - 1) * page_size).limit(page_size)).all()
    items = [
        {
            "id": row.id,
            "status": row.status,
            "started_at": row.started_at,
            "finished_at": row.finished_at,
            "summary": row.summary,
        }
        for row in rows
    ]
    if isinstance(current_actor, ApiKey):
        db.commit()
    return {"items": items, "total": total, "page": page, "page_size": page_size}
