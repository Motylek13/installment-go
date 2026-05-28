#!/usr/bin/env bash
# Генерирует секреты и конфиги для Prometheus/Alertmanager (запуск на VPS в корне репо).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

ENV_FILE="${ENV_FILE:-.env}"
TOKEN_FILE="deploy/prometheus/metrics_token"
AM_OUT="deploy/prometheus/alertmanager.generated.yml"

read_env() {
  local key="$1"
  grep -E "^${key}=" "${ENV_FILE}" 2>/dev/null | cut -d= -f2- | tr -d '\r"' || true
}

ensure_env() {
  local key="$1"
  local val="$2"
  if grep -q "^${key}=" "${ENV_FILE}" 2>/dev/null; then
    return 0
  fi
  echo "${key}=${val}" >>"${ENV_FILE}"
  echo "==> добавлено в ${ENV_FILE}: ${key}"
}

if [[ ! -f "${ENV_FILE}" ]]; then
  echo "Нет ${ENV_FILE}"
  exit 1
fi

METRICS_TOKEN="$(read_env METRICS_TOKEN)"
GRAFANA_ADMIN_PASSWORD="$(read_env GRAFANA_ADMIN_PASSWORD)"
TELEGRAM_BOT_TOKEN="$(read_env TELEGRAM_BOT_TOKEN)"
BACKUP_ALERT_CHAT_ID="$(read_env BACKUP_ALERT_CHAT_ID)"

if [[ -z "${METRICS_TOKEN}" ]]; then
  METRICS_TOKEN="$(openssl rand -hex 24)"
  ensure_env "METRICS_TOKEN" "${METRICS_TOKEN}"
  ensure_env "METRICS_ENABLED" "true"
fi

if [[ -z "${GRAFANA_ADMIN_PASSWORD}" ]]; then
  GRAFANA_ADMIN_PASSWORD="$(openssl rand -hex 16)"
  ensure_env "GRAFANA_ADMIN_PASSWORD" "${GRAFANA_ADMIN_PASSWORD}"
fi

printf '%s' "${METRICS_TOKEN}" >"${TOKEN_FILE}"
chmod 644 "${TOKEN_FILE}"

mkdir -p deploy/prometheus

if [[ -n "${TELEGRAM_BOT_TOKEN}" && -n "${BACKUP_ALERT_CHAT_ID}" ]]; then
  cat >"${AM_OUT}" <<EOF
global:
  resolve_timeout: 5m

route:
  receiver: telegram
  group_by: [alertname, severity]
  group_wait: 30s
  group_interval: 5m
  repeat_interval: 4h

receivers:
  - name: telegram
    telegram_configs:
      - bot_token: '${TELEGRAM_BOT_TOKEN}'
        chat_id: ${BACKUP_ALERT_CHAT_ID}
        parse_mode: HTML
        message: '{{ template "telegram.default.message" . }}'

templates:
  - /etc/alertmanager/templates/*.tmpl
EOF
  echo "==> Alertmanager: Telegram chat ${BACKUP_ALERT_CHAT_ID}"
else
  cat >"${AM_OUT}" <<'EOF'
global:
  resolve_timeout: 5m

route:
  receiver: blackhole

receivers:
  - name: blackhole
EOF
  echo "==> Alertmanager: без Telegram (добавьте TELEGRAM_BOT_TOKEN и BACKUP_ALERT_CHAT_ID в .env, перезапустите alertmanager)"
fi
chmod 644 "${AM_OUT}" 2>/dev/null || true

echo "==> metrics token → ${TOKEN_FILE}"
echo "==> Grafana: admin / пароль в GRAFANA_ADMIN_PASSWORD (.env)"
