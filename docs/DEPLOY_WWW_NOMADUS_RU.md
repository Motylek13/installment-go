# Продакшен: https://www.nomadus.ru

Сайт не «вшит» в код: публичный адрес задаётся переменной **`APP_BASE_URL`**. Чтобы всё работало (OAuth, возврат с ЮKassa, webhook URL в настройках продавца), на сервере должны совпасть DNS, HTTPS и значение в `.env`.

## 1. DNS

У регистратора домена `nomadus.ru`:

| Тип | Имя | Значение |
|-----|-----|----------|
| A | `@` | IP вашего VPS |
| A | `www` | тот же IP |

(При желании вместо A для `www` можно CNAME на `@`.)

## 2. HTTPS (Caddy на VPS)

Пример готового файла: [`deploy/Caddyfile.nomadus.ru`](../deploy/Caddyfile.nomadus.ru) — скопируйте в `/etc/caddy/Caddyfile` (или подключите `import`), перезапустите Caddy:

```bash
sudo caddy fmt --overwrite /etc/caddy/Caddyfile
sudo systemctl reload caddy
```

Смысл конфига:

- `https://nomadus.ru` → редирект на `https://www.nomadus.ru`;
- `https://www.nomadus.ru` → прокси на приложение `127.0.0.1:8080` (порт, который публикует `docker compose` для сервиса `app`).

## 3. Переменные в `.env` на сервере

В каталоге с проектом (например `~/installment-go/.env`):

```env
APP_ENV=production
APP_BASE_URL=https://www.nomadus.ru
AUTH_DEV_MODE=false
APP_BIND=127.0.0.1:8080
TRUSTED_PROXY_IPS=127.0.0.1
```

Остальное (`INSTALLMENT_SECRET`, `POSTGRES_PASSWORD`, SMTP, `YOOKASSA_*`, OAuth) — как у вас уже настроено, только убедитесь, что секреты не утекли в git.

После hardening (CSRF, refresh-сессии, Argon2id) рекомендуется также:

```env
YOOKASSA_WEBHOOK_SECRET=<случайная строка из openssl rand -hex 32>
# Опционально: IP ЮKassa (см. документацию провайдера)
YOOKASSA_WEBHOOK_IP_ALLOWLIST=
```

В кабинете ЮKassa для webhook можно передать тот же секрет в заголовке `X-Webhook-Secret` (если провайдер не поддерживает — оставьте проверку только через API + IP allowlist).

## Деплой (обновление кода)

На VPS из каталога репозитория:

```bash
cd ~/installment-go
bash scripts/deploy-production.sh
```

С локальной машины (если в `~/.ssh/config` есть `Host installment-vps`):

```bash
bash scripts/deploy-production.sh --remote
```

На VPS без git-репозитория скрипт сам выполнит **rsync** исходников, затем `docker compose build/up`. После деплоя: `bash scripts/verify-deployment.sh` (локально) или `VERIFY_PUBLIC_URL=https://www.nomadus.ru bash scripts/verify-deployment.sh`.

Или вручную:

```bash
cd ~/installment-go
git pull --ff-only
docker compose up -d --build
curl -fsS http://127.0.0.1:8080/health
```

## 4. OAuth (VK / Google) и почта

Пошагово (Gmail SMTP, пароли приложений, ключи): **[OAUTH_AND_EMAIL.md](./OAUTH_AND_EMAIL.md)**.

В кабинетах провайдеров добавьте **точные** redirect URI (старые на IP можно удалить):

- Google: `https://www.nomadus.ru/api/auth/oauth/google/callback`
- VK: `https://www.nomadus.ru/api/auth/oauth/vk/callback`

(Если используете только один провайдер — настройте соответствующий.)

## 5. ЮKassa

1. **Подписка платформы** (глобальные `YOOKASSA_*` в `.env`): в кабинете ЮKassa укажите webhook  
   `https://www.nomadus.ru/api/yookassa/webhook`.
2. **Оплата взносов продавцом** (ключи в настройках продавца в приложении): в настройках ЮKassa продавца тот же webhook URL.

Return URL после оплаты формируется из `APP_BASE_URL`, поэтому после смены домена дополнительно в ЮKassa ничего для return обычно не вводят.

## 6. Проверка

- Открыть `https://www.nomadus.ru/health` — ответ `{"status":"ok"}`.
- Войти через OAuth с нового домена.
- Тестовая оплата (если включена ЮKassa).

Если что-то редиректит на старый URL — поищите на сервере старый `APP_BASE_URL` в `.env` и в переменных `docker compose` / override-файлах.

## 7. CI deploy (опционально)

- **Deploy production** (`.github/workflows/deploy-production.yml`) — на push в `main`/`master`: `go test`, сборка Docker; при заданных SSH-секретах — `git pull` и `docker compose up` на VPS, проверка `/health/ready`.
- **Deploy staging** (`.github/workflows/deploy-staging.yml`) — ручной запуск в GitHub Actions.

Секреты репозитория:

| Secret | Назначение |
|--------|------------|
| `DEPLOY_SSH_HOST` | IP или hostname VPS |
| `DEPLOY_SSH_USER` | SSH-пользователь |
| `DEPLOY_SSH_KEY` | Приватный ключ |
| `DEPLOY_REPO_DIR` | Каталог на сервере (по умолчанию `~/installment-go`) |

Включите опцию **remote**, чтобы после тестов и сборки образа выполнить `git pull` и `docker compose up` на сервере.
