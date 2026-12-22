#!/bin/sh
# Consistent online backup of the SQLite database via sqlite3 .backup
# (safe while the app is running, WAL included), copied to ./backups/.
# Usage: ./scripts/backup.sh [keep]     # keep = backups to retain (default 14)
# Cron example (daily 03:30):
#   30 3 * * * cd /opt/ponta-socket && ./scripts/backup.sh >> backups/backup.log 2>&1
set -eu
cd "$(dirname "$0")/.."
KEEP="${1:-14}"
STAMP="$(date +%Y%m%d-%H%M%S)"
FILE="database-${STAMP}.sqlite"
mkdir -p backups
docker compose -f docker-compose.prod.yml exec -T app sh -c \
  "mkdir -p /app/storage/backups && sqlite3 /app/storage/database.sqlite \".backup '/app/storage/backups/${FILE}'\""
docker compose -f docker-compose.prod.yml cp "app:/app/storage/backups/${FILE}" "backups/${FILE}"
docker compose -f docker-compose.prod.yml exec -T app rm -f "/app/storage/backups/${FILE}"
# Prune old backups, keep the newest $KEEP.
ls -1t backups/database-*.sqlite 2>/dev/null | tail -n "+$((KEEP + 1))" | while read -r old; do rm -f "$old"; done
echo "backups/${FILE}"
