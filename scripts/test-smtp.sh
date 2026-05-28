#!/usr/bin/env bash
set -euo pipefail

TO="${1:-}"
if [[ -z "${TO}" ]]; then
  echo "Usage: $0 recipient@example.com"
  exit 1
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

COMPOSE="docker compose -f docker-compose.yml"
[[ -f docker-compose.monitoring.yml ]] && COMPOSE="${COMPOSE} -f docker-compose.monitoring.yml"

echo "==> SMTP test to ${TO}"
${COMPOSE} exec -T app /app/installment-go -smtp-test "${TO}"
