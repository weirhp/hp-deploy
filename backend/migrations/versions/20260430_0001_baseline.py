"""baseline schema

Revision ID: 20260430_0001
Revises:
Create Date: 2026-04-30 00:00:00
"""
from __future__ import annotations

from alembic import op
import sqlalchemy as sa
from sqlalchemy import inspect


revision = "20260430_0001"
down_revision = None
branch_labels = None
depends_on = None


def _tables(metadata: sa.MetaData) -> list[sa.Table]:
    users = sa.Table(
        "users",
        metadata,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("username", sa.String(64), nullable=False, unique=True, index=True),
        sa.Column("password_hash", sa.String(255), nullable=False),
        sa.Column("role", sa.String(16), nullable=False),
        sa.Column("is_active", sa.Boolean(), nullable=False),
        sa.Column("must_change_password", sa.Boolean(), nullable=False),
        sa.Column("failed_login_count", sa.Integer(), nullable=False),
        sa.Column("locked_until", sa.DateTime(), nullable=True),
        sa.Column("created_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
    )
    task_groups = sa.Table(
        "task_groups",
        metadata,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("name", sa.String(128), nullable=False, unique=True, index=True),
        sa.Column("description", sa.Text(), nullable=True),
        sa.Column("created_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
    )
    ssh_keys = sa.Table(
        "ssh_keys",
        metadata,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("name", sa.String(128), nullable=False, unique=True, index=True),
        sa.Column("private_key_enc", sa.Text(), nullable=False),
        sa.Column("passphrase_enc", sa.Text(), nullable=True),
        sa.Column("public_key", sa.Text(), nullable=False),
        sa.Column("fingerprint", sa.String(128), nullable=True),
        sa.Column("description", sa.Text(), nullable=True),
        sa.Column("created_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
    )
    hosts = sa.Table(
        "hosts",
        metadata,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("name", sa.String(128), nullable=False, unique=True, index=True),
        sa.Column("address", sa.String(255), nullable=False),
        sa.Column("port", sa.Integer(), nullable=False),
        sa.Column("username", sa.String(128), nullable=False),
        sa.Column("auth_type", sa.String(16), nullable=False),
        sa.Column("credential_id", sa.Integer(), sa.ForeignKey("ssh_keys.id", ondelete="SET NULL"), nullable=True),
        sa.Column("password_enc", sa.Text(), nullable=True),
        sa.Column("private_key_enc", sa.Text(), nullable=True),
        sa.Column("description", sa.Text(), nullable=True),
        sa.Column("created_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
    )
    notification_configs = sa.Table(
        "notification_configs",
        metadata,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("name", sa.String(128), nullable=False, unique=True, index=True),
        sa.Column("provider", sa.String(32), nullable=False),
        sa.Column("hook_url_enc", sa.Text(), nullable=False),
        sa.Column("secret_enc", sa.Text(), nullable=True),
        sa.Column("is_active", sa.Boolean(), nullable=False),
        sa.Column("description", sa.Text(), nullable=True),
        sa.Column("created_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
    )
    tasks = sa.Table(
        "tasks",
        metadata,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("name", sa.String(128), nullable=False, unique=True, index=True),
        sa.Column("description", sa.Text(), nullable=True),
        sa.Column("script", sa.Text(), nullable=False),
        sa.Column("work_dir", sa.String(500), nullable=True),
        sa.Column("timeout_sec", sa.Integer(), nullable=False),
        sa.Column("run_mode", sa.String(16), nullable=False),
        sa.Column("created_by", sa.Integer(), sa.ForeignKey("users.id"), nullable=True),
        sa.Column("created_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
    )
    executions = sa.Table(
        "executions",
        metadata,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("task_id", sa.Integer(), sa.ForeignKey("tasks.id"), nullable=False, index=True),
        sa.Column("triggered_by", sa.Integer(), sa.ForeignKey("users.id"), nullable=True),
        sa.Column("status", sa.String(16), nullable=False),
        sa.Column("started_at", sa.DateTime(), nullable=True),
        sa.Column("finished_at", sa.DateTime(), nullable=True),
        sa.Column("exit_code", sa.Integer(), nullable=True),
        sa.Column("summary", sa.Text(), nullable=True),
        sa.Column("params_json", sa.Text(), nullable=True),
    )
    execution_hosts = sa.Table(
        "execution_hosts",
        metadata,
        sa.Column("id", sa.Integer(), primary_key=True),
        sa.Column("execution_id", sa.Integer(), sa.ForeignKey("executions.id", ondelete="CASCADE"), nullable=False, index=True),
        sa.Column("host_id", sa.Integer(), sa.ForeignKey("hosts.id"), nullable=False, index=True),
        sa.Column("status", sa.String(16), nullable=False),
        sa.Column("exit_code", sa.Integer(), nullable=True),
        sa.Column("started_at", sa.DateTime(), nullable=True),
        sa.Column("finished_at", sa.DateTime(), nullable=True),
        sa.Column("log_file_path", sa.String(1000), nullable=True),
    )
    return [
        users,
        task_groups,
        ssh_keys,
        hosts,
        notification_configs,
        tasks,
        sa.Table(
            "user_task_group",
            metadata,
            sa.Column("user_id", sa.Integer(), sa.ForeignKey("users.id", ondelete="CASCADE"), primary_key=True),
            sa.Column("task_group_id", sa.Integer(), sa.ForeignKey("task_groups.id", ondelete="CASCADE"), primary_key=True),
        ),
        sa.Table(
            "task_group_rel",
            metadata,
            sa.Column("task_id", sa.Integer(), sa.ForeignKey("tasks.id", ondelete="CASCADE"), primary_key=True),
            sa.Column("task_group_id", sa.Integer(), sa.ForeignKey("task_groups.id", ondelete="CASCADE"), primary_key=True),
        ),
        sa.Table(
            "task_host",
            metadata,
            sa.Column("task_id", sa.Integer(), sa.ForeignKey("tasks.id", ondelete="CASCADE"), primary_key=True),
            sa.Column("host_id", sa.Integer(), sa.ForeignKey("hosts.id", ondelete="RESTRICT"), primary_key=True),
        ),
        sa.Table(
            "task_notification_rel",
            metadata,
            sa.Column("task_id", sa.Integer(), sa.ForeignKey("tasks.id", ondelete="CASCADE"), primary_key=True),
            sa.Column(
                "notification_config_id",
                sa.Integer(),
                sa.ForeignKey("notification_configs.id", ondelete="CASCADE"),
                primary_key=True,
            ),
        ),
        sa.Table(
            "task_log_paths",
            metadata,
            sa.Column("id", sa.Integer(), primary_key=True),
            sa.Column("task_id", sa.Integer(), sa.ForeignKey("tasks.id", ondelete="CASCADE"), nullable=False, index=True),
            sa.Column("host_id", sa.Integer(), sa.ForeignKey("hosts.id", ondelete="SET NULL"), nullable=True),
            sa.Column("path", sa.String(1000), nullable=False),
            sa.Column("alias", sa.String(128), nullable=True),
        ),
        sa.Table(
            "task_params",
            metadata,
            sa.Column("id", sa.Integer(), primary_key=True),
            sa.Column("task_id", sa.Integer(), sa.ForeignKey("tasks.id", ondelete="CASCADE"), nullable=False, index=True),
            sa.Column("key", sa.String(64), nullable=False),
            sa.Column("label", sa.String(128), nullable=False),
            sa.Column("type", sa.String(16), nullable=False),
            sa.Column("required", sa.Boolean(), nullable=False),
            sa.Column("default_value", sa.Text(), nullable=True),
            sa.Column("options_json", sa.Text(), nullable=True),
            sa.Column("multiple", sa.Boolean(), nullable=False),
            sa.Column("sort_order", sa.Integer(), nullable=False),
            sa.UniqueConstraint("task_id", "key", name="uq_task_param_key"),
        ),
        executions,
        execution_hosts,
        sa.Table(
            "execution_log_chunks",
            metadata,
            sa.Column("id", sa.Integer(), primary_key=True),
            sa.Column(
                "execution_host_id",
                sa.Integer(),
                sa.ForeignKey("execution_hosts.id", ondelete="CASCADE"),
                nullable=False,
                index=True,
            ),
            sa.Column("seq", sa.Integer(), nullable=False),
            sa.Column("ts", sa.DateTime(), server_default=sa.func.now(), nullable=False),
            sa.Column("stream", sa.String(16), nullable=False),
            sa.Column("content", sa.Text(), nullable=False),
            sa.UniqueConstraint("execution_host_id", "seq", name="uq_execution_host_seq"),
        ),
        sa.Table(
            "system_settings",
            metadata,
            sa.Column("key", sa.String(128), primary_key=True),
            sa.Column("value", sa.Text(), nullable=False),
            sa.Column("updated_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
        ),
        sa.Table(
            "audit_logs",
            metadata,
            sa.Column("id", sa.Integer(), primary_key=True),
            sa.Column("user_id", sa.Integer(), sa.ForeignKey("users.id"), nullable=True),
            sa.Column("action", sa.String(128), nullable=False, index=True),
            sa.Column("target", sa.String(255), nullable=True),
            sa.Column("detail", sa.Text(), nullable=True),
            sa.Column("created_at", sa.DateTime(), server_default=sa.func.now(), nullable=False),
        ),
    ]


def upgrade() -> None:
    bind = op.get_bind()
    metadata = sa.MetaData()
    tables = _tables(metadata)
    metadata.create_all(bind=bind, tables=tables, checkfirst=True)

    inspector = inspect(bind)
    if "hosts" in inspector.get_table_names():
        host_columns = {col["name"] for col in inspector.get_columns("hosts")}
        if "credential_id" not in host_columns:
            op.add_column("hosts", sa.Column("credential_id", sa.Integer(), nullable=True))


def downgrade() -> None:
    bind = op.get_bind()
    metadata = sa.MetaData()
    metadata.reflect(bind=bind)
    for name in (
        "audit_logs",
        "system_settings",
        "execution_log_chunks",
        "execution_hosts",
        "executions",
        "task_params",
        "task_log_paths",
        "task_notification_rel",
        "task_host",
        "task_group_rel",
        "user_task_group",
        "tasks",
        "notification_configs",
        "hosts",
        "ssh_keys",
        "task_groups",
        "users",
    ):
        table = metadata.tables.get(name)
        if table is not None:
            table.drop(bind=bind, checkfirst=True)
