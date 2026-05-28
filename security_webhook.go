package main

import (
	"net"
	"net/http"
	"os"
	"strings"
)

func yookassaWebhookAllowed(r *http.Request) bool {
	raw := strings.TrimSpace(os.Getenv("YOOKASSA_WEBHOOK_IP_ALLOWLIST"))
	if raw == "" {
		return true
	}
	ip := net.ParseIP(clientIP(r))
	if ip == nil {
		return false
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, cidr, err := net.ParseCIDR(part); err == nil {
			if cidr.Contains(ip) {
				return true
			}
			continue
		}
		if allowed := net.ParseIP(part); allowed != nil && allowed.Equal(ip) {
			return true
		}
	}
	return false
}

func (a *App) guardYooKassaWebhook(w http.ResponseWriter, r *http.Request) bool {
	if !yookassaWebhookAllowed(r) {
		auditLog("webhook_blocked", "warn", "yookassa webhook ip not allowed", r, "", map[string]any{"ip": a.clientIP(r)})
		recordWebhookError("yookassa", "forbidden")
		writeSafeError(w, http.StatusForbidden, "forbidden")
		return false
	}
	secret := strings.TrimSpace(os.Getenv("YOOKASSA_WEBHOOK_SECRET"))
	if secret != "" {
		got := strings.TrimSpace(r.Header.Get("X-YooKassa-Webhook-Secret"))
		if got == "" {
			got = strings.TrimSpace(r.Header.Get("X-Webhook-Secret"))
		}
		if got != secret {
			auditLog("webhook_blocked", "warn", "yookassa webhook secret mismatch", r, "", nil)
			recordWebhookError("yookassa", "forbidden")
			writeSafeError(w, http.StatusForbidden, "forbidden")
			return false
		}
	}
	return true
}
