package main

import (
	"testing"
	"time"
)

func TestRasulReimportDoesNotDoubleInvestorBalance(t *testing.T) {
	now := time.Now().UTC()
	store := &Store{
		Users: map[string]*User{
			"s1": {ID: "s1", Role: "seller"},
		},
		Merchants: map[string]*Merchant{
			"m1": {ID: "m1", UserID: "s1", Active: true},
		},
		Investors: map[string]*Investor{
			"inv1": {ID: "inv1", MerchantID: "m1", Name: "Иван", Balance: 1_000_000, CreatedAt: now, UpdatedAt: now},
		},
		Contracts: map[string]*Contract{
			"c1": {
				ID:         "c1",
				Number:     "R-1",
				MerchantID: "m1",
				Status:     "active",
				InvestorAllocations: []ContractInvestorAllocation{{
					InvestorID: "inv1",
					Amount:     500_000,
				}},
			},
		},
		Schedules: map[string]*ScheduleItem{
			"s1": {
				ID:                 "s1",
				ContractID:         "c1",
				InstallmentNumber: 1,
				TotalAmount:        100_000,
				PrincipalAmount:    80_000,
				InterestAmount:     20_000,
				Status:             "paid",
				PaidAmount:         100_000,
			},
		},
		Payments: map[string]*Payment{
			"p1": {
				ID:                "p1",
				ContractID:        "c1",
				ScheduleID:        "s1",
				Status:            "completed",
				PrincipalPaid:     80_000,
				InstallmentIncome: 20_000,
				CreatedAt:         now,
			},
		},
	}

	inv := store.Investors["inv1"]
	contract := store.Contracts["c1"]
	store.creditContractInvestorsLocked(contract, paymentSummary{
		PrincipalPaid:     80_000,
		InstallmentIncome: 20_000,
	}, now)
	afterCredit := inv.Balance

	store.clearContractPaymentsLocked(contract)
	if inv.Balance != 1_000_000 {
		t.Fatalf("after reverse balance %d want 1000000", inv.Balance)
	}

	inv.Balance = 1_000_000
	store.creditContractInvestorsLocked(contract, paymentSummary{
		PrincipalPaid:     80_000,
		InstallmentIncome: 20_000,
	}, now)
	if inv.Balance != afterCredit {
		t.Fatalf("after re-apply balance %d want %d", inv.Balance, afterCredit)
	}
}
