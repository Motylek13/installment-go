package main

import "testing"

func TestRoleHasPermission(t *testing.T) {
	if !roleHasPermission(MerchantRoleViewer, PermView) {
		t.Fatal("viewer should view")
	}
	if roleHasPermission(MerchantRoleViewer, PermPayment) {
		t.Fatal("viewer should not pay")
	}
	if !roleHasPermission(MerchantRoleCashier, PermPayment) {
		t.Fatal("cashier should pay")
	}
	if roleHasPermission(MerchantRoleCashier, PermContractWrite) {
		t.Fatal("cashier should not write contracts")
	}
	if !roleHasPermission(MerchantRoleFull, PermContractWrite) {
		t.Fatal("full should write contracts")
	}
	if roleHasPermission(MerchantRoleFull, PermTeam) {
		t.Fatal("full should not manage team")
	}
}

func TestNormalizeMerchantMemberRoleMigratesLegacy(t *testing.T) {
	if normalizeMerchantMemberRole("manager") != MerchantRoleFull {
		t.Fatalf("manager -> %s", normalizeMerchantMemberRole("manager"))
	}
	if normalizeMerchantMemberRole("accountant") != MerchantRoleCashier {
		t.Fatalf("accountant -> %s", normalizeMerchantMemberRole("accountant"))
	}
}

func TestMerchantMemberAccessByEmail(t *testing.T) {
	s := &Store{
		Users: map[string]*User{
			"u2": {ID: "u2", Email: "cashier@test.local", Role: "seller"},
		},
		Merchants: map[string]*Merchant{
			"m1": {ID: "m1", UserID: "u1", Active: true},
		},
		MerchantMembers: map[string]*MerchantMember{
			"mem1": {ID: "mem1", MerchantID: "m1", Email: "cashier@test.local", Role: MerchantRoleCashier},
		},
	}
	user := s.Users["u2"]
	if s.merchantRoleForUserLocked(user, "m1") != MerchantRoleCashier {
		t.Fatalf("role %q", s.merchantRoleForUserLocked(user, "m1"))
	}
	if !s.userCanMerchantPermLocked(user, "m1", PermPayment) {
		t.Fatal("cashier should record payments")
	}
}
