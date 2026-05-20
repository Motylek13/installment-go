#!/usr/bin/env bash
# Первичная настройка VPS (Ubuntu). Запуск: bash scripts/vps-bootstrap.sh
set -euo pipefail

if [[ "$(id -un)" != "deploy" ]]; then
  echo "Запустите от пользователя deploy"
  exit 1
fi

sudo apt-get update -qq
sudo apt-get install -y git curl ca-certificates

if ! command -v docker >/dev/null 2>&1; then
  sudo apt-get install -y docker.io docker-compose-v2
  sudo usermod -aG docker deploy
  echo "Docker установлен. Если группа docker не применилась — перелогиньтесь и запустите скрипт снова."
fi

REPO_DIR="${HOME}/installment-go"
REPO_URL="${REPO_URL:-https://github.com/Motylek13/installment-go.git}"

if [[ ! -d "${REPO_DIR}/.git" ]]; then
  git clone "${REPO_URL}" "${REPO_DIR}"
else
  cd "${REPO_DIR}"
  git pull --ff-only
fi

cd "${REPO_DIR}"

if [[ ! -f .env ]]; then
  SECRET="$(openssl rand -hex 32)"
  PG_PASS="$(openssl rand -hex 16)"
  PUBLIC_URL="${PUBLIC_URL:-http://$(curl -fsS ifconfig.me 2>/dev/null || echo 127.0.0.1):8080}"
  cat > .env <<EOF
APP_ENV=development
APP_BASE_URL=${PUBLIC_URL}
APP_BIND=0.0.0.0:8080
INSTALLMENT_SECRET=${SECRET}
POSTGRES_PASSWORD=${PG_PASS}
AUTH_DEV_MODE=true
EOF
  chmod 600 .env
  echo "Создан .env (без SMTP). Добавьте SMTP и смените APP_ENV=production когда будет домен."
  echo "Для продакшена на www.nomadus.ru см. docs/DEPLOY_WWW_NOMADUS_RU.md (в т.ч. APP_BASE_URL=https://www.nomadus.ru)."
fi

docker compose up -d --build
docker compose ps
curl -fsS "http://127.0.0.1:8080/health" && echo ""

echo "Готово. Откройте: $(grep ^APP_BASE_URL= .env | cut -d= -f2-)"
