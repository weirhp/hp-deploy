# HP-Deploy

轻量级类 Jenkins 运维部署工具，基于 Python + SQLite + FastAPI + React。

## 功能

- JWT 登录，首启自动创建 `xadmin / admin123`
- 超级管理员 / 普通用户两种角色
- 用户管理、任务分组管理
- 主机管理、SSH 测试连接、Web SSH 终端
- 部署任务 CRUD、复制、参数化（文本 / 下拉，支持多选）
- 任务执行、历史记录、实时控制台输出
- 执行日志下载/预览
- 远端业务日志目录浏览、在线预览、tail -f WebSocket 跟随

## 启动后端

```bat
run-backend.bat
```

后端地址：`http://localhost:8000`
API 文档：`http://localhost:8000/docs`

后端配置通过 `HP_DEPLOY_` 前缀环境变量读取。默认会按顺序加载项目根目录或 `backend/` 下的 `.env` 与 `.env.{HP_DEPLOY_ENV}`；也可以设置 `HP_DEPLOY_ENV_FILE` 指定配置文件。

## 启动前端

```bat
run-frontend.bat
```

前端地址：`http://localhost:5173`

## Go 开发环境

如果本机没有全局 Go，可以使用项目脚本把 Go SDK 下载到 `.tools/go`：

```bat
powershell -ExecutionPolicy Bypass -File scripts\setup-go.ps1
```

Linux/macOS：

```sh
sh scripts/setup-go.sh
```

默认下载 Go 1.22.12。需要换版本时设置 `GO_VERSION`；需要走内部下载源时设置 `GO_DOWNLOAD_BASE_URL`。

本地启动 Go 后端：

```bat
run-go-backend.bat
```

停止：

```bat
stop-go-backend.bat
```

Linux/macOS：

```sh
sh scripts/run-go-backend.sh
sh scripts/stop-go-backend.sh
```

本地 Go 后端默认监听 `:8000`，数据库使用 `data/hp-deploy-go.sqlite3`，日志写入 `data/logs`。

## 默认账号

- 用户名：`xadmin`
- 密码：`admin123`

首次登录后请修改密码。

## 数据目录

运行时数据位于 `data/`：

- `hp-deploy.sqlite3`：SQLite 数据库
- `secret.key`：敏感字段加密密钥
- `logs/`：执行日志

## 数据库迁移

后端已接入 Alembic。服务启动时默认执行 `alembic upgrade head`，再初始化管理员、系统设置和执行恢复逻辑。

手动执行迁移：

```bat
cd backend
alembic -c alembic.ini upgrade head
```

生成新的迁移文件：

```bat
cd backend
alembic -c alembic.ini revision --autogenerate -m "change description"
```

## Docker Compose 部署

先创建生产配置：

```bat
copy .env.production.example .env.production
```

修改 `.env.production` 中的 `HP_DEPLOY_JWT_SECRET`、管理员初始密码、端口和跨域地址后启动：

```bat
docker-start.bat
```

停止：

```bat
docker-stop.bat
```

Linux/macOS 可使用统一部署脚本：

```sh
sh scripts/linux-deploy.sh init-env production
sh scripts/linux-deploy.sh start production
```

停止、重启、查看状态和日志：

```sh
sh scripts/linux-deploy.sh stop production
sh scripts/linux-deploy.sh restart production
sh scripts/linux-deploy.sh status production
sh scripts/linux-deploy.sh logs production
```

只看某个服务日志：

```sh
sh scripts/linux-deploy.sh backend-logs production
sh scripts/linux-deploy.sh frontend-logs production
```

手动执行数据库迁移：

```sh
sh scripts/linux-deploy.sh migrate production
```

备份运行数据：

```sh
sh scripts/linux-deploy.sh backup production
```

兼容脚本仍可使用：

```sh
sh scripts/docker-start.sh production
sh scripts/docker-stop.sh production
```

启动、停止、日志、迁移等 Compose 命令默认都会带项目名参数 `-p hpdeploy`，避免不同部署目录生成不同的容器名前缀。如需覆盖项目名，可设置环境变量 `HP_DEPLOY_COMPOSE_PROJECT`。

Compose 默认暴露：

- 前端：`http://localhost:8080`
- 后端 API：`http://localhost:8000`

前端容器会在启动时生成 `config.js`，可通过 `.env.production` 中的 `FRONTEND_API_BASE` 和 `FRONTEND_WS_BASE` 调整运行时 API / WebSocket 地址。

容器默认使用上海时区：`.env.production` 中的 `TZ=Asia/Shanghai` 会传入后端和前端容器，`docker-compose.yml` 会把宿主机的 `/usr/share/zoneinfo/Asia/Shanghai` 挂载为容器内的 `/etc/localtime`，不需要在镜像构建时安装 `tzdata`。

### 切换 Go 后端

项目包含实验性的 Go 后端实现，目录为 `backend-go/`。默认生产部署仍使用 Python 后端；如需切换 Go 后端，在 `.env.production` 中设置：

```env
HP_DEPLOY_BACKEND=go
```

然后重新启动：

```sh
sh scripts/linux-deploy.sh start production
```

或 Windows：

```bat
docker-start.bat production
```

部署脚本会自动叠加 `docker-compose.backend-go.yml`，服务名仍然是 `backend`，前端不需要修改访问地址。Go 后端默认使用 `/app/data/hp-deploy-go.sqlite3`，避免影响老的 Python 后端数据库。当前 Go 后端已覆盖登录、用户、任务、分组、密钥、通知、安全 Key、审计、概览、任务分页过滤、钉钉测试、SSH 连通性测试、远端文件管理、Web SSH 终端、远端业务日志浏览/tail、SSH 任务执行实时输出、执行队列、历史保留、执行通知、任务级权限控制、运行中取消和 Python Fernet 敏感字段兼容。

### 国内环境构建

`.env.production.example` 已内置国内构建参数：

```env
PYTHON_BASE_IMAGE=docker.1ms.run/library/python:3.12-slim
NODE_BASE_IMAGE=docker.1ms.run/library/node:22-alpine
NGINX_BASE_IMAGE=docker.1ms.run/library/nginx:1.27-alpine
GO_BASE_IMAGE=docker.1ms.run/library/golang:1.22-bookworm
DEBIAN_BASE_IMAGE=docker.1ms.run/library/debian:bookworm-slim
PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple
NPM_REGISTRY=https://registry.npmmirror.com
GOPROXY=https://goproxy.cn,direct
```

如果服务器已有公司内部镜像仓库，直接把 `PYTHON_BASE_IMAGE`、`NODE_BASE_IMAGE`、`NGINX_BASE_IMAGE` 改成内部镜像地址即可。Dockerfile 未依赖 `docker/dockerfile` 外部语法镜像，避免国内环境构建时额外访问 Docker Hub。
