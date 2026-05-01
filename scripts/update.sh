#!/usr/bin/env sh
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"

cd "$SCRIPT_DIR/.."
git pull
if [ $? -ne 0 ]; then
    echo "git pull failed"
    exit 1
fi
bash "$SCRIPT_DIR/linux-deploy.sh" start production
