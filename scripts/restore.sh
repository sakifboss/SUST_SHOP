#!/bin/sh
# Restore a backup made by scripts/backup.sh. THIS REPLACES THE CURRENT DATA.
#   ./scripts/restore.sh backups/db-20261201T033000Z.dump backups/storage-20261201T033000Z.tar.gz
set -eu

DB_FILE="${1:?usage: restore.sh <db-*.dump> [storage-*.tar.gz]}"
FILES_FILE="${2:-}"
COMPOSE="${COMPOSE:-docker compose -f docker-compose.prod.yml --env-file .env}"
# Named volume holding uploads: "<compose project name>_storage" (the project is "bdshop-prod").
STORAGE_VOLUME="${STORAGE_VOLUME:-bdshop-prod_storage}"

[ -s "$DB_FILE" ] || { echo "not found or empty: $DB_FILE" >&2; exit 1; }
printf 'This will REPLACE the database%s. Type "restore" to continue: ' "${FILES_FILE:+ and all uploaded files}"
read -r answer
[ "$answer" = "restore" ] || { echo "aborted"; exit 1; }

echo "stopping web, api and caddy (postgres keeps running)"
$COMPOSE stop caddy web api

echo "restoring database from $DB_FILE"
$COMPOSE exec -T postgres pg_restore --list < "$DB_FILE" > /dev/null
$COMPOSE exec -T postgres sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists --no-owner --single-transaction' < "$DB_FILE"

if [ -n "$FILES_FILE" ]; then
  [ -s "$FILES_FILE" ] || { echo "not found or empty: $FILES_FILE" >&2; exit 1; }
  echo "restoring uploads from $FILES_FILE"
  # A throw-away container with the storage volume mounted read-write (the api image has no shell).
  $COMPOSE run --rm --no-deps -T --entrypoint sh -v "$STORAGE_VOLUME:/restore" caddy \
    -c 'find /restore -mindepth 1 -delete && tar xzf - -C /restore && chown -R 65532:65532 /restore' < "$FILES_FILE"
fi

echo "starting the stack"
$COMPOSE up -d
echo "done — check https://\$SITE_DOMAIN and the admin dashboard"
