# AGENTS.md

本文件是给 AI 编码助手和协作者使用的项目级约定。修改代码前先阅读本文件和相关模块，优先沿用现有实现方式。

## 项目结构

- `backend/`：FastAPI + SQLAlchemy + Alembic 后端。
- `backend-go/`：Go 语言后端实现，当前用于逐步替换 Python 后端。
- `frontend/`：React + Vite 前端。
- `scripts/`：Linux/macOS 部署脚本和兼容脚本。
- `data/`：运行时数据目录，包含 SQLite 数据库、密钥和日志，不要把运行数据提交到仓库。
- `docker-compose.yml`、`docker-start.bat`、`docker-stop.bat`：容器部署入口。

## 通用规则

- 保持改动范围小，优先修复用户提出的问题，不做无关重构。
- 不要回滚或覆盖未确认来源的本地改动。
- 不要提交运行时数据、构建产物和本地环境文件，例如 `data/`、`frontend/dist/`、`.env.production`。
- 代码和文档默认使用 UTF-8。已有中文文档和中文界面文案可以继续使用中文。
- 搜索代码优先使用 `rg`。
- 手工编辑文件优先使用补丁方式，避免用脚本批量重写无关内容。

## 后端约定

- 后端入口和路由在 `backend/app/main.py` 与 `backend/app/api/`。
- 数据模型在 `backend/app/db/models.py`，接口模型在 `backend/app/schemas.py`。
- 业务逻辑尽量放到 `backend/app/services/`，接口层保持薄一些。
- 新增或修改数据库表结构时，必须新增 Alembic 迁移文件到 `backend/migrations/versions/`。
- 仅新增 Pydantic 返回字段、模型 `@property` 或查询预加载，不属于表结构变更，不需要迁移。
- 时间字段优先使用项目已有时间工具；不要重新引入零散的 `datetime.utcnow()`。
- 修改后端后至少运行：

```bat
cd backend
python -m compileall app
```

涉及迁移时还要验证：

```bat
cd backend
alembic -c alembic.ini upgrade head
```

## Go 后端约定

- Go 后端位于 `backend-go/`，入口在 `backend-go/cmd/server/main.go`。
- 当前 Go 后端优先保证接口路径和返回结构兼容前端；强交互能力可以逐步迁移。
- 本地没有全局 Go 时，可以使用项目内 `.tools/go/bin/go.exe`。
- 修改 Go 后端后运行：

```bat
cd backend-go
go fmt ./...
go mod tidy
go build ./cmd/server
```

- 如果本机没有全局 Go，先运行 `scripts\setup-go.ps1` 或 `sh scripts/setup-go.sh`，使用项目内 `.tools/go`。
- 不要提交本地编译出的 `backend-go/*.exe`。

## 前端约定

- 页面组件在 `frontend/src/pages/`，通用 UI 在 `frontend/src/components/`。
- API 调用统一走 `frontend/src/api.js`。
- 图标优先使用 `lucide-react`，不要手写重复 SVG。
- 弹出确认操作使用项目已有的友好确认对话框，不要使用浏览器原生 `confirm`。
- 下拉、表格、弹窗、移动端布局要优先沿用现有 CSS 类和交互模式。
- 移动端交互要避免依赖鼠标专属操作；目录打开、菜单、终端功能键等要兼容触控。
- 修改前端后运行：

```bat
cd frontend
npm run build
```

Vite 的大 chunk 警告目前是已知提示；除非任务要求性能拆包，否则不要因为这个提示做大范围重构。

## 数据库和升级

- 老版本升级依赖 Alembic，任何真实表结构变化都要有迁移。
- 迁移要兼容已有 SQLite 数据，避免破坏历史数据。
- 新增字段要考虑默认值、空值和旧数据展示。
- 删除字段或数据前必须确认兼容性和用户需求。

## Docker 和部署

- Docker Compose 默认项目名为 `hpdeploy`，脚本中不要移除 `-p hpdeploy` 相关逻辑。
- 默认后端实现是 Python；`.env.production` 中设置 `HP_DEPLOY_BACKEND=go` 时，部署脚本会叠加 `docker-compose.backend-go.yml`。
- 国内环境构建参数在 `.env.production.example` 中维护。
- Dockerfile 不应依赖 `docker/dockerfile` 外部语法镜像。
- 时区使用 `TZ=Asia/Shanghai` 加 Compose 挂载宿主机 `/usr/share/zoneinfo/Asia/Shanghai` 到容器 `/etc/localtime`，不要为了时区在构建阶段安装 `tzdata`。
- 修改部署脚本后，要同时考虑 Windows bat 和 Linux shell 脚本是否需要同步。

## 安全和权限

- 不要把真实密钥、密码、Hook URL、私钥或生产 Token 写入仓库。
- API Key、SSH Key、通知配置等敏感信息展示时要做脱敏或只显示必要部分。
- 第三方调用能力必须经过安全 Key 权限控制，不能绕过任务授权。
- 普通用户权限变更要注意任务分组授权边界。

## 推荐验证顺序

根据改动范围选择验证：

```bat
cd backend
python -m compileall app
```

```bat
cd frontend
npm run build
```

```sh
sh scripts/linux-deploy.sh start production
sh scripts/linux-deploy.sh status production
```

如果本机没有 Docker，可说明未执行 Docker 验证，不要假装已验证。
