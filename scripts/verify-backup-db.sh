#!/bin/sh
set -eu

exec /app/server verify-backup-db "$1"
