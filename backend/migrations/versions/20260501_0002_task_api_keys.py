"""task settings and api keys

Revision ID: 20260501_0002
Revises: 20260430_0001
Create Date: 2026-05-01 00:00:00
"""
from __future__ import annotations

from alembic import op
import sqlalchemy as sa
from sqlalchemy import inspect


revision = "20260501_0002"
down_revision = "20260430_0001"
branch_labels = None
depends_on = None


def _columns(table_name: str) -> set[str]:
    bind = op.get_bind()
    inspector = inspect(bind)
    if table_name not in inspector.get_table_names():
        return set()
    return {col["name"] for col in inspector.get_columns(table_name)}


def upgrade() -> None:
    bind = op.get_bind()
    inspector = inspect(bind)
    tables = set(inspector.get_table_names())

    if "tasks" in tables and "history_keep_count" not in _columns("tasks"):
        op.add_column("tasks", sa.Column("history_keep_count", sa.Integer(), nullable=True))
    if "tasks" in tables:
        op.execute("UPDATE tasks SET history_keep_count = 200 WHERE history_keep_count IS NULL")

    if "task_params" in tables and "source_task_id" not in _columns("task_params"):
        op.add_column("task_params", sa.Column("source_task_id", sa.Integer(), nullable=True))

    if "api_keys" not in tables:
        op.create_table(
            "api_keys",
            sa.Column("id", sa.Integer(), primary_key=True),
            sa.Column("name", sa.String(128), nullable=False),
            sa.Column("key_hash", sa.String(128), nullable=False),
            sa.Column("key_prefix", sa.String(16), nullable=False),
            sa.Column("is_active", sa.Boolean(), nullable=False),
            sa.Column("description", sa.Text(), nullable=True),
            sa.Column("last_used_at", sa.DateTime(), nullable=True),
            sa.Column("created_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
            sa.Column("updated_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
        )
        op.create_index("ix_api_keys_name", "api_keys", ["name"], unique=True)
        op.create_index("ix_api_keys_key_hash", "api_keys", ["key_hash"], unique=True)
        op.create_index("ix_api_keys_key_prefix", "api_keys", ["key_prefix"])

    tables = set(inspect(bind).get_table_names())
    if "api_key_task_rel" not in tables:
        op.create_table(
            "api_key_task_rel",
            sa.Column("api_key_id", sa.Integer(), sa.ForeignKey("api_keys.id", ondelete="CASCADE"), primary_key=True),
            sa.Column("task_id", sa.Integer(), sa.ForeignKey("tasks.id", ondelete="CASCADE"), primary_key=True),
        )


def downgrade() -> None:
    bind = op.get_bind()
    metadata = sa.MetaData()
    metadata.reflect(bind=bind)
    for name in ("api_key_task_rel", "api_keys"):
        table = metadata.tables.get(name)
        if table is not None:
            table.drop(bind=bind, checkfirst=True)
