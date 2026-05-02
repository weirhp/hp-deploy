from __future__ import annotations

from datetime import datetime
from typing import Any, Literal

from pydantic import BaseModel, Field


class TokenOut(BaseModel):
    access_token: str
    token_type: str = "bearer"
    must_change_password: bool = False
    user: "UserOut"


class LoginIn(BaseModel):
    username: str
    password: str


class ChangePasswordIn(BaseModel):
    old_password: str
    new_password: str = Field(min_length=8)


class TaskGroupBase(BaseModel):
    name: str
    description: str | None = None


class TaskGroupCreate(TaskGroupBase):
    pass


class TaskGroupUpdate(BaseModel):
    name: str | None = None
    description: str | None = None


class TaskGroupOut(TaskGroupBase):
    id: int
    created_at: datetime | None = None

    class Config:
        from_attributes = True


class UserCreate(BaseModel):
    username: str
    password: str = Field(min_length=8)
    role: Literal["admin", "user"] = "user"
    is_active: bool = True
    task_group_ids: list[int] = []


class UserUpdate(BaseModel):
    role: Literal["admin", "user"] | None = None
    is_active: bool | None = None
    task_group_ids: list[int] | None = None


class ResetPasswordIn(BaseModel):
    password: str = Field(min_length=8)


class UserOut(BaseModel):
    id: int
    username: str
    role: str
    is_active: bool
    must_change_password: bool
    task_groups: list[TaskGroupOut] = []

    class Config:
        from_attributes = True


class SshKeyCreate(BaseModel):
    name: str
    private_key: str
    passphrase: str | None = None
    description: str | None = None


class SshKeyUpdate(BaseModel):
    name: str | None = None
    private_key: str | None = None
    passphrase: str | None = None
    description: str | None = None


class SshKeyOut(BaseModel):
    id: int
    name: str
    public_key: str
    fingerprint: str | None
    description: str | None
    created_at: datetime | None = None

    class Config:
        from_attributes = True


class NotificationConfigCreate(BaseModel):
    name: str
    provider: Literal["dingding"] = "dingding"
    hook_url: str
    secret: str | None = None
    is_active: bool = True
    description: str | None = None


class NotificationConfigUpdate(BaseModel):
    name: str | None = None
    provider: Literal["dingding"] | None = None
    hook_url: str | None = None
    secret: str | None = None
    is_active: bool | None = None
    description: str | None = None


class NotificationConfigOut(BaseModel):
    id: int
    name: str
    provider: str
    hook_url_masked: str
    secret_set: bool
    is_active: bool
    description: str | None
    created_at: datetime | None = None

    class Config:
        from_attributes = True


class ApiKeyCreate(BaseModel):
    name: str
    is_active: bool = True
    description: str | None = None
    task_ids: list[int] = []


class ApiKeyUpdate(BaseModel):
    name: str | None = None
    is_active: bool | None = None
    description: str | None = None
    task_ids: list[int] | None = None


class ApiKeyOut(BaseModel):
    id: int
    name: str
    key_prefix: str
    is_active: bool
    description: str | None
    last_used_at: datetime | None = None
    created_at: datetime | None = None
    tasks: list["TaskLiteOut"] = []

    class Config:
        from_attributes = True


class ApiKeyCreateOut(BaseModel):
    api_key: ApiKeyOut
    key: str


class HostBase(BaseModel):
    name: str
    address: str
    port: int = 22
    username: str
    auth_type: Literal["password", "key"] = "password"
    credential_id: int | None = None
    is_bastion: bool = False
    bastion_host_id: int | None = None
    description: str | None = None


class HostCreate(HostBase):
    password: str | None = None
    private_key: str | None = None


class HostUpdate(BaseModel):
    name: str | None = None
    address: str | None = None
    port: int | None = None
    username: str | None = None
    auth_type: Literal["password", "key"] | None = None
    credential_id: int | None = None
    is_bastion: bool | None = None
    bastion_host_id: int | None = None
    password: str | None = None
    private_key: str | None = None
    description: str | None = None


