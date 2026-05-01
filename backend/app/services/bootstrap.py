from __future__ import annotations

from sqlalchemy import inspect, select, text
from sqlalchemy.orm import Session

from app.core.config import settings
from app.core.security import hash_password
from app.db.models import Execution, ExecutionHost, SystemSetting, Task, User
from app.db.session import Base, engine
from app.services.audit import audit


def init_db() -> None:
    import app.db.models  # noqa: F401

    Base.metadata.create_all(bind=engine)
    _migrate_existing_sqlite()


def _migrate_existing_sqlite() -> None:
    if engine.dialect.name != "sqlite":
        return
    inspector = inspect(engine)
    host_columns = {col["name"] for col in inspector.get_columns("hosts")}
    with engine.begin() as conn:
        if "credential_id" not in host_columns:
            conn.execute(text("ALTER TABLE hosts ADD COLUMN credential_id INTEGER"))


def bootstrap_admin(db: Session) -> None:
    exists = db.scalar(select(User).where(User.role == "admin"))
    if exists:
        return
    admin = User(
        username=settings.bootstrap_admin_username,
        password_hash=hash_password(settings.bootstrap_admin_password),
        role="admin",
        is_active=True,
        must_change_password=True,
    )
    db.add(admin)
    db.flush()
    audit(db, admin, "bootstrap_admin", "users", {"username": admin.username})
    db.commit()


def bootstrap_system_settings(db: Session) -> None:
    if not db.get(SystemSetting, "max_concurrent_executions"):
        db.add(SystemSetting(key="max_concurrent_executions", value="2"))
    db.execute(text("UPDATE tasks SET history_keep_count = 200 WHERE history_keep_count IS NULL"))
    db.commit()


def recover_stale_executions(db: Session) -> None:
    rows = db.scalars(select(Execution).where(Execution.status.in_(("pending", "running")))).all()
    if not rows:
        return
    for execution in rows:
        execution.status = "failed"
        execution.summary = execution.summary or "服务重启后标记为失败"
        for host in execution.hosts:
            if host.status in {"pending", "running"}:
                host.status = "failed"
    db.commit()
