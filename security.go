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

func (a *App) writeAuthJSON(w http.ResponseWriter, r *http.Request, status int, user *User, merchant *Merchant, extras map[string]any) {
	access := ""
	_, access, refresh, err := a.createSessionLocked(user.ID, r)
	if err == nil {
		a.setRefreshCookie(w, refresh)
		a.persistStoreAsync()
	}
	if access == "" {
		access = a.issueToken(user.ID, legacyTokenTTL)
	}
	payload := a.authPayload(user, merchant, access)
	for key, value := range extras {
		payload[key] = value
	}
	if token, ok := payload["token"].(string); ok && token != "" {
		a.setSessionCookie(w, token)
		if isProduction() && !isMobileAPIClient(r) {
			delete(payload, "token")
		}
	}
	writeJSON(w, status, payload)
}

var sensitiveQueryKeys = []string{
	"password", "pass", "pwd", "token", "secret", "code",
	"new_password", "current_password", "secret_key",
}

func redirectWithoutSensitiveQuery(w http.ResponseWriter, r *http.Request) bool {
	// OAuth callbacks use ?code= authorization_code; do not strip it.
	if r.URL.Path == "/vk-oauth-callback" {
		return false
	}
	if strings.HasPrefix(r.URL.Path, "/api/auth/oauth/") && strings.HasSuffix(r.URL.Path, "/callback") {
		return false
	}
	q := r.URL.Query()
	changed := false
	hadPassword := false
	for _, key := range sensitiveQueryKeys {
		if q.Get(key) != "" {
			q.Del(key)
			changed = true
			if key == "password" || key == "pass" || key == "pwd" {
				hadPassword = true
			}
		}
	}
	if hadPassword && q.Get("email") != "" {
		q.Del("email")
		changed = true
	}
	if !changed {
		return false
	}
	clean := *r.URL
	clean.RawQuery = q.Encode()
	if clean.RawQuery == "" {
		http.Redirect(w, r, clean.Path, http.StatusSeeOther)
		return true
	}
	http.Redirect(w, r, clean.RequestURI(), http.StatusSeeOther)
	return true
}

func (a *App) securityMiddleware(next http.Handler) http.Handler {
	return a.wrapSecurity(next)
}

type rateLimiter struct {
	mu      sync.Mutex
	entries map[string][]time.Time
}

func newRateLimiter() *rateLimiter {
	rl := &rateLimiter{entries: map[string][]time.Time{}}
	go rl.cleanupLoop()
	return rl
}

// cleanupLoop periodically removes stale entries so the map does not grow
// unboundedly when many unique source IPs are seen (e.g. during a DDoS).
func (rl *rateLimiter) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		rl.cleanup()
	}
}

func (rl *rateLimiter) cleanup() {
	cutoff := time.Now().Add(-10 * time.Minute)
	rl.mu.Lock()
	defer rl.mu.Unlock()
	for key, times := range rl.entries {
		allExpired := true
		for _, t := range times {
			if t.After(cutoff) {
				allExpired = false
				break
			}
		}
		if allExpired {
			delete(rl.entries, key)
		}
	}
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
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimitAuth — security_api.go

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

func isMobileAPIClient(r *http.Request) bool {
	// X-App-Platform is the primary signal: mobile apps set it explicitly.
	// This header cannot be set by cross-origin requests (CORS), but can be
	// set by same-origin XSS — treat it as a convenience hint, not a
	// security boundary. The token in the response body is required only
	// because native apps cannot access HttpOnly cookies; web clients keep
	// the token only in the cookie.
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("X-App-Platform"))) {
	case "ios", "android":
		return true
	}
	ua := strings.ToLower(strings.TrimSpace(r.UserAgent()))
	return strings.Contains(ua, "installmentgo-ios") || strings.Contains(ua, "installmentgo-android")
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

// hashPassword, checkPassword, upgradePasswordHashIfLegacy — security_password.go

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
			log.Printf("WARNING: AUTH_DEV_MODE is enabled — auth codes are returned in API responses. " +
				"Never enable this in production (ensure APP_ENV=production or configure SMTP_HOST)")
			return true
		}
		if v == "0" || strings.EqualFold(v, "false") || strings.EqualFold(v, "no") {
			if !smtpConfigured {
				log.Printf("WARNING: SMTP not configured and AUTH_DEV_MODE=0 — auth codes will not be " +
					"delivered. Set SMTP_HOST or AUTH_DEV_MODE=1 for local development.")
			}
			return !smtpConfigured
		}
	}
	if !smtpConfigured {
		log.Printf("WARNING: SMTP_HOST is not set — auth dev mode active, auth codes returned in API responses. " +
			"Configure SMTP_HOST or set APP_ENV=production before deploying.")
		return true
	}
	return false
}
