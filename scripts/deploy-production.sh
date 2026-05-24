#!/usr/bin/env bash
# Продакшен-деплой на VPS (Docker Compose). Запуск из корня репозитория:
#   bash scripts/deploy-production.sh
# С удалённого Mac (если настроен SSH Host installment-vps):
#   bash scripts/deploy-production.sh --remote
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

REMOTE=false
USE_RSYNC=false
SSH_HOST="${DEPLOY_SSH_HOST:-installment-vps}"
REPO_DIR="${DEPLOY_REPO_DIR:-~/installment-go}"

for arg in "$@"; do
  case "${arg}" in
    --remote|-r) REMOTE=true ;;
    --rsync) USE_RSYNC=true ;;
    -h|--help)
      echo "Usage: $0 [--remote] [--rsync]"
      echo "  --remote  SSH на ${SSH_HOST}, каталог ${REPO_DIR}"
      echo "  --rsync   Синхронизация файлов (если на VPS нет git clone)"
      exit 0
      ;;
  esac
done

deploy_local() {
  if [[ ! -f .env ]]; then
    echo "Нет .env — скопируйте .env.example и задайте production-значения."
    exit 1
  fi
  if grep -q '^APP_ENV=production' .env 2>/dev/null; then
    if ! grep -q '^TRUSTED_PROXY_IPS=.' .env 2>/dev/null; then
      echo "WARNING: для production задайте TRUSTED_PROXY_IPS=127.0.0.1 (Caddy на том же VPS)"
    fi
  fi
  echo "==> docker compose build"
  docker compose build app
  echo "==> docker compose up -d"
  docker compose up -d --remove-orphans
  echo "==> status"
  docker compose ps
  echo "==> health"
  curl -fsS "http://127.0.0.1:8080/health" && echo ""
  curl -fsS "http://127.0.0.1:8080/health/ready" && echo "" || echo "WARN: /health/ready not ready"
  bash scripts/verify-deployment.sh
  BASE="$(grep -E '^APP_BASE_URL=' .env | cut -d= -f2- | tr -d '"' || true)"
  echo "Готово. Локально: http://127.0.0.1:8080/health"
  [[ -n "${BASE}" ]] && echo "Публичный URL (из .env): ${BASE}"
}

sync_remote() {
  echo "==> rsync → ${SSH_HOST}:${REPO_DIR}"
  rsync -az --delete \
    --exclude '.env' \
    --exclude '.git/' \
    --exclude 'data/' \
    --exclude 'backups/' \
    --exclude '.idea/' \
    "${ROOT}/" "${SSH_HOST}:${REPO_DIR}/"
}

deploy_remote() {
  if ${USE_RSYNC} || ! ssh "${SSH_HOST}" "test -d ${REPO_DIR}/.git" 2>/dev/null; then
    USE_RSYNC=true
    sync_remote
  fi
  echo "==> SSH ${SSH_HOST}:${REPO_DIR}"
  ssh "${SSH_HOST}" bash -s <<EOF
set -euo pipefail
cd ${REPO_DIR}
if [[ -d .git ]]; then
  git fetch origin
  git pull --ff-only
fi
if [[ ! -f .env ]]; then
  echo "На сервере нет .env — создайте вручную (см. docs/DEPLOY_WWW_NOMADUS_RU.md)"
  exit 1
fi
docker compose build app
docker compose up -d --remove-orphans
echo "==> wait for app"
for i in 1 2 3 4 5 6 7 8 9 10; do
  if curl -fsS http://127.0.0.1:8080/health/ready >/dev/null 2>&1; then break; fi
  sleep 2
done
docker compose ps
curl -fsS http://127.0.0.1:8080/health && echo ""
curl -fsS http://127.0.0.1:8080/health/ready && echo ""
grep -E '^APP_BASE_URL=' .env || true
echo "Удалённый деплой завершён."
EOF
  BASE_URL="$(ssh "${SSH_HOST}" "grep -E '^APP_BASE_URL=' ${REPO_DIR}/.env 2>/dev/null | cut -d= -f2-" || true)"
  if [[ -n "${BASE_URL}" ]]; then
    echo "==> проверка ${BASE_URL}"
    VERIFY_PUBLIC_URL="${BASE_URL}" bash scripts/verify-deployment.sh || echo "Публичная проверка не прошла (DNS/TLS/Caddy?)"
  fi
}

if ${REMOTE}; then
  deploy_remote
else
  deploy_local
fi
