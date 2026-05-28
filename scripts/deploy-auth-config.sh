#!/usr/bin/env bash
# Деплой кода + перезапуск app после правок OAuth/SMTP в .env на VPS.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SSH_HOST="${DEPLOY_SSH_HOST:-installment-vps}"
REPO_DIR="${DEPLOY_REPO_DIR:-~/installment-go}"
COMPOSE="docker compose -f docker-compose.yml -f docker-compose.monitoring.yml"

rsync -az \
  --exclude '.env' \
  --exclude '.env.auth' \
  --exclude '.git/' \
  --exclude 'data/' \
  --exclude 'backups/' \
  --exclude '.idea/' \
  --exclude 'node_modules/' \
  "${ROOT}/" "${SSH_HOST}:${REPO_DIR}/"

ssh "${SSH_HOST}" bash -s <<EOF
set -euo pipefail
cd ${REPO_DIR}
grep -q '^OAUTH_LOGIN_ENABLED=' .env 2>/dev/null || echo 'OAUTH_LOGIN_ENABLED=true' >> .env
${COMPOSE} build app
${COMPOSE} up -d app
sleep 5
curl -fsS http://127.0.0.1:8080/health
echo ""
VERIFY_PUBLIC_URL=https://www.nomadus.ru bash scripts/verify-auth-config.sh
EOF

echo "Готово. Проверьте вход: https://www.nomadus.ru"
