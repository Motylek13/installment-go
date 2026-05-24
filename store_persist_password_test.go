package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreJSONPreservesPasswordHash(t *testing.T) {
	hash := hashPassword("user-secret-pass")
	store := &Store{
		Users: map[string]*User{
			"u1": {
				ID:             "u1",
				Email:          "seller@test.local",
				PasswordHash:   hash,
				SessionVersion: 3,
				Role:           "seller",
			},
		},
	}
	raw, err := json.Marshal(store)
	if err != nil {
		t.Fatal(err)
	}
	if !jsonContainsField(raw, "password_hash") {
		t.Fatalf("marshaled store must include password_hash, got: %s", string(raw))
	}
	var loaded Store
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	u := loaded.Users["u1"]
	if u == nil {
		t.Fatal("user missing after unmarshal")
	}
	if u.PasswordHash == "" {
		t.Fatal("password_hash must survive json round-trip")
	}
	if !checkPassword(u.PasswordHash, "user-secret-pass") {
		t.Fatal("restored hash must verify original password")
	}
	if u.SessionVersion != 3 {
		t.Fatalf("session_version %d want 3", u.SessionVersion)
	}
}

func TestPublicUserStripsSecrets(t *testing.T) {
	u := &User{
		ID:             "u1",
		Email:          "a@b.ru",
		PasswordHash:   hashPassword("x"),
		MFASecret:      "SECRET",
		SessionVersion: 2,
		Role:           "seller",
	}
	pub := publicUser(u)
	if pub.PasswordHash != "" || pub.MFASecret != "" || pub.SessionVersion != 0 {
		t.Fatal("publicUser must strip password, mfa secret and session version")
	}
}

func jsonContainsField(raw []byte, key string) bool {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}
	users, _ := m["users"].(map[string]any)
	if users == nil {
		return false
	}
	for _, v := range users {
		row, _ := v.(map[string]any)
		if row == nil {
			continue
		}
		if _, ok := row[key]; ok {
			return true
		}
	}
	return false
}

func TestPersistStoreAsyncDoesNotDropPasswordHash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")
	hash := hashPassword("persist-me")
	store := &Store{
		path: path,
		Users: map[string]*User{
			"u1": {
				ID:           "u1",
				Email:        "seller@test.local",
				PasswordHash: hash,
				Role:         "seller",
			},
		},
	}
	app := &App{store: store}

	store.mu.Lock()
	store.Users["u1"].PasswordHash = hashPassword("updated-secret")
	store.mu.Unlock()

	app.persistStoreAsync()
	app.waitPersistAsync()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Store
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	u := loaded.Users["u1"]
	if u == nil || u.PasswordHash == "" {
		t.Fatal("async persist must write password_hash")
	}
	if !checkPassword(u.PasswordHash, "updated-secret") {
		t.Fatal("async persist must save latest password hash")
	}
}
