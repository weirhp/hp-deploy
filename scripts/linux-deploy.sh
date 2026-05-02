#!/usr/bin/env sh
set -eu

ROOT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$ROOT_DIR"

ENV_NAME="${HP_DEPLOY_ENV_NAME:-${2:-production}}"
ENV_FILE=".env.${ENV_NAME}"
EXAMPLE_FILE=".env.production.example"
COMPOSE_PROJECT="${HP_DEPLOY_COMPOSE_PROJECT:-hpdeploy}"

usage() {
  cat <<EOF
Usage:
  sh scripts/linux-deploy.sh <command> [env]

Commands:
  init-env     Create .env.<env> from .env.production.example and generate a JWT secret
  start        Build and start services
  stop         Stop services
  restart      Restart services
  status       Show service status
  logs         Follow logs
  backend-logs Follow backend logs
  frontend-logs Follow frontend logs
  migrate      Run backend Alembic migrations manually
  backup       Backup data directory to backups/

Examples:
  sh scripts/linux-deploy.sh init-env production
  sh scripts/linux-deploy.sh start production
  sh scripts/linux-deploy.sh logs production
EOF
}

compose_cmd() {
  if docker compose version >/dev/null 2>&1; then
    printf '%s\n' "docker compose"
    return
  fi
  if command -v docker-compose >/dev/null 2>&1; then
    printf '%s\n' "docker-compose"
    return
  fi
  echo "Docker Compose is not installed. Install Docker with Compose plugin first." >&2
  exit 1
}

backend_impl() {
  if [ -n "${HP_DEPLOY_BACKEND:-}" ]; then
    printf '%s\n' "$HP_DEPLOY_BACKEND"
    return
  fi
  if [ -f "$ENV_FILE" ]; then
    sed -n 's/^HP_DEPLOY_BACKEND=//p' "$ENV_FILE" | tail -n 1
    return
  fi
  printf '%s\n' "python"
}

require_docker() {
  if ! command -v docker >/dev/null 2>&1; then
    echo "Docker is not installed or not in PATH." >&2
    exit 1
  fi
}

require_env() {
  if [ ! -f "$ENV_FILE" ]; then
    echo "Missing ${ENV_FILE}. Run: sh scripts/linux-deploy.sh init-env ${ENV_NAME}" >&2
    exit 1
  fi
}

generate_secret() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 32
    return
  fi
  tr -dc 'A-Za-z0-9' < /dev/urandom | head -c 64
  printf '\n'
}

init_env() {
  if [ -f "$ENV_FILE" ]; then
    echo "${ENV_FILE} already exists."
    return
  fi
  if [ ! -f "$EXAMPLE_FILE" ]; then
    echo "Missing ${EXAMPLE_FILE}." >&2
    exit 1
  fi

  cp "$EXAMPLE_FILE" "$ENV_FILE"
  secret="$(generate_secret)"
  sed -i "s|^HP_DEPLOY_JWT_SECRET=.*|HP_DEPLOY_JWT_SECRET=${secret}|" "$ENV_FILE"

  echo "Created ${ENV_FILE}."
  echo "Review ports, CORS origins, admin password, and notification/network settings before starting."
}

compose() {
  require_docker
  require_env
  cmd="$(compose_cmd)"
  compose_files="-f docker-compose.yml"
  if [ "$(backend_impl)" = "go" ]; then
    compose_files="$compose_files -f docker-compose.backend-go.yml"
  fi
  # shellcheck disable=SC2086
  DOCKER_BUILDKIT="${DOCKER_BUILDKIT:-1}" COMPOSE_DOCKER_CLI_BUILD="${COMPOSE_DOCKER_CLI_BUILD:-1}" \
    $cmd $compose_files --env-file "$ENV_FILE" -p "$COMPOSE_PROJECT" "$@"
}

backup_data() {
  require_env
  mkdir -p backups
  ts="$(date +%Y%m%d-%H%M%S)"
  target="backups/hp-deploy-data-${ts}.tar.gz"
  if [ ! -d data ]; then
    echo "No data directory to backup."
    return
  fi
  tar -czf "$target" data
  echo "Backup written to ${target}"
}

COMMAND="${1:-}"

case "$COMMAND" in
  init-env)
    init_env
    ;;
  start)
    compose up -d --build
    compose ps
    ;;
  stop)
    compose down
    ;;
  restart)
    compose down
    compose up -d --build
    compose ps
    ;;
  status)
    compose ps
    ;;
  logs)
    compose logs -f --tail=200
    ;;
  backend-logs)
    compose logs -f --tail=200 backend
    ;;
  frontend-logs)
    compose logs -f --tail=200 frontend
    ;;
  migrate)
    if [ "$(backend_impl)" = "go" ]; then
      echo "Go backend initializes its SQLite schema on startup; Alembic migrations only apply to the Python backend."
    else
      compose run --rm backend alembic -c /app/backend/alembic.ini upgrade head
    fi
    ;;
  backup)
    backup_data
    ;;
  ""|-h|--help|help)
    usage
    ;;
  *)
    echo "Unknown command: ${COMMAND}" >&2
    usage
    exit 1
    ;;
esac
