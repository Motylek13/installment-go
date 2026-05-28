#!/usr/bin/env bash
# Полная установка мониторинга на VPS: rsync + env + compose + проверка restore.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

SSH_HOST="${DEPLOY_SSH_HOST:-installment-vps}"
REPO_DIR="${DEPLOY_REPO_DIR:-~/installment-go}"
COMPOSE="docker compose -f docker-compose.yml -f docker-compose.monitoring.yml"

echo "==> rsync → ${SSH_HOST}"
rsync -az --delete \
  --exclude '.env' \
  --exclude '.git/' \
  --exclude 'data/' \
  --exclude 'backups/' \
  --exclude '.idea/' \
  --exclude 'node_modules/' \
  "${ROOT}/" "${SSH_HOST}:${REPO_DIR}/"

echo "==> setup on VPS"
ssh "${SSH_HOST}" bash -s <<EOF
set -euo pipefail
cd ${REPO_DIR}
bash scripts/setup-monitoring.sh
grep -q '^METRICS_ENABLED=' .env || echo 'METRICS_ENABLED=true' >> .env
${COMPOSE} build app
${COMPOSE} up -d --remove-orphans
echo "==> wait app"
for i in 1 2 3 4 5 6 7 8 9 10; do
  curl -fsS http://127.0.0.1:8080/health >/dev/null 2>&1 && break
  sleep 2
done
METRICS_TOKEN=\$(grep '^METRICS_TOKEN=' .env | cut -d= -f2-)
curl -fsS -H "Authorization: Bearer \${METRICS_TOKEN}" http://127.0.0.1:8080/metrics | grep -m1 installment_ || true
curl -fsS http://127.0.0.1:9090/-/healthy && echo " prometheus ok"
chmod 644 deploy/prometheus/metrics_token deploy/prometheus/alertmanager.generated.yml 2>/dev/null || true
${COMPOSE} restart alertmanager prometheus 2>/dev/null || true
sleep 5
${COMPOSE} ps
echo "==> backup restore verify (manual)"
${COMPOSE} run --rm --entrypoint /bin/sh backup-verify /backup/verify-backup-restore.sh || true
cat backups/restore-verify-status.json 2>/dev/null || echo "no status yet"
EOF

echo ""
echo "Готово. На VPS (SSH tunnel):"
echo "  Prometheus: http://127.0.0.1:9090"
echo "  Grafana:    http://127.0.0.1:3000  (логин admin, пароль GRAFANA_ADMIN_PASSWORD в .env на сервере)"
echo "  ssh -L 9090:127.0.0.1:9090 -L 3000:127.0.0.1:3000 ${SSH_HOST}"
