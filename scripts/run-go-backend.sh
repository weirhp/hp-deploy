#!/usr/bin/env sh
set -eu

ROOT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT_DIR"

sh scripts/setup-go.sh

mkdir -p .run data/logs

PID_FILE=".run/backend-go.pid"
if [ -f "$PID_FILE" ]; then
  pid="$(cat "$PID_FILE" || true)"
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
    echo "Go backend already running. PID: ${pid}"
    exit 0
  fi
fi

export GOROOT="${ROOT_DIR}/.tools/go"
export PATH="${GOROOT}/bin:${PATH}"
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
export HP_DEPLOY_GO_ADDR="${HP_DEPLOY_GO_ADDR:-:8000}"
export HP_DEPLOY_GO_DATA_DIR="${HP_DEPLOY_GO_DATA_DIR:-${ROOT_DIR}/data}"
export HP_DEPLOY_GO_DATABASE_PATH="${HP_DEPLOY_GO_DATABASE_PATH:-${ROOT_DIR}/data/hp-deploy-go.sqlite3}"
export HP_DEPLOY_EXEC_LOG_DIR="${HP_DEPLOY_EXEC_LOG_DIR:-${ROOT_DIR}/data/logs}"
export HP_DEPLOY_SECRET_KEY_FILE="${HP_DEPLOY_SECRET_KEY_FILE:-${ROOT_DIR}/data/secret.key}"
export HP_DEPLOY_JWT_SECRET="${HP_DEPLOY_JWT_SECRET:-dev-go-change-me}"
export HP_DEPLOY_BOOTSTRAP_ADMIN_USERNAME="${HP_DEPLOY_BOOTSTRAP_ADMIN_USERNAME:-xadmin}"
export HP_DEPLOY_BOOTSTRAP_ADMIN_PASSWORD="${HP_DEPLOY_BOOTSTRAP_ADMIN_PASSWORD:-admin123}"

echo "Starting Go backend on ${HP_DEPLOY_GO_ADDR}..."
(cd backend-go && nohup go run ./cmd/server > "${ROOT_DIR}/.run/backend-go.out.log" 2> "${ROOT_DIR}/.run/backend-go.err.log" & echo $! > "${ROOT_DIR}/${PID_FILE}")
echo "Go backend started. PID: $(cat "$PID_FILE")"
echo "Logs:"
echo "  .run/backend-go.out.log"
echo "  .run/backend-go.err.log"
