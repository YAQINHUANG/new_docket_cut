#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

for render in /dev/dri/renderD*; do
    if [ -c "$render" ]; then
        exec docker compose -f docker-compose.yml -f docker-compose.qsv.yml "$@"
    fi
done
exec docker compose -f docker-compose.yml "$@"
