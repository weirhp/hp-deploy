from __future__ import annotations

from datetime import datetime

from sqlalchemy import Boolean, DateTime, ForeignKey, Integer, String, Text, UniqueConstraint, func
from sqlalchemy.orm import Mapped, mapped_column, relationship

from app.db.session import Base


class TimestampMixin:
    created_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())
    updated_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now(), onupdate=func.now())


class UserTaskGroup(Base):
    __tablename__ = "user_task_group"
    user_id: Mapped[int] = mapped_column(ForeignKey("users.id", ondelete="CASCADE"), primary_key=True)
    task_group_id: Mapped[int] = mapped_column(ForeignKey("task_groups.id", ondelete="CASCADE"), primary_key=True)


class TaskGroupRel(Base):
    __tablename__ = "task_group_rel"
    task_id: Mapped[int] = mapped_column(ForeignKey("tasks.id", ondelete="CASCADE"), primary_key=True)
    task_group_id: Mapped[int] = mapped_column(ForeignKey("task_groups.id", ondelete="CASCADE"), primary_key=True)


class TaskHost(Base):
    __tablename__ = "task_host"
    task_id: Mapped[int] = mapped_column(ForeignKey("tasks.id", ondelete="CASCADE"), primary_key=True)
    host_id: Mapped[int] = mapped_column(ForeignKey("hosts.id", ondelete="RESTRICT"), primary_key=True)


class TaskNotificationRel(Base):
    __tablename__ = "task_notification_rel"
    task_id: Mapped[int] = mapped_column(ForeignKey("tasks.id", ondelete="CASCADE"), primary_key=True)
    notification_config_id: Mapped[int] = mapped_column(ForeignKey("notification_configs.id", ondelete="CASCADE"), primary_key=True)


class ApiKeyTaskRel(Base):
    __tablename__ = "api_key_task_rel"
    api_key_id: Mapped[int] = mapped_column(ForeignKey("api_keys.id", ondelete="CASCADE"), primary_key=True)
    task_id: Mapped[int] = mapped_column(ForeignKey("tasks.id", ondelete="CASCADE"), primary_key=True)


class User(Base, TimestampMixin):
    __tablename__ = "users"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    username: Mapped[str] = mapped_column(String(64), unique=True, index=True)
    password_hash: Mapped[str] = mapped_column(String(255))
    role: Mapped[str] = mapped_column(String(16), default="user")
    is_active: Mapped[bool] = mapped_column(Boolean, default=True)
    must_change_password: Mapped[bool] = mapped_column(Boolean, default=False)
    failed_login_count: Mapped[int] = mapped_column(Integer, default=0)
    locked_until: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)

    task_groups: Mapped[list[TaskGroup]] = relationship(
        secondary="user_task_group", back_populates="users", lazy="selectin"
    )


class TaskGroup(Base):
    __tablename__ = "task_groups"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(128), unique=True, index=True)
    description: Mapped[str | None] = mapped_column(Text, nullable=True)
    created_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())

    users: Mapped[list[User]] = relationship(
        secondary="user_task_group", back_populates="task_groups", lazy="selectin"
    )
    tasks: Mapped[list[Task]] = relationship(
        secondary="task_group_rel", back_populates="task_groups", lazy="selectin"
    )


class Host(Base, TimestampMixin):
    __tablename__ = "hosts"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(128), unique=True, index=True)
    address: Mapped[str] = mapped_column(String(255))
    port: Mapped[int] = mapped_column(Integer, default=22)
    username: Mapped[str] = mapped_column(String(128))
    auth_type: Mapped[str] = mapped_column(String(16), default="password")
    credential_id: Mapped[int | None] = mapped_column(ForeignKey("ssh_keys.id", ondelete="SET NULL"), nullable=True)
    password_enc: Mapped[str | None] = mapped_column(Text, nullable=True)
    private_key_enc: Mapped[str | None] = mapped_column(Text, nullable=True)
    is_bastion: Mapped[bool] = mapped_column(Boolean, default=False)
    bastion_host_id: Mapped[int | None] = mapped_column(ForeignKey("hosts.id", ondelete="SET NULL"), nullable=True)
    description: Mapped[str | None] = mapped_column(Text, nullable=True)

    tasks: Mapped[list[Task]] = relationship(secondary="task_host", back_populates="hosts", lazy="selectin")
    credential: Mapped[SshKey | None] = relationship(lazy="selectin")
    bastion_host: Mapped[Host | None] = relationship(remote_side=[id], foreign_keys=[bastion_host_id], lazy="selectin")


