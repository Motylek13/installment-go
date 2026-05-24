package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("INSTALLMENT_SECRET", "test-secret-32-characters-minimum-length")
	dir := t.TempDir()
	path := filepath.Join(dir, "store.json")
	store, err := loadStore(path)
	if err != nil {
		t.Fatalf("loadStore: %v", err)
	}
	ensureStoreMaps(store)
	return &App{
		store:  store,
		events: newEventHub(64),
		secret: []byte("test-secret-32-characters-minimum-length"),
		shared: newMemorySharedKV(),
	}
}

func seedSeller(t *testing.T, app *App, email string) (*User, *Merchant, string) {
	t.Helper()
	if email == "" {
		email = "seller@test.local"
	}
	now := time.Now().UTC()
	app.store.mu.Lock()
	defer app.store.mu.Unlock()
	user := &User{
		ID:            newID(),
		Email:         email,
		PasswordHash:  hashPassword("password123"),
		Role:          "seller",
		FirstName:     "Test",
		LastName:      "Seller",
		EmailVerified: true,
		IsTest:        true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	app.store.Users[user.ID] = user
	merchant := app.createSellerMerchantLocked(user, "Test Store", email, "", now)
	if err := app.store.saveLocked(); err != nil {
		t.Fatalf("save: %v", err)
	}
	token := app.issueAccessToken(user.ID, "", legacyTokenTTL)
	return user, merchant, token
}

func apiRequest(t *testing.T, app *App, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	handler := app.securityMiddleware(http.HandlerFunc(app.route))
	csrfToken := ""
	if method != http.MethodGet && method != http.MethodHead && strings.HasPrefix(path, "/api/") {
		csrfReq := httptest.NewRequest(http.MethodGet, "/api/auth/csrf", nil)
		if token != "" {
			csrfReq.Header.Set("Authorization", "Bearer "+token)
		}
		csrfRec := httptest.NewRecorder()
		handler.ServeHTTP(csrfRec, csrfReq)
		if csrfRec.Code == http.StatusOK {
			var csrfResp map[string]string
			_ = json.NewDecoder(csrfRec.Body).Decode(&csrfResp)
			csrfToken = csrfResp["csrf_token"]
		}
		for _, c := range csrfRec.Result().Cookies() {
			if c.Name == csrfCookieName {
				csrfToken = c.Value
			}
		}
	}
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if csrfToken != "" {
		req.Header.Set("X-CSRF-Token", csrfToken)
		req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrfToken})
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeJSONBody(t *testing.T, rec *httptest.ResponseRecorder, dest any) {
	t.Helper()
	if err := json.NewDecoder(rec.Body).Decode(dest); err != nil {
		t.Fatalf("decode body: %v", err)
	}
}
