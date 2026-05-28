package main

import (
	"strings"
	"testing"
)

func TestVkUsesIDProtocol(t *testing.T) {
	if vkUsesIDProtocol("12345678") {
		t.Fatal("numeric id should be legacy")
	}
	if !vkUsesIDProtocol("M4zjcCleUOXq9hzCVP8m") {
		t.Fatal("alphanumeric id should be VK ID")
	}
}

func TestOAuthPKCEChallengeRFC7636(t *testing.T) {
	const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	const want = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got := oauthPKCEChallenge(verifier); got != want {
		t.Fatalf("challenge = %q, want %q", got, want)
	}
}

func TestVkOAuthAuthorizeURLUsesIDHost(t *testing.T) {
	t.Setenv("VK_CLIENT_ID", "M4zjcCleUOXq9hzCVP8m")
	t.Setenv("APP_BASE_URL", "https://www.nomadus.ru")
	entry := oauthState{Provider: "vk"}
	u, err := vkOAuthAuthorizeURL("abcd1234abcd1234abcd1234abcd1234", &entry)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u, "id.vk.ru/authorize") {
		t.Fatalf("expected VK ID host, got %s", u)
	}
	if entry.CodeVerifier == "" {
		t.Fatal("expected code_verifier to be set")
	}
	if !strings.Contains(u, "code_challenge=") {
		t.Fatal("expected PKCE challenge in URL")
	}
}
