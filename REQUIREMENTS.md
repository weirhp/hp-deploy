# HP-Deploy 运维部署工具 — 需求规格说明书 (Requirements Spec)

> 一个类 Jenkins 的轻量级运维部署工具。基于 Python + SQLite + Web 实现，聚焦"任务编排、远程执行、实时日志、权限分组"。

---

## 1. 项目概述

### 1.1 目标
为中小团队提供一个**轻量、自托管、无需复杂插件体系**的部署/运维任务执行平台，支持：
- 用户与权限管理（超级管理员 / 普通用户）
- 基于"任务分组"的权限隔离
- 远程主机统一管理（SSH 协议）
- 部署任务的创建、复制、执行、历史回溯
- 实时控制台输出（WebSocket 流式）
- 远程日志目录浏览与下载

### 1.2 非目标（首期不做）
- 不做分布式 Master/Agent 架构（单机即可）
- 不做插件市场
- 不做流水线 (Pipeline DSL)，只支持单步骤脚本（后续可扩展为多步骤）
- 不做 LDAP/SSO（首期仅本地账户）

---

## 2. 技术栈

| 层 | 选型 | 说明 |
|---|---|---|
| 语言 | Python 3.10+ | |
| Web 框架 | FastAPI | 原生支持 WebSocket，文档自动生成 |
| ORM | SQLAlchemy 2.x | |
| 数据库 | SQLite | 单文件，零运维 |
| 数据库迁移 | Alembic | |
| 异步任务 | APScheduler + 自管理子进程 | 不引入 Redis/Celery |
| 远程执行 | Paramiko（SSH） | 支持密码与密钥两种认证 |
| 前端 | React + Vite + TailwindCSS + shadcn/ui | SPA |
| 实时日志 | WebSocket | |
| 鉴权 | JWT (Access Token) + 后端会话 | |
| 密码存储 | bcrypt | |
| 部署形态 | 单进程 uvicorn，前端打包后由后端静态托管 | |

---

## 3. 角色与权限模型

### 3.1 角色
| 角色 | 标识 | 描述 |
|---|---|---|
| 超级管理员 | `admin` | 拥有系统全部权限，可管理用户、分组、主机、任务，可执行任意任务 |
| 普通用户 | `user` | 仅能查看/执行被分配到的"任务分组"下的任务；不能管理用户、分组、主机 |

### 3.2 权限矩阵（首期）
| 功能 | 超管 | 普通用户 |
|---|---|---|
| 用户管理（增删改、改密、分配分组） | ✅ | ❌ |
| 任务分组管理（增删改） | ✅ | ❌ |
| 主机管理（增删改、测试连通性、Web SSH 终端） | ✅ | ❌ 不可见 |
| 任务管理（创建/编辑/删除/复制） | ✅ | ❌ 首期普通用户**仅查看与执行**，不能创建/编辑/删除/复制 |
| 执行任务 | ✅ 全部 | ✅ 仅其所属分组下的任务 |
| 查看任务历史与日志 | ✅ 全部 | ✅ 仅其所属分组下的任务 |
| 修改自己的密码 | ✅ | ✅ |

> **分组即权限边界**：用户 ↔ 任务分组 是多对多关系；任务 ↔ 任务分组 也是多对多关系。普通用户能看到的任务 = 该用户所在任务分组的并集中包含的所有任务。

---

## 4. 数据模型 (ER 概要)

```
User (id, username, password_hash, role, is_active, created_at, updated_at)
TaskGroup (id, name, description, created_at)
UserTaskGroup (user_id, task_group_id)         -- M:N 用户-分组
Host (id, name, address, port, username, auth_type[password|key],
      password_enc, private_key_enc, description, created_at)
Task (id, name, description, script, work_dir, timeout_sec,
      created_by, created_at, updated_at)
TaskHost (task_id, host_id)                    -- M:N 任务-目标主机
TaskGroupRel (task_id, task_group_id)          -- M:N 任务-分组
TaskLogPath (id, task_id, host_id_nullable, path, alias)  -- 任务的远程日志目录（可多个）
TaskParam (id, task_id, key, label, type[text|select], required,
           default_value, options_json, multiple, sort_order)
           -- 任务参数定义；type=select 时 options_json 为 ["v1","v2",...]，multiple 仅 select 有效
Execution (id, task_id, triggered_by, status[pending|running|success|failed|canceled],
           started_at, finished_at, exit_code, summary, params_json)
           -- params_json 为本次执行用户填入的参数快照
ExecutionHost (id, execution_id, host_id, status, exit_code,
               started_at, finished_at, log_file_path)
ExecutionLogChunk (id, execution_host_id, seq, ts, stream[stdout|stderr], content)
                   -- 落盘到文件，DB 仅记元信息（性能考虑）
AuditLog (id, user_id, action, target, detail, created_at)
```

