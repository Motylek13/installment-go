# Безопасность Installment Go

## Аутентификация

- Пароли: **Argon2id** (`argon2id:`); legacy bcrypt/SHA-256 принимаются при входе и мигрируют.
- Access token 15 мин + **refresh rotation** (cookie `installment_refresh`, путь `/api/auth`).
- Сессия: **HttpOnly cookie** `installment_session` (в production access token не в JSON).
- **MFA TOTP**: `POST /api/auth/mfa/setup|enable|disable|verify` (action в `parts[3]`), вход с `mfa_code`; UI в Настройки → Безопасность.
- **CSRF**: cookie `installment_csrf` + заголовок `X-CSRF-Token` на mutating `/api/*`.
- OAuth: редирект `/?oauth=success` без токена в URL.
- Коды email хранятся как **HMAC-хэша**.
- Rate limit: auth 20/min, sensitive 10/min, API 600/min, webhook 120/min.
- Полный отчёт: [SECURITY_AUDIT.md](./SECURITY_AUDIT.md).

## Паспортные данные

- Фото паспорта **не сохраняются** в БД/JSON — только извлечённые поля и метаданные файла.
- OCR вызывается только по внутреннему URL `passport-ocr-russian` (в production проверяется hostname).
- См. также [PASSPORT_OCR_PRIVACY.md](./PASSPORT_OCR_PRIVACY.md).

## Сохранность данных

- Все изменения (пароли, пользователи, договоры) пишутся в **PostgreSQL** (`app_state`, volume `postgres-data`).
- Сохранение после каждой операции; при остановке контейнера — дополнительный flush.
- Ежедневный бэкап: сервис `backup` → каталог `./backups` (7 копий).
- Ежемесячная проверка restore: сервис `backup-verify`, статус в `backups/restore-verify-status.json` — см. [MONITORING.md](./MONITORING.md).
- Пароль админа из `.env` **не перезаписывается** при перезапуске (только при первом создании или `ADMIN_FORCE_RESET_PASSWORD=true`).
- Хеши паролей пользователей сохраняются в `app_state` (поле `password_hash` в JSON) и переживают рестарт и деплой.
- Reconcile **не** меняет пароли; случайная подстановка пароля при пустом хеше отключена.
- В API ответах по-прежнему используется `publicUser()` — хеш пароля клиенту не отдаётся.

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
