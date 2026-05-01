from __future__ import annotations

from datetime import datetime


def local_now() -> datetime:
    return datetime.now().replace(microsecond=0)
