package main

import "testing"

func TestInvestorIncomeFromInterestPaidPercent(t *testing.T) {
	contract := &Contract{
		Commission: 10000,
		InvestorAllocations: []ContractInvestorAllocation{{
			InvestorID:    "inv1",
			Amount:        50000,
			IncomeMode:    InvestorIncomeProfitPercent,
			IncomePercent: 50,
		}},
	}
	got := investorIncomeFromInterestPaid(contract, 1000, nil)
	want := Money(500)
	if got != want {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestInvestorIncomeFromInterestPaidFixedTakesAllInterestUntilCap(t *testing.T) {
	contract := &Contract{
		Commission: 10000,
		InvestorAllocations: []ContractInvestorAllocation{{
			InvestorID:        "inv1",
			Amount:            50000,
			IncomeMode:        InvestorIncomeFixedAmount,
			FixedIncomeAmount: 60000,
		}},
	}
	earned := map[string]Money{}
	got := investorIncomeFromInterestPaid(contract, 1000, earned)
	if got != 1000 {
		t.Fatalf("first payment: got %v want 1000", got)
	}
	if earned["inv1"] != 1000 {
		t.Fatalf("earned %v want 1000", earned["inv1"])
	}
	got2 := investorIncomeFromInterestPaid(contract, 5000, earned)
	if got2 != 5000 {
		t.Fatalf("second payment: got %v want 5000", got2)
	}
}

func TestInvestorIncomeFromInterestPaidFixedOverflowToSeller(t *testing.T) {
	contract := &Contract{
		Commission: 80000,
		InvestorAllocations: []ContractInvestorAllocation{{
			InvestorID:        "inv1",
			Amount:            50000,
			IncomeMode:        InvestorIncomeFixedAmount,
			FixedIncomeAmount: 60000,
		}},
	}
	earned := map[string]Money{"inv1": 55000}
	got := investorIncomeFromInterestPaid(contract, 10000, earned)
	if got != 5000 {
		t.Fatalf("got %v want 5000 (cap remainder)", got)
	}
	if earned["inv1"] != 60000 {
		t.Fatalf("earned %v want 60000", earned["inv1"])
	}
}

func TestInvestorIncomeFromInterestPaidFixedLowRevenue(t *testing.T) {
	contract := &Contract{
		Commission: 30000,
		InvestorAllocations: []ContractInvestorAllocation{{
			InvestorID:        "inv1",
			Amount:            50000,
			IncomeMode:        InvestorIncomeFixedAmount,
			FixedIncomeAmount: 60000,
		}},
	}
	earned := map[string]Money{}
	got := investorIncomeFromInterestPaid(contract, 25000, earned)
	if got != 25000 {
		t.Fatalf("got %v want 25000 (all revenue to investor)", got)
	}
}

func TestApplyInvestorIncomeDefaultsFixed(t *testing.T) {
	store := &Store{
		Investors: map[string]*Investor{
			"inv1": {
				ID:                "inv1",
				IncomeMode:        InvestorIncomeFixedAmount,
				FixedIncomeAmount: 5000,
			},
		},
	}
	alloc := ContractInvestorAllocation{InvestorID: "inv1", Amount: 1000}
	applyInvestorIncomeDefaults(store, &alloc, contractInvestorAmountInput{InvestorID: "inv1"})
	if alloc.IncomeMode != InvestorIncomeFixedAmount {
		t.Fatalf("mode %q", alloc.IncomeMode)
	}
	if alloc.FixedIncomeAmount != 5000 {
		t.Fatalf("fixed %v", alloc.FixedIncomeAmount)
	}
	if alloc.IncomePercent != 0 {
		t.Fatalf("percent should be 0")
	}
}
