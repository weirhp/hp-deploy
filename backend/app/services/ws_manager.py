from __future__ import annotations

from collections import defaultdict
from typing import Any

from fastapi import WebSocket


class WebSocketManager:
    def __init__(self) -> None:
        self.execution_clients: dict[int, set[WebSocket]] = defaultdict(set)

    async def connect_execution(self, execution_id: int, websocket: WebSocket) -> None:
        await websocket.accept()
        self.execution_clients[execution_id].add(websocket)

    def disconnect_execution(self, execution_id: int, websocket: WebSocket) -> None:
        self.execution_clients[execution_id].discard(websocket)
        if not self.execution_clients[execution_id]:
            self.execution_clients.pop(execution_id, None)

    async def broadcast_execution(self, execution_id: int, message: dict[str, Any]) -> None:
        stale: list[WebSocket] = []
        for ws in list(self.execution_clients.get(execution_id, set())):
            try:
                await ws.send_json(message)
            except Exception:
                stale.append(ws)
        for ws in stale:
            self.disconnect_execution(execution_id, ws)


manager = WebSocketManager()
