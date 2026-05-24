package main

import (
	"testing"
	"time"
)

func TestDeleteInvestorLocked(t *testing.T) {
	store := &Store{
		Investors: map[string]*Investor{
			"inv1": {ID: "inv1", Name: "Free", Balance: 0, EarnedBalance: 0},
			"inv2": {ID: "inv2", Name: "Funded", Balance: 10000, EarnedBalance: 0},
			"inv3": {ID: "inv3", Name: "Linked"},
		},
		Contracts: map[string]*Contract{
			"c1": {
				ID:     "c1",
				Number: "C-1",
				InvestorAllocations: []ContractInvestorAllocation{{
					InvestorID: "inv3",
					Amount:     5000,
				}},
			},
		},
		InvestorPayouts: map[string]*InvestorPayout{
			"p1": {ID: "p1", InvestorID: "inv1", Amount: 100, CreatedAt: time.Now().UTC()},
		},
	}

	if err := store.deleteInvestorLocked("inv1"); err != nil {
		t.Fatalf("delete free investor: %v", err)
	}
	if store.Investors["inv1"] != nil {
		t.Fatal("investor should be removed")
	}
	if store.InvestorPayouts["p1"] != nil {
		t.Fatal("payout history should be removed with investor")
	}

	if err := store.deleteInvestorLocked("inv2"); err == nil {
		t.Fatal("expected error for investor with balance")
	}

	if err := store.deleteInvestorLocked("inv3"); err == nil {
		t.Fatal("expected error for investor linked to contract")
	}

	if reason := store.investorDeleteBlockReasonLocked("inv1"); reason != "инвестор не найден" {
		t.Fatalf("deleted investor block reason %q", reason)
	}
	if store.investorDeleteBlockReasonLocked("inv2") == "" {
		t.Fatal("expected block reason for balance")
	}
	if store.investorDeleteBlockReasonLocked("inv3") == "" {
		t.Fatal("expected block reason for contract link")
	}
}
