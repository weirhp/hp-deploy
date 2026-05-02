"""host bastion settings

Revision ID: 20260502_0003
Revises: 20260501_0002
Create Date: 2026-05-02 00:00:00
"""
from __future__ import annotations

from alembic import op
import sqlalchemy as sa
from sqlalchemy import inspect


revision = "20260502_0003"
down_revision = "20260501_0002"
branch_labels = None
depends_on = None


def _columns(table_name: str) -> set[str]:
    bind = op.get_bind()
    inspector = inspect(bind)
    if table_name not in inspector.get_table_names():
        return set()
    return {col["name"] for col in inspector.get_columns(table_name)}


def upgrade() -> None:
    cols = _columns("hosts")
    if "is_bastion" not in cols:
        op.add_column("hosts", sa.Column("is_bastion", sa.Boolean(), nullable=False, server_default=sa.false()))
    if "bastion_host_id" not in cols:
        op.add_column("hosts", sa.Column("bastion_host_id", sa.Integer(), nullable=True))


def downgrade() -> None:
    # SQLite deployments keep additive host columns for compatibility.
    pass
