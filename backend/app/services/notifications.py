from __future__ import annotations

import base64
import hashlib
import hmac
import json
import time
from datetime import datetime
from urllib import parse, request

from app.core.security import decrypt_text
from app.db.models import Execution, NotificationConfig


def notify_execution_started(execution: Execution) -> None:
    _notify_execution(execution, "开始执行")


def notify_execution_finished(execution: Execution) -> None:
    _notify_execution(execution, "执行完成")


def test_notification(config: NotificationConfig) -> None:
    if config.provider == "dingding":
        _send_dingding(config, "HP-Deploy 通知测试", "### HP-Deploy 通知测试\n\n这是一条测试消息，用于验证通知配置是否可用。")


def _notify_execution(execution: Execution, stage: str) -> None:
    task = execution.task
    configs = [cfg for cfg in (task.notification_configs if task else []) if cfg.is_active]
    if not configs:
        return
    title = f"HP-Deploy {stage}: {task.name if task else execution.task_id}"
    lines = [
        f"### {title}",
        f"- 任务: {task.name if task else execution.task_id}",
        f"- 执行 ID: {execution.id}",
        f"- 状态: {execution.status}",
        f"- 开始时间: {_format_dt(execution.started_at)}",
    ]
    if execution.finished_at:
        lines.append(f"- 结束时间: {_format_dt(execution.finished_at)}")
    if execution.summary:
        lines.append(f"- 摘要: {execution.summary}")
    content = "\n\n".join(lines)
    for config in configs:
        try:
            if config.provider == "dingding":
                _send_dingding(config, title, content)
        except Exception:
            # Notifications must not affect task execution.
            pass


def _format_dt(value: datetime | None) -> str:
    return value.strftime("%Y-%m-%d %H:%M:%S") if value else "-"


def _send_dingding(config: NotificationConfig, title: str, markdown: str) -> None:
    hook_url = decrypt_text(config.hook_url_enc)
    if not hook_url:
        return
    secret = decrypt_text(config.secret_enc)
    if secret:
        timestamp = str(round(time.time() * 1000))
        string_to_sign = f"{timestamp}\n{secret}".encode("utf-8")
        digest = hmac.new(secret.encode("utf-8"), string_to_sign, hashlib.sha256).digest()
        sign = parse.quote_plus(base64.b64encode(digest).decode("utf-8"))
        separator = "&" if "?" in hook_url else "?"
        hook_url = f"{hook_url}{separator}timestamp={timestamp}&sign={sign}"
    payload = {
        "msgtype": "markdown",
        "markdown": {"title": title, "text": markdown},
    }
    data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    req = request.Request(hook_url, data=data, headers={"Content-Type": "application/json"}, method="POST")
    with request.urlopen(req, timeout=5) as resp:
        resp.read()
