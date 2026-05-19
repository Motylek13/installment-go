package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const sessionCookieName = "installment_session"

func appEnv() string {
	return strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
}

func isProduction() bool {
	switch appEnv() {
	case "production", "prod", "live":
		return true
	default:
		return false
	}
}

func validateSecurityConfig(secret []byte) {
	if len(secret) < 32 {
		if isProduction() {
			log.Fatalf("INSTALLMENT_SECRET must be at least 32 characters in production")
		}
		log.Printf("WARNING: INSTALLMENT_SECRET should be at least 32 characters")
	}
	weak := []string{
		"dev-secret-change-me",
		"change-me",
		"secret",
		"installment",
	}
	secretStr := string(secret)
	for _, w := range weak {
		if strings.EqualFold(secretStr, w) {
			if isProduction() {
				log.Fatalf("refusing to start: INSTALLMENT_SECRET is a known weak default (APP_ENV=%s)", appEnv())
			}
			log.Printf("WARNING: weak INSTALLMENT_SECRET — set a long random value before production")
			return
		}
	}
}

func passportDocumentPublic(doc *PassportDocument) *PassportDocument {
	if doc == nil {
		return nil
	}
	copy := *doc
	copy.MainPageBase64 = ""
	copy.RegistrationBase64 = ""
	return &copy
}

func (a *App) writeAuthJSON(w http.ResponseWriter, status int, user *User, merchant *Merchant, extras map[string]any) {
	payload := a.authPayload(user, merchant)
	for key, value := range extras {
		payload[key] = value
	}
	if token, ok := payload["token"].(string); ok && token != "" {
		a.setSessionCookie(w, token)
		if isProduction() {
			delete(payload, "token")
		}
	}
	writeJSON(w, status, payload)
}

func (a *App) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'")
		if isProduction() {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

type rateLimiter struct {
	mu      sync.Mutex
	entries map[string][]time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{entries: map[string][]time.Time{}}
}

func (rl *rateLimiter) allow(key string, limit int, window time.Duration) bool {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()
	cutoff := now.Add(-window)
	times := rl.entries[key]
	filtered := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			filtered = append(filtered, t)
		}
	}
	if len(filtered) >= limit {
		rl.entries[key] = filtered
		return false
	}
	filtered = append(filtered, now)
	rl.entries[key] = filtered
	return true
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *App) rateLimitAuth(w http.ResponseWriter, r *http.Request) bool {
	if a.authLimiter == nil {
		return true
	}
	key := clientIP(r) + ":" + r.URL.Path
	if a.authLimiter.allow(key, 20, time.Minute) {
		return true
	}
	writeError(w, http.StatusTooManyRequests, "слишком много попыток, подождите минуту")
	return false
}

func (a *App) setSessionCookie(w http.ResponseWriter, token string) {
	if token == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isProduction(),
		MaxAge:   int((24 * time.Hour).Seconds()),
	})
}

func (a *App) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isProduction(),
		MaxAge:   -1,
	})
}

func sessionTokenFromRequest(r *http.Request) string {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (a *App) hashAuthCode(code string) string {
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte("auth-code:"))
	_, _ = mac.Write([]byte(code))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *App) verifyAuthCodeHash(stored, code string) bool {
	if stored == "" || code == "" {
		return false
	}
	if len(stored) == 64 && !strings.Contains(stored, ":") {
		return subtle.ConstantTimeCompare([]byte(stored), []byte(a.hashAuthCode(code))) == 1
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(code)) == 1
}

func hashPassword(password string) string {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return "bcrypt:" + string(hash)
}

func checkPassword(encoded, password string) bool {
	if strings.HasPrefix(encoded, "bcrypt:") {
		return bcrypt.CompareHashAndPassword([]byte(strings.TrimPrefix(encoded, "bcrypt:")), []byte(password)) == nil
	}
	parts := strings.Split(encoded, ":")
	if len(parts) != 2 {
		return false
	}
	sum := sha256.Sum256([]byte(parts[0] + ":" + password))
	expected := []byte(parts[1])
	actual := []byte(hex.EncodeToString(sum[:]))
	return subtle.ConstantTimeCompare(expected, actual) == 1
}

func upgradePasswordHashIfLegacy(encoded, password string) string {
	if strings.HasPrefix(encoded, "bcrypt:") || !checkPassword(encoded, password) {
		return encoded
	}
	return hashPassword(password)
}

func validateRussianDocsOCRURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("RUSSIAN_DOCS_OCR_URL is empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("unsupported OCR URL scheme: %s", u.Scheme)
	}
	host := strings.ToLower(u.Hostname())
	if isProduction() {
		allowed := []string{"passport-ocr-russian", "localhost", "127.0.0.1"}
		ok := false
		for _, name := range allowed {
			if host == name || strings.HasSuffix(host, "."+name) {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("RUSSIAN_DOCS_OCR_URL host %q is not allowed in production", host)
		}
	}
	return nil
}

func sanitizePassportDocuments(docs map[string]*PassportDocument) {
	if docs == nil {
		return
	}
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		doc.MainPageBase64 = ""
		doc.RegistrationBase64 = ""
	}
}

func exposeAuthCodeInAPI(devCode string, sendErr error) bool {
	if devCode == "" {
		return false
	}
	if isProduction() {
		return false
	}
	if sendErr != nil {
		log.Printf("auth code email failed (not exposed in production): %v", sendErr)
	}
	return authDevMode()
}

func authDevMode() bool {
	if isProduction() {
		return false
	}
	smtpConfigured := strings.TrimSpace(os.Getenv("SMTP_HOST")) != ""
	if v := strings.TrimSpace(os.Getenv("AUTH_DEV_MODE")); v != "" {
		if v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes") {
			return true
		}
		if v == "0" || strings.EqualFold(v, "false") || strings.EqualFold(v, "no") {
			return !smtpConfigured
		}
	}
	return !smtpConfigured
}