> 敏感字段（密码、私钥）使用对称加密（Fernet，密钥来自环境变量 `HP_DEPLOY_SECRET`）落库。

---

## 5. 功能详细需求

### 5.1 用户登录
- F-LOGIN-1：登录页输入用户名/密码，校验通过后下发 JWT。
- F-LOGIN-2：JWT 默认有效期 8 小时，过期前 30 分钟自动续签。
- F-LOGIN-3：连续 5 次密码错误后，账户锁定 15 分钟。
- F-LOGIN-4：登录、登出、修改密码均写入 `AuditLog`。
- F-LOGIN-5：首次启动系统时自动创建 `xadmin / admin123`（首登强制改密）。

### 5.2 用户管理（超管）
- F-USER-1：用户列表（分页、按用户名/角色搜索）。
- F-USER-2：新增用户：用户名（唯一）、初始密码、角色、是否启用、勾选所属任务分组（多选）。
- F-USER-3：编辑用户：角色、启用状态、所属任务分组。
- F-USER-4：重置密码（超管直接重置为指定值，目标用户下次登录强制改密）。
- F-USER-5：禁用而非物理删除（保留审计可追溯）；超管可二次确认后物理删除。
- F-USER-6：不允许删除自身、不允许把唯一一个 `admin` 改成 `user`。

### 5.3 任务分组管理（超管）
- F-GROUP-1：分组列表（名称、描述、关联用户数、关联任务数）。
- F-GROUP-2：增/改/删分组；删除前需确认（解绑所有用户与任务关联）。
- F-GROUP-3：分组名称全局唯一。

### 5.4 修改密码
- F-PWD-1：任何登录用户均可修改自己的密码：旧密码 + 新密码 + 确认新密码。
- F-PWD-2：密码强度规则：长度 ≥ 8，至少包含字母与数字。
- F-PWD-3：修改成功后失效当前以外的所有 token（可选实现）。

### 5.5 主机管理（**仅超级管理员**可见与操作）
- F-HOST-1：主机字段：名称、IP/域名、端口（默认 22）、SSH 用户名、认证方式（密码 / 密钥）、密码或私钥、描述。
- F-HOST-2：支持"测试连接"按钮，后端发起一次 `echo ok` 探测并返回结果。
- F-HOST-3：主机被任务引用时不允许删除，需先解除引用。
- F-HOST-4：私钥/密码加密存储，前端永不回显明文。
- F-HOST-5：普通用户访问主机管理相关 API 一律返回 403；前端导航对其隐藏入口。

#### 5.5.1 Web SSH 终端（超管专属）
- F-HOST-T1：主机列表中的每条记录提供 "打开终端" 操作，点击后在浏览器中打开**交互式 SSH 终端**（基于 xterm.js + WebSocket + Paramiko `invoke_shell`）。
- F-HOST-T2：终端以**多标签页（Tab）**形式承载，支持**同时打开多个不同主机或同一主机多个会话**；每个 Tab 独立维护 WebSocket 连接、终端尺寸、输入焦点。
- F-HOST-T3：支持窗口尺寸自适应（前端 resize 事件 → 后端 `resize_pty(cols, rows)`）。
- F-HOST-T4：会话空闲超时（默认 30 分钟）后自动断开；用户也可手动关闭单个 Tab。
- F-HOST-T5：每次开启/关闭终端、关键命令（可选记录开关）写入 `AuditLog`。
- F-HOST-T6：WebSocket 鉴权基于 JWT；服务端二次校验当前用户为超管，否则拒绝握手。
- F-HOST-T7：前端复制/粘贴、Ctrl+C/Ctrl+D 等常用键位与本地终端一致；支持暗色主题。

