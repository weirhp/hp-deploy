from __future__ import annotations

import json

from fastapi import HTTPException
from sqlalchemy import select
from sqlalchemy.orm import Session

from app.db.models import Host, NotificationConfig, Task, TaskGroup, TaskLogPath, TaskParam
from app.schemas import TaskCreate, TaskParamIn, TaskUpdate


def load_hosts(db: Session, ids: list[int]) -> list[Host]:
    hosts = list(db.scalars(select(Host).where(Host.id.in_(ids)))) if ids else []
    if len(hosts) != len(set(ids)):
        raise HTTPException(status_code=400, detail="Some hosts do not exist")
    return hosts


def load_groups(db: Session, ids: list[int]) -> list[TaskGroup]:
    groups = list(db.scalars(select(TaskGroup).where(TaskGroup.id.in_(ids)))) if ids else []
    if len(groups) != len(set(ids)):
        raise HTTPException(status_code=400, detail="Some task groups do not exist")
    return groups


def load_notification_configs(db: Session, ids: list[int]) -> list[NotificationConfig]:
    configs = list(db.scalars(select(NotificationConfig).where(NotificationConfig.id.in_(ids)))) if ids else []
    if len(configs) != len(set(ids)):
        raise HTTPException(status_code=400, detail="Some notification configs do not exist")
    return configs


def set_task_children(db: Session, task: Task, payload: TaskCreate | TaskUpdate) -> None:
    if getattr(payload, "host_ids", None) is not None:
        task.hosts = load_hosts(db, payload.host_ids or [])
    if getattr(payload, "task_group_ids", None) is not None:
        task.task_groups = load_groups(db, payload.task_group_ids or [])
    if getattr(payload, "notification_config_ids", None) is not None:
        task.notification_configs = load_notification_configs(db, payload.notification_config_ids or [])
    if getattr(payload, "log_paths", None) is not None:
        log_paths = payload.log_paths or []
        if any(not x.host_id for x in log_paths):
            raise HTTPException(status_code=400, detail="Log path host is required")
        load_hosts(db, [x.host_id for x in log_paths if x.host_id])
        if task.id is not None:
            task.log_paths.clear()
            db.flush()
        task.log_paths = [TaskLogPath(host_id=x.host_id, path=x.path, alias=x.alias) for x in log_paths]
    if getattr(payload, "params", None) is not None:
        source_task_ids = [x.source_task_id for x in (payload.params or []) if x.type == "execution_id" and x.source_task_id]
        if source_task_ids:
            existing = set(db.scalars(select(Task.id).where(Task.id.in_(source_task_ids))).all())
            if existing != set(source_task_ids):
                raise HTTPException(status_code=400, detail="Some source tasks do not exist")
        if task.id is not None:
            task.params.clear()
            db.flush()
        task.params = [param_from_schema(x) for x in (payload.params or [])]


def param_from_schema(param: TaskParamIn) -> TaskParam:
    return TaskParam(
        key=param.key,
        label=param.label,
        type=param.type,
        source_task_id=param.source_task_id,
        required=param.required,
        default_value=param.default_value,
        options_json=json.dumps(param.options, ensure_ascii=False),
        multiple=param.multiple,
        sort_order=param.sort_order,
    )


def task_param_to_out(param: TaskParam) -> dict:
    return {
        "id": param.id,
        "key": param.key,
        "label": param.label,
        "type": param.type,
        "source_task_id": param.source_task_id,
        "required": param.required,
        "default_value": param.default_value,
        "options": json.loads(param.options_json or "[]"),
        "multiple": param.multiple,
        "sort_order": param.sort_order,
    }
