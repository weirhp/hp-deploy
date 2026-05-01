from __future__ import annotations

import asyncio
import json
import shlex
import shutil
import threading
from datetime import datetime
from pathlib import Path
from uuid import uuid4

from sqlalchemy import func, select
from sqlalchemy.orm import Session

from app.core.config import settings
from app.db.models import Execution, ExecutionHost, ExecutionLogChunk, Host, SystemSetting, Task, User
from app.db.session import SessionLocal
from app.services.notifications import notify_execution_finished, notify_execution_started
from app.services.ssh import ssh_client
from app.services.ws_manager import manager

_running_channels: dict[int, object] = {}
ACTIVE_EXECUTION_STATUSES = {"queued", "pending", "running"}


def get_max_concurrent_executions(db: Session) -> int:
    row = db.get(SystemSetting, "max_concurrent_executions")
    try:
        value = int(row.value) if row else 2
    except (TypeError, ValueError):
        value = 2
    return max(1, value)


def count_running_executions(db: Session) -> int:
    return db.scalar(select(func.count()).select_from(Execution).where(Execution.status.in_(("pending", "running")))) or 0


def get_queue_snapshot(db: Session) -> dict:
    max_concurrent = get_max_concurrent_executions(db)
    running = count_running_executions(db)
    queued_rows = db.scalars(select(Execution).where(Execution.status == "queued").order_by(Execution.id.asc())).all()
    return {
        "max_concurrent_executions": max_concurrent,
        "running": running,
        "queued": len(queued_rows),
        "available_slots": max(0, max_concurrent - running),
        "items": [
            {
                "id": row.id,
                "task_id": row.task_id,
                "task_name": row.task.name if row.task else "",
                "status": row.status,
                "created_at": row.started_at,
            }
            for row in queued_rows
        ],
    }


def _export_lines(params: dict) -> str:
    lines = []
    for key, value in params.items():
        if isinstance(value, list):
            value = ",".join(map(str, value))
        lines.append(f"export {key}={shlex.quote(str(value))}")
    return "\n".join(lines)


def _resolve_dynamic_params(params: dict, *, user: User | None, task: Task, execution_id: int) -> dict:
    now = datetime.utcnow()
    values = {
        "{{now}}": now.strftime("%Y-%m-%d %H:%M:%S"),
        "{{date}}": now.strftime("%Y-%m-%d"),
        "{{time}}": now.strftime("%H:%M:%S"),
        "{{timestamp}}": str(int(now.timestamp())),
        "{{timestamp_ms}}": str(int(now.timestamp() * 1000)),
        "{{uuid}}": str(uuid4()),
        "{{user}}": user.username if user else "api-key",
        "{{task_id}}": str(task.id),
        "{{execution_id}}": str(execution_id),
    }

    def resolve(value):
        if isinstance(value, list):
            return [resolve(item) for item in value]
        if isinstance(value, str):
            for token, replacement in values.items():
                value = value.replace(token, replacement)
        return value

    return {key: resolve(value) for key, value in params.items()}


def _with_default_params(task: Task, params: dict) -> dict:
    merged = {}
    for param in task.params:
        if param.default_value not in (None, ""):
            merged[param.key] = param.default_value
    merged.update(params or {})
    return merged


def start_execution(db: Session, task: Task, user: User | None, params: dict) -> Execution:
    existing = db.scalar(
        select(Execution)
        .where(Execution.task_id == task.id, Execution.status.in_(ACTIVE_EXECUTION_STATUSES))
        .order_by(Execution.id.desc())
        .limit(1)
    )
    if existing:
        return existing
    execution = Execution(
        task_id=task.id,
        triggered_by=user.id if user else None,
        status="pending" if count_running_executions(db) < get_max_concurrent_executions(db) else "queued",
        params_json="{}",
    )
    db.add(execution)
    db.flush()
    execution.params_json = json.dumps(
        _resolve_dynamic_params(_with_default_params(task, params), user=user, task=task, execution_id=execution.id),
        ensure_ascii=False,
    )
    for host in task.hosts:
        db.add(ExecutionHost(execution_id=execution.id, host_id=host.id, status="pending"))
    db.flush()
    return execution


