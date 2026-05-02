from __future__ import annotations

import asyncio
import select
import shlex

from fastapi import APIRouter, WebSocket
from sqlalchemy.orm import Session

from app.api.deps import get_ws_user
from app.api.executions import ensure_execution_visible
from app.api.logs import _ensure_log_path, _ensure_no_symlink, _safe_join
from app.core.config import settings
from app.db.models import Host
from app.db.session import SessionLocal
from app.services.audit import audit
from app.services.ssh import ssh_client
from app.services.ws_manager import manager

router = APIRouter(tags=["websockets"])


@router.websocket("/ws/executions/{execution_id}")
async def execution_ws(websocket: WebSocket, execution_id: int):
    db: Session = SessionLocal()
    try:
        user = await get_ws_user(websocket, db)
        ensure_execution_visible(db, user, execution_id)
        await manager.connect_execution(execution_id, websocket)
        while True:
            await websocket.receive_text()
    except Exception:
        pass
    finally:
        manager.disconnect_execution(execution_id, websocket)
        db.close()


@router.websocket("/ws/tasks/{task_id}/log-paths/{lp_id}/tail")
async def tail_log_ws(websocket: WebSocket, task_id: int, lp_id: int):
    db: Session = SessionLocal()
    try:
        user = await get_ws_user(websocket, db)
        lp = _ensure_log_path(db, task_id, lp_id, user)
        file = websocket.query_params.get("file")
        if not file:
            await websocket.close(code=4400)
            return
        await websocket.accept()
        host = lp.host or (lp.task.hosts[0] if lp.task.hosts else None)
        if not host:
            await websocket.send_json({"type": "error", "message": "No host available"})
            return
        remote_file = _safe_join(lp.path, file)
        cmd = f"tail -F {shlex.quote(remote_file)}"
        with ssh_client(host) as client:
            sftp = client.open_sftp()
            try:
                _ensure_no_symlink(sftp, lp.path, file)
            finally:
                sftp.close()
            _, stdout, stderr = client.exec_command(cmd, get_pty=True)
            ch = stdout.channel
            while True:
                if ch.recv_ready():
                    data = ch.recv(4096).decode(errors="replace")
                    await websocket.send_json({"type": "data", "content": data})
                await asyncio.sleep(0.2)
    except Exception:
        pass
    finally:
        db.close()


@router.websocket("/ws/hosts/{host_id}/terminal")
async def terminal_ws(websocket: WebSocket, host_id: int):
    db: Session = SessionLocal()
    try:
        user = await get_ws_user(websocket, db)
        if user.role != "admin":
            await websocket.close(code=4403)
            return
        host = db.get(Host, host_id)
        if not host:
            await websocket.close(code=4404)
            return
        await websocket.accept()
        audit(db, user, "open_terminal", "hosts", {"host_id": host_id})
        db.commit()
        with ssh_client(host) as client:
            channel = client.invoke_shell(term="xterm", width=120, height=32)
            channel.setblocking(0)

            async def reader():
                while True:
                    try:
                        if channel.recv_ready():
                            data = channel.recv(4096).decode(errors="replace")
                            await websocket.send_text(data)
                        await asyncio.sleep(0.02)
                    except Exception:
                        break

            reader_task = asyncio.create_task(reader())
            while True:
                msg = await asyncio.wait_for(websocket.receive_json(), timeout=settings.terminal_idle_timeout_seconds)
                t = msg.get("type")
                if t == "input":
                    channel.send(msg.get("data", ""))
                elif t == "resize":
                    channel.resize_pty(width=int(msg.get("cols", 120)), height=int(msg.get("rows", 32)))
                elif t == "close":
                    break
            reader_task.cancel()
            channel.close()
        audit(db, user, "close_terminal", "hosts", {"host_id": host_id})
        db.commit()
    except Exception:
        pass
    finally:
        db.close()
