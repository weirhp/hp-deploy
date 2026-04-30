"""Application settings."""
from __future__ import annotations

import os
from functools import lru_cache
from pathlib import Path

from pydantic_settings import BaseSettings, SettingsConfigDict


BASE_DIR = Path(__file__).resolve().parent.parent.parent  # backend/
PROJECT_ROOT = BASE_DIR.parent  # repo root
DATA_DIR = PROJECT_ROOT / "data"
LOG_DIR = DATA_DIR / "logs"
DATA_DIR.mkdir(parents=True, exist_ok=True)
LOG_DIR.mkdir(parents=True, exist_ok=True)


def _env_files() -> tuple[str, ...] | None:
    custom = os.environ.get("HP_DEPLOY_ENV_FILE")
    if custom:
        return (custom,)
    env_name = os.environ.get("HP_DEPLOY_ENV", "development")
    candidates = (
        PROJECT_ROOT / ".env",
        BASE_DIR / ".env",
        PROJECT_ROOT / f".env.{env_name}",
        BASE_DIR / f".env.{env_name}",
    )
    files = tuple(str(path) for path in candidates if path.exists())
    return files or None


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="HP_DEPLOY_", extra="ignore")

    app_name: str = "HP-Deploy"
    env: str = "development"
    debug: bool = False

    # database
    database_url: str = f"sqlite:///{(DATA_DIR / 'hp-deploy.sqlite3').as_posix()}"
    run_migrations_on_startup: bool = True

    # auth
    jwt_secret: str = "change-me-please-use-env-HP_DEPLOY_JWT_SECRET"
    jwt_algorithm: str = "HS256"
    jwt_expires_minutes: int = 60 * 8  # 8h

    # encryption key file (Fernet). Auto-generated on first launch.
    secret_key_file: Path = DATA_DIR / "secret.key"

    # admin bootstrap
    bootstrap_admin_username: str = "xadmin"
    bootstrap_admin_password: str = "admin123"

    # login lockout
    login_max_attempts: int = 5
    login_lock_minutes: int = 15

    # execution
    exec_default_timeout: int = 1800
    exec_log_dir: Path = LOG_DIR
    exec_history_keep_per_task: int = 200

    # log viewer
    log_preview_default_lines: int = 500
    log_max_download_bytes: int = 100 * 1024 * 1024  # 100MB

    # web ssh terminal
    terminal_idle_timeout_seconds: int = 1800

    # cors (for dev frontend)
    cors_origins: list[str] = ["http://localhost:5173", "http://127.0.0.1:5173"]


@lru_cache
def get_settings() -> Settings:
    s = Settings(_env_file=_env_files())
    # allow JWT secret override via env standard name as well
    env_jwt = os.environ.get("HP_DEPLOY_JWT_SECRET")
    if env_jwt:
        s.jwt_secret = env_jwt
    return s


settings = get_settings()
