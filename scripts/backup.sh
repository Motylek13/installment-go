#!/bin/sh
set -eu

BACKUP_DIR="${BACKUP_DIR:-/backups}"
RETENTION_COUNT="${RETENTION_COUNT:-7}"
PGHOST="${PGHOST:-postgres}"
PGPORT="${PGPORT:-5432}"
PGUSER="${PGUSER:-installment}"
PGPASSWORD="${PGPASSWORD:-installment}"
PGDATABASE="${PGDATABASE:-installment}"
INSTALLMENT_DATA="${INSTALLMENT_DATA:-/app/data/store.json}"

DATE_TAG="$(date +%Y-%m-%d)"
mkdir -p "$BACKUP_DIR"

log() {
  printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S %Z')" "$*"
}

prune_old_backups() {
  # Оставляем RETENTION_COUNT самых свежих файлов бэкапа.
  files="$(ls -1t "$BACKUP_DIR"/installment-* 2>/dev/null || true)"
  if [ -z "$files" ]; then
    return 0
  fi
  echo "$files" | tail -n +"$((RETENTION_COUNT + 1))" | while IFS= read -r old; do
    [ -n "$old" ] || continue
    log "remove old backup: $old"
    rm -f "$old"
  done
}

backup_postgres() {
  export PGPASSWORD
  target="$BACKUP_DIR/installment-${DATE_TAG}.dump"
  log "postgres dump -> $target"
  pg_dump -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$PGDATABASE" -Fc -f "$target"
  chmod 600 "$target" 2>/dev/null || true
}

backup_json_file() {
  if [ ! -f "$INSTALLMENT_DATA" ]; then
    log "json store not found at $INSTALLMENT_DATA, skip"
    return 0
  fi
  target="$BACKUP_DIR/installment-${DATE_TAG}.json"
  log "json copy -> $target"
  cp "$INSTALLMENT_DATA" "$target"
  chmod 600 "$target" 2>/dev/null || true
}

log "backup start"

if command -v pg_dump >/dev/null 2>&1 && pg_isready -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" >/dev/null 2>&1; then
  backup_postgres
else
  log "postgres unavailable, trying json file backup"
  backup_json_file
fi

prune_old_backups
log "backup done (kept last ${RETENTION_COUNT} copies)"
