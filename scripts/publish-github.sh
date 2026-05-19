#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

REMOTE="git@github.com:Motylek13/installment-go.git"
REPO="Motylek13/installment-go"

git remote set-url origin "$REMOTE"

if ! command -v gh >/dev/null 2>&1; then
  echo "Установите GitHub CLI: brew install gh"
  exit 1
fi

if ! gh auth status >/dev/null 2>&1; then
  echo "Один раз войдите в GitHub CLI:"
  gh auth login -h github.com -p ssh -s repo,delete_repo
fi

if ! gh repo view "$REPO" >/dev/null 2>&1; then
  echo "Создаём репозиторий $REPO …"
  gh repo create installment-go --public --source=. --remote=origin \
    --description "Installment Go — monolith backoffice for installment accounting"
fi

echo "Пушим в origin …"
git push -u origin master
echo "Готово: https://github.com/$REPO"