### 5.6 部署任务管理
#### 5.6.1 字段
| 字段 | 必填 | 说明 |
|---|---|---|
| 任务名称 | ✅ | 全局唯一 |
| 任务描述 | ❌ | 多行文本 |
| 目标主机 | ✅ | 多选，引用主机管理中的主机 |
| 执行脚本 | ✅ | 多行 Shell；执行时上传到目标主机临时目录 `/tmp/hp-deploy/<exec_id>.sh` 后 `bash` 执行 |
| 工作目录 | ❌ | 远程执行的 `cwd`，默认 `$HOME` |
| 超时时间 | ❌ | 单主机单次执行超时（秒），默认 1800 |
| 所在分组 | ✅ | 多选，至少一个 |
| 日志目录 | ❌ | 多个；每条包含：路径（远端绝对路径）、别名、可选绑定到具体主机（不绑定即所有目标主机通用） |
| 参数定义 | ❌ | 见 5.6.2，多条；执行时由触发者填值，作为环境变量注入脚本 |

#### 5.6.2 任务参数（Parameters）
- F-PARAM-1：每个任务可定义 0..N 个参数，每个参数包含：`key`（脚本内变量名，如 `VERSION`）、`label`（界面显示名）、`type`（`text` 文本输入 / `select` 下拉选择）、`required`、`default_value`、`sort_order`。
- F-PARAM-2：当 `type = select` 时，需配置候选项列表（`options`），并可设置 `multiple = true/false`：
  - 单选 → 注入为 `KEY=value`；
  - 多选 → 注入为 `KEY=value1,value2`（逗号分隔，UI 可配置分隔符，默认逗号）。
- F-PARAM-3：当 `type = text` 时为单行文本输入；可选填占位提示与正则校验（`pattern`）。
- F-PARAM-4：超管在任务编辑页通过"参数"子区块新增/编辑/排序/删除参数。
- F-PARAM-5：触发执行时弹出参数表单（按 `sort_order` 渲染），校验通过后才进入执行；无参数任务则直接执行。
- F-PARAM-6：参数值在远端脚本中以**环境变量**形式可见（执行器在 `bash script.sh` 前 `export KEY=...`），同时整体快照写入 `Execution.params_json`，可在历史详情中回看本次填入的值。
- F-PARAM-7：复制任务时参数定义一并复制。

#### 5.6.3 操作
- F-TASK-1：列表（按名称、分组筛选）；普通用户仅看到所属分组的任务。
- F-TASK-2：新增 / 编辑 / 删除（删除前确认，保留历史执行记录）。**仅超级管理员可用**。
- F-TASK-3：**复制任务**：克隆所有字段（含参数定义），名称默认追加 ` - Copy`，主机/分组/日志目录关联一并复制；复制后跳转到编辑页。**仅超级管理员可用**。
- F-TASK-4：详情页 Tab：`概览` / `执行历史` / `日志目录浏览` / `配置`（普通用户不可见 `配置` Tab 的编辑入口，仅可只读查看概览与历史/日志）。

### 5.7 任务执行
- F-RUN-1：点击"执行"，后端创建一条 `Execution` 与每个目标主机一条 `ExecutionHost`（状态 `pending`）。
- F-RUN-2：默认**并行**对所有目标主机执行；可在任务配置里切换"串行/并行"（首期默认并行，UI 预留开关）。
- F-RUN-3：实时控制台：前端通过 WebSocket 订阅 `/ws/executions/{id}`，后端将每台主机的 stdout/stderr 行级推送（带主机标签着色）。
- F-RUN-4：可以**取消执行**：后端发送中断（关闭 SSH 通道并尝试 kill 远端进程），状态置为 `canceled`。
- F-RUN-5：执行结束后，整体状态由所有 `ExecutionHost` 汇总：全部 success → success；任一 failed/canceled → failed/canceled。
- F-RUN-6：单次执行的完整日志同时落盘到 `data/logs/<task_id>/<exec_id>/<host_id>.log`，便于后续下载。

