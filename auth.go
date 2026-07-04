package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type oauthState struct {
	Provider     string
	UserID       string
	CodeVerifier string // VK ID (PKCE)
	MobileClient bool
	ExpiresAt    time.Time
}

const mobileOAuthCallbackScheme = "installmentgo://oauth/callback"

func mobileOAuthRedirectURL(values url.Values) string {
	return mobileOAuthCallbackScheme + "?" + values.Encode()
}

func isGmailAddress(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	return strings.HasSuffix(email, "@gmail.com") || strings.HasSuffix(email, "@googlemail.com")
}

// userHasGoogleLogin — OAuth Google или подтверждённый Gmail (вход через Google по этой почте).
func userHasGoogleLogin(user *User) bool {
	if user == nil {
		return false
	}
	if strings.TrimSpace(user.GoogleID) != "" {
		return true
	}
	return user.GoogleEmailLinked && user.EmailVerified && isGmailAddress(user.Email)
}

func applyGoogleLinkAfterEmailVerifyLocked(user *User, email string) {
	if user == nil {
		return
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if isGmailAddress(email) {
		user.GoogleEmailLinked = true
		return
	}
	user.GoogleEmailLinked = false
}

func isValidEmail(email string) bool {
	email = strings.TrimSpace(email)
	if email == "" || !strings.Contains(email, "@") {
		return false
	}
	parts := strings.Split(email, "@")
	return len(parts) == 2 && parts[0] != "" && parts[1] != "" && strings.Contains(parts[1], ".")
}

func userPlatformReady(user *User) bool {
	if user == nil {
		return false
	}
	if isAdmin(user) {
		return true
	}
	if user.IsTest || isTestEmail(user.Email) {
		return true
	}
	return user.EmailVerified && isValidEmail(user.Email)
}

func publicUser(user *User) *User {
	if user == nil {
		return nil
	}
	copy := *user
	copy.PasswordHash = ""
	copy.MFASecret = ""
	copy.SessionVersion = 0
	return &copy
}

// publicClient returns a sanitized copy safe for cross-user API responses
// (e.g. a seller viewing a client). In addition to the auth credentials
// stripped by publicUser it also removes OAuth provider IDs and internal
// fields that are only relevant to the account owner.
func publicClient(user *User) *User {
	if user == nil {
		return nil
	}
	copy := publicUser(user)
	copy.GoogleID = ""
	copy.VKID = ""
	copy.TelegramID = ""
	copy.PendingEmail = ""
	copy.GoogleEmailLinked = false
	return copy
}

func (a *App) authPayload(user *User, merchant *Merchant, accessToken string) map[string]any {
	payload := map[string]any{
		"user":                     publicUser(user),
		"token":                    accessToken,
		"platform_ready":           userPlatformReady(user),
		"needs_email_verification": !userPlatformReady(user),
		"mfa_enabled":              user.MFAEnabled,
	}
	if merchant != nil {
		payload["merchant"] = merchant
	}
	return payload
}

func appBaseURL() string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/")
	if base == "" {
		return "http://localhost:8080"
	}
	return base
}

