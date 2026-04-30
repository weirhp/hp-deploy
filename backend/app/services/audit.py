from __future__ import annotations

import json
from typing import Any

from sqlalchemy.orm import Session

from app.db.models import AuditLog, User


def audit(db: Session, user: User | None, action: str, target: str | None = None, detail: Any = None) -> None:
    if detail is None or isinstance(detail, str):
        detail_text = detail
    else:
        detail_text = json.dumps(detail, ensure_ascii=False, default=str)
    db.add(AuditLog(user_id=user.id if user else None, action=action, target=target, detail=detail_text))
