#!/usr/bin/env bash
# Проверка после деплоя: health, readiness, статика, опционально публичный URL.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

BASE_LOCAL="${VERIFY_BASE_URL:-http://127.0.0.1:8080}"
PUBLIC="${VERIFY_PUBLIC_URL:-}"

fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "OK: $*"; }

echo "==> local ${BASE_LOCAL}"
curl -fsS "${BASE_LOCAL}/health" | grep -q '"status"' || fail "/health"
ok "/health"

curl -fsS "${BASE_LOCAL}/health/ready" | grep -q '"status"' || fail "/health/ready"
ok "/health/ready"

code="$(curl -s -o /dev/null -w '%{http_code}' "${BASE_LOCAL}/")"
[[ "${code}" == "200" ]] || fail "GET / returned ${code}"
ok "SPA index (${code})"

code="$(curl -s -o /dev/null -w '%{http_code}' "${BASE_LOCAL}/api/auth/providers")"
[[ "${code}" == "200" ]] || fail "/api/auth/providers returned ${code}"
ok "/api/auth/providers (${code})"

if [[ -n "${PUBLIC}" ]]; then
  echo "==> public ${PUBLIC}"
  curl -fsS "${PUBLIC}/health" | grep -q '"status"' || fail "public /health"
  ok "public /health"
  curl -fsS "${PUBLIC}/health/ready" || echo "WARN: public /health/ready not ready (check DB/Redis)"
fi

echo "==> All deployment checks passed."