func (a *App) handleAuth(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 3 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch parts[2] {
	case "register":
		a.authRegister(w, r)
	case "register-client":
		a.authRegisterBuyer(w, r)
	case "login":
		a.authLogin(w, r)
	case "providers":
		a.authProviders(w, r)
	case "session":
		a.authSession(w, r)
	case "logout":
		a.authLogout(w, r)
	case "refresh":
		a.authRefresh(w, r)
	case "csrf":
		a.authCSRF(w, r)
	case "mfa":
		if len(parts) < 3 {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		a.handleAuthMFA(w, r, parts)
	case "saml":
		a.handleAuthSAML(w, r, parts)
	case "oauth":
		if len(parts) < 4 {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		a.authOAuth(w, r, parts[3:])
	case "email":
		if len(parts) < 4 {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		a.authEmail(w, r, parts[3])
	case "password":
		if len(parts) < 4 {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		a.authPassword(w, r, parts[3])
	case "account":
		a.authAccount(w, r, parts[3:])
	case "accept-invite":
		a.handleAuthAcceptInvite(w, r)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) authProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	registrationOn := registrationEnabled()
	if !registrationOn {
		a.store.mu.RLock()
		registrationOn = a.store.platformFeaturesLocked().RegistrationOpen
		a.store.mu.RUnlock()
	}
	oauthOn := oauthLoginEnabled()
	resp := map[string]any{
		"google":                oauthOn && strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")) != "",
		"vk":                    oauthOn && strings.TrimSpace(os.Getenv("VK_CLIENT_ID")) != "",
		"telegram":              oauthOn && strings.TrimSpace(os.Getenv("TELEGRAM_BOT_USERNAME")) != "" && strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN")) != "",
		"telegram_bot_username": strings.TrimSpace(os.Getenv("TELEGRAM_BOT_USERNAME")),
		"gmail_required":        true,
		"registration_enabled":  registrationOn,
	}
	if oauthOn && strings.TrimSpace(os.Getenv("VK_CLIENT_ID")) != "" {
		resp["vk_redirect_uri"] = vkOAuthRedirectURI()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) authSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	user, err := a.requireUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	a.store.mu.RLock()
	merchant := a.store.merchantForUserLocked(user.ID)
	a.store.mu.RUnlock()
	a.writeAuthJSON(w, r, http.StatusOK, user, merchant, nil)
}

func (a *App) authCSRF(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeSafeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	token := a.ensureCSRFCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"csrf_token": token})
}

func (a *App) authLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	token := sessionTokenFromRequest(r)
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if token != "" {
		if _, sessionID, err := a.parseAccessToken(token); err == nil && sessionID != "" {
			a.store.sessionMu.Lock()
			if sess := a.store.AuthSessions[sessionID]; sess != nil {
				sess.Revoked = true
			}
			a.store.sessionMu.Unlock()
			a.store.mu.Lock()
			_ = a.store.saveLocked()
			a.store.mu.Unlock()
		}
	}
	a.clearSessionCookie(w)
	a.clearRefreshCookie(w)
	auditLog("logout", "info", "user logged out", r, "", nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) authRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !registrationEnabled() {
		writeError(w, http.StatusForbidden, "регистрация временно отключена")
		return
	}
	if !a.rateLimitAuth(w, r) {
		return
	}
	var req struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		StoreName string `json:"store_name"`
		Phone     string `json:"phone"`
	}
	if !decode(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" || req.FirstName == "" || req.LastName == "" {
		writeError(w, http.StatusBadRequest, "email, password, first_name and last_name are required")
		return
	}
	if err := validatePasswordPolicy(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !isValidEmail(email) {
		writeError(w, http.StatusBadRequest, "укажите корректный email")
		return
	}

	a.store.mu.Lock()
	for _, u := range a.store.Users {
		if strings.EqualFold(u.Email, email) {
			a.store.mu.Unlock()
			writeError(w, http.StatusConflict, "email already registered")
			return
		}
	}
	now := time.Now().UTC()
	user := &User{
		ID:           newID(),
		Email:        email,
		PasswordHash: hashPassword(req.Password),
		Role:         "seller",
		FirstName:    strings.TrimSpace(req.FirstName),
		LastName:     strings.TrimSpace(req.LastName),
		Phone:        strings.TrimSpace(req.Phone),
		PendingEmail: email,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if isTestEmail(email) {
		user.IsTest = true
		user.EmailVerified = true
	}
	a.store.Users[user.ID] = user
	merchant := a.createSellerMerchantLocked(user, req.StoreName, email, req.Phone, now)
	var devCode string
	var sendErr error
	if !user.EmailVerified {
		devCode, sendErr = a.issueAuthCodeLocked(user.ID, email, "email_verify")
	}
	if err := a.store.saveLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.store.mu.Unlock()
	extras := map[string]any{}
	if exposeAuthCodeInAPI(devCode, sendErr) {
		extras["dev_code"] = devCode
	}
	a.writeAuthJSON(w, r, http.StatusCreated, user, merchant, extras)
}

func (a *App) authRegisterBuyer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !registrationEnabled() {
		writeError(w, http.StatusForbidden, "регистрация временно отключена")
		return
	}
	if !a.rateLimitAuth(w, r) {
		return
	}
	var req struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Phone     string `json:"phone"`
	}
	if !decode(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" || req.FirstName == "" || req.LastName == "" {
		writeError(w, http.StatusBadRequest, "email, password, first_name and last_name are required")
		return
	}
	if err := validatePasswordPolicy(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !isValidEmail(email) {
		writeError(w, http.StatusBadRequest, "укажите корректный email")
		return
	}
	phone := normalizePhone(req.Phone)
	a.store.mu.Lock()
	now := time.Now().UTC()
	var user *User

	if byEmail := a.store.findBuyerByEmailLocked(email); byEmail != nil {
		if !buyerClaimableOnRegister(byEmail) {
			a.store.mu.Unlock()
			writeError(w, http.StatusConflict, "email already registered")
			return
		}
		user = byEmail
	} else if phone != "" {
		for _, c := range a.store.Users {
			if c.Role == "buyer" && clientPhoneMatches(c, phone) {
				user = c
				break
			}
		}
	}

	if user != nil {
		if !buyerClaimableOnRegister(user) {
			a.store.mu.Unlock()
			writeError(w, http.StatusConflict, "аккаунт с этим телефоном или email уже зарегистрирован — войдите")
			return
		}
		a.store.claimBuyerOnRegisterLocked(user, email, req.Password, req.FirstName, req.LastName, phone)
	} else {
		user = &User{
			ID:            newID(),
			Email:         email,
			PasswordHash:  hashPassword(req.Password),
			Role:          "buyer",
			FirstName:     strings.TrimSpace(req.FirstName),
			LastName:      strings.TrimSpace(req.LastName),
			Phone:         phone,
			Phones:        normalizeClientPhones(nil, phone),
			EmailVerified: true,
			IsTest:        isTestEmail(email),
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		a.store.Users[user.ID] = user
	}
	if err := a.store.saveLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.store.mu.Unlock()
	a.writeAuthJSON(w, r, http.StatusCreated, user, nil, nil)
}

func (a *App) authLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "вход только через POST; не передавайте пароль в адресной строке")
		return
	}
	if strings.TrimSpace(r.URL.Query().Get("password")) != "" {
		writeError(w, http.StatusBadRequest, "пароль в URL не принимается — используйте форму входа")
		return
	}
	if !a.rateLimitAuth(w, r) {
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		MFACode  string `json:"mfa_code"`
	}
	if !decode(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	a.store.mu.RLock()
	var user *User
	for _, u := range a.store.Users {
		if strings.EqualFold(u.Email, email) {
			user = u
			break
		}
	}
	merchant := (*Merchant)(nil)
	if user != nil {
		merchant = a.store.merchantForUserLocked(user.ID)
	}
	a.store.mu.RUnlock()
	if user == nil || user.PasswordHash == "" || !checkPassword(user.PasswordHash, req.Password) {
		auditLog("login_fail", "warn", "invalid credentials", r, "", map[string]any{"email": email})
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if !a.verifyMFAIfRequired(w, r, user, req.MFACode) {
		return
	}
	auditLog("login_ok", "info", "password login", r, user.ID, map[string]any{"email": email})
	if upgraded := upgradePasswordHashIfLegacy(user.PasswordHash, req.Password); upgraded != user.PasswordHash {
		a.store.mu.Lock()
		if found := a.store.Users[user.ID]; found != nil {
			found.PasswordHash = upgraded
			user.PasswordHash = upgraded
		}
		if err := a.store.saveLocked(); err != nil {
			log.Printf("password upgrade persist failed: %v", err)
		}
		a.store.mu.Unlock()
	}
	a.writeAuthJSON(w, r, http.StatusOK, user, merchant, nil)
}

func (a *App) authEmail(w http.ResponseWriter, r *http.Request, action string) {
	user, err := a.requireUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	switch action {
	case "send-code":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if isDemoAccount(user) {
			writeError(w, http.StatusForbidden, "смена email недоступна для демо-аккаунта")
			return
		}
		var req struct {
			Email string `json:"email"`
		}
		if !decode(w, r, &req) {
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		pending := strings.ToLower(strings.TrimSpace(user.PendingEmail))
		if pending != "" && (email == "" || strings.EqualFold(email, pending)) {
			email = pending
		}
		if email == "" {
			writeError(w, http.StatusBadRequest, "укажите email")
			return
		}
		if user.Role == "seller" && !isGmailAddress(email) {
			writeError(w, http.StatusBadRequest, "для продавца можно использовать только Gmail (@gmail.com)")
			return
		}
		if !isValidEmail(email) {
			writeError(w, http.StatusBadRequest, "укажите корректный email")
			return
		}
		for _, u := range a.store.Users {
			if u.ID != user.ID && strings.EqualFold(u.Email, email) && u.EmailVerified {
				writeError(w, http.StatusConflict, "этот email уже используется")
				return
			}
		}
		user.PendingEmail = email
		user.UpdatedAt = time.Now().UTC()
		code, sendErr := a.issueAuthCodeLocked(user.ID, email, "email_verify")
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		resp := map[string]any{"message": "код отправлен на email", "email": email}
		if exposeAuthCodeInAPI(code, sendErr) {
			resp["dev_code"] = code
		}
		writeJSON(w, http.StatusOK, resp)
	case "verify":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req struct {
			Email string `json:"email"`
			Code  string `json:"code"`
		}
		if !decode(w, r, &req) {
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		code := strings.TrimSpace(req.Code)
		if email == "" || code == "" {
			writeError(w, http.StatusBadRequest, "email and code are required")
			return
		}
		a.store.mu.Lock()
		if !a.verifyAuthCodeLocked(user.ID, email, code, "email_verify") {
			a.store.mu.Unlock()
			writeError(w, http.StatusBadRequest, "неверный или просроченный код")
			return
		}
		for _, u := range a.store.Users {
			if u.ID != user.ID && strings.EqualFold(u.Email, email) {
				a.store.mu.Unlock()
				writeError(w, http.StatusConflict, "этот email уже используется")
				return
			}
		}
		user.Email = email
		user.PendingEmail = ""
		user.EmailVerified = true
		applyGoogleLinkAfterEmailVerifyLocked(user, email)
		user.UpdatedAt = time.Now().UTC()
		if merchant := a.store.merchantForUserLocked(user.ID); merchant != nil {
			merchant.Email = email
			merchant.UpdatedAt = user.UpdatedAt
		}
		if err := a.store.saveLocked(); err != nil {
			a.store.mu.Unlock()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		merchant := a.store.merchantForUserLocked(user.ID)
		a.store.mu.Unlock()
		a.writeAuthJSON(w, r, http.StatusOK, user, merchant, nil)
		return
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) authPassword(w http.ResponseWriter, r *http.Request, action string) {
	switch action {
	case "forgot":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !a.rateLimitSensitiveAuth(w, r) {
			return
		}
		var req struct {
			Email string `json:"email"`
		}
		if !decode(w, r, &req) {
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		if email == "" {
			writeError(w, http.StatusBadRequest, "email is required")
			return
		}
		a.store.mu.Lock()
		var user *User
		for _, u := range a.store.Users {
			if strings.EqualFold(u.Email, email) {
				user = u
				break
			}
		}
		var devCode string
		var sendErr error
		if user != nil && user.PasswordHash != "" && !isDemoAccount(user) {
			devCode, sendErr = a.issueAuthCodeLocked(user.ID, email, "password_reset")
		}
		_ = a.store.saveLocked()
		a.store.mu.Unlock()
		resp := map[string]any{"message": "если аккаунт существует, код отправлен на почту"}
		if exposeAuthCodeInAPI(devCode, sendErr) {
			resp["dev_code"] = devCode
		}
		writeJSON(w, http.StatusOK, resp)
	case "reset":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !a.rateLimitSensitiveAuth(w, r) {
			return
		}
		var req struct {
			Email       string `json:"email"`
			Code        string `json:"code"`
			NewPassword string `json:"new_password"`
		}
		if !decode(w, r, &req) {
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		code := strings.TrimSpace(req.Code)
		if email == "" || code == "" || req.NewPassword == "" {
			writeError(w, http.StatusBadRequest, "email, code and new_password are required")
			return
		}
		if err := validatePasswordPolicy(req.NewPassword); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		var user *User
		for _, u := range a.store.Users {
			if strings.EqualFold(u.Email, email) {
				user = u
				break
			}
		}
		if user == nil || !a.verifyAuthCodeLocked(user.ID, email, code, "password_reset") {
			writeError(w, http.StatusBadRequest, "неверный или просроченный код")
			return
		}
		user.PasswordHash = hashPassword(req.NewPassword)
		user.UpdatedAt = time.Now().UTC()
		a.revokeAllSessionsLocked(user.ID)
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, "не удалось сохранить пароль")
			return
		}
		auditLog("password_reset", "info", "password reset completed", r, user.ID, nil)
		writeJSON(w, http.StatusOK, map[string]any{"message": "пароль обновлён"})
	case "change":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		user, err := a.requireUser(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		if isDemoAccount(user) {
			writeError(w, http.StatusForbidden, "смена пароля недоступна для демо-аккаунта")
			return
		}
		var req struct {
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if !decode(w, r, &req) {
			return
		}
		if err := validatePasswordPolicy(req.NewPassword); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		found := a.store.Users[user.ID]
		if found == nil {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		if found.PasswordHash != "" && !checkPassword(found.PasswordHash, req.CurrentPassword) {
			writeError(w, http.StatusUnauthorized, "неверный текущий пароль")
			return
		}
		found.PasswordHash = hashPassword(req.NewPassword)
		found.UpdatedAt = time.Now().UTC()
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, "не удалось сохранить пароль")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"message": "пароль изменён"})
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) authOAuth(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	provider := parts[0]
	action := parts[1]
	switch provider {
	case "google", "vk":
		if len(parts) >= 3 && action == "link" && parts[2] == "start" {
			a.oauthLinkStart(w, r, provider)
			return
		}
		if action == "unlink" && r.Method == http.MethodPost {
			a.oauthUnlink(w, r, provider)
			return
		}
		switch action {
		case "start":
			a.oauthStart(w, r, provider)
		case "callback":
			a.oauthCallback(w, r, provider)
		default:
			writeError(w, http.StatusNotFound, "not found")
		}
	case "telegram":
		if action == "start-page" && r.Method == http.MethodGet {
			a.oauthTelegramStartPage(w, r)
			return
		}
		if action == "login" && r.Method == http.MethodPost {
			a.oauthTelegram(w, r)
			return
		}
		if action == "link" && r.Method == http.MethodPost {
			a.oauthTelegramLink(w, r)
			return
		}
		if action == "unlink" && r.Method == http.MethodPost {
			a.oauthUnlink(w, r, "telegram")
			return
		}
		writeError(w, http.StatusNotFound, "not found")
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) oauthStart(w http.ResponseWriter, r *http.Request, provider string) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	state := randomHex(16)
	if provider == "vk" && vkUsesIDProtocol(strings.TrimSpace(os.Getenv("VK_CLIENT_ID"))) {
		state = oauthStateToken()
	}
	entry := oauthState{
		Provider:     provider,
		ExpiresAt:    time.Now().Add(10 * time.Minute),
		MobileClient: strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("client")), "ios"),
	}

	switch provider {
	case "google":
		cfg := a.googleOAuthConfig()
		if cfg.ClientID == "" {
			writeError(w, http.StatusServiceUnavailable, "Google OAuth не настроен")
			return
		}
		_ = a.shared.oauthSet(state, entry, 10*time.Minute)
		http.Redirect(w, r, cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "select_account")), http.StatusFound)
	case "vk":
		authURL, err := vkOAuthAuthorizeURL(state, &entry)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		_ = a.shared.oauthSet(state, entry, 10*time.Minute)
		http.Redirect(w, r, authURL, http.StatusFound)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) oauthCallback(w http.ResponseWriter, r *http.Request, provider string) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	pending, pendingOK := a.peekOAuthState(state, provider)
	linkMode := pendingOK && pending.UserID != ""

	if errCode := strings.TrimSpace(r.URL.Query().Get("error")); errCode != "" {
		if pendingOK {
			a.shared.oauthDelete(state)
		}
		msg := oauthProviderErrorMessage(provider, errCode, r.URL.Query().Get("error_description"))
		log.Printf("oauth %s callback provider error: %s %s", provider, errCode, r.URL.Query().Get("error_description"))
		a.oauthCallbackRedirect(w, r, linkMode, provider, msg, pendingOK && pending.MobileClient)
		return
	}

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		if pendingOK {
			a.shared.oauthDelete(state)
		}
		log.Printf("oauth %s callback: empty code, state_ok=%v query=%s", provider, pendingOK, r.URL.RawQuery)
		a.oauthCallbackRedirect(w, r, linkMode, provider, oauthMissingCodeMessage(provider), pendingOK && pending.MobileClient)
		return
	}

	oauthStateEntry, ok := a.consumeOAuthState(state, provider)
	if !ok {
		a.oauthCallbackRedirect(w, r, linkMode, provider, "Сессия входа истекла. Начните вход заново.", pending.MobileClient)
		return
	}

	var profile oauthProfile
	var err error
	switch provider {
	case "google":
		profile, err = a.fetchGoogleProfile(r.Context(), code)
	case "vk":
		deviceID := strings.TrimSpace(r.URL.Query().Get("device_id"))
		if vkUsesIDProtocol(strings.TrimSpace(os.Getenv("VK_CLIENT_ID"))) && deviceID == "" {
			a.oauthCallbackRedirect(w, r, linkMode, provider, "VK не вернул device_id. Попробуйте вход снова.", oauthStateEntry.MobileClient)
			return
		}
		profile, err = a.fetchVKProfile(r.Context(), code, deviceID, state, oauthStateEntry)
	default:
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		log.Printf("oauth %s token exchange failed: %v", provider, err)
		a.oauthCallbackRedirect(w, r, linkMode, provider, "Не удалось проверить вход. Попробуйте снова или войдите по email.", oauthStateEntry.MobileClient)
		return
	}
	if oauthStateEntry.UserID != "" {
		user, err := a.linkOAuthToUser(oauthStateEntry.UserID, profile)
		if err != nil {
			a.oauthCallbackRedirect(w, r, true, provider, err.Error(), oauthStateEntry.MobileClient)
			return
		}
		_ = user
		if oauthStateEntry.MobileClient {
			http.Redirect(w, r, mobileOAuthRedirectURL(url.Values{"status": {"linked"}}), http.StatusFound)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("%s/?link=%s&status=success", appBaseURL(), provider), http.StatusFound)
		return
	}
	user, _, token, err := a.loginOrCreateOAuthUser(profile)
	if err != nil {
		a.oauthCallbackRedirect(w, r, false, provider, err.Error(), oauthStateEntry.MobileClient)
		return
	}
	auditLog("login_ok", "info", "oauth login", r, user.ID, map[string]any{"provider": provider})
	if oauthStateEntry.MobileClient {
		q := url.Values{}
		q.Set("token", token)
		http.Redirect(w, r, mobileOAuthRedirectURL(q), http.StatusFound)
		return
	}
	a.setSessionCookie(w, token)
	http.Redirect(w, r, appBaseURL()+"/?oauth=success", http.StatusFound)
}

func (a *App) oauthCallbackRedirect(w http.ResponseWriter, r *http.Request, linkMode bool, provider, message string, mobile bool) {
	if mobile {
		q := url.Values{"error": {message}}
		http.Redirect(w, r, mobileOAuthRedirectURL(q), http.StatusFound)
		return
	}
	if linkMode {
		http.Redirect(w, r, fmt.Sprintf("%s/?link=%s&status=error&message=%s", appBaseURL(), provider, url.QueryEscape(message)), http.StatusFound)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("%s/?oauth=error&message=%s", appBaseURL(), url.QueryEscape(message)), http.StatusFound)
}

func oauthMissingCodeMessage(provider string) string {
	switch provider {
	case "google":
		return "Google не выдал код входа. Откройте сайт в Chrome или Safari (не во встроенном браузере Telegram). " +
			"Если в Google Cloud приложение в режиме Testing — добавьте ваш Gmail в OAuth → Test users."
	case "vk":
		return "VK не выдал код входа. Попробуйте снова в обычном браузере."
	default:
		return "Провайдер не выдал код входа. Попробуйте снова."
	}
}

func oauthProviderErrorMessage(provider, errCode, errDesc string) string {
	errDesc = strings.TrimSpace(errDesc)
	switch errCode {
	case "access_denied":
		if provider == "google" {
			return "Вход через Google отменён или аккаунт не в списке тестировщиков. " +
				"В Google Cloud Console → OAuth consent screen добавьте email в Test users или опубликуйте приложение."
		}
		return "Вход отменён. Разрешите доступ приложению."
	case "redirect_uri_mismatch":
		return "Неверный redirect URI в кабинете провайдера. Для Google укажите: " +
			appBaseURL() + "/api/auth/oauth/google/callback"
	case "invalid_scope":
		return "Неверные scope в настройках OAuth-приложения."
	case "invalid_request":
		if provider == "vk" && strings.EqualFold(errDesc, "Security Error") {
			return "Ошибка VK: устаревший способ входа или неверный redirect URI. " +
				"В кабинете VK ID (id.vk.com) укажите redirect: " + vkOAuthRedirectURI() +
				". Если входите из Telegram — откройте сайт в Chrome/Safari."
		}
	}
	if errDesc != "" {
		return errDesc
	}
	return "Ошибка OAuth: " + errCode
}

func (a *App) peekOAuthState(state, provider string) (oauthState, bool) {
	if state == "" {
		return oauthState{}, false
	}
	entry, ok := a.shared.oauthGet(state)
	if !ok || entry.Provider != provider || time.Now().After(entry.ExpiresAt) {
		return oauthState{}, false
	}
	return entry, true
}

type oauthProfile struct {
	Provider      string
	ProviderID    string
	Email         string
	EmailVerified bool
	FirstName     string
	LastName      string
	Phone         string
}

func (a *App) loginOrCreateOAuthUser(profile oauthProfile) (*User, *Merchant, string, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	now := time.Now().UTC()
	var user *User
	for _, u := range a.store.Users {
		switch profile.Provider {
		case "google":
			if u.GoogleID == profile.ProviderID {
				user = u
			}
		case "vk":
			if u.VKID == profile.ProviderID {
				user = u
			}
		case "telegram":
			if u.TelegramID == profile.ProviderID {
				user = u
			}
		}
		if user != nil {
			break
		}
	}
	if user == nil && profile.Email != "" {
		for _, u := range a.store.Users {
			if strings.EqualFold(u.Email, profile.Email) {
				user = u
				break
			}
		}
	}
	if user == nil {
		if !oauthLoginEnabled() {
			return nil, nil, "", errors.New("регистрация через соцсети отключена")
		}
		user = &User{
			ID:        newID(),
			Role:      "seller",
			FirstName: profile.FirstName,
			LastName:  profile.LastName,
			Phone:     profile.Phone,
			CreatedAt: now,
			UpdatedAt: now,
		}
		a.store.Users[user.ID] = user
		a.createSellerMerchantLocked(user, "", profile.Email, profile.Phone, now)
	}
	switch profile.Provider {
	case "google":
		user.GoogleID = profile.ProviderID
		user.GoogleEmailLinked = false
	case "vk":
		user.VKID = profile.ProviderID
	case "telegram":
		user.TelegramID = profile.ProviderID
	}
	if profile.FirstName != "" {
		user.FirstName = profile.FirstName
	}
	if profile.LastName != "" {
		user.LastName = profile.LastName
	}
	if profile.Email != "" {
		if user.Email == "" || strings.HasSuffix(strings.ToLower(user.Email), "@pending.local") {
			user.Email = strings.ToLower(profile.Email)
		}
	}
	if profile.EmailVerified && isGmailAddress(profile.Email) {
		user.Email = strings.ToLower(profile.Email)
		user.EmailVerified = true
		user.PendingEmail = ""
	}
	user.UpdatedAt = now
	merchant := a.store.merchantForUserLocked(user.ID)
	if err := a.store.saveLocked(); err != nil {
		return nil, nil, "", err
	}
	if !userPlatformReady(user) && user.PendingEmail == "" && isGmailAddress(user.Email) {
		_, _ = a.issueAuthCodeLocked(user.ID, user.Email, "email_verify")
		_ = a.store.saveLocked()
	}
	return user, merchant, a.issueToken(user.ID, 24*time.Hour), nil
}

func (a *App) oauthTelegram(w http.ResponseWriter, r *http.Request) {
	req, ok := a.parseTelegramAuthRequest(w, r)
	if !ok {
		return
	}
	profile := oauthProfile{
		Provider:   "telegram",
		ProviderID: req["id"],
		FirstName:  req["first_name"],
		LastName:   req["last_name"],
	}
	user, merchant, _, err := a.loginOrCreateOAuthUser(profile)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	auditLog("login_ok", "info", "telegram login", r, user.ID, nil)
	a.writeAuthJSON(w, r, http.StatusOK, user, merchant, nil)
}

func (a *App) oauthTelegramStartPage(w http.ResponseWriter, r *http.Request) {
	bot := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_USERNAME"))
	if bot == "" {
		http.Error(w, "Telegram OAuth не настроен", http.StatusServiceUnavailable)
		return
	}
	base := strings.TrimRight(appBaseURL(), "/")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="ru"><head><meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>Вход через Telegram</title>
<style>body{font-family:-apple-system,sans-serif;padding:24px;text-align:center;background:#0b1220;color:#e8edf5}
.box{max-width:360px;margin:40px auto;padding:24px;border-radius:16px;background:#151d2e}
.err{color:#f87171;margin-top:16px;font-size:14px}</style></head><body>
<div class="box"><h2>Installment Go</h2><p>Войдите через Telegram</p>
<div id="tg"></div><p id="err" class="err"></p></div>
<script>
function onTelegramAuth(user){
  fetch('%s/api/auth/oauth/telegram/login',{
    method:'POST',headers:{'Content-Type':'application/json','X-App-Platform':'ios'},
    body:JSON.stringify(user)
  }).then(r=>r.json()).then(data=>{
    if(!data.token){document.getElementById('err').textContent=data.error||data.message||'Нет токена';return;}
    location.href='installmentgo://oauth/callback?token='+encodeURIComponent(data.token);
  }).catch(e=>{document.getElementById('err').textContent=e.message||'Ошибка входа';});
}
</script>
<script async src="https://telegram.org/js/telegram-widget.js?22"
  data-telegram-login="%s" data-size="large" data-onauth="onTelegramAuth(user)" data-request-access="write"></script>
</body></html>`, base, html.EscapeString(bot))
}

func verifyTelegramAuth(data map[string]string, botToken string) bool {
	hash := data["hash"]
	if hash == "" {
		return false
	}
	authDate, err := strconv.ParseInt(data["auth_date"], 10, 64)
	if err != nil || time.Now().Unix()-authDate > 86400 {
		return false
	}
	checkData := make(map[string]string, len(data))
	for k, v := range data {
		if k != "hash" {
			checkData[k] = v
		}
	}
	keys := make([]string, 0, len(checkData))
	for k := range checkData {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var check strings.Builder
	for i, k := range keys {
		if i > 0 {
			check.WriteByte('\n')
		}
		check.WriteString(k)
		check.WriteByte('=')
		check.WriteString(checkData[k])
	}
	secretKey := sha256.Sum256([]byte(botToken))
	mac := hmac.New(sha256.New, secretKey[:])
	mac.Write([]byte(check.String()))
	expected := hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(hash)) == 1
}

func (a *App) googleOAuthConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET")),
		RedirectURL:  appBaseURL() + "/api/auth/oauth/google/callback",
		Scopes:       []string{"openid", "email", "profile"},
		Endpoint:     google.Endpoint,
	}
}

func (a *App) fetchGoogleProfile(ctx context.Context, code string) (oauthProfile, error) {
	cfg := a.googleOAuthConfig()
	token, err := cfg.Exchange(ctx, code)
	if err != nil {
		return oauthProfile{}, err
	}
	client := cfg.Client(ctx, token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		return oauthProfile{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return oauthProfile{}, err
	}
	var info struct {
		ID            string `json:"id"`
		Email         string `json:"email"`
		VerifiedEmail bool   `json:"verified_email"`
		GivenName     string `json:"given_name"`
		FamilyName    string `json:"family_name"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return oauthProfile{}, err
	}
	return oauthProfile{
		Provider:      "google",
		ProviderID:    info.ID,
		Email:         strings.ToLower(strings.TrimSpace(info.Email)),
		EmailVerified: info.VerifiedEmail,
		FirstName:     info.GivenName,
		LastName:      info.FamilyName,
	}, nil
}

func (a *App) consumeOAuthState(state, provider string) (oauthState, bool) {
	entry, ok := a.peekOAuthState(state, provider)
	if !ok {
		return oauthState{}, false
	}
	a.shared.oauthDelete(state)
	return entry, true
}

func (a *App) requirePlatformReadyUser(w http.ResponseWriter, r *http.Request) (*User, bool) {
	user, err := a.requireUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return nil, false
	}
	if !userPlatformReady(user) {
		msg := "сначала подтвердите email"
		if isAdmin(user) {
			msg = "аккаунт недоступен"
		}
		writeError(w, http.StatusForbidden, msg)
		return nil, false
	}
	return user, true
}

func userLoginMethodsCount(user *User) int {
	if user == nil {
		return 0
	}
	count := 0
	if user.PasswordHash != "" {
		count++
	}
	if userHasGoogleLogin(user) {
		count++
	}
	if user.VKID != "" {
		count++
	}
	if user.TelegramID != "" {
		count++
	}
	return count
}

func (s *Store) findUserByOAuthLocked(provider, providerID string) *User {
	for _, user := range s.Users {
		switch provider {
		case "google":
			if user.GoogleID == providerID {
				return user
			}
		case "vk":
			if user.VKID == providerID {
				return user
			}
		case "telegram":
			if user.TelegramID == providerID {
				return user
			}
		}
	}
	return nil
}

func (a *App) setOAuthProviderLocked(user *User, profile oauthProfile) error {
	existing := a.store.findUserByOAuthLocked(profile.Provider, profile.ProviderID)
	if existing != nil && existing.ID != user.ID {
		return fmt.Errorf("этот аккаунт %s уже привязан к другому пользователю", strings.ToUpper(profile.Provider))
	}
	switch profile.Provider {
	case "google":
		user.GoogleID = profile.ProviderID
		user.GoogleEmailLinked = false
	case "vk":
		user.VKID = profile.ProviderID
	case "telegram":
		user.TelegramID = profile.ProviderID
	default:
		return fmt.Errorf("unknown provider")
	}
	user.UpdatedAt = time.Now().UTC()
	return nil
}

func (a *App) clearOAuthProviderLocked(user *User, provider string) error {
	switch provider {
	case "google":
		if !userHasGoogleLogin(user) {
			return fmt.Errorf("Google не привязан")
		}
	case "vk":
		if user.VKID == "" {
			return fmt.Errorf("VK не привязан")
		}
	case "telegram":
		if user.TelegramID == "" {
			return fmt.Errorf("Telegram не привязан")
		}
	default:
		return fmt.Errorf("unknown provider")
	}
	if !wouldHaveLoginMethodAfterUnlink(user, provider) {
		return fmt.Errorf("нельзя отвязать последний способ входа")
	}
	switch provider {
	case "google":
		user.GoogleID = ""
		user.GoogleEmailLinked = false
	case "vk":
		user.VKID = ""
	case "telegram":
		user.TelegramID = ""
	}
	user.UpdatedAt = time.Now().UTC()
	return nil
}

func wouldHaveLoginMethodAfterUnlink(user *User, provider string) bool {
	count := userLoginMethodsCount(user)
	switch provider {
	case "google":
		if userHasGoogleLogin(user) {
			count--
		}
	case "vk":
		if user.VKID != "" {
			count--
		}
	case "telegram":
		if user.TelegramID != "" {
			count--
		}
	}
	return count > 0
}

func (a *App) oauthLinkStart(w http.ResponseWriter, r *http.Request, provider string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	user, ok := a.requirePlatformReadyUser(w, r)
	if !ok {
		return
	}
	switch provider {
	case "google":
		cfg := a.googleOAuthConfig()
		if strings.TrimSpace(cfg.ClientID) == "" {
			writeError(w, http.StatusServiceUnavailable, "Google OAuth не настроен")
			return
		}
		state := randomHex(16)
		_ = a.shared.oauthSet(state, oauthState{Provider: provider, UserID: user.ID, ExpiresAt: time.Now().Add(10 * time.Minute)}, 10*time.Minute)
		writeJSON(w, http.StatusOK, map[string]string{"url": cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "select_account"))})
	case "vk":
		if strings.TrimSpace(os.Getenv("VK_CLIENT_ID")) == "" {
			writeError(w, http.StatusServiceUnavailable, "VK OAuth не настроен")
			return
		}
		state := oauthStateToken()
		if !vkUsesIDProtocol(strings.TrimSpace(os.Getenv("VK_CLIENT_ID"))) {
			state = randomHex(16)
		}
		entry := oauthState{Provider: provider, UserID: user.ID, ExpiresAt: time.Now().Add(10 * time.Minute)}
		authURL, err := vkOAuthAuthorizeURL(state, &entry)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_ = a.shared.oauthSet(state, entry, 10*time.Minute)
		writeJSON(w, http.StatusOK, map[string]string{"url": authURL})
	default:
		writeError(w, http.StatusBadRequest, "привязка доступна для Google, VK и Telegram")
	}
}

