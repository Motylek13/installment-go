package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRedirectWithoutSensitiveQuery(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?email=a%40b.ru&password=secret", nil)
	rec := httptest.NewRecorder()
	if !redirectWithoutSensitiveQuery(rec, req) {
		t.Fatal("expected redirect")
	}
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d want 303", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if loc == "" || loc == "/?email=a%40b.ru&password=secret" {
		t.Fatalf("unexpected location %q", loc)
	}
}
