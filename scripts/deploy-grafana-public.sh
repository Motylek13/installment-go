#!/usr/bin/env bash
# Публикует Grafana на grafana.nomadus.ru (Caddy + дашборд).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

SSH_HOST="${DEPLOY_SSH_HOST:-installment-vps}"
REPO_DIR="${DEPLOY_REPO_DIR:-~/installment-go}"
COMPOSE="docker compose -f docker-compose.yml -f docker-compose.monitoring.yml"

echo "==> rsync"
rsync -az \
  --exclude '.env' \
  --exclude '.git/' \
  --exclude 'data/' \
  --exclude 'backups/' \
  --exclude '.idea/' \
  --exclude 'node_modules/' \
  "${ROOT}/" "${SSH_HOST}:${REPO_DIR}/"

echo "==> Caddy + Grafana on VPS"
ssh "${SSH_HOST}" bash -s <<EOF
set -euo pipefail
cd ${REPO_DIR}

grep -q '^GRAFANA_ROOT_URL=' .env 2>/dev/null || echo 'GRAFANA_ROOT_URL=https://grafana.nomadus.ru/' >> .env
grep -q '^GRAFANA_DOMAIN=' .env 2>/dev/null || echo 'GRAFANA_DOMAIN=grafana.nomadus.ru' >> .env

if docker ps --format '{{.Names}}' | grep -qx caddy-nomadus; then
  docker exec caddy-nomadus caddy reload --config /etc/caddy/Caddyfile 2>/dev/null || docker restart caddy-nomadus
  echo "==> Caddy (docker caddy-nomadus) reloaded"
elif command -v caddy >/dev/null 2>&1; then
  sudo cp deploy/Caddyfile.nomadus.ru /etc/caddy/Caddyfile
  sudo caddy validate --config /etc/caddy/Caddyfile
  sudo systemctl reload caddy
  echo "==> Caddy reloaded"
else
  echo "WARN: Caddy не найден"
fi

chmod 644 deploy/prometheus/metrics_token deploy/prometheus/alertmanager.generated.yml 2>/dev/null || true
${COMPOSE} up -d grafana
${COMPOSE} restart grafana
sleep 4
curl -fsS -o /dev/null -w '%{http_code}' http://127.0.0.1:3000/api/health
echo " grafana local"
EOF

echo ""
echo "Откройте: https://grafana.nomadus.ru"
echo "Логин: admin  |  Пароль: grep GRAFANA_ADMIN_PASSWORD на VPS (.env)"
echo "Дашборд: Installment Go — обзор (папка Installment)"