func (a *App) linkOAuthToUser(userID string, profile oauthProfile) (*User, error) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	user := a.store.Users[userID]
	if user == nil {
		return nil, fmt.Errorf("user not found")
	}
	if !userPlatformReady(user) {
		if isAdmin(user) {
			return nil, fmt.Errorf("аккаунт недоступен")
		}
		return nil, fmt.Errorf("сначала подтвердите email")
	}
	if err := a.setOAuthProviderLocked(user, profile); err != nil {
		return nil, err
	}
	if err := a.store.saveLocked(); err != nil {
		return nil, err
	}
	return user, nil
}

func (a *App) oauthUnlink(w http.ResponseWriter, r *http.Request, provider string) {
	user, ok := a.requirePlatformReadyUser(w, r)
	if !ok {
		return
	}
	a.store.mu.Lock()
	found := a.store.Users[user.ID]
	if found == nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err := a.clearOAuthProviderLocked(found, provider); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.store.saveLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	merchant := a.store.merchantForUserLocked(found.ID)
	a.store.mu.Unlock()
	a.writeAuthJSON(w, r, http.StatusOK, found, merchant, nil)
}

func (a *App) oauthTelegramLink(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requirePlatformReadyUser(w, r)
	if !ok {
		return
	}
	req, ok := a.parseTelegramAuthRequest(w, r)
	if !ok {
		return
	}
	profile := oauthProfile{
		Provider:   "telegram",
		ProviderID: req["id"],
		FirstName:  req["first_name"],
		LastName:   req["last_name"],
	}
	a.store.mu.Lock()
	found := a.store.Users[user.ID]
	if found == nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err := a.setOAuthProviderLocked(found, profile); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err := a.store.saveLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	merchant := a.store.merchantForUserLocked(found.ID)
	a.store.mu.Unlock()
	a.writeAuthJSON(w, r, http.StatusOK, found, merchant, nil)
}