def launch_execution(execution_id: int) -> None:
    db = SessionLocal()
    try:
        execution = db.get(Execution, execution_id)
        if not execution or execution.status != "pending" or execution.started_at is not None:
            return
        execution.status = "running"
        execution.started_at = datetime.utcnow()
        db.commit()
    finally:
        db.close()
    threading.Thread(target=_run_execution_thread, args=(execution_id,), daemon=True).start()


def _run_execution_thread(execution_id: int) -> None:
    db = SessionLocal()
    try:
        try:
            execution = db.get(Execution, execution_id)
            if not execution:
                return
            execution.status = "running"
            execution.started_at = execution.started_at or datetime.utcnow()
            db.commit()
            notify_execution_started(execution)
            task = execution.task
            params = json.loads(execution.params_json or "{}")
            if task.run_mode == "serial":
                for eh in execution.hosts:
                    _run_host(db, execution, eh, task, params)
            else:
                threads = []
                for eh in execution.hosts:
                    t = threading.Thread(target=_run_host_thread, args=(execution_id, eh.id), daemon=True)
                    t.start()
                    threads.append(t)
                for t in threads:
                    t.join()
                db.refresh(execution)
            statuses = [h.status for h in execution.hosts]
            if any(s == "canceled" for s in statuses):
                execution.status = "canceled"
            elif all(s == "success" for s in statuses):
                execution.status = "success"
                execution.exit_code = 0
            else:
                execution.status = "failed"
                execution.exit_code = 1
            execution.finished_at = datetime.utcnow()
            db.commit()
            notify_execution_finished(execution)
            asyncio.run(manager.broadcast_execution(execution_id, {"type": "status", "status": execution.status}))
            prune_task_history(db, task)
        except Exception as exc:
            _mark_execution_failed(db, execution_id, exc)
    finally:
        db.close()
        start_queued_executions()


def _mark_execution_failed(db: Session, execution_id: int, exc: Exception) -> None:
    execution = db.get(Execution, execution_id)
    if not execution:
        return
    now = datetime.utcnow()
    summary = f"[hp-deploy] {type(exc).__name__}: {exc}"
    execution.status = "failed"
    execution.exit_code = 1
    execution.summary = summary[:2000]
    execution.started_at = execution.started_at or now
    execution.finished_at = now
    for eh in execution.hosts:
        if eh.status in {"pending", "running"}:
            eh.status = "failed"
            eh.exit_code = 1
            eh.started_at = eh.started_at or now
            eh.finished_at = now
    db.commit()
    notify_execution_finished(execution)
    prune_task_history(db, execution.task)
    try:
        asyncio.run(manager.broadcast_execution(execution_id, {"type": "status", "status": "failed", "error": summary}))
    except Exception:
        pass


def prune_task_history(db: Session, task: Task) -> None:
    keep = task.history_keep_count if task.history_keep_count is not None else settings.exec_history_keep_per_task
    if keep < 0:
        return
    rows = db.scalars(select(Execution).where(Execution.task_id == task.id).order_by(Execution.id.desc())).all()
    stale = rows[keep:] if keep else rows
    if not stale:
        return
    for execution in stale:
        log_dir = Path(settings.exec_log_dir) / str(task.id) / str(execution.id)
        db.delete(execution)
        if log_dir.exists():
            shutil.rmtree(log_dir, ignore_errors=True)
    db.commit()


def start_queued_executions() -> None:
    db = SessionLocal()
    try:
        while count_running_executions(db) < get_max_concurrent_executions(db):
            execution = db.scalar(select(Execution).where(Execution.status == "queued").order_by(Execution.id.asc()).limit(1))
            if not execution:
                return
            execution.status = "pending"
            db.commit()
            launch_execution(execution.id)
    finally:
        db.close()


