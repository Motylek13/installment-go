# Installment Go

Go monolith for installment accounting (seller backoffice, buyer portal, admin). SPA embedded in `web/`.

## What Is Included

- Auth: Argon2id, refresh cookies, CSRF, optional MFA (TOTP), OAuth (Google/VK/Telegram).
- Roles: seller, buyer, admin.
- Merchants, products, contracts, schedules, scoring, guarantors, investors.
- Payments: manual recording and YooKassa (seller + platform subscription).
- Notifications (upcoming/overdue), stats, earnings, finance module, Excel import/export.
- Passport OCR via local Docker service (no external image APIs).
- PostgreSQL (`DATABASE_URL`) or file `data/store.json`.
- Seller bootstrap: `GET /api/seller/bootstrap` (one request for dashboard data).
- Events: `GET /api/events/recent`, `GET /api/events/stream` (SSE).
- Merchant team invites: `GET/POST /api/merchants/{id}/members`.
- Quick search: `GET /api/search?q=` (command palette ⌘K / Ctrl+K).
- Health: `/health`, `/health/ready` (Postgres + Redis).
- Optional scale-out: `ENTITY_INDEX_TABLES=1`, `REDIS_URL` (see `.env.example`).

See [docs/PRODUCT.md](docs/PRODUCT.md) and [docs/openapi.yaml](docs/openapi.yaml).

**Roadmap:** [docs/ROADMAP.md](docs/ROADMAP.md) — Phase 2 complete; Phase 3 normalized SQL; SAML stub for enterprise SSO.

## Run

Recommended with PostgreSQL:

```bash
docker compose up --build
```

### Ежедневные бэкапы

Сервис `backup` в `docker-compose.yml` создаёт дамп PostgreSQL **каждый день в 00:00** (часовой пояс `BACKUP_TZ`, по умолчанию `Europe/Moscow`) и хранит **последние 7** копии в каталоге `backups/`.

Ручной запуск:

```bash
docker compose exec backup /backup/backup.sh
```

Восстановление из дампа:

```bash
pg_restore -h localhost -U installment -d installment --clean --if-exists backups/installment-YYYY-MM-DD.dump
```

Then open:

```text
http://localhost:8080/
```

### Продакшен-домен (www.nomadus.ru)

Публичный URL задаётся **`APP_BASE_URL`** (см. `.env.example`). Для вывода сайта на **https://www.nomadus.ru** — DNS на IP VPS, HTTPS reverse proxy (например Caddy) и обновление `.env` на сервере; пошагово: [docs/DEPLOY_WWW_NOMADUS_RU.md](docs/DEPLOY_WWW_NOMADUS_RU.md), пример Caddy: [deploy/Caddyfile.nomadus.ru](deploy/Caddyfile.nomadus.ru).

Local without PostgreSQL:

```bash
go run .
```

Environment variables:

- `ADDR`, default `:8080`
- `DATABASE_URL`, optional PostgreSQL connection string
- `INSTALLMENT_DATA`, default `data/store.json`
- `INSTALLMENT_SECRET`, default `dev-secret-change-me`

Single-container fallback without PostgreSQL:

```bash
docker build -t installment-go .
docker run --rm -p 8080:8080 -v "$PWD/data:/app/data" installment-go
```

## Quick API Flow

Register a buyer:

```bash
curl -s http://localhost:8080/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"buyer@example.com","password":"secret","first_name":"Ivan","last_name":"Buyer","role":"buyer"}'
```

Use the returned token:

```bash
TOKEN="paste-token-here"
```

Create a seller user, merchant, product, then a contract:

```bash
curl -s http://localhost:8080/api/merchants \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Demo Store","email":"store@example.com"}'
```

```bash
curl -s http://localhost:8080/api/products \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"merchant_id":"MERCHANT_ID","name":"Laptop","price":120000,"currency":"RUB","min_installment_period":3,"max_installment_period":12,"min_down_payment":10000}'
```

```bash
curl -s http://localhost:8080/api/contracts \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"product_id":"PRODUCT_ID","term_months":6,"down_payment":200,"interest_rate":4.5,"credit_limit":5000}'
```

Get the generated schedule:

```bash
curl -s http://localhost:8080/api/contracts/CONTRACT_ID/schedule \
  -H "Authorization: Bearer $TOKEN"
```

Record a payment:

```bash
curl -s http://localhost:8080/api/payments \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"contract_id":"CONTRACT_ID","schedule_id":"SCHEDULE_ID","amount":174.17,"method":"manual"}'
```

Stats:

```bash
curl -s http://localhost:8080/api/stats/overview \
  -H "Authorization: Bearer $TOKEN"
```

## Main Endpoints

- `POST /api/auth/register`
- `POST /api/auth/login`
- `GET /api/users`
- `POST /api/merchants`
- `GET /api/merchants`
- `POST /api/products`
- `GET /api/products`
- `POST /api/products/{id}/calculate`
- `POST /api/contracts`
- `GET /api/contracts`
- `GET /api/contracts/{id}`
- `GET /api/contracts/{id}/schedule`
- `GET /api/contracts/client/{clientId}`
- `POST /api/contracts/{id}/cancel`
- `POST /api/payments`
- `GET /api/payments`
- `GET /api/payments/client/{clientId}`
- `POST /api/scoring/check`
- `GET /api/stats/overview`

## ЮKassa

Подключение онлайн-оплаты для **подписки продавца (500 ₽/мес)** и **платежей клиентов по рассрочке**.

### 1. Переменные окружения

```yaml
YOOKASSA_SHOP_ID: "ваш shopId"
YOOKASSA_SECRET_KEY: "ваш secretKey"
APP_BASE_URL: "https://your-domain.com"   # публичный URL приложения
```

Без `YOOKASSA_*` подписка активируется сразу (dev-режим), клиентская оплата недоступна.

### 2. Настройка в личном кабинете ЮKassa

1. [yookassa.ru](https://yookassa.ru) → создайте магазин → возьмите **shopId** и **Секретный ключ**.
2. **Интеграция → HTTP-уведомления** → URL:
   ```text
   https://your-domain.com/api/yookassa/webhook
   ```
   Событие: `payment.succeeded`.
3. **Return URL** задаётся автоматически (`APP_BASE_URL`).

### 3. API

| Эндпоинт | Кто | Описание |
|---|---|---|
| `POST /api/subscription/pay` | Продавец | Создаёт платёж, возвращает `confirmation_url` |
| `POST /api/client/payments/yookassa` | Клиент | Оплата взноса по `{contract_id, schedule_id}` |
| `POST /api/yookassa/webhook` | ЮKassa | Подтверждение оплаты (без авторизации) |
| `GET /api/checkout/{id}` | Авторизованный пользователь | Статус платежа после возврата |

### 4. Поток оплаты

1. Фронт вызывает `POST .../pay` → получает `confirmation_url`.
2. Пользователь переходит на страницу ЮKassa и платит.
3. ЮKassa шлёт webhook → подписка/платёж по договору фиксируются автоматически.
4. Пользователь возвращается на сайт → статус проверяется через `GET /api/checkout/{id}`.

### 5. Локальная разработка

Для webhook нужен публичный HTTPS (ngrok, cloudflared):

```bash
ngrok http 8080
# APP_BASE_URL=https://xxxx.ngrok.io
# webhook: https://xxxx.ngrok.io/api/yookassa/webhook
```
