package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleAuthMFARoutes(t *testing.T) {
	app := &App{store: &Store{Users: map[string]*User{}}}
	parts := []string{"api", "auth", "mfa", "setup"}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/mfa/setup", nil)
	rec := httptest.NewRecorder()
	app.handleAuthMFA(rec, req, parts)
	if rec.Code == http.StatusNotFound {
		t.Fatalf("expected mfa setup route, got 404")
	}
}
