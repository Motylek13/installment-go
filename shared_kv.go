package main

import (
	"encoding/json"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

type sharedKV interface {
	allow(key string, limit int, window time.Duration) bool
	oauthSet(state string, entry oauthState, ttl time.Duration) error
	oauthGet(state string) (oauthState, bool)
	oauthDelete(state string)
}

type memorySharedKV struct {
	rate    *rateLimiter
	oauthMu sync.Mutex
	oauth   map[string]oauthState
}

func newMemorySharedKV() *memorySharedKV {
	return &memorySharedKV{
		rate:  newRateLimiter(),
		oauth: map[string]oauthState{},
	}
}

func (m *memorySharedKV) allow(key string, limit int, window time.Duration) bool {
	return m.rate.allow(key, limit, window)
}

func (m *memorySharedKV) oauthSet(state string, entry oauthState, _ time.Duration) error {
	m.oauthMu.Lock()
	defer m.oauthMu.Unlock()
	m.oauth[state] = entry
	return nil
}

func (m *memorySharedKV) oauthGet(state string) (oauthState, bool) {
	m.oauthMu.Lock()
	defer m.oauthMu.Unlock()
	entry, ok := m.oauth[state]
	if !ok {
		return oauthState{}, false
	}
	if time.Now().After(entry.ExpiresAt) {
		delete(m.oauth, state)
		return oauthState{}, false
	}
	return entry, true
}

func (m *memorySharedKV) oauthDelete(state string) {
	m.oauthMu.Lock()
	defer m.oauthMu.Unlock()
	delete(m.oauth, state)
}

func initSharedKV() sharedKV {
	if url := strings.TrimSpace(os.Getenv("REDIS_URL")); url != "" {
		kv, err := newRedisSharedKV(url)
		if err != nil {
			log.Printf("redis unavailable, using memory shared state: %v", err)
			return newMemorySharedKV()
		}
		log.Printf("shared state: redis")
		return kv
	}
	return newMemorySharedKV()
}

func marshalOAuthState(entry oauthState) ([]byte, error) {
	return json.Marshal(entry)
}

func unmarshalOAuthState(raw []byte) (oauthState, error) {
	var entry oauthState
	err := json.Unmarshal(raw, &entry)
	return entry, err
}
