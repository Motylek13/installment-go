#!/bin/sh
# Проверка восстановления последнего pg_dump: temp DB → sanity → status JSON + опциональный алерт.
set -eu

BACKUP_DIR="${BACKUP_DIR:-/backups}"
STATUS_FILE="${RESTORE_VERIFY_STATUS_FILE:-$BACKUP_DIR/restore-verify-status.json}"
PGHOST="${PGHOST:-postgres}"
PGPORT="${PGPORT:-5432}"
PGUSER="${PGUSER:-installment}"
PGPASSWORD="${PGPASSWORD:-installment}"
PGDATABASE="${PGDATABASE:-installment}"
VERIFY_DB_PREFIX="${VERIFY_DB_PREFIX:-installment_restore_verify}"

log() {
  printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S %Z')" "$*"
}

write_status() {
  ok="$1"
  dump_file="${2:-}"
  message="${3:-}"
  finished_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  mkdir -p "$(dirname "$STATUS_FILE")"
  # shellcheck disable=SC2016
  cat >"$STATUS_FILE" <<EOF
{"ok":$ok,"finished_at":"$finished_at","dump_file":"$dump_file","message":"$message"}
EOF
}

send_alert() {
  text="$1"
  if [ -n "${ALERT_WEBHOOK_URL:-}" ]; then
    esc=$(printf '%s' "$text" | sed 's/\\/\\\\/g; s/"/\\"/g' | tr '\n' ' ')
    curl -fsS -m 30 -X POST -H 'Content-Type: application/json' \
      -d "{\"text\":\"$esc\"}" "$ALERT_WEBHOOK_URL" >/dev/null 2>&1 || log "alert webhook failed"
  fi
  if [ -n "${TELEGRAM_BOT_TOKEN:-}" ] && [ -n "${BACKUP_ALERT_CHAT_ID:-}" ]; then
    curl -fsS -m 30 -X POST "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/sendMessage" \
      -d "chat_id=${BACKUP_ALERT_CHAT_ID}" \
      --data-urlencode "text=$text" >/dev/null 2>&1 || log "telegram alert failed"
  fi
}

latest_dump() {
  ls -1t "$BACKUP_DIR"/installment-*.dump 2>/dev/null | head -n 1
}

cleanup_verify_db() {
  db_name="$1"
  export PGPASSWORD
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 \
    -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '$db_name' AND pid <> pg_backend_pid();" \
    >/dev/null 2>&1 || true
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 \
    -c "DROP DATABASE IF EXISTS \"$db_name\";" >/dev/null 2>&1 || true
}

run_verify() {
  dump="$(latest_dump)"
  if [ -z "$dump" ] || [ ! -f "$dump" ]; then
    msg="no postgres dump found in $BACKUP_DIR"
    log "FAIL: $msg"
    write_status false "" "$msg"
    send_alert "Installment backup restore verify FAILED: $msg"
    return 1
  fi

  verify_db="${VERIFY_DB_PREFIX}_$(date +%s)"
  export PGPASSWORD
  log "restore verify using dump: $dump -> database $verify_db"

  cleanup_verify_db "$verify_db"
  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d postgres -v ON_ERROR_STOP=1 \
    -c "CREATE DATABASE \"$verify_db\" OWNER \"$PGUSER\";"

  trap 'cleanup_verify_db "$verify_db"' EXIT INT TERM

  pg_restore -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$verify_db" --no-owner --no-acl "$dump"

  psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$verify_db" -v ON_ERROR_STOP=1 -tA <<'SQL'
SELECT CASE
  WHEN EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'app_state') THEN 'ok'
  ELSE 'missing_app_state'
END;
SQL

  tables="$(psql -h "$PGHOST" -p "$PGPORT" -U "$PGUSER" -d "$verify_db" -tA -c \
    "SELECT COUNT(*)::text FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE';")"
  if [ "${tables:-0}" -lt 1 ]; then
    msg="restored database has no public tables"
    log "FAIL: $msg"
    write_status false "$dump" "$msg"
    send_alert "Installment backup restore verify FAILED ($dump): $msg"
    return 1
  fi

  log "sanity OK (public tables: $tables)"
  write_status true "$dump" "restore ok, public tables=$tables"
  log "restore verify passed"
  return 0
}

log "restore verify start"
if run_verify; then
  exit 0
fi
exit 1