### 5.8 任务历史
- F-HIST-1：每次执行生成一条历史记录（编号、触发人、开始/结束时间、耗时、状态、各主机状态）。
- F-HIST-2：点击历史记录可"回看"控制台输出（从落盘日志读取并按需流式渲染）。
- F-HIST-3：支持下载单主机日志或打包下载本次全部日志（zip）。
- F-HIST-4：历史记录保留策略：默认保留最近 200 条 / 任务，超过则归档（仅删除日志文件，DB 记录保留）；可在系统设置中调整。

### 5.9 任务日志查看（业务日志，与执行日志区分）
> "对于每个任务可以查看他的日志信息" — 指任务在远端主机上产出的**业务日志文件**（如 `/var/log/app/app.log`），而非工具自身执行日志。

- F-LOG-1：任务详情页的"日志目录"Tab，列出该任务配置的所有日志目录及对应主机。
- F-LOG-2：点击某个目录 → 通过 SSH 列出目录下文件（名称、大小、修改时间）。
- F-LOG-3：点击文件 → 可选操作：
  - **在线查看（预览）**：读取末尾 N 行（默认 500，可调），在浏览器内文本展示，支持搜索高亮、自动换行开关、字体大小调节。
  - **实时跟随（tail -f）**：以 WebSocket 持续推送新增内容，类似 `tail -f`，前端自动滚动到底部；支持"暂停跟随 / 恢复跟随"按钮，暂停时可向上翻阅历史而不会被新数据打断。
  - **下载**：作为附件下载到本地。
- F-LOG-4：在线查看与 tail 模式可在同一页内**一键切换**；切换 tail 时，后端基于 SFTP/Shell 增量读取（`tail -F` 或基于 offset 轮询），断线后前端自动重连并从上次 offset 续传。
- F-LOG-5：仅允许在任务配置的目录范围内浏览（路径白名单校验，防止越权 `../`）。
- F-LOG-6：日志文件大小超过阈值（默认 100MB）时禁止整文件下载，提示使用预览或 tail。
- F-LOG-7：普通用户在其授权分组下的任务中可查看/跟随日志；非授权任务不可见。

---

## 6. 非功能需求

| 类别 | 要求 |
|---|---|
| 性能 | 单机支持 ≥ 50 个目标主机的并行执行；WebSocket 推送延迟 < 500ms |
| 安全 | 密码 bcrypt；敏感字段 Fernet 加密；JWT 鉴权；CSRF 由 Token 模型规避；所有写操作审计 |
| 可观测 | 结构化日志（JSON），按天滚动；关键操作进入 `AuditLog` |
| 可部署 | 提供 `docker-compose.yml` 与裸机启动脚本 `run.sh` / `run.bat` |
| 可移植 | 全部数据存在 `data/` 目录（DB + 日志 + 加密密钥），便于备份/迁移 |
| 国际化 | 首期仅中文 UI |
| 兼容 | 浏览器：Chrome / Edge 最新两个版本 |

---

## 7. 目录结构（建议）

```
hp-deploy/
├─ backend/
│  ├─ app/
│  │  ├─ api/            # 路由
│  │  ├─ core/           # 配置、安全、日志
│  │  ├─ db/             # session、models、migrations
│  │  ├─ services/       # 业务逻辑（auth/user/group/host/task/exec/log）
│  │  ├─ runner/         # SSH 执行器、WebSocket 推送
│  │  └─ main.py
│  ├─ alembic/
│  ├─ pyproject.toml
│  └─ README.md
├─ frontend/
│  ├─ src/
│  ├─ index.html
│  └─ package.json
├─ data/                 # 运行时数据（gitignore）
│  ├─ hp-deploy.sqlite3
│  ├─ logs/
│  └─ secret.key
├─ docker-compose.yml
└─ README.md
```

---

