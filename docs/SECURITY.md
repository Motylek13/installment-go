# Безопасность Installment Go

## Аутентификация

- Пароли хранятся как **bcrypt** (`bcrypt:`); старые SHA-256 хэши принимаются при входе и автоматически обновляются.
- Сессия: **HttpOnly cookie** `installment_session` (в production токен не отдаётся в JSON).
- OAuth: редирект `/?oauth=success` без токена в URL.
- Коды email/SMS-подобной верификации хранятся в виде **HMAC-хэша**, не plaintext.
- `dev_code` в API только при `AUTH_DEV_MODE=true` и `APP_ENV` ≠ `production`.
- Лимит попыток входа/регистрации: 20 запросов/мин с IP.

## Паспортные данные

- Фото паспорта **не сохраняются** в БД/JSON — только извлечённые поля и метаданные файла.
- OCR вызывается только по внутреннему URL `passport-ocr-russian` (в production проверяется hostname).
- См. также [PASSPORT_OCR_PRIVACY.md](./PASSPORT_OCR_PRIVACY.md).

## Сохранность данных

- Все изменения (пароли, пользователи, договоры) пишутся в **PostgreSQL** (`app_state`, volume `postgres-data`).
- Сохранение после каждой операции; при остановке контейнера — дополнительный flush.
- Ежедневный бэкап: сервис `backup` → каталог `./backups` (7 копий).
- Пароль админа из `.env` **не перезаписывается** при перезапуске (только при первом создании или `ADMIN_FORCE_RESET_PASSWORD=true`).
- Сброшенные админом пароли пользователей хранятся в БД и переживают рестарт.

## Production checklist

1. `APP_ENV=production`
2. `INSTALLMENT_SECRET` — случайная строка ≥ 32 символов
3. `AUTH_DEV_MODE=false`, настроен **SMTP**
4. **ЮKassa** для оплаты подписки (бесплатная активация отключена)
5. Postgres не публикуется в интернет (в compose — `127.0.0.1:5432`)
6. TLS через reverse proxy (nginx/Caddy), `APP_BASE_URL` с `https://`
7. Не коммитьте `.env` с секретами

## Админ

- `POST /api/admin/reconcile` — только роль `admin`.
- Reconcile больше не помечает email проверенным автоматически и не ставит пароль `secret`.
