from __future__ import annotations

from pathlib import Path

from fastapi import APIRouter, Depends, HTTPException
from fastapi.responses import FileResponse, PlainTextResponse
from sqlalchemy import select
from sqlalchemy.orm import Session

from app.api.deps import get_current_actor
from app.db.models import ApiKey, ApiKeyTaskRel, Execution, ExecutionHost, TaskGroupRel, User, UserTaskGroup
from app.db.session import get_db
from app.schemas import ExecutionOut
from app.services.audit import audit
from app.services.runner import cancel_execution

router = APIRouter(prefix="/executions", tags=["executions"])


def ensure_execution_visible(db: Session, actor: User | ApiKey, execution_id: int) -> Execution:
    execution = db.get(Execution, execution_id)
    if not execution:
        raise HTTPException(status_code=404, detail="Execution not found")
    if isinstance(actor, ApiKey):
        allowed = db.scalar(
            select(ApiKeyTaskRel.task_id)
            .where(ApiKeyTaskRel.api_key_id == actor.id, ApiKeyTaskRel.task_id == execution.task_id)
            .limit(1)
        )
        if not allowed:
            raise HTTPException(status_code=404, detail="Execution not found")
        return execution
    if actor.role == "admin":
        return execution
    allowed = db.scalar(
        select(TaskGroupRel.task_id)
        .join(UserTaskGroup, UserTaskGroup.task_group_id == TaskGroupRel.task_group_id)
        .where(UserTaskGroup.user_id == actor.id, TaskGroupRel.task_id == execution.task_id)
        .limit(1)
    )
    if not allowed:
        raise HTTPException(status_code=404, detail="Execution not found")
    return execution


@router.get("/{execution_id}", response_model=ExecutionOut)
def get_execution(execution_id: int, current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)) -> Execution:
    execution = ensure_execution_visible(db, current_actor, execution_id)
    if isinstance(current_actor, ApiKey):
        db.commit()
    return execution


@router.post("/{execution_id}/cancel")
def cancel(execution_id: int, current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)) -> dict[str, bool]:
    execution = ensure_execution_visible(db, current_actor, execution_id)
    cancel_execution(db, execution)
    audit(db, current_actor if isinstance(current_actor, User) else None, "cancel_execution", "executions", {"execution_id": execution_id, "api_key_id": current_actor.id if isinstance(current_actor, ApiKey) else None})
    db.commit()
    return {"ok": True}


@router.get("/{execution_id}/log/{host_id}")
def download_log(execution_id: int, host_id: int, current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)):
    execution = ensure_execution_visible(db, current_actor, execution_id)
    eh = db.scalar(select(ExecutionHost).where(ExecutionHost.execution_id == execution.id, ExecutionHost.host_id == host_id))
    if not eh or not eh.log_file_path:
        raise HTTPException(status_code=404, detail="Log not found")
    path = Path(eh.log_file_path)
    if not path.exists():
        raise HTTPException(status_code=404, detail="Log file not found")
    return FileResponse(path, filename=path.name)


@router.get("/{execution_id}/log/{host_id}/preview")
def preview_log(execution_id: int, host_id: int, lines: int = 500, current_actor: User | ApiKey = Depends(get_current_actor), db: Session = Depends(get_db)):
    execution = ensure_execution_visible(db, current_actor, execution_id)
    eh = db.scalar(select(ExecutionHost).where(ExecutionHost.execution_id == execution.id, ExecutionHost.host_id == host_id))
    if not eh or not eh.log_file_path:
        raise HTTPException(status_code=404, detail="Log not found")
    path = Path(eh.log_file_path)
    if not path.exists():
        raise HTTPException(status_code=404, detail="Log file not found")
    content = "".join(path.read_text(encoding="utf-8", errors="replace").splitlines(True)[-lines:])
    return PlainTextResponse(content)
