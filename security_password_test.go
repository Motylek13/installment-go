package main

import "testing"

func TestArgon2PasswordHashAndVerify(t *testing.T) {
	password := "Str0ngPass!99"
	encoded := hashPassword(password)
	if !stringsHasPrefix(encoded, argon2Prefix) {
		t.Fatalf("expected argon2id hash, got %q", encoded)
	}
	if !checkPassword(encoded, password) {
		t.Fatal("argon2 password should verify")
	}
	if checkPassword(encoded, "wrong") {
		t.Fatal("wrong password must not verify")
	}
}

func TestUpgradeLegacyBcrypt(t *testing.T) {
	legacy := hashPasswordBcryptFallback("legacy6")
	if !checkPassword(legacy, "legacy6") {
		t.Fatal("bcrypt legacy should verify")
	}
	upgraded := upgradePasswordHashIfLegacy(legacy, "legacy6")
	if !stringsHasPrefix(upgraded, argon2Prefix) {
		t.Fatalf("expected upgrade to argon2, got %q", upgraded)
	}
}

func stringsHasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}
