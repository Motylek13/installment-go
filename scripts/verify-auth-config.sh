#!/usr/bin/env bash
set -euo pipefail

BASE="${VERIFY_PUBLIC_URL:-http://127.0.0.1:8080}"
BASE="${BASE%/}"

echo "==> GET ${BASE}/api/auth/providers"
curl -fsS "${BASE}/api/auth/providers" | python3 -m json.tool 2>/dev/null || curl -fsS "${BASE}/api/auth/providers"
echo ""

ENV_FILE="${ENV_FILE:-.env}"
if [[ -f "${ENV_FILE}" ]]; then
  echo "==> .env (наличие ключей, без значений)"
  for k in SMTP_HOST GOOGLE_CLIENT_ID VK_CLIENT_ID TELEGRAM_BOT_USERNAME ALLOW_REGISTRATION OAUTH_LOGIN_ENABLED APP_BASE_URL; do
    if grep -q "^${k}=" "${ENV_FILE}" 2>/dev/null; then
      val=$(grep "^${k}=" "${ENV_FILE}" | cut -d= -f2- | tr -d '\r')
      if [[ -n "${val}" ]]; then
        echo "  ${k}=<set>"
      else
        echo "  ${k}=<empty>"
      fi
    else
      echo "  ${k}=<missing>"
    fi
  done
fi
