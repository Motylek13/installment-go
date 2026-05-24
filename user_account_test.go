package main

import (
	"testing"
	"time"
)

func TestUserDeactivateAndDelete(t *testing.T) {
	store := &Store{
		Users: map[string]*User{
			"s1": {ID: "s1", Email: "s@test.ru", Role: "seller", CreatedAt: time.Now().UTC()},
			"a1": {ID: "a1", Email: "a@test.ru", Role: "admin", CreatedAt: time.Now().UTC()},
		},
		Merchants: map[string]*Merchant{
			"m1": {ID: "m1", UserID: "s1", Name: "Shop", Active: true, CreatedAt: time.Now().UTC()},
		},
		Contracts: map[string]*Contract{},
		Investors: map[string]*Investor{},
		Products:  map[string]*Product{},
	}

	if err := store.setUserDeactivatedLocked("s1", true); err != nil {
		t.Fatalf("deactivate seller: %v", err)
	}
	if !store.Users["s1"].Deactivated {
		t.Fatal("seller should be deactivated")
	}
	if store.Merchants["m1"].Active {
		t.Fatal("merchant should be inactive")
	}

	if err := store.setUserDeactivatedLocked("s1", false); err != nil {
		t.Fatalf("reactivate seller: %v", err)
	}
	if store.Users["s1"].Deactivated {
		t.Fatal("seller should be active again")
	}

	if err := store.deleteUserLocked("a1"); err == nil {
		t.Fatal("expected error deleting sole admin")
	}

	if err := store.deleteUserLocked("s1"); err != nil {
		t.Fatalf("delete empty seller: %v", err)
	}
	if store.Users["s1"] != nil {
		t.Fatal("seller user should be removed")
	}
	if store.Merchants["m1"] != nil {
		t.Fatal("merchant should be removed")
	}
}

func TestUserDeleteBlockedByContract(t *testing.T) {
	store := &Store{
		Users: map[string]*User{
			"s1": {ID: "s1", Role: "seller"},
			"a1": {ID: "a1", Role: "admin"},
			"a2": {ID: "a2", Role: "admin"},
		},
		Merchants: map[string]*Merchant{
			"m1": {ID: "m1", UserID: "s1", Active: true},
		},
		Contracts: map[string]*Contract{
			"c1": {ID: "c1", Number: "R-1", MerchantID: "m1"},
		},
		Investors: map[string]*Investor{},
		Products:  map[string]*Product{},
	}
	if reason := store.userDeleteBlockReasonLocked("s1"); reason == "" {
		t.Fatal("expected block reason for seller with contract")
	}
	if err := store.deleteUserLocked("s1"); err == nil {
		t.Fatal("expected delete error")
	}
}
