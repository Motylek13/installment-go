package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIdempotencyReplay(t *testing.T) {
	store := &Store{
		Users:              map[string]*User{"u1": {ID: "u1", Email: "a@b.com", Role: "seller", EmailVerified: true}},
		IdempotencyRecords: map[string]*IdempotencyRecord{},
	}
	app := &App{store: store}
	user := store.Users["u1"]

	req := httptest.NewRequest(http.MethodPost, "/api/contracts", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Idempotency-Key", "test-key-1")
	w := httptest.NewRecorder()

	called := 0
	app.withIdempotency(w, req, user, func(w http.ResponseWriter) {
		called++
		writeJSON(w, http.StatusCreated, map[string]string{"ok": "1"})
	})
	if called != 1 {
		t.Fatalf("expected handler once, got %d", called)
	}
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d", w.Code)
	}

	w2 := httptest.NewRecorder()
	called = 0
	app.withIdempotency(w2, req, user, func(w http.ResponseWriter) {
		called++
		writeJSON(w, http.StatusCreated, map[string]string{"ok": "2"})
	})
	if called != 0 {
		t.Fatalf("expected replay without handler, got %d calls", called)
	}
	if w2.Header().Get("X-Idempotency-Replayed") != "true" {
		t.Fatalf("expected replay header")
	}
	if !bytes.Contains(w2.Body.Bytes(), []byte(`"ok":"1"`)) {
		t.Fatalf("body %s", w2.Body.String())
	}
}
