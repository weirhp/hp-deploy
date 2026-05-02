# HP-Deploy Go Backend

这是 HP-Deploy 的 Go 语言后端实现目录，用于逐步替换 Python FastAPI 后端。

## 当前状态

Go 后端已经提供：

- JWT 登录、退出、修改密码、当前用户信息
- 用户管理、任务分组管理
- 主机、SSH 密钥、通知配置、安全 Key 的基础 CRUD
- SSH 真实连通性测试
- 远端系统文件浏览、文本读取、保存、上传、删除、图片预览
- Web SSH 终端
- 远端业务日志浏览、预览、下载、清空、删除和 tail 跟踪
- 任务 CRUD、参数配置、通过 SSH 执行脚本、执行历史、日志文件和实时 WebSocket 输出
- 执行并发队列、同任务运行中防重复执行、历史记录保留
- 任务开始和结束钉钉通知
- 普通用户按任务分组授权可见，安全 Key 按授权任务可见
- 兼容 Python 后端 Fernet 加密字段，读取同一个 `secret.key` 后可解密老库中的主机密码、私钥、通知 Hook 等敏感字段
- Go 新写入的敏感字段也会使用 Fernet 加密
- 系统设置、系统概览、审计日志
- Docker Compose 可切换部署
- 任务中心分页、搜索、分组过滤和最后执行信息
- 钉钉机器人测试发送

仍需继续精细对齐的能力：

- Go 默认仍使用独立数据库 `/app/data/hp-deploy-go.sqlite3`，正式切老库前需要在测试环境先验证数据兼容
- 运行中任务取消已会关闭 Go 进程内的 SSH session/client；如果远端脚本自行 fork 到后台，仍需要脚本自行处理子进程退出

主要前端交互接口已具备可用实现，剩余项属于运行策略和权限细节对齐。

## 代码结构

- `cmd/server/main.go`：启动入口和配置加载
- `cmd/server/routes.go`：HTTP 路由注册
- `cmd/server/auth.go`：登录、JWT、权限中间件、安全 Key 认证
- `cmd/server/db.go`：SQLite 表初始化和管理员初始化
- `cmd/server/users.go`：用户管理
- `cmd/server/groups.go`：任务分组管理
- `cmd/server/hosts.go`：主机基础管理
- `cmd/server/ssh_client.go`：SSH 连接和认证
- `cmd/server/host_files.go`：远端 SFTP 文件管理和图片预览
- `cmd/server/ssh_keys.go`：SSH 密钥新增、导入、生成和公钥提取
- `cmd/server/notifications.go`：通知配置和钉钉测试
- `cmd/server/api_keys.go`：第三方安全 Key 管理
- `cmd/server/tasks.go`：任务、参数和执行历史兼容接口
- `cmd/server/runner.go`：通过 SSH 执行任务脚本
- `cmd/server/task_logs.go`：远端业务日志浏览、预览、下载、清空、删除
- `cmd/server/websocket.go`：Web SSH 终端、日志 tail、执行输出推送
- `cmd/server/views.go`：任务、执行、主机等响应结构组装
- `cmd/server/system.go`：系统设置、概览、审计日志
- `cmd/server/*_util.go`、`util.go`、`relations.go`：通用工具和关系表处理

## 本地构建

项目根目录可以放置本地 Go SDK 到 `.tools/go`，不要求全局安装 Go。优先使用项目脚本准备环境：

```powershell
scripts\setup-go.ps1
```

Linux/macOS:

```sh
sh scripts/setup-go.sh
```

PowerShell:

```powershell
$env:GOROOT = (Resolve-Path ..\.tools\go)
$env:PATH = "$env:GOROOT\bin;$env:PATH"
$env:GOPROXY = "https://goproxy.cn,direct"
go mod tidy
go build ./cmd/server
```

## Docker 构建

Go 后端通过项目根目录的 `docker-compose.backend-go.yml` 参与部署。默认生产部署仍使用 Python 后端。

切换 Go 后端：

```env
HP_DEPLOY_BACKEND=go
```

然后重新启动：

```sh
sh scripts/linux-deploy.sh start production
```

或 Windows:

```bat
docker-start.bat production
```

Go 后端默认使用独立数据库文件 `/app/data/hp-deploy-go.sqlite3`，避免影响已经部署的 Python 后端数据库。Go 已兼容 Python 后端的 Fernet `secret.key`，确认兼容后，可以在 `docker-compose.backend-go.yml` 中把 `HP_DEPLOY_GO_DATABASE_PATH` 调整为 `/app/data/hp-deploy.sqlite3`。