func (a *App) parseTelegramAuthRequest(w http.ResponseWriter, r *http.Request) (map[string]string, bool) {
	var raw map[string]any
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return nil, false
	}
	req := make(map[string]string, len(raw))
	for key, value := range raw {
		req[key] = fmt.Sprint(value)
	}
	botToken := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if botToken == "" {
		writeError(w, http.StatusServiceUnavailable, "Telegram OAuth не настроен")
		return nil, false
	}
	if !verifyTelegramAuth(req, botToken) {
		writeError(w, http.StatusUnauthorized, "invalid telegram auth")
		return nil, false
	}
	return req, true
}

func (a *App) createSellerMerchantLocked(user *User, storeName, email, phone string, now time.Time) *Merchant {
	for _, merchant := range a.store.Merchants {
		if merchant.UserID == user.ID {
			return merchant
		}
	}
	storeName = strings.TrimSpace(storeName)
	if storeName == "" {
		storeName = strings.TrimSpace(user.FirstName + " " + user.LastName)
	}
	if storeName == "" {
		storeName = "Мой магазин"
	}
	merchant := &Merchant{
		ID:          newID(),
		UserID:      user.ID,
		Code:        "M-" + now.Format("20060102150405"),
		Name:        storeName,
		Email:       email,
		Phone:       strings.TrimSpace(phone),
		Description: "Магазин продавца",
		Active:      true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if user.IsTest {
		merchant.IsTest = true
	}
	a.store.Merchants[merchant.ID] = merchant
	return merchant
}

func (a *App) issueAuthCodeLocked(userID, email, purpose string) (string, error) {
	a.store.purgeExpiredAuthCodesLocked()
	plainCode := randomDigits(6)
	now := time.Now().UTC()
	entry := &AuthCode{
		ID:        newID(),
		UserID:    userID,
		Email:     strings.ToLower(strings.TrimSpace(email)),
		Code:      a.hashAuthCode(plainCode),
		Purpose:   purpose,
		ExpiresAt: now.Add(15 * time.Minute),
		CreatedAt: now,
	}
	a.store.AuthCodes[entry.ID] = entry
	subject := "Код подтверждения Installment Go"
	body := fmt.Sprintf("Ваш код: %s\nКод действует 15 минут.", plainCode)
	if purpose == "password_reset" {
		subject = "Сброс пароля Installment Go"
		body = fmt.Sprintf("Код для сброса пароля: %s\nКод действует 15 минут.", plainCode)
	}
	sendErr := a.sendEmail(email, subject, body)
	if sendErr != nil {
		log.Printf("send email failed: %v", sendErr)
	}
	return plainCode, sendErr
}

func (a *App) verifyAuthCodeLocked(userID, email, code, purpose string) bool {
	a.store.purgeExpiredAuthCodesLocked()
	email = strings.ToLower(strings.TrimSpace(email))
	code = strings.TrimSpace(code)
	for id, entry := range a.store.AuthCodes {
		if entry.UserID == userID && entry.Email == email && entry.Purpose == purpose && a.verifyAuthCodeHash(entry.Code, code) {
			delete(a.store.AuthCodes, id)
			return true
		}
	}
	return false
}

func (s *Store) purgeExpiredAuthCodesLocked() {
	if s.AuthCodes == nil {
		s.AuthCodes = map[string]*AuthCode{}
	}
	now := time.Now().UTC()
	for id, entry := range s.AuthCodes {
		if entry.ExpiresAt.Before(now) {
			delete(s.AuthCodes, id)
		}
	}
}

func randomDigits(length int) string {
	out := make([]byte, length)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			out[i] = '0'
			continue
		}
		out[i] = byte('0' + n.Int64())
	}
	return string(out)
}