class SshKey(Base, TimestampMixin):
    __tablename__ = "ssh_keys"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(128), unique=True, index=True)
    private_key_enc: Mapped[str] = mapped_column(Text)
    passphrase_enc: Mapped[str | None] = mapped_column(Text, nullable=True)
    public_key: Mapped[str] = mapped_column(Text)
    fingerprint: Mapped[str | None] = mapped_column(String(128), nullable=True)
    description: Mapped[str | None] = mapped_column(Text, nullable=True)


class NotificationConfig(Base, TimestampMixin):
    __tablename__ = "notification_configs"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(128), unique=True, index=True)
    provider: Mapped[str] = mapped_column(String(32), default="dingding")
    hook_url_enc: Mapped[str] = mapped_column(Text)
    secret_enc: Mapped[str | None] = mapped_column(Text, nullable=True)
    is_active: Mapped[bool] = mapped_column(Boolean, default=True)
    description: Mapped[str | None] = mapped_column(Text, nullable=True)

    tasks: Mapped[list[Task]] = relationship(
        secondary="task_notification_rel", back_populates="notification_configs", lazy="selectin"
    )

    @property
    def hook_url_masked(self) -> str:
        return "已配置"

    @property
    def secret_set(self) -> bool:
        return bool(self.secret_enc)


class ApiKey(Base, TimestampMixin):
    __tablename__ = "api_keys"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(128), unique=True, index=True)
    key_hash: Mapped[str] = mapped_column(String(128), unique=True, index=True)
    key_prefix: Mapped[str] = mapped_column(String(16), index=True)
    is_active: Mapped[bool] = mapped_column(Boolean, default=True)
    description: Mapped[str | None] = mapped_column(Text, nullable=True)
    last_used_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)

    tasks: Mapped[list[Task]] = relationship(secondary="api_key_task_rel", back_populates="api_keys", lazy="selectin")


class Task(Base, TimestampMixin):
    __tablename__ = "tasks"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    name: Mapped[str] = mapped_column(String(128), unique=True, index=True)
    description: Mapped[str | None] = mapped_column(Text, nullable=True)
    script: Mapped[str] = mapped_column(Text)
    work_dir: Mapped[str | None] = mapped_column(String(500), nullable=True)
    timeout_sec: Mapped[int] = mapped_column(Integer, default=1800)
    run_mode: Mapped[str] = mapped_column(String(16), default="parallel")
    history_keep_count: Mapped[int] = mapped_column(Integer, default=200)
    created_by: Mapped[int | None] = mapped_column(ForeignKey("users.id"), nullable=True)

    hosts: Mapped[list[Host]] = relationship(secondary="task_host", back_populates="tasks", lazy="selectin")
    task_groups: Mapped[list[TaskGroup]] = relationship(
        secondary="task_group_rel", back_populates="tasks", lazy="selectin"
    )
    log_paths: Mapped[list[TaskLogPath]] = relationship(back_populates="task", cascade="all, delete-orphan", lazy="selectin")
    params: Mapped[list[TaskParam]] = relationship(
        back_populates="task",
        cascade="all, delete-orphan",
        lazy="selectin",
        order_by="TaskParam.sort_order",
        foreign_keys="TaskParam.task_id",
    )
    notification_configs: Mapped[list[NotificationConfig]] = relationship(
        secondary="task_notification_rel", back_populates="tasks", lazy="selectin"
    )
    api_keys: Mapped[list[ApiKey]] = relationship(secondary="api_key_task_rel", back_populates="tasks", lazy="selectin")


class TaskLogPath(Base):
    __tablename__ = "task_log_paths"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    task_id: Mapped[int] = mapped_column(ForeignKey("tasks.id", ondelete="CASCADE"), index=True)
    host_id: Mapped[int | None] = mapped_column(ForeignKey("hosts.id", ondelete="SET NULL"), nullable=True)
    path: Mapped[str] = mapped_column(String(1000))
    alias: Mapped[str | None] = mapped_column(String(128), nullable=True)

    task: Mapped[Task] = relationship(back_populates="log_paths")
    host: Mapped[Host | None] = relationship(lazy="selectin")


