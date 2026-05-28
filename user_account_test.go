package main

import "testing"

func TestPlatformMemberUser(t *testing.T) {
	sellerCard := &User{Role: "buyer", Email: "client-abc@local", EmailVerified: false}
	if platformMemberUser(sellerCard) {
		t.Fatal("seller-created client card should not be platform member")
	}
	verifiedBuyer := &User{
		Role: "buyer", Email: "buyer@gmail.com", EmailVerified: true,
		PasswordHash: hashPassword("secret12"),
	}
	if !platformMemberUser(verifiedBuyer) {
		t.Fatal("self-registered verified buyer should be platform member")
	}
	unverified := &User{Role: "buyer", Email: "x@gmail.com", PasswordHash: hashPassword("secret12")}
	if platformMemberUser(unverified) {
		t.Fatal("unverified buyer should not be platform member")
	}
	if !platformMemberUser(&User{Role: "seller", Email: "s@shop.com"}) {
		t.Fatal("seller should be platform member")
	}
}

func TestAdminPlatformUser(t *testing.T) {
	if adminPlatformUser(&User{Role: "buyer", Email: "client-x@local"}) {
		t.Fatal("seller client card should not appear in admin platform list")
	}
	unverified := &User{Role: "buyer", Email: "new@gmail.com", EmailVerified: false, PasswordHash: "x"}
	if !adminPlatformUser(unverified) {
		t.Fatal("unverified buyer with real email should appear in admin list")
	}
	if !adminPlatformUser(&User{Role: "buyer", Email: "", PendingEmail: "wait@gmail.com", EmailVerified: false}) {
		t.Fatal("buyer with pending real email should appear")
	}
	if !adminPlatformUser(&User{Role: "seller", Email: "s@shop.com", EmailVerified: false}) {
		t.Fatal("seller with unverified email should appear")
	}
}

func TestAdminSetUserEmailLocked(t *testing.T) {
	store := &Store{
		Users: map[string]*User{
			"u1": {ID: "u1", Role: "seller", Email: "old@gmail.com"},
			"u2": {ID: "u2", Role: "seller", Email: "other@gmail.com"},
		},
		Merchants: map[string]*Merchant{
			"m1": {ID: "m1", UserID: "u1", Email: "old@gmail.com"},
		},
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.adminSetUserEmailLocked(store.Users["u1"], "new@gmail.com"); err != nil {
		t.Fatal(err)
	}
	u1 := store.Users["u1"]
	if u1.Email != "new@gmail.com" || !u1.EmailVerified || u1.PendingEmail != "" {
		t.Fatalf("unexpected user: %+v", u1)
	}
	if !u1.GoogleEmailLinked {
		t.Fatal("expected google_email_linked for gmail")
	}
	if store.Merchants["m1"].Email != "new@gmail.com" {
		t.Fatal("merchant email should sync")
	}
	if err := store.adminSetUserEmailLocked(store.Users["u1"], "other@gmail.com"); err == nil {
		t.Fatal("expected conflict with u2 email")
	}
}
