from __future__ import annotations

from fastapi import APIRouter, Depends
from sqlalchemy import select
from sqlalchemy.orm import Session, selectinload

from app.api.deps import require_admin
from app.db.models import AuditLog, User
from app.db.session import get_db
from app.schemas import AuditLogOut

router = APIRouter(prefix="/audit-logs", tags=["audit-logs"])


@router.get("", response_model=list[AuditLogOut])
def list_audit_logs(offset: int = 0, limit: int = 200, _: User = Depends(require_admin), db: Session = Depends(get_db)) -> list[AuditLog]:
    stmt = (
        select(AuditLog)
        .options(selectinload(AuditLog.user))
        .order_by(AuditLog.id.desc())
        .offset(offset)
        .limit(limit)
    )
    return list(db.scalars(stmt))