class TaskParam(Base):
    __tablename__ = "task_params"
    __table_args__ = (UniqueConstraint("task_id", "key", name="uq_task_param_key"),)

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    task_id: Mapped[int] = mapped_column(ForeignKey("tasks.id", ondelete="CASCADE"), index=True)
    key: Mapped[str] = mapped_column(String(64))
    label: Mapped[str] = mapped_column(String(128))
    type: Mapped[str] = mapped_column(String(16), default="text")
    source_task_id: Mapped[int | None] = mapped_column(ForeignKey("tasks.id", ondelete="SET NULL"), nullable=True)
    required: Mapped[bool] = mapped_column(Boolean, default=False)
    default_value: Mapped[str | None] = mapped_column(Text, nullable=True)
    options_json: Mapped[str | None] = mapped_column(Text, nullable=True)
    multiple: Mapped[bool] = mapped_column(Boolean, default=False)
    sort_order: Mapped[int] = mapped_column(Integer, default=0)

    task: Mapped[Task] = relationship(back_populates="params", foreign_keys=[task_id])

    @property
    def options(self) -> list[str]:
        import json

        try:
            return json.loads(self.options_json or "[]")
        except Exception:
            return []


class Execution(Base):
    __tablename__ = "executions"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    task_id: Mapped[int] = mapped_column(ForeignKey("tasks.id"), index=True)
    triggered_by: Mapped[int | None] = mapped_column(ForeignKey("users.id"), nullable=True)
    status: Mapped[str] = mapped_column(String(16), default="pending")
    started_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    finished_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    exit_code: Mapped[int | None] = mapped_column(Integer, nullable=True)
    summary: Mapped[str | None] = mapped_column(Text, nullable=True)
    params_json: Mapped[str | None] = mapped_column(Text, nullable=True)

    task: Mapped[Task] = relationship(lazy="selectin")
    hosts: Mapped[list[ExecutionHost]] = relationship(back_populates="execution", cascade="all, delete-orphan", lazy="selectin")


class ExecutionHost(Base):
    __tablename__ = "execution_hosts"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    execution_id: Mapped[int] = mapped_column(ForeignKey("executions.id", ondelete="CASCADE"), index=True)
    host_id: Mapped[int] = mapped_column(ForeignKey("hosts.id"), index=True)
    status: Mapped[str] = mapped_column(String(16), default="pending")
    exit_code: Mapped[int | None] = mapped_column(Integer, nullable=True)
    started_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    finished_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    log_file_path: Mapped[str | None] = mapped_column(String(1000), nullable=True)

    execution: Mapped[Execution] = relationship(back_populates="hosts")
    host: Mapped[Host] = relationship(lazy="selectin")
    chunks: Mapped[list[ExecutionLogChunk]] = relationship(back_populates="execution_host", cascade="all, delete-orphan")


class ExecutionLogChunk(Base):
    __tablename__ = "execution_log_chunks"
    __table_args__ = (UniqueConstraint("execution_host_id", "seq", name="uq_execution_host_seq"),)

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    execution_host_id: Mapped[int] = mapped_column(ForeignKey("execution_hosts.id", ondelete="CASCADE"), index=True)
    seq: Mapped[int] = mapped_column(Integer)
    ts: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())
    stream: Mapped[str] = mapped_column(String(16))
    content: Mapped[str] = mapped_column(Text)

    execution_host: Mapped[ExecutionHost] = relationship(back_populates="chunks")


class SystemSetting(Base):
    __tablename__ = "system_settings"

    key: Mapped[str] = mapped_column(String(128), primary_key=True)
    value: Mapped[str] = mapped_column(Text)
    updated_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now(), onupdate=func.now())


class AuditLog(Base):
    __tablename__ = "audit_logs"

    id: Mapped[int] = mapped_column(Integer, primary_key=True)
    user_id: Mapped[int | None] = mapped_column(ForeignKey("users.id"), nullable=True)
    action: Mapped[str] = mapped_column(String(128), index=True)
    target: Mapped[str | None] = mapped_column(String(255), nullable=True)
    detail: Mapped[str | None] = mapped_column(Text, nullable=True)
    created_at: Mapped[datetime] = mapped_column(DateTime, server_default=func.now())

    user: Mapped[User | None] = relationship(lazy="selectin")

    @property
    def user_username(self) -> str | None:
        return self.user.username if self.user else None
