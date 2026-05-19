#!/usr/bin/env bash
# Один раз на VPS (запросит пароль sudo): bash scripts/vps-install-docker.sh
set -euo pipefail
sudo apt-get update -qq
sudo apt-get install -y docker.io docker-compose-v2
sudo usermod -aG docker "${USER}"
echo "Готово. Выйдите из SSH (exit) и зайдите снова, затем:"
echo "  cd ~/installment-go && docker compose up -d --build"
