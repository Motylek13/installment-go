package main

import (
	"bytes"
	"net/http"
	"strings"
	"time"
)

const idempotencyTTL = 24 * time.Hour

// maxIdempotencyKeyLen caps Idempotency-Key header length to prevent
// unbounded memory growth in the persistent store.
const maxIdempotencyKeyLen = 256

// IdempotencyRecord caches a prior JSON API response for safe mobile retries.
type IdempotencyRecord struct {
	UserID     string    `json:"user_id"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	StatusCode int       `json:"status_code"`
	Body       []byte    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

type idempotencyCapture struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
	header http.Header
}

func (c *idempotencyCapture) Header() http.Header {
	if c.header == nil {
		c.header = make(http.Header)
	}
	return c.header
}

func (c *idempotencyCapture) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(b)
}

func (c *idempotencyCapture) WriteHeader(statusCode int) {
	c.status = statusCode
}

func (a *App) idempotencyCompositeKey(user *User, r *http.Request) string {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || user == nil {
		return ""
	}
	if len(key) > maxIdempotencyKeyLen {
		// Ignore oversized keys to prevent unbounded store growth.
		return ""
	}
	return user.ID + ":" + key
}

func (a *App) replayIdempotency(w http.ResponseWriter, composite string) bool {
	if composite == "" {
		return false
	}
	a.store.mu.RLock()
	rec := a.store.IdempotencyRecords[composite]
	a.store.mu.RUnlock()
	if rec == nil || time.Since(rec.CreatedAt) > idempotencyTTL {
		return false
	}
	for k, vals := range rec.headerSnapshot() {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("X-Idempotency-Replayed", "true")
	w.WriteHeader(rec.StatusCode)
	_, _ = w.Write(rec.Body)
	return true
}

func (rec *IdempotencyRecord) headerSnapshot() http.Header {
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	return h
}

func (a *App) saveIdempotency(user *User, r *http.Request, composite string, status int, body []byte) {
	if composite == "" {
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	if a.store.IdempotencyRecords == nil {
		a.store.IdempotencyRecords = map[string]*IdempotencyRecord{}
	}
	a.store.IdempotencyRecords[composite] = &IdempotencyRecord{
		UserID:     user.ID,
		Method:     r.Method,
		Path:       r.URL.Path,
		StatusCode: status,
		Body:       append([]byte(nil), body...),
		CreatedAt:  time.Now().UTC(),
	}
	_ = a.store.persistLocked()
}

// withIdempotency runs handler and caches JSON responses for POST/PATCH when Idempotency-Key is set.
func (a *App) withIdempotency(w http.ResponseWriter, r *http.Request, user *User, handler func(http.ResponseWriter)) {
	composite := a.idempotencyCompositeKey(user, r)
	if a.replayIdempotency(w, composite) {
		return
	}
	cap := &idempotencyCapture{ResponseWriter: w}
	handler(cap)
	if composite == "" {
		for k, vals := range cap.header {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		if cap.status == 0 {
			cap.status = http.StatusOK
		}
		w.WriteHeader(cap.status)
		_, _ = w.Write(cap.body.Bytes())
		return
	}
	a.saveIdempotency(user, r, composite, cap.status, cap.body.Bytes())
	for k, vals := range cap.header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	if cap.status == 0 {
		cap.status = http.StatusOK
	}
	w.WriteHeader(cap.status)
	_, _ = w.Write(cap.body.Bytes())
}
