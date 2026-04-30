#!/usr/bin/env sh
set -eu

env_name="${1:-production}"
env_file=".env.${env_name}"
if [ ! -f "$env_file" ]; then
  env_file=".env"
fi
if [ ! -f "$env_file" ]; then
  echo "Missing ${env_file}. Copy .env.production.example to .env.production first." >&2
  exit 1
fi

docker compose --env-file "$env_file" up -d --build
