package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	refreshCookieName   = "installment_refresh"
	accessTokenTTL      = 15 * time.Minute
	refreshTokenTTL     = 7 * 24 * time.Hour
	legacyTokenTTL      = 24 * time.Hour
)

type AuthSession struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	RefreshHash string    `json:"refresh_hash"`
	Fingerprint string    `json:"fingerprint"`
	UserAgent   string    `json:"user_agent,omitempty"`
	IP          string    `json:"ip,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	LastUsedAt  time.Time `json:"last_used_at"`
	Revoked     bool      `json:"revoked,omitempty"`
}

func sessionFingerprint(r *http.Request, ip string) string {
	ua := strings.TrimSpace(r.UserAgent())
	mac := hmac.New(sha256.New, []byte("session-fp"))
	_, _ = mac.Write([]byte(ip + "|" + ua))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *App) hashRefreshToken(token string) string {
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte("refresh:"))
	_, _ = mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *App) createSessionLocked(userID string, r *http.Request) (*AuthSession, string, string, error) {
	ip := a.clientIP(r)
	fp := sessionFingerprint(r, ip)
	refreshRaw := randomToken(32)
	session := &AuthSession{
		ID:          newID(),
		UserID:      userID,
		RefreshHash: a.hashRefreshToken(refreshRaw),
		Fingerprint: fp,
		UserAgent:   strings.TrimSpace(r.UserAgent()),
		IP:          ip,
		CreatedAt:   time.Now().UTC(),
		ExpiresAt:   time.Now().UTC().Add(refreshTokenTTL),
		LastUsedAt:  time.Now().UTC(),
	}
	a.store.sessionMu.Lock()
	defer a.store.sessionMu.Unlock()
	if a.store.AuthSessions == nil {
		a.store.AuthSessions = map[string]*AuthSession{}
	}
	a.store.AuthSessions[session.ID] = session
	access := a.issueAccessToken(userID, session.ID, accessTokenTTL)
	return session, access, refreshRaw, nil
}

func (a *App) issueAccessToken(userID, sessionID string, ttl time.Duration) string {
	user := a.store.Users[userID]
	version := 0
	if user != nil {
		version = user.SessionVersion
	}
	payload := fmt.Sprintf("%s|%s|%d|%d", userID, sessionID, version, time.Now().Add(ttl).Unix())
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(payload))
	signature := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func (a *App) parseAccessToken(token string) (userID, sessionID string, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", "", errors.New("invalid token")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", "", errors.New("invalid token")
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", errors.New("invalid token")
	}
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write(payloadBytes)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return "", "", errors.New("invalid token")
	}
	fields := strings.Split(string(payloadBytes), "|")
	var version int
	var exp int64
	switch len(fields) {
	case 2:
		userID = fields[0]
		sessionID = ""
		exp, err = strconv.ParseInt(fields[1], 10, 64)
	case 4:
		userID = fields[0]
		sessionID = fields[1]
		version, _ = strconv.Atoi(fields[2])
		exp, err = strconv.ParseInt(fields[3], 10, 64)
	default:
		return "", "", errors.New("invalid token")
	}
	if err != nil || time.Now().Unix() > exp {
		return "", "", errors.New("token expired")
	}
	a.store.mu.RLock()
	user := a.store.Users[userID]
	a.store.mu.RUnlock()
	if user != nil && version != user.SessionVersion {
		return "", "", errors.New("token revoked")
	}
	if sessionID != "" {
		a.store.sessionMu.Lock()
		sess := a.store.AuthSessions[sessionID]
		a.store.sessionMu.Unlock()
		if sess == nil || sess.Revoked || sess.UserID != userID || time.Now().After(sess.ExpiresAt) {
			return "", "", errors.New("session expired")
		}
	}
	return userID, sessionID, nil
}

func (a *App) setRefreshCookie(w http.ResponseWriter, token string) {
	if token == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     "/api/auth",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   isProduction(),
		MaxAge:   int(refreshTokenTTL.Seconds()),
	})
}

func (a *App) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api/auth",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   isProduction(),
		MaxAge:   -1,
	})
}

func refreshTokenFromRequest(r *http.Request) string {
	if c, err := r.Cookie(refreshCookieName); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (a *App) revokeAllSessionsLocked(userID string) {
	a.store.sessionMu.Lock()
	for _, s := range a.store.AuthSessions {
		if s != nil && s.UserID == userID {
			s.Revoked = true
		}
	}
	a.store.sessionMu.Unlock()
	if u := a.store.Users[userID]; u != nil {
		u.SessionVersion++
		u.UpdatedAt = time.Now().UTC()
	}
}

func (a *App) authRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeSafeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !a.rateLimitAuth(w, r) {
		return
	}
	refresh := refreshTokenFromRequest(r)
	if refresh == "" {
		writeSafeError(w, http.StatusUnauthorized, "refresh required")
		return
	}
	hash := a.hashRefreshToken(refresh)
	a.store.sessionMu.Lock()
	var session *AuthSession
	for _, s := range a.store.AuthSessions {
		if s != nil && !s.Revoked && subtle.ConstantTimeCompare([]byte(s.RefreshHash), []byte(hash)) == 1 {
			session = s
			break
		}
	}
	if session == nil || time.Now().After(session.ExpiresAt) {
		a.store.sessionMu.Unlock()
		writeSafeError(w, http.StatusUnauthorized, "invalid refresh")
		return
	}
	fp := sessionFingerprint(r, a.clientIP(r))
	if session.Fingerprint != "" && subtle.ConstantTimeCompare([]byte(session.Fingerprint), []byte(fp)) != 1 {
		a.store.sessionMu.Unlock()
		auditLog("session_fingerprint", "warn", "refresh fingerprint mismatch", r, session.UserID, nil)
		writeSafeError(w, http.StatusUnauthorized, "session invalid")
		return
	}
	session.Revoked = true
	userID := session.UserID
	a.store.sessionMu.Unlock()
	a.store.mu.RLock()
	user := a.store.Users[userID]
	a.store.mu.RUnlock()
	if user == nil || !userAccountEnabled(user) {
		writeSafeError(w, http.StatusUnauthorized, "user not found")
		return
	}
	a.store.sessionMu.Lock()
	newSess, access, newRefresh, err := a.createSessionLocked(user.ID, r)
	a.store.sessionMu.Unlock()
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError, "session error")
		return
	}
	_ = newSess
	a.store.mu.Lock()
	if err := a.store.saveLocked(); err != nil {
		a.store.mu.Unlock()
		writeSafeError(w, http.StatusInternalServerError, "save failed")
		return
	}
	a.store.mu.Unlock()
	a.setSessionCookie(w, access)
	a.setRefreshCookie(w, newRefresh)
	a.store.mu.RLock()
	merchant := a.store.merchantForUserLocked(user.ID)
	a.store.mu.RUnlock()
	payload := map[string]any{
		"user":           publicUser(user),
		"platform_ready": userPlatformReady(user),
	}
	if merchant != nil {
		payload["merchant"] = merchant
	}
	if !isProduction() {
		payload["token"] = access
	}
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) issueToken(userID string, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = legacyTokenTTL
	}
	return a.issueAccessToken(userID, "", ttl)
}

func (a *App) parseToken(token string) (string, error) {
	id, _, err := a.parseAccessToken(token)
	return id, err
}
