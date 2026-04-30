from __future__ import annotations

from fastapi import APIRouter, Depends, HTTPException
from sqlalchemy import select
from sqlalchemy.orm import Session

from app.api.deps import require_admin
from app.core.security import encrypt_text
from app.db.models import NotificationConfig, TaskNotificationRel, User
from app.db.session import get_db
from app.schemas import NotificationConfigCreate, NotificationConfigOut, NotificationConfigUpdate
from app.services.audit import audit
from app.services.notifications import test_notification

router = APIRouter(prefix="/notification-configs", tags=["notification-configs"])


@router.get("", response_model=list[NotificationConfigOut])
def list_notification_configs(_: User = Depends(require_admin), db: Session = Depends(get_db)) -> list[NotificationConfig]:
    return list(db.scalars(select(NotificationConfig).order_by(NotificationConfig.id.desc())))


@router.post("", response_model=NotificationConfigOut)
def create_notification_config(payload: NotificationConfigCreate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> NotificationConfig:
    if db.scalar(select(NotificationConfig).where(NotificationConfig.name == payload.name)):
        raise HTTPException(status_code=409, detail="Notification config name already exists")
    row = NotificationConfig(
        name=payload.name,
        provider=payload.provider,
        hook_url_enc=encrypt_text(payload.hook_url) or "",
        secret_enc=encrypt_text(payload.secret),
        is_active=payload.is_active,
        description=payload.description,
    )
    db.add(row)
    audit(db, admin, "create_notification_config", "notification_configs", {"name": row.name, "provider": row.provider})
    db.commit()
    db.refresh(row)
    return row


@router.put("/{config_id}", response_model=NotificationConfigOut)
def update_notification_config(config_id: int, payload: NotificationConfigUpdate, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> NotificationConfig:
    row = db.get(NotificationConfig, config_id)
    if not row:
        raise HTTPException(status_code=404, detail="Notification config not found")
    if payload.name is not None:
        exists = db.scalar(select(NotificationConfig).where(NotificationConfig.name == payload.name, NotificationConfig.id != config_id))
        if exists:
            raise HTTPException(status_code=409, detail="Notification config name already exists")
        row.name = payload.name
    if payload.provider is not None:
        row.provider = payload.provider
    if payload.hook_url is not None:
        row.hook_url_enc = encrypt_text(payload.hook_url) or ""
    if payload.secret is not None:
        row.secret_enc = encrypt_text(payload.secret)
    if payload.is_active is not None:
        row.is_active = payload.is_active
    if payload.description is not None:
        row.description = payload.description
    audit(db, admin, "update_notification_config", "notification_configs", {"config_id": row.id})
    db.commit()
    db.refresh(row)
    return row


@router.post("/{config_id}/test")
def test_notification_config(config_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    row = db.get(NotificationConfig, config_id)
    if not row:
        raise HTTPException(status_code=404, detail="Notification config not found")
    try:
        test_notification(row)
    except Exception as exc:
        raise HTTPException(status_code=400, detail=f"Notification test failed: {exc}") from exc
    audit(db, admin, "test_notification_config", "notification_configs", {"config_id": config_id})
    db.commit()
    return {"ok": True}


@router.delete("/{config_id}")
def delete_notification_config(config_id: int, admin: User = Depends(require_admin), db: Session = Depends(get_db)) -> dict[str, bool]:
    row = db.get(NotificationConfig, config_id)
    if not row:
        raise HTTPException(status_code=404, detail="Notification config not found")
    if db.scalar(select(TaskNotificationRel).where(TaskNotificationRel.notification_config_id == config_id)):
        raise HTTPException(status_code=400, detail="Notification config is referenced by tasks")
    db.delete(row)
    audit(db, admin, "delete_notification_config", "notification_configs", {"config_id": config_id})
    db.commit()
    return {"ok": True}
