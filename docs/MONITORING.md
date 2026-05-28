# Мониторинг (Prometheus) и проверка бэкапов

## Prometheus-метрики приложения

Эндпоинт: `GET /metrics` (включён по умолчанию, `METRICS_ENABLED=false` отключает).

Защита (рекомендуется на production):

```env
METRICS_TOKEN=длинный-случайный-токен
```

Запрос с заголовком `Authorization: Bearer <token>` или `X-Metrics-Token: <token>`. Без `METRICS_TOKEN` эндпоинт открыт — используйте только во внутренней сети.

### Метрики

| Имя | Тип | Описание |
|-----|-----|----------|
| `installment_http_requests_total` | counter | HTTP по `method`, `path` (нормализованный), `status` |
| `installment_http_request_duration_seconds` | histogram | Latency API и страниц |
| `installment_webhook_requests_total` | counter | Webhook: `provider` (`yookassa`, `telegram`), `result` (`success`, `ignored`, `error`) |
| `installment_webhook_errors_total` | counter | Ошибки webhook: `provider`, `reason` (`forbidden`, `bad_request`, `verify_failed`, …) |

Пути webhook в метриках агрегируются: `/api/telegram/webhook`, `/api/yookassa/webhook`.

### Docker Compose (рекомендуется на VPS)

```bash
bash scripts/setup-monitoring.sh
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d
```

Prometheus опрашивает `app:8080` во внутренней сети; UI только на `127.0.0.1:9090` и `:3000` (Grafana).

Полная установка с Mac: `bash scripts/install-monitoring-vps.sh`

### Grafana из интернета

- URL: **https://grafana.nomadus.ru**
- Логин: `admin`, пароль: `GRAFANA_ADMIN_PASSWORD` в `.env` на VPS
- Дашборд: **Installment Go — обзор** (папка Installment)
- Caddy: блок `grafana.nomadus.ru` в `deploy/Caddyfile.nomadus.ru`, контейнер `caddy-nomadus`
- Деплой: `bash scripts/deploy-grafana-public.sh`

### Пример scrape (внешний Prometheus)

```yaml
scrape_configs:
  - job_name: installment
    metrics_path: /metrics
    scheme: https
    static_configs:
      - targets: ['www.nomadus.ru']
    authorization:
      credentials: '<METRICS_TOKEN>'
```

### Алерты

Готовые правила: [deploy/prometheus/alerts.yml](../deploy/prometheus/alerts.yml).

## Проверка restore бэкапа (ежемесячно)

Сервис `backup-verify` в `docker-compose.yml`:

1. Берёт последний `backups/installment-*.dump`
2. Восстанавливает во временную БД `installment_restore_verify_*`
3. Проверяет наличие `app_state` и таблиц в `public`
4. Пишет `backups/restore-verify-status.json`
5. При ошибке шлёт алерт (webhook и/или Telegram)

Расписание: **1-е число каждого месяца, 03:00** (`BACKUP_TZ`, по умолчанию `Europe/Moscow`).

### Переменные

```env
# Алерт при неудачной проверке (достаточно одного канала)
ALERT_WEBHOOK_URL=https://hooks.example.com/backup-alerts
TELEGRAM_BOT_TOKEN=
BACKUP_ALERT_CHAT_ID=

# Ручной прогон при старте контейнера
RESTORE_VERIFY_ON_START=1
```

### Ручной запуск

```bash
docker compose run --rm backup-verify /bin/sh /backup/verify-backup-restore.sh
```

### Мониторинг статуса

Файл `backups/restore-verify-status.json`:

```json
{"ok":true,"finished_at":"2026-05-01T00:05:12Z","dump_file":"/backups/installment-2026-05-01.dump","message":"restore ok, public tables=12"}
```

Рекомендация: внешний check (cron / blackbox) — `ok == true` и `finished_at` не старше 35 дней.

Пример проверки:

```bash
test "$(jq -r .ok backups/restore-verify-status.json)" = "true"
```
