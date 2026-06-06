# HP-Deploy Go Backend

这是 HP-Deploy 的唯一后端实现。

## 能力范围

- JWT 登录、退出、修改密码、当前用户信息
- 用户管理、任务分组管理
- 主机、堡垒机、SSH 密钥、通知配置、安全 Key 的 CRUD
- SSH 连通性测试
- 远端系统文件浏览、文本读取、保存、上传、删除、图片预览
- Web SSH 终端
- 远端业务日志浏览、预览、下载、清空、删除和 tail 跟踪
- 日志路径禁止跟随软链接
- 任务 CRUD、参数配置、通过 SSH 执行脚本、执行历史、日志文件和实时 WebSocket 输出
- 执行并发队列、同任务运行中防重复执行、历史记录保留
- 任务开始和结束外部通知，支持钉钉机器人、飞书机器人和 Email
- 普通用户按任务分组授权可见，安全 Key 按授权任务可见
- 敏感字段使用 Fernet 加密
- 系统设置、系统概览、审计日志
- Docker Compose 部署

## 代码结构

- `cmd/server/main.go`：启动入口和配置加载
- `cmd/server/routes.go`：HTTP 路由注册
- `cmd/server/auth.go`：登录、JWT、权限中间件、安全 Key 认证
- `cmd/server/db.go`：SQLite 表初始化和管理员初始化
- `cmd/server/users.go`：用户管理
- `cmd/server/groups.go`：任务分组管理
- `cmd/server/hosts.go`：主机基础管理
- `cmd/server/ssh_client.go`：SSH 连接、堡垒机转发和认证
- `cmd/server/host_files.go`：远端 SFTP 文件管理和图片预览
- `cmd/server/ssh_keys.go`：SSH 密钥新增、导入、生成和公钥提取
- `cmd/server/notifications.go`：通知配置、渠道发送和测试
- `cmd/server/api_keys.go`：第三方安全 Key 管理
- `cmd/server/tasks.go`：任务、参数和执行历史接口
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

项目根目录的 `docker-compose.yml` 会直接构建并运行本后端。

```sh
sh scripts/linux-deploy.sh start production
```

或 Windows:

```bat
docker-start.bat production
```
