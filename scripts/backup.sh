#!/bin/sh
# Back up the production database (pg_dump, custom format) and the uploaded files.
#   ./scripts/backup.sh                 # from the repository root on the server
#   BACKUP_DIR=/var/backups/bdshop KEEP_DAYS=30 ./scripts/backup.sh
# Cron (daily 03:30):  30 3 * * * cd /opt/bdshop && ./scripts/backup.sh >> /var/log/bdshop-backup.log 2>&1
set -eu

BACKUP_DIR="${BACKUP_DIR:-./backups}"
KEEP_DAYS="${KEEP_DAYS:-14}"
COMPOSE="${COMPOSE:-docker compose -f docker-compose.prod.yml --env-file .env}"
TS="$(date -u +%Y%m%dT%H%M%SZ)"

mkdir -p "$BACKUP_DIR"
umask 077 # backups contain customer data: readable by the owner only

DB_FILE="$BACKUP_DIR/db-$TS.dump"
FILES_FILE="$BACKUP_DIR/storage-$TS.tar.gz"

echo "[$TS] dumping database → $DB_FILE"
$COMPOSE exec -T postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --format=custom --no-owner' > "$DB_FILE.partial"
mv "$DB_FILE.partial" "$DB_FILE"

echo "[$TS] archiving uploads → $FILES_FILE"
$COMPOSE exec -T caddy tar czf - -C /srv/storage . > "$FILES_FILE.partial"
mv "$FILES_FILE.partial" "$FILES_FILE"

# Sanity checks: non-empty files and a readable dump.
[ -s "$DB_FILE" ] || { echo "database dump is empty" >&2; exit 1; }
[ -s "$FILES_FILE" ] || { echo "storage archive is empty" >&2; exit 1; }
$COMPOSE exec -T postgres pg_restore --list < "$DB_FILE" > /dev/null

echo "[$TS] removing backups older than $KEEP_DAYS days"
find "$BACKUP_DIR" -maxdepth 1 -type f \( -name 'db-*.dump' -o -name 'storage-*.tar.gz' \) -mtime +"$KEEP_DAYS" -print -delete

echo "[$TS] done: $(du -h "$DB_FILE" | cut -f1) database, $(du -h "$FILES_FILE" | cut -f1) uploads"
echo "Copy $BACKUP_DIR off this server (e.g. rclone to cloud storage) — a backup on the same disk is not a backup."
