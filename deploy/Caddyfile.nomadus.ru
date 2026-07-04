# Скопируйте в /etc/caddy/Caddyfile (или подключите через import).
# На сервере в .env: APP_BASE_URL=https://www.nomadus.ru, APP_BIND=127.0.0.1:8080

nomadus.ru {
	redir https://www.nomadus.ru{uri} permanent
}

www.nomadus.ru {
	@supernatural path /supernatural /supernatural/*
	handle @supernatural {
		uri strip_prefix /supernatural
		reverse_proxy 127.0.0.1:8766
	}
	handle {
		encode gzip zstd
		header {
			-Server
			Strict-Transport-Security "max-age=63072000; includeSubDomains; preload"
			X-Content-Type-Options nosniff
			X-Frame-Options DENY
			Referrer-Policy strict-origin-when-cross-origin
		}
		reverse_proxy 127.0.0.1:8080 {
			header_up X-Forwarded-Proto {scheme}
			header_up X-Forwarded-Host {host}
		}
	}
}

# Grafana (Prometheus datasource внутри Docker). DNS: grafana.nomadus.ru → VPS
grafana.nomadus.ru {
	encode gzip zstd
	header {
		-Server
		Strict-Transport-Security "max-age=63072000; includeSubDomains; preload"
		X-Content-Type-Options nosniff
		X-Frame-Options SAMEORIGIN
		Referrer-Policy strict-origin-when-cross-origin
	}
	reverse_proxy 127.0.0.1:3000 {
		header_up Host {host}
		header_up X-Forwarded-Proto {scheme}
		header_up X-Forwarded-Host {host}
		header_up X-Real-IP {remote_host}
	}
}
