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
```

Остальное (`INSTALLMENT_SECRET`, `DATABASE_URL` / `POSTGRES_PASSWORD`, SMTP, `YOOKASSA_*`, OAuth) — как у вас уже настроено, только убедитесь, что секреты не утекли в git.

Перезапуск приложения:

```bash
cd ~/installment-go   # или ваш путь
docker compose up -d --build app
```

## 4. OAuth (VK / Google)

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
