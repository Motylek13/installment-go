#!/bin/sh
set -eu

BACKUP_SCRIPT="${BACKUP_SCRIPT:-/backup/backup.sh}"
export TZ="${TZ:-Europe/Moscow}"

log() {
  printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S %Z')" "$*"
}

run_backup() {
  log "running scheduled backup"
  /bin/sh "$BACKUP_SCRIPT"
}

seconds_until_midnight() {
  now="$(date +%s)"
  since_midnight=$((now % 86400))
  echo $((86400 - since_midnight))
}

log "backup scheduler started (daily at 00:00, TZ=$TZ)"
log "retention: last ${RETENTION_COUNT:-7} copies in ${BACKUP_DIR:-/backups}"

run_backup

while true; do
  wait_secs="$(seconds_until_midnight)"
  log "next backup in ${wait_secs}s (at 00:00)"
  sleep "$wait_secs"
  run_backup
done