func (a *App) sendEmail(to, subject, body string) error {
	if strings.TrimSpace(os.Getenv("SMTP_HOST")) == "" {
		if authDevMode() {
			log.Printf("DEV EMAIL to=%s subject=%s (SMTP not configured)", to, subject)
		}
		return fmt.Errorf("smtp not configured")
	}
	return sendSMTPEmail(to, subject, body)
}

func (a *App) authAccount(w http.ResponseWriter, r *http.Request, tail []string) {
	user, err := a.requireUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	if isAdmin(user) {
		writeError(w, http.StatusBadRequest, "администраторов удаляет другой администратор в разделе «Аккаунты»")
		return
	}
	if len(tail) == 0 && r.Method == http.MethodDelete {
		a.authAccountDelete(w, r, user)
		return
	}
	if len(tail) == 1 && tail[0] == "deactivate" && r.Method == http.MethodPost {
		a.authAccountDeactivate(w, r, user)
		return
	}
	if len(tail) == 1 && tail[0] == "activate" && r.Method == http.MethodPost {
		a.authAccountActivate(w, r, user)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func readAccountPasswordField(r *http.Request) string {
	defer r.Body.Close()
	var req struct {
		Password string `json:"password"`
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		return ""
	}
	return strings.TrimSpace(req.Password)
}

func (a *App) authAccountDeactivate(w http.ResponseWriter, r *http.Request, user *User) {
	if isDemoAccount(user) {
		writeError(w, http.StatusForbidden, "деактивация недоступна для демо-аккаунта")
		return
	}
	password := readAccountPasswordField(r)
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	found := a.store.Users[user.ID]
	if found == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if found.PasswordHash != "" {
		if password == "" || !checkPassword(found.PasswordHash, password) {
			writeError(w, http.StatusUnauthorized, "укажите текущий пароль")
			return
		}
	}
	if err := a.store.setUserDeactivatedLocked(found.ID, true); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.store.persistLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить данные")
		return
	}
	a.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deactivated"})
}

func (a *App) authAccountActivate(w http.ResponseWriter, r *http.Request, user *User) {
	readAccountPasswordField(r)
	a.store.mu.Lock()
	found := a.store.Users[user.ID]
	if found == nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err := a.store.setUserDeactivatedLocked(found.ID, false); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.store.persistLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "не удалось сохранить данные")
		return
	}
	merchant := a.store.merchantForUserLocked(found.ID)
	a.store.mu.Unlock()
	a.writeAuthJSON(w, r, http.StatusOK, found, merchant, nil)
}

func (a *App) authAccountDelete(w http.ResponseWriter, r *http.Request, user *User) {
	if isDemoAccount(user) {
		writeError(w, http.StatusForbidden, "удаление аккаунта недоступно для демо-аккаунта")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	found := a.store.Users[user.ID]
	if found == nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if found.PasswordHash != "" {
		if req.Password == "" || !checkPassword(found.PasswordHash, req.Password) {
			writeError(w, http.StatusUnauthorized, "укажите текущий пароль")
			return
		}
	}
	if err := a.store.deleteUserLocked(found.ID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.store.persistLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить данные")
		return
	}
	a.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}
