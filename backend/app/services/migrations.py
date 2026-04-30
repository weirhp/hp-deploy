from __future__ import annotations

from pathlib import Path

from alembic import command
from alembic.config import Config

from app.core.config import BASE_DIR, settings


def _config() -> Config:
    config_path = BASE_DIR / "alembic.ini"
    cfg = Config(str(config_path))
    cfg.set_main_option("script_location", str(BASE_DIR / "migrations"))
    cfg.set_main_option("sqlalchemy.url", settings.database_url.replace("%", "%%"))
    return cfg


def run_startup_migrations() -> None:
    if not settings.run_migrations_on_startup:
        return
    Path(settings.exec_log_dir).mkdir(parents=True, exist_ok=True)
    command.upgrade(_config(), "head")