class HostLiteOut(BaseModel):
    id: int
    name: str
    address: str
    port: int
    username: str
    is_bastion: bool = False

    class Config:
        from_attributes = True


class HostOut(HostBase):
    id: int
    credential: SshKeyOut | None = None
    bastion_host: HostLiteOut | None = None

    class Config:
        from_attributes = True


class TaskLogPathIn(BaseModel):
    id: int | None = None
    host_id: int | None = None
    path: str
    alias: str | None = None


class TaskParamIn(BaseModel):
    id: int | None = None
    key: str
    label: str
    type: Literal["text", "select", "execution_id"] = "text"
    source_task_id: int | None = None
    required: bool = False
    default_value: str | None = None
    options: list[str] = []
    multiple: bool = False
    sort_order: int = 0


class TaskParamOut(TaskParamIn):
    id: int

    class Config:
        from_attributes = True


class TaskCreate(BaseModel):
    name: str
    description: str | None = None
    script: str
    work_dir: str | None = None
    timeout_sec: int = 1800
    run_mode: Literal["parallel", "serial"] = "parallel"
    history_keep_count: int = Field(default=200, ge=0, le=10000)
    host_ids: list[int]
    task_group_ids: list[int]
    log_paths: list[TaskLogPathIn] = []
    params: list[TaskParamIn] = []
    notification_config_ids: list[int] = []


class TaskUpdate(BaseModel):
    name: str | None = None
    description: str | None = None
    script: str | None = None
    work_dir: str | None = None
    timeout_sec: int | None = None
    run_mode: Literal["parallel", "serial"] | None = None
    history_keep_count: int | None = Field(default=None, ge=0, le=10000)
    host_ids: list[int] | None = None
    task_group_ids: list[int] | None = None
    log_paths: list[TaskLogPathIn] | None = None
    params: list[TaskParamIn] | None = None
    notification_config_ids: list[int] | None = None


class TaskLogPathOut(BaseModel):
    id: int
    host_id: int | None
    path: str
    alias: str | None
    host: HostOut | None = None

    class Config:
        from_attributes = True


class TaskOut(BaseModel):
    id: int
    name: str
    description: str | None
    script: str
    work_dir: str | None
    timeout_sec: int
    run_mode: str
    history_keep_count: int | None = 200
    hosts: list[HostOut] = []
    task_groups: list[TaskGroupOut] = []
    log_paths: list[TaskLogPathOut] = []
    params: list[TaskParamOut] = []
    notification_configs: list[NotificationConfigOut] = []

    class Config:
        from_attributes = True


class TaskLiteOut(BaseModel):
    id: int
    name: str

    class Config:
        from_attributes = True


class RunTaskIn(BaseModel):
    params: dict[str, Any] = {}


class ExecutionHostOut(BaseModel):
    id: int
    host_id: int
    status: str
    exit_code: int | None
    started_at: datetime | None
    finished_at: datetime | None
    log_file_path: str | None
    host: HostOut | None = None

    class Config:
        from_attributes = True


class ExecutionOut(BaseModel):
    id: int
    task_id: int
    triggered_by: int | None
    status: str
    started_at: datetime | None
    finished_at: datetime | None
    exit_code: int | None
    summary: str | None
    params_json: str | None
    hosts: list[ExecutionHostOut] = []

    class Config:
        from_attributes = True


class AuditLogOut(BaseModel):
    id: int
    user_id: int | None
    user_username: str | None = None
    action: str
    target: str | None
    detail: str | None
    created_at: datetime

    class Config:
        from_attributes = True


class SystemSettingsOut(BaseModel):
    max_concurrent_executions: int


class SystemSettingsUpdate(BaseModel):
    max_concurrent_executions: int = Field(ge=1, le=100)
