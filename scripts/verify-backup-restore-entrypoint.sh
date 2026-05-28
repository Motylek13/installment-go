#!/bin/sh
# Ежемесячная проверка restore: 1-е число, 03:00 (локальная TZ). Совместимо с busybox (Alpine).
set -eu

VERIFY_SCRIPT="${VERIFY_SCRIPT:-/backup/verify-backup-restore.sh}"
export TZ="${TZ:-Europe/Moscow}"
RUN_ON_START="${RESTORE_VERIFY_ON_START:-0}"
LAST_RUN_TAG_FILE="${RESTORE_VERIFY_LAST_TAG:-/backups/.restore-verify-last-tag}"

log() {
  printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S %Z')" "$*"
}

run_verify() {
  log "running restore verify"
  /bin/sh "$VERIFY_SCRIPT"
}

should_run_now() {
  day="$(date +%d)"
  hour="$(date +%H)"
  tag="$(date +%Y-%m)"
  [ "$day" = "01" ] && [ "$hour" = "03" ] || return 1
  if [ -f "$LAST_RUN_TAG_FILE" ] && [ "$(cat "$LAST_RUN_TAG_FILE" 2>/dev/null || true)" = "$tag" ]; then
    return 1
  fi
  echo "$tag" >"$LAST_RUN_TAG_FILE"
  return 0
}

log "restore-verify scheduler started (monthly on day 1 at 03:00, TZ=$TZ)"

if [ "$RUN_ON_START" = "1" ]; then
  run_verify || true
fi

while true; do
  if should_run_now; then
    if run_verify; then
      log "restore verify succeeded"
    else
      log "restore verify failed (alert sent if configured)"
    fi
  fi
  sleep 1800
done
