# Google / VK / почта (коды, сброс пароля)

Продакшен: **https://www.nomadus.ru**

## 1. Переменные в `.env` на VPS

Скопируйте блок в `~/installment-go/.env` (значения — свои):

```env
# Почта (Gmail: пароль приложения, не обычный пароль аккаунта)
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_FROM=noreply@nomadus.ru
SMTP_USER=your@gmail.com
SMTP_PASSWORD=xxxx-xxxx-xxxx-xxxx

# Google OAuth
GOOGLE_CLIENT_ID=....apps.googleusercontent.com
GOOGLE_CLIENT_SECRET=GOCSPX-...

# VK OAuth
VK_CLIENT_ID=12345678
VK_CLIENT_SECRET=...

# Telegram Login (у вас уже может быть TELEGRAM_BOT_TOKEN)
TELEGRAM_BOT_USERNAME=YourBotName

# Регистрация по email — можно оставить выключенной
ALLOW_REGISTRATION=false
# Вход через Google/VK/Telegram при ALLOW_REGISTRATION=false — по умолчанию включён
OAUTH_LOGIN_ENABLED=true
```

После правок:

```bash
cd ~/installment-go
docker compose -f docker-compose.yml -f docker-compose.monitoring.yml up -d --build app
```

Проверка:

```bash
bash scripts/verify-auth-config.sh
curl -s https://www.nomadus.ru/api/auth/providers | python3 -m json.tool
```

---

## 2. Gmail — исходящая почта

1. Google Account → **Безопасность** → **Двухэтапная аутентификация** (включить).
2. **Пароли приложений** → создать для «Почта» / «Другое».
3. В `.env`: `SMTP_HOST=smtp.gmail.com`, `SMTP_PORT=587`, `SMTP_USER` = ваш Gmail, `SMTP_PASSWORD` = 16-символьный пароль приложения.
4. `SMTP_FROM` — тот же Gmail или адрес с **псевдонимом** в настройках Gmail.

Тест с VPS:

```bash
bash scripts/test-smtp.sh your@email.com
```

Коды уходят при: регистрации, подтверждении Gmail, **сбросе пароля** (`POST /api/auth/password/forgot`).

---

## 3. Google — вход

1. [Google Cloud Console](https://console.cloud.google.com/) → проект → **APIs & Services** → **Credentials**.
2. **OAuth consent screen** — External, заполнить название и домен `nomadus.ru`.
3. **Create OAuth client ID** → Web application.
4. **Authorized redirect URIs** (точно):

   `https://www.nomadus.ru/api/auth/oauth/google/callback`

5. Client ID и Secret → в `.env` как `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET`.

На странице входа появится кнопка Google, если задан `GOOGLE_CLIENT_ID` и `OAUTH_LOGIN_ENABLED` не `false`.

После входа через Google с **@gmail.com** email считается подтверждённым.

---

## 4. VK — вход

Новые приложения создаются в [VK ID](https://id.vk.com) (client_id буквенно-цифровой, OAuth 2.1 + PKCE). Старые приложения ВКонтакте с **числовым** ID по-прежнему работают через `oauth.vk.com`.

### VK ID (рекомендуется)

1. [id.vk.com](https://id.vk.com) → создать приложение → платформа **Web**.
2. **Доверенный redirect URI** (точно, без слэша в конце пути):

   `https://www.nomadus.ru/api/auth/oauth/vk/callback`

3. **Базовый домен:** `www.nomadus.ru` (и при необходимости `nomadus.ru`).
4. **Доверенный redirect URI** — скопируйте **точно** (без лишнего слэша), один из вариантов:
   - `https://www.nomadus.ru/api/auth/oauth/vk/callback` (по умолчанию)
   - `https://www.nomadus.ru/vk-oauth-callback` (если в кабинете VK удобнее короткий URL; тогда в `.env`: `VK_REDIRECT_URI=https://www.nomadus.ru/vk-oauth-callback`)
5. Включить доступ **email** в правах приложения. Если при входе «Ошибка загрузки» — в `.env` попробуйте `VK_OAUTH_SCOPE=vkid.personal_info` (без email) или уберите переменную.
6. **ID приложения** → `VK_CLIENT_ID`. Секрет для обмена кода на сервере **не нужен** (PKCE); `VK_CLIENT_SECRET` можно оставить пустым.

Проверка: `GET https://www.nomadus.ru/api/auth/providers` → поле `vk_redirect_uri` должно **совпадать** с redirect URI в кабинете VK ID.

### Legacy (только цифровой client_id)

1. [vk.com/apps?act=manage](https://vk.com/apps?act=manage) → тип «Веб-сайт», базовый домен `nomadus.ru`.
2. Тот же redirect URI, что выше.
3. `VK_CLIENT_ID` + `VK_CLIENT_SECRET` (защищённый ключ).

---

## 5. Telegram — вход

Уже используется `TELEGRAM_BOT_TOKEN` и `TELEGRAM_BOT_USERNAME` (без `@`).

В [@BotFather](https://t.me/BotFather): `/setdomain` → `nomadus.ru`.

---

## 6. Поведение регистрации

| Настройка | Эффект |
|-----------|--------|
| `ALLOW_REGISTRATION=false` | Форма «Регистрация» по email скрыта |
| `OAUTH_LOGIN_ENABLED=true` (по умолчанию) | Вход Google/VK/Telegram и **новые** продавцы через OAuth |
| `OAUTH_LOGIN_ENABLED=false` | Только уже привязанные аккаунты OAuth, новых через соцсети нет |

---

## 7. Redirect URI (шпаргалка)

| Провайдер | URL |
|-----------|-----|
| Google | `https://www.nomadus.ru/api/auth/oauth/google/callback` |
| VK | `https://www.nomadus.ru/api/auth/oauth/vk/callback` |

`APP_BASE_URL` на сервере должен быть **`https://www.nomadus.ru`** (без слэша в конце).
