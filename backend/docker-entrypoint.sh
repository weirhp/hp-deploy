#!/bin/sh
set -eu

mkdir -p /app/data/logs

if [ "${HP_DEPLOY_RUN_MIGRATIONS_ON_STARTUP:-true}" = "true" ]; then
  alembic -c /app/backend/alembic.ini upgrade head
fi

exec "$@"
