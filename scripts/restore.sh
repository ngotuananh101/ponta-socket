#!/bin/sh
# Restore a backup made by scripts/backup.sh. Stops the app, replaces the
# database inside the storage volume, starts the app again.
# Usage: ./scripts/restore.sh backups/database-YYYYMMDD-HHMMSS.sqlite
set -eu
cd "$(dirname "$0")/.."
[ $# -eq 1 ] && [ -f "$1" ] || { echo "usage: $0 backups/database-<timestamp>.sqlite" >&2; exit 1; }
FILE="$(basename "$1")"
DIR="$(cd "$(dirname "$1")" && pwd)"
docker compose -f docker-compose.prod.yml stop app
docker compose -f docker-compose.prod.yml run --rm --no-deps \
  -v "${DIR}:/restore:ro" --entrypoint sh app -c \
  "cp /restore/${FILE} /app/storage/database.sqlite && rm -f /app/storage/database.sqlite-wal /app/storage/database.sqlite-shm"
docker compose -f docker-compose.prod.yml up -d app
echo "restored ${FILE}"
