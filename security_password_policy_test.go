package main

import (
	"os"
	"testing"
)

func withProductionEnv(t *testing.T, fn func()) {
	t.Helper()
	prev := os.Getenv("APP_ENV")
	if err := os.Setenv("APP_ENV", "production"); err != nil {
		t.Fatalf("setenv: %v", err)
	}
	defer os.Setenv("APP_ENV", prev)
	fn()
}

func TestValidatePasswordPolicyDev(t *testing.T) {
	// В dev: только минимальная длина.
	if err := validatePasswordPolicy("abc123"); err != nil {
		t.Fatalf("6-char dev password should pass: %v", err)
	}
	if err := validatePasswordPolicy("short"); err == nil {
		t.Fatal("5-char password should fail in dev")
	}
}

func TestValidatePasswordPolicyMaxLen(t *testing.T) {
	long := make([]byte, maxPasswordLen+1)
	for i := range long {
		long[i] = 'a'
	}
	if err := validatePasswordPolicy(string(long)); err == nil {
		t.Fatal("over-long password must be rejected (DoS guard)")
	}
}

func TestValidatePasswordPolicyProd(t *testing.T) {
	withProductionEnv(t, func() {
		cases := []struct {
			pw   string
			pass bool
			name string
		}{
			{"Str0ngPass!9", true, "strong"},
			{"MyP12345xyz", true, "complex-long"},
			{"short1A", false, "too short for prod (10)"},
			{"alllowercase1", false, "no uppercase"},
			{"ALLUPPERCASE1", false, "no lowercase"},
			{"NoDigitsHere", false, "no digit"},
			{"Password123", false, "common weak (blocklist)"},
			{"Aaaaaaaaaa1", false, "low entropy (<3 unique-ish)"},
			{"Abcdefghij1", true, "not fully sequential (has digit+upper)"},
		}
		for _, c := range cases {
			err := validatePasswordPolicy(c.pw)
			if c.pass && err != nil {
				t.Errorf("%s: expected pass, got %v", c.name, err)
			}
			if !c.pass && err == nil {
				t.Errorf("%s: expected reject, got nil", c.name)
			}
		}
	})
}

func TestIsSequentialRun(t *testing.T) {
	if !isSequentialRun("abcdef") {
		t.Error("ascending run should be detected")
	}
	if !isSequentialRun("fedcba") {
		t.Error("descending run should be detected")
	}
	if isSequentialRun("ab12xy") {
		t.Error("non-sequential should not be flagged")
	}
}
