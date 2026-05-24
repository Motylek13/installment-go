package main

import (
	"testing"
	"time"
)

func TestScopeForSellerClientNewAlwaysPending(t *testing.T) {
	store := &Store{
		Users: map[string]*User{
			"s1": {ID: "s1", Role: "seller"},
			"c1": {ID: "c1", Role: "buyer", FirstName: "A", LastName: "B"},
		},
	}
	seller := store.Users["s1"]
	client := store.Users["c1"]
	if got := store.scopeForSellerClientLocked(client, seller, true, "private"); got != clientScopeGlobalPending {
		t.Fatalf("new client scope: got %q want global_pending", got)
	}
}

func TestFindClientByIdentitySkipsOtherSellerPrivate(t *testing.T) {
	store := &Store{
		Users: map[string]*User{
			"s1": {ID: "s1", Role: "seller"},
			"s2": {ID: "s2", Role: "seller"},
			"c1": {ID: "c1", Role: "buyer", Passport: "1234 567890", FirstName: "Ivan", LastName: "Ivanov"},
		},
		SellerClientLinks: map[string]*SellerClientLink{
			"l1": {ID: "l1", SellerID: "s2", ClientID: "c1", Scope: clientScopeGlobalPending},
		},
		GlobalClientVerifications: map[string]*GlobalClientVerification{
			"c1": {ClientID: "c1", Status: "pending", SubmittedAt: time.Now().UTC()},
		},
	}
	seller := store.Users["s1"]
	input := ClientInput{Passport: "1234567890", FirstName: "Ivan", LastName: "Ivanov"}
	if found := store.findClientByIdentityLocked(input, seller); found != nil {
		t.Fatal("seller s1 should not match s2 private pending client")
	}
}

func TestMergeClientRecords(t *testing.T) {
	store := &Store{
		Users: map[string]*User{
			"from": {ID: "from", Role: "buyer", FirstName: "New", Passport: "1111"},
			"to":   {ID: "to", Role: "buyer", FirstName: "Old", Passport: "2222"},
		},
		Contracts: map[string]*Contract{
			"x": {ID: "x", ClientID: "from", Number: "1"},
		},
		SellerClientLinks: map[string]*SellerClientLink{
			"l1": {ID: "l1", SellerID: "s1", ClientID: "from", Scope: clientScopeGlobalPending},
		},
		GlobalClientVerifications: map[string]*GlobalClientVerification{
			"from": {ClientID: "from", Status: "pending"},
		},
	}
	if err := store.mergeClientRecordsLocked("from", "to", "application"); err != nil {
		t.Fatal(err)
	}
	if store.Users["from"] != nil {
		t.Fatal("from should be deleted")
	}
	if store.Contracts["x"].ClientID != "to" {
		t.Fatalf("contract client_id = %s", store.Contracts["x"].ClientID)
	}
	if store.Users["to"].Passport != "1111" {
		t.Fatalf("passport = %q", store.Users["to"].Passport)
	}
}

func TestBuyerRegisterClaimsClientByEmail(t *testing.T) {
	store := &Store{
		Users: map[string]*User{
			"c1": {
				ID:        "c1",
				Role:      "buyer",
				Email:     "client-abc@local",
				FirstName: "Ivan",
				LastName:  "Petrov",
				Phone:     "+79991112233",
			},
		},
		Contracts: map[string]*Contract{
			"ct1": {ID: "ct1", ClientID: "c1", Number: "R-1"},
		},
	}
	store.claimBuyerOnRegisterLocked(store.Users["c1"], "ivan@example.com", "password123", "Ivan", "Petrov", "+79991112233")
	if store.Users["c1"].Email != "ivan@example.com" {
		t.Fatalf("email %q", store.Users["c1"].Email)
	}
	if store.Users["c1"].PasswordHash == "" {
		t.Fatal("password hash required after claim")
	}
	if !checkPassword(store.Users["c1"].PasswordHash, "password123") {
		t.Fatal("password verify failed")
	}
	if store.Contracts["ct1"].ClientID != "c1" {
		t.Fatal("contracts must stay on same client id")
	}
	if !buyerClaimableOnRegister(&User{Role: "buyer", Email: "client-x@local"}) {
		t.Fatal("placeholder should be claimable")
	}
	if buyerClaimableOnRegister(&User{Role: "buyer", Email: "real@mail.com", PasswordHash: hashPassword("x")}) {
		t.Fatal("registered buyer should not be claimable")
	}
}