def _run_host_thread(execution_id: int, execution_host_id: int) -> None:
    db = SessionLocal()
    try:
        try:
            execution = db.get(Execution, execution_id)
            eh = db.get(ExecutionHost, execution_host_id)
            if not execution or not eh:
                return
            params = json.loads(execution.params_json or "{}")
            _run_host(db, execution, eh, execution.task, params)
        except Exception as exc:
            eh = db.get(ExecutionHost, execution_host_id)
            if eh:
                now = datetime.utcnow()
                eh.status = "failed"
                eh.exit_code = 1
                eh.started_at = eh.started_at or now
                eh.finished_at = now
                db.commit()
            try:
                asyncio.run(manager.broadcast_execution(execution_id, {"type": "line", "stream": "stderr", "content": f"[hp-deploy] {type(exc).__name__}: {exc}\n"}))
            except Exception:
                pass
    finally:
        db.close()


def _run_host(db: Session, execution: Execution, eh: ExecutionHost, task: Task, params: dict) -> None:
    host: Host = eh.host
    eh.status = "running"
    eh.started_at = datetime.utcnow()
    log_dir = Path(settings.exec_log_dir) / str(task.id) / str(execution.id)
    log_dir.mkdir(parents=True, exist_ok=True)
    log_path = log_dir / f"{host.id}.log"
    eh.log_file_path = str(log_path)
    db.commit()
    seq = 0
    try:
        with ssh_client(host, timeout=15) as client, log_path.open("a", encoding="utf-8") as fp:
            script_path = f"/tmp/hp-deploy/{execution.id}-{host.id}.sh"
            sftp = client.open_sftp()
            try:
                try:
                    sftp.mkdir("/tmp/hp-deploy")
                except Exception:
                    pass
                with sftp.file(script_path, "w") as remote:
                    remote.write(task.script)
                sftp.chmod(script_path, 0o700)
            finally:
                sftp.close()
            exports = _export_lines(params)
            cd = f"cd {shlex.quote(task.work_dir)} && " if task.work_dir else ""
            cmd = f"{exports}\n{cd}bash {shlex.quote(script_path)}"
            stdin, stdout, stderr = client.exec_command(cmd, get_pty=False, timeout=task.timeout_sec or settings.exec_default_timeout)
            _running_channels[eh.id] = stdout.channel
            for line in iter(stdout.readline, ""):
                seq = _append_log(db, eh, seq, "stdout", line, fp)
                asyncio.run(manager.broadcast_execution(execution.id, {"type": "line", "host_id": host.id, "stream": "stdout", "content": line}))
            err = stderr.read().decode(errors="replace")
            if err:
                for line in err.splitlines(True):
                    seq = _append_log(db, eh, seq, "stderr", line, fp)
                    asyncio.run(manager.broadcast_execution(execution.id, {"type": "line", "host_id": host.id, "stream": "stderr", "content": line}))
            exit_code = stdout.channel.recv_exit_status()
            eh.exit_code = exit_code
            eh.status = "success" if exit_code == 0 else "failed"
    except Exception as exc:
        with log_path.open("a", encoding="utf-8") as fp:
            seq = _append_log(db, eh, seq, "stderr", f"[hp-deploy] {exc}\n", fp)
        eh.status = "failed"
        eh.exit_code = 1
    finally:
        _running_channels.pop(eh.id, None)
        eh.finished_at = datetime.utcnow()
        db.commit()


def _append_log(db: Session, eh: ExecutionHost, seq: int, stream: str, content: str, fp) -> int:
    fp.write(content)
    fp.flush()
    db.add(ExecutionLogChunk(execution_host_id=eh.id, seq=seq, stream=stream, content=content))
    db.commit()
    return seq + 1


def cancel_execution(db: Session, execution: Execution) -> None:
    for eh in execution.hosts:
        ch = _running_channels.get(eh.id)
        if ch:
            try:
                ch.close()
            except Exception:
                pass
        if eh.status in {"pending", "running"}:
            eh.status = "canceled"
            eh.finished_at = datetime.utcnow()
    execution.status = "canceled"
    execution.finished_at = datetime.utcnow()
