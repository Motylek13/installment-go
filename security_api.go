package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type ctxKey string

const requestIDKey ctxKey = "request_id"

const (
	csrfCookieName     = "installment_csrf"
	defaultAPIBodyMax  = 1 << 20  // 1 MiB JSON
	uploadBodyMax      = 32 << 20 // multipart handled per-route
)

func requestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

func newRequestID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// parseTrustedProxies принимает список IP и/или CIDR (через запятую).
// Одиночный IP трактуется как /32 (IPv4) или /128 (IPv6). CIDR (например
// 172.16.0.0/12 для Docker-сетей) поддерживается напрямую.
func parseTrustedProxies() []*net.IPNet {
	raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXY_IPS"))
	if raw == "" {
		return nil
	}
	var out []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, cidr, err := net.ParseCIDR(part); err == nil {
			out = append(out, cidr)
			continue
		}
		if ip := net.ParseIP(part); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			out = append(out, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	return out
}

func remoteIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return net.ParseIP(r.RemoteAddr)
	}
	return net.ParseIP(host)
}

func requestFromTrustedProxy(r *http.Request, trusted []*net.IPNet) bool {
	if len(trusted) == 0 {
		return false
	}
	rip := remoteIP(r)
	if rip == nil {
		return false
	}
	for _, n := range trusted {
		if n.Contains(rip) {
			return true
		}
	}
	return false
}

func clientIPTrusted(r *http.Request, trusted []*net.IPNet) string {
	if requestFromTrustedProxy(r, trusted) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *App) clientIP(r *http.Request) string {
	if len(a.trustedProxies) > 0 {
		return clientIPTrusted(r, a.trustedProxies)
	}
	return clientIP(r)
}

// realClientIP — для логов/аудита: если прямой пир приватный/loopback (значит
// запрос пришёл через локальный обратный прокси Caddy), берём последний адрес
// из X-Forwarded-For — реальный IP клиента. Спуфинг невозможен: приложение
// слушает только 127.0.0.1, наружу его видит лишь Caddy.
func realClientIP(r *http.Request) string {
	rip := remoteIP(r)
	if rip != nil && (rip.IsLoopback() || rip.IsPrivate()) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	return clientIP(r)
}

func (a *App) rateLimitKey(r *http.Request, suffix string) string {
	return a.clientIP(r) + ":" + suffix
}

func (a *App) rateLimit(w http.ResponseWriter, r *http.Request, bucket, suffix string, limit int, window time.Duration) bool {
	if a.shared == nil {
		return true
	}
	key := bucket + ":" + a.rateLimitKey(r, suffix)
	if a.shared.allow(key, limit, window) {
		return true
	}
	auditLog("rate_limit", "warn", "rate limit exceeded", r, "", map[string]any{"key": key})
	writeSafeError(w, http.StatusTooManyRequests, "слишком много запросов, подождите")
	return false
}

func (a *App) rateLimitAuth(w http.ResponseWriter, r *http.Request) bool {
	return a.rateLimit(w, r, "auth", r.URL.Path, 20, time.Minute)
}

func (a *App) rateLimitSensitiveAuth(w http.ResponseWriter, r *http.Request) bool {
	return a.rateLimit(w, r, "auth-sensitive", r.URL.Path, 10, time.Minute)
}

func (a *App) rateLimitAPI(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return true
	}
	return a.rateLimit(w, r, "api", "api", 600, time.Minute)
}

func (a *App) rateLimitWebhook(w http.ResponseWriter, r *http.Request) bool {
	return a.rateLimit(w, r, "webhook", "webhook", 120, time.Minute)
}

func writeSafeError(w http.ResponseWriter, status int, publicMessage string) {
	writeJSON(w, status, map[string]string{"error": publicMessage})
}

func writeSafeErrorFrom(w http.ResponseWriter, status int, publicMessage string, err error) {
	if err != nil && !isProduction() {
		writeJSON(w, status, map[string]string{"error": publicMessage, "detail": err.Error()})
		return
	}
	writeSafeError(w, status, publicMessage)
}

func csrfExemptPath(path string) bool {
	switch {
	case path == "/api/auth/login",
		path == "/api/auth/register",
		path == "/api/auth/register-client",
		path == "/api/auth/accept-invite",
		path == "/api/auth/logout",
		path == "/api/auth/refresh",
		path == "/api/auth/csrf",
		path == "/api/auth/mfa/verify",
		path == "/api/yookassa/webhook",
		strings.HasPrefix(path, "/api/telegram/webhook/"),
		strings.HasPrefix(path, "/api/public/"),
		strings.HasPrefix(path, "/api/auth/oauth/"):
		return true
	default:
		return false
	}
}

func (a *App) ensureCSRFCookie(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(csrfCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return c.Value
	}
	token := randomToken(32)
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    token,
		Path:     "/",
		SameSite: http.SameSiteStrictMode,
		Secure:   isProduction(),
		MaxAge:   int((24 * time.Hour).Seconds()),
	})
	return token
}

func (a *App) validateCSRF(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") || csrfExemptPath(r.URL.Path) {
		return true
	}
	cookie, err := r.Cookie(csrfCookieName)
	if err != nil || cookie.Value == "" {
		auditLog("csrf_fail", "warn", "missing csrf cookie", r, "", nil)
		writeSafeError(w, http.StatusForbidden, "csrf token required")
		return false
	}
	header := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
	if header == "" {
		auditLog("csrf_fail", "warn", "missing csrf header", r, "", nil)
		writeSafeError(w, http.StatusForbidden, "csrf token required")
		return false
	}
	if subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(header)) != 1 {
		auditLog("csrf_fail", "warn", "csrf mismatch", r, "", nil)
		writeSafeError(w, http.StatusForbidden, "invalid csrf token")
		return false
	}
	return true
}

func maxBodyBytesForPath(path string) int64 {
	if strings.Contains(path, "/passport/") || strings.Contains(path, "/import/") || strings.Contains(path, "/public/support/") {
		return uploadBodyMax
	}
	return defaultAPIBodyMax
}

func (a *App) wrapSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if redirectWithoutSensitiveQuery(w, r) {
			return
		}
		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			reqID = newRequestID()
		}
		w.Header().Set("X-Request-ID", reqID)
		ctx := context.WithValue(r.Context(), requestIDKey, reqID)
		r = r.WithContext(ctx)

		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		csp := "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
		w.Header().Set("Content-Security-Policy", csp)
		if isProduction() {
			w.Header().Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
		}

		_ = a.ensureCSRFCookie(w, r)

		if strings.HasPrefix(r.URL.Path, "/api/") && !a.rateLimitAPI(w, r) {
			return
		}
		if r.URL.Path == "/api/yookassa/webhook" && !a.rateLimitWebhook(w, r) {
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && !a.validateCSRF(w, r) {
			return
		}

		maxBody := maxBodyBytesForPath(r.URL.Path)
		if r.Body != nil && r.ContentLength != 0 {
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}

		next.ServeHTTP(w, r)
	})
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeSafe(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if strings.Contains(err.Error(), "too large") {
			writeSafeError(w, http.StatusRequestEntityTooLarge, "payload too large")
			return false
		}
		writeSafeError(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}
