from __future__ import annotations

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware
from sqlalchemy.orm import Session

from app.api import api_keys, audit_logs, auth, executions, hosts, logs, notification_configs, ssh_keys, system, task_groups, tasks, users, websockets
from app.core.config import settings
from app.db.session import SessionLocal
from app.services.bootstrap import bootstrap_admin, bootstrap_system_settings, recover_stale_executions
from app.services.migrations import run_startup_migrations
from app.services.runner import start_queued_executions

app = FastAPI(title=settings.app_name, version="0.1.0")

app.add_middleware(
    CORSMiddleware,
    allow_origins=settings.cors_origins,
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)


@app.on_event("startup")
def on_startup() -> None:
    run_startup_migrations()
    db: Session = SessionLocal()
    try:
        bootstrap_admin(db)
        bootstrap_system_settings(db)
        recover_stale_executions(db)
    finally:
        db.close()
    start_queued_executions()


@app.get("/api/health")
def health() -> dict[str, str]:
    return {"status": "ok"}


app.include_router(auth.router, prefix="/api")
app.include_router(users.router, prefix="/api")
app.include_router(task_groups.router, prefix="/api")
app.include_router(hosts.router, prefix="/api")
app.include_router(ssh_keys.router, prefix="/api")
app.include_router(notification_configs.router, prefix="/api")
app.include_router(api_keys.router, prefix="/api")
app.include_router(tasks.router, prefix="/api")
app.include_router(executions.router, prefix="/api")
app.include_router(logs.router, prefix="/api")
app.include_router(audit_logs.router, prefix="/api")
app.include_router(system.router, prefix="/api")
app.include_router(websockets.router)
