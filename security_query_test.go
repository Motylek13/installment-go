package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestRedirectWithoutSensitiveQueryOAuthCallback(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/auth/oauth/google/callback?code=abc&state=xyz", nil)
	rec := httptest.NewRecorder()
	if redirectWithoutSensitiveQuery(rec, req) {
		t.Fatal("oauth callback must keep authorization code in query")
	}
}

func TestRedirectWithoutSensitiveQueryVKAliasCallback(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/vk-oauth-callback?code=abc&device_id=1&state=xyz", nil)
	rec := httptest.NewRecorder()
	if redirectWithoutSensitiveQuery(rec, req) {
		t.Fatal("vk alias callback must keep authorization code in query")
	}
}

// TestPublicClientStripsOAuthFields is a regression guard verifying that
// publicClient() strips all cross-user-sensitive fields beyond what publicUser
// already removes. Seller-facing client endpoints use publicClient so that
// Google/VK/Telegram provider IDs and pending email changes are never
// exposed to third parties.
func TestPublicClientStripsOAuthFields(t *testing.T) {
	u := &User{
		ID:             "u1",
		Email:          "test@example.com",
		PasswordHash:   "bcrypt-hash-value",
		MFASecret:      "totp-secret-base32",
		SessionVersion: 7,
		GoogleID:       "google-subject-id",
		VKID:           "vk-uid-123",
		TelegramID:     "tg-12345",
		PendingEmail:   "new@example.com",
		GoogleEmailLinked: true,
	}

	pub := publicUser(u)
	if pub.PasswordHash != "" {
		t.Error("publicUser: PasswordHash must be empty")
	}
	if pub.MFASecret != "" {
		t.Error("publicUser: MFASecret must be empty")
	}
	if pub.SessionVersion != 0 {
		t.Error("publicUser: SessionVersion must be zero")
	}
	// publicUser preserves owner-visible fields
	if pub.PendingEmail == "" {
		t.Error("publicUser: PendingEmail should be kept for self-view")
	}
	if pub.GoogleID == "" {
		t.Error("publicUser: GoogleID should be kept for self-view")
	}

	cli := publicClient(u)
	if cli.PasswordHash != "" {
		t.Error("publicClient: PasswordHash must be empty")
	}
	if cli.MFASecret != "" {
		t.Error("publicClient: MFASecret must be empty")
	}
	if cli.SessionVersion != 0 {
		t.Error("publicClient: SessionVersion must be zero")
	}
	if cli.GoogleID != "" {
		t.Error("publicClient: GoogleID must be stripped for cross-user view")
	}
	if cli.VKID != "" {
		t.Error("publicClient: VKID must be stripped for cross-user view")
	}
	if cli.TelegramID != "" {
		t.Error("publicClient: TelegramID must be stripped for cross-user view")
	}
	if cli.PendingEmail != "" {
		t.Error("publicClient: PendingEmail must be stripped for cross-user view")
	}
	if cli.GoogleEmailLinked {
		t.Error("publicClient: GoogleEmailLinked must be stripped for cross-user view")
	}

	// Serialization guard: marshal the sanitized structs and verify the
	// sensitive keys are absent from the JSON output.
	for name, obj := range map[string]any{"publicUser": pub, "publicClient": cli} {
		data, _ := json.Marshal(obj)
		s := string(data)
		for _, forbidden := range []string{"password_hash", "mfa_secret"} {
			if strings.Contains(s, forbidden) {
				t.Errorf("%s JSON contains forbidden key %q: %s", name, forbidden, s)
			}
		}
	}
	// Raw User guard: ensure that a raw *User DOES contain sensitive fields
	// in its JSON (so the persistence layer can save them), but we flag it
	// here as documentation — this is why we must always use publicUser/publicClient.
	rawJSON, _ := json.Marshal(u)
	rawStr := string(rawJSON)
	if !strings.Contains(rawStr, "password_hash") {
		t.Error("raw User JSON should contain password_hash (needed for persistence); if this fails the struct tag changed — re-check publicUser stripping")
	}
}
