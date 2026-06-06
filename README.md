# HP-Deploy

轻量级类 Jenkins 运维部署工具，基于 Go + SQLite + React。

## 功能

- JWT 登录，首启自动创建 `xadmin / admin123`
- 超级管理员 / 普通用户两种角色
- 用户管理、任务分组管理
- 主机管理、SSH 测试连接、堡垒机跳转、Web SSH 终端
- SSH 密钥管理，支持导入和生成密钥
- 通知管理，支持钉钉机器人、飞书机器人、Email 和测试发送
- 部署任务 CRUD、复制、参数化、执行队列和历史保留
- 任务执行、历史记录、实时控制台输出
- 执行日志下载/预览
- 远端业务日志目录浏览、在线预览、下载、tail 跟随
- 安全 Key 管理，支持限制第三方系统可操作任务

## 本地启动

如果本机没有全局 Go，可以使用项目脚本把 Go SDK 下载到 `.tools/go`：

```bat
powershell -ExecutionPolicy Bypass -File scripts\setup-go.ps1
```

Linux/macOS：

```sh
sh scripts/setup-go.sh
```

启动后端：

```bat
run-go-backend.bat
```

停止后端：

```bat
stop-go-backend.bat
```

Linux/macOS：

```sh
sh scripts/run-go-backend.sh
sh scripts/stop-go-backend.sh
```

后端默认监听 `http://localhost:8000`，数据库使用 `data/hp-deploy.sqlite3`，日志写入 `data/logs`。

启动前端：

```bat
run-frontend.bat
```

前端地址：`http://localhost:5173`

## 默认账号

- 用户名：`xadmin`
- 密码：`admin123`

首次登录后请修改密码。

## 数据目录

运行时数据位于 `data/`：

- `hp-deploy.sqlite3`：SQLite 数据库
- `secret.key`：敏感字段加密密钥
- `logs/`：执行日志

Go 后端启动时会自动初始化和补齐 SQLite 表结构。

## Docker Compose 部署

先创建生产配置：

```bat
copy .env.production.example .env.production
```

修改 `.env.production` 中的 `HP_DEPLOY_JWT_SECRET`、管理员初始密码、端口后启动：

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

备份运行数据：

```sh
sh scripts/linux-deploy.sh backup production
```

兼容脚本仍可使用：

```sh
sh scripts/docker-start.sh production
sh scripts/docker-stop.sh production
```

启动、停止、日志等 Compose 命令默认都会带项目名参数 `-p hpdeploy`，避免不同部署目录生成不同的容器名前缀。如需覆盖项目名，可设置环境变量 `HP_DEPLOY_COMPOSE_PROJECT`。

Compose 默认暴露：

- 前端：`http://localhost:8080`
- 后端 API：`http://localhost:8000`

前端容器会在启动时生成 `config.js`，可通过 `.env.production` 中的 `FRONTEND_API_BASE` 和 `FRONTEND_WS_BASE` 调整运行时 API / WebSocket 地址。

容器默认使用上海时区：`.env.production` 中的 `TZ=Asia/Shanghai` 会传入后端和前端容器，`docker-compose.yml` 会把宿主机的 `/usr/share/zoneinfo/Asia/Shanghai` 挂载为容器内的 `/etc/localtime`。

## 国内环境构建

`.env.production.example` 已内置国内构建参数：

```env
GO_BASE_IMAGE=docker.1ms.run/library/golang:1.22-bookworm
BACKEND_RUNTIME_BASE_IMAGE=scratch
NODE_BASE_IMAGE=docker.1ms.run/library/node:22-alpine
NGINX_BASE_IMAGE=docker.1ms.run/library/nginx:1.27-alpine
GOPROXY=https://goproxy.cn,direct
NPM_REGISTRY=https://registry.npmmirror.com
```

后端运行层默认使用 `scratch`，静态 Go 二进制不再拉取 Debian 运行时镜像。如果服务器已有公司内部镜像仓库，直接把 `GO_BASE_IMAGE`、`NODE_BASE_IMAGE`、`NGINX_BASE_IMAGE` 改成内部镜像地址即可；只有明确需要自定义后端运行基础镜像时才改 `BACKEND_RUNTIME_BASE_IMAGE`。Dockerfile 未依赖 `docker/dockerfile` 外部语法镜像，避免国内环境构建时额外访问 Docker Hub。
