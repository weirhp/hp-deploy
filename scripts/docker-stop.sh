#!/usr/bin/env sh
set -eu

env_name="${1:-production}"
env_file=".env.${env_name}"
if [ ! -f "$env_file" ]; then
  env_file=".env"
fi

if [ -f "$env_file" ]; then
  docker compose --env-file "$env_file" down
else
  docker compose down
fi
