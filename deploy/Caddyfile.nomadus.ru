# Скопируйте в /etc/caddy/Caddyfile (или подключите через import).
# На сервере в .env: APP_BASE_URL=https://www.nomadus.ru, APP_BIND=127.0.0.1:8080

nomadus.ru {
	redir https://www.nomadus.ru{uri} permanent
}

www.nomadus.ru {
	reverse_proxy 127.0.0.1:8080
}
