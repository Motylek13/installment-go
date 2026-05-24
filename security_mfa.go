package main

import (
	"crypto/rand"
	"encoding/base32"
	"net/http"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

func (a *App) handleAuthMFA(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 3 {
		writeSafeError(w, http.StatusNotFound, "not found")
		return
	}
	if len(parts) < 4 || parts[2] != "mfa" {
		writeSafeError(w, http.StatusNotFound, "not found")
		return
	}
	switch parts[3] {
	case "setup":
		a.authMFASetup(w, r)
	case "enable":
		a.authMFAEnable(w, r)
	case "disable":
		a.authMFADisable(w, r)
	case "verify":
		a.authMFAVerify(w, r)
	default:
		writeSafeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) authMFASetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeSafeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	user, err := a.requireUser(r)
	if err != nil {
		writeSafeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !a.rateLimitSensitiveAuth(w, r) {
		return
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "InstallmentGo",
		AccountName: user.Email,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		writeSafeError(w, http.StatusInternalServerError, "mfa setup failed")
		return
	}
	a.store.mu.Lock()
	found := a.store.Users[user.ID]
	if found == nil {
		a.store.mu.Unlock()
		writeSafeError(w, http.StatusNotFound, "user not found")
		return
	}
	found.MFASecret = key.Secret()
	found.UpdatedAt = time.Now().UTC()
	_ = a.store.saveLocked()
	a.store.mu.Unlock()
	auditLog("mfa_setup", "info", "mfa secret generated", r, user.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":       key.Secret(),
		"otpauth_url":  key.URL(),
		"mfa_enabled":  found.MFAEnabled,
	})
}

func (a *App) authMFAEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeSafeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	user, err := a.requireUser(r)
	if err != nil {
		writeSafeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &req) {
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		writeSafeError(w, http.StatusBadRequest, "code required")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	found := a.store.Users[user.ID]
	if found == nil || found.MFASecret == "" {
		writeSafeError(w, http.StatusBadRequest, "run mfa setup first")
		return
	}
	if !totp.Validate(code, found.MFASecret) {
		auditLog("mfa_enable_fail", "warn", "invalid totp", r, user.ID, nil)
		writeSafeError(w, http.StatusBadRequest, "invalid code")
		return
	}
	found.MFAEnabled = true
	found.UpdatedAt = time.Now().UTC()
	_ = a.store.saveLocked()
	auditLog("mfa_enabled", "info", "mfa enabled", r, user.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{"mfa_enabled": true})
}

func (a *App) authMFADisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeSafeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	user, err := a.requireUser(r)
	if err != nil {
		writeSafeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	found := a.store.Users[user.ID]
	if found == nil {
		writeSafeError(w, http.StatusNotFound, "user not found")
		return
	}
	if found.MFAEnabled {
		if !totp.Validate(strings.TrimSpace(req.Code), found.MFASecret) {
			writeSafeError(w, http.StatusBadRequest, "invalid code")
			return
		}
	}
	if found.PasswordHash != "" && !checkPassword(found.PasswordHash, req.Password) {
		writeSafeError(w, http.StatusUnauthorized, "invalid password")
		return
	}
	found.MFAEnabled = false
	found.MFASecret = ""
	found.UpdatedAt = time.Now().UTC()
	a.revokeAllSessionsLocked(found.ID)
	_ = a.store.saveLocked()
	auditLog("mfa_disabled", "info", "mfa disabled", r, user.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{"mfa_enabled": false})
}

func (a *App) authMFAVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeSafeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !a.rateLimitAuth(w, r) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	code := strings.TrimSpace(req.Code)
	a.store.mu.RLock()
	var found *User
	for _, u := range a.store.Users {
		if strings.EqualFold(u.Email, email) {
			found = u
			break
		}
	}
	a.store.mu.RUnlock()
	if found == nil || !found.MFAEnabled || found.MFASecret == "" {
		writeSafeError(w, http.StatusBadRequest, "invalid credentials")
		return
	}
	if !totp.Validate(code, found.MFASecret) {
		auditLog("mfa_login_fail", "warn", "mfa verify failed", r, found.ID, nil)
		writeSafeError(w, http.StatusUnauthorized, "invalid code")
		return
	}
	a.store.mu.RLock()
	merchant := a.store.merchantForUserLocked(found.ID)
	a.store.mu.RUnlock()
	a.writeAuthJSON(w, r, http.StatusOK, found, merchant, nil)
}

func (a *App) verifyMFAIfRequired(w http.ResponseWriter, r *http.Request, user *User, mfaCode string) bool {
	if user == nil || !user.MFAEnabled {
		return true
	}
	code := strings.TrimSpace(mfaCode)
	if code == "" {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":      "mfa_required",
			"message":    "требуется код двухфакторной аутентификации",
			"mfa_enabled": true,
		})
		return false
	}
	if !totp.Validate(code, user.MFASecret) {
		auditLog("mfa_login_fail", "warn", "login mfa failed", r, user.ID, nil)
		writeSafeError(w, http.StatusUnauthorized, "invalid mfa code")
		return false
	}
	return true
}

func generateMFABackupCodes(n int) []string {
	out := make([]string, 0, n)
	enc := base32.StdEncoding.WithPadding(base32.NoPadding)
	for i := 0; i < n; i++ {
		b := make([]byte, 5)
		_, _ = rand.Read(b)
		out = append(out, enc.EncodeToString(b)[:8])
	}
	return out
}