## 8. API 概览（草案）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/auth/login` | 登录 |
| POST | `/api/auth/logout` | 登出 |
| POST | `/api/auth/change-password` | 改密 |
| GET/POST/PUT/DELETE | `/api/users` | 用户管理（超管） |
| GET/POST/PUT/DELETE | `/api/task-groups` | 分组管理 |
| GET/POST/PUT/DELETE | `/api/hosts` | 主机管理（超管） |
| POST | `/api/hosts/{id}/test` | 测试连接（超管） |
| WS | `/ws/hosts/{id}/terminal` | Web SSH 交互终端（超管，支持多 Tab 多会话） |
| GET/POST/PUT/DELETE | `/api/tasks` | 任务管理 |
| POST | `/api/tasks/{id}/copy` | 复制任务 |
| POST | `/api/tasks/{id}/run` | 触发执行 |
| GET | `/api/tasks/{id}/executions` | 历史列表 |
| GET | `/api/executions/{id}` | 执行详情 |
| POST | `/api/executions/{id}/cancel` | 取消执行 |
| GET | `/api/executions/{id}/log/{host_id}` | 下载执行日志 |
| WS | `/ws/executions/{id}` | 实时控制台 |
| GET | `/api/tasks/{id}/log-paths/{lp_id}/list` | 列出业务日志目录 |
| GET | `/api/tasks/{id}/log-paths/{lp_id}/preview` | 在线查看业务日志（末尾 N 行） |
| WS | `/ws/tasks/{id}/log-paths/{lp_id}/tail` | 实时跟随业务日志（tail -f） |
| GET | `/api/tasks/{id}/params` | 任务参数定义列表 |
| PUT | `/api/tasks/{id}/params` | 批量保存任务参数定义（超管） |
| GET | `/api/audit-logs` | 审计日志（超管） |

---

## 9. 关键流程

### 9.1 任务执行时序
```
User → Web → POST /tasks/{id}/run
Web  → DB   : create Execution + ExecutionHost(pending)
Web  → User : { execution_id }   (立即返回)
Worker(异步) → 对每台主机：
    1. SSH 连接（带超时）
    2. 上传脚本到 /tmp/hp-deploy/<exec_id>.sh
    3. exec_command  bash <script>
    4. 行级读 stdout/stderr → 写盘 + 推送 WS
    5. 收集 exit_code → 更新 ExecutionHost 状态
所有主机完成 → 汇总 Execution 状态
```

### 9.2 普通用户可见任务计算
```sql
SELECT DISTINCT t.* FROM tasks t
JOIN task_group_rel tgr ON tgr.task_id = t.id
JOIN user_task_group utg ON utg.task_group_id = tgr.task_group_id
WHERE utg.user_id = :uid;
```

---

## 10. 里程碑（建议）

| M | 内容 | 估时 |
|---|---|---|
| M1 | 后端骨架：FastAPI + SQLAlchemy + Alembic + JWT 登录 + 用户/分组/改密 | 3d |
| M2 | 主机管理 + SSH 测试连接 + 加密落库 + Web SSH 多 Tab 终端 | 4d |
| M3 | 任务 CRUD + 复制 + 与主机/分组/日志目录的关联 + 任务参数（text/select 单/多选） | 4d |
| M4 | 执行引擎（Paramiko + 子线程/异步）+ 落盘 + WebSocket 实时输出 | 4d |
| M5 | 历史记录 + 回看 + 下载 | 2d |
| M6 | 业务日志浏览 / 预览 / tail / 下载 | 3d |
| M7 | 前端 SPA：登录、主框架、各模块 UI、实时控制台 | 8d |
| M8 | 打包：Docker、文档、首启向导 | 2d |

合计：约 **28 人日**。

---

## 11. 已确认决策

- **普通用户权限**：仅"查看 + 执行"任务，不能创建/编辑/删除/复制；不能访问主机管理。
- **主机管理**：仅超级管理员可见与操作，包括 Web SSH 终端。
- **任务参数化**：纳入首期，支持 `text` 与 `select`（select 可配置是否多选）。
- **在线日志**：支持网页预览 + 实时 tail 跟随，可暂停/恢复。

## 12. 待确认事项 (Open Questions)

1. **执行模式**：是否需要"串行执行多主机"作为可选项？（首期默认并行）
2. **审批流**：是否需要"任务执行前审批"？（首期不做）
3. **通知**：执行结果是否需要邮件/钉钉/飞书 Webhook 通知？
4. **多副本/HA**：单机即可？还是需要预留水平扩展能力？
5. **凭据复用**：是否需要"凭据库"（独立于主机的 SSH 凭据，主机引用凭据），便于密钥轮换？
6. **Web 终端命令审计**：终端内的输入命令是否需要逐条记录审计（合规场景）？默认不记录。

> 默认按"并行 / 不做审批 / 不通知 / 单机 / 不做凭据库 / 不审计命令"实施，如有不同意见请在评审时指出。
