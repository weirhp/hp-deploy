from __future__ import annotations

from fastapi import APIRouter, Depends
from sqlalchemy import func, select
from sqlalchemy.orm import Session

from app.api.deps import get_current_user, require_admin
from app.db.models import Execution, SystemSetting, Task, User
from app.db.session import get_db
from app.schemas import SystemSettingsOut, SystemSettingsUpdate
from app.services.audit import audit
from app.services.runner import get_max_concurrent_executions, get_queue_snapshot, start_queued_executions

router = APIRouter(prefix="/system", tags=["system"])


@router.get("/settings", response_model=SystemSettingsOut)
def get_settings(current_user: User = Depends(get_current_user), db: Session = Depends(get_db)) -> SystemSettingsOut:
    return SystemSettingsOut(max_concurrent_executions=get_max_concurrent_executions(db))


@router.put("/settings", response_model=SystemSettingsOut)
def update_settings(payload: SystemSettingsUpdate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> SystemSettingsOut:
    row = db.get(SystemSetting, "max_concurrent_executions")
    if row:
        row.value = str(payload.max_concurrent_executions)
    else:
        db.add(SystemSetting(key="max_concurrent_executions", value=str(payload.max_concurrent_executions)))
    audit(db, admin, "update_system_settings", "system", {"max_concurrent_executions": payload.max_concurrent_executions})
    db.commit()
    start_queued_executions()
    return SystemSettingsOut(max_concurrent_executions=payload.max_concurrent_executions)


@router.get("/overview")
def overview(current_user: User = Depends(get_current_user), db: Session = Depends(get_db)) -> dict:
    task_total = db.scalar(select(func.count()).select_from(Task)) or 0
    queue = get_queue_snapshot(db)
    status_rows = db.execute(
        select(Execution.status, func.count()).group_by(Execution.status)
    ).all()
    return {
        "tasks": {"total": task_total},
        "executions": {status: count for status, count in status_rows},
        "queue": queue,
    }
