package main

import (
	"testing"
	"time"
)

func TestApplyRasulInstallmentPaidDoesNotCreditInvestorBalance(t *testing.T) {
	now := time.Now().UTC()
	store := &Store{
		Investors: map[string]*Investor{
			"inv1": {ID: "inv1", Name: "Иван", Balance: 5_000_000, CreatedAt: now, UpdatedAt: now},
		},
		Contracts: map[string]*Contract{
			"c1": {
				ID:         "c1",
				MerchantID: "m1",
				Commission: 200_000,
				InvestorAllocations: []ContractInvestorAllocation{{
					InvestorID:    "inv1",
					Amount:        1_000_000,
					IncomePercent: 100,
				}},
			},
		},
	}
	contract := store.Contracts["c1"]
	item := &ScheduleItem{
		ID:                "s1",
		ContractID:        "c1",
		InstallmentNumber: 1,
		TotalAmount:       300_000,
		PrincipalAmount:   240_000,
		InterestAmount:    60_000,
		Status:            "pending",
	}
	before := store.Investors["inv1"].Balance
	summary := store.applyRasulInstallmentPaidLocked(contract, item, 300_000, now)
	if summary.PrincipalPaid <= 0 {
		t.Fatal("expected payment summary")
	}
	if store.Investors["inv1"].Balance != before {
		t.Fatalf("rasul import must not change investor balance: got %d want %d", store.Investors["inv1"].Balance, before)
	}
}

func TestApplyRasulInvestorSheetBalancesRestoresExcelBalance(t *testing.T) {
	now := time.Now().UTC()
	store := &Store{
		Investors: map[string]*Investor{
			"inv1": {ID: "inv1", Name: "Иван", Balance: 9_999_999, CreatedAt: now, UpdatedAt: now},
		},
	}
	profiles := []rasulInvestorProfile{{Name: "Иван", Balance: 4_500_000}}
	byName := map[string]string{"иван": "inv1"}
	store.applyRasulInvestorSheetBalancesLocked(profiles, byName)
	if store.Investors["inv1"].Balance != 4_500_000 {
		t.Fatalf("balance %d want 4500000 from sheet", store.Investors["inv1"].Balance)
	}
}

func TestRasulReimportSheetBalanceNotDoubledByPayments(t *testing.T) {
	now := time.Now().UTC()
	store := &Store{
		Investors: map[string]*Investor{
			"inv1": {ID: "inv1", Name: "Иван", Balance: 1_000_000, CreatedAt: now, UpdatedAt: now},
		},
		Contracts: map[string]*Contract{
			"c1": {
				ID:         "c1",
				Number:     "R-1",
				MerchantID: "m1",
				Commission: 100_000,
				InvestorAllocations: []ContractInvestorAllocation{{
					InvestorID:    "inv1",
					Amount:        500_000,
					IncomePercent: 100,
				}},
			},
		},
		Schedules: map[string]*ScheduleItem{
			"s1": {
				ID:                "s1",
				ContractID:        "c1",
				InstallmentNumber: 1,
				TotalAmount:       100_000,
				PrincipalAmount:   80_000,
				InterestAmount:    20_000,
				Status:            "pending",
			},
		},
		Payments: map[string]*Payment{},
	}
	contract := store.Contracts["c1"]
	item := store.Schedules["s1"]
	sheetBalance := Money(1_000_000)
	profiles := []rasulInvestorProfile{{Name: "Иван", Balance: sheetBalance}}
	byName := map[string]string{"иван": "inv1"}

	// Имитация повторного импорта: сброс платежей без отката Balance, баланс из листа, снова «оплаты».
	store.clearContractRasulImportLocked(contract)
	store.applyRasulInvestorSheetBalancesLocked(profiles, byName)
	store.applyRasulInstallmentPaidLocked(contract, item, 100_000, now)
	store.applyRasulInvestorSheetBalancesLocked(profiles, byName)

	if store.Investors["inv1"].Balance != sheetBalance {
		t.Fatalf("after reimport balance %d want sheet %d", store.Investors["inv1"].Balance, sheetBalance)
	}
}

func TestRasulClearImportDoesNotDebitUncreditedBalance(t *testing.T) {
	now := time.Now().UTC()
	store := &Store{
		Investors: map[string]*Investor{
			"inv1": {ID: "inv1", Name: "Иван", Balance: 2_000_000, CreatedAt: now, UpdatedAt: now},
		},
		Contracts: map[string]*Contract{
			"c1": {
				ID:         "c1",
				MerchantID: "m1",
				Commission: 50_000,
				InvestorAllocations: []ContractInvestorAllocation{{
					InvestorID:    "inv1",
					Amount:        400_000,
					IncomePercent: 100,
				}},
			},
		},
		Payments: map[string]*Payment{
			"p1": {
				ID:                "p1",
				ContractID:        "c1",
				Status:            "completed",
				PrincipalPaid:     100_000,
				InstallmentIncome: 10_000,
				Method:            "import",
				CreatedAt:         now,
			},
		},
	}
	before := store.Investors["inv1"].Balance
	store.clearContractRasulImportLocked(store.Contracts["c1"])
	if store.Investors["inv1"].Balance != before {
		t.Fatalf("rasul clear must not debit balance: got %d want %d", store.Investors["inv1"].Balance, before)
	}
	if len(store.Payments) != 0 {
		t.Fatalf("payments cleared, got %d", len(store.Payments))
	}
}

func TestRasulContractForImportDedupesByNumber(t *testing.T) {
	now := time.Now().UTC()
	store := &Store{
		Contracts: map[string]*Contract{
			"c1": {ID: "c1", Number: "R-5", MerchantID: "m1", TotalAmount: 100, CreatedAt: now},
			"c2": {ID: "c2", Number: "R-5", MerchantID: "m1", TotalAmount: 200, CreatedAt: now},
		},
		Payments: map[string]*Payment{
			"p2": {ID: "p2", ContractID: "c2", Status: "completed", Method: "import", CreatedAt: now},
		},
	}
	contract, ok := store.rasulContractForImportLocked("m1", "R-5")
	if !ok || contract == nil {
		t.Fatal("expected contract")
	}
	if contract.ID != "c1" {
		t.Fatalf("kept contract %s want c1", contract.ID)
	}
	if _, exists := store.Contracts["c2"]; exists {
		t.Fatal("duplicate contract R-5 should be removed")
	}
	if len(store.Payments) != 0 {
		t.Fatal("duplicate contract payments should be cleared")
	}
}

func TestRasulDoubleImportSamePaymentCount(t *testing.T) {
	now := time.Now().UTC()
	store := &Store{
		Contracts: map[string]*Contract{
			"c1": {
				ID:           "c1",
				Number:       "R-9",
				MerchantID:   "m1",
				TotalAmount:  300_000,
				Commission:   30_000,
				Currency:     defaultCurrency,
				TermMonths:   3,
				MonthlyPayment: 100_000,
				StartDate:    now.Format("2006-01-02"),
			},
		},
		Payments:  map[string]*Payment{},
		Schedules: map[string]*ScheduleItem{},
	}
	contract := store.Contracts["c1"]
	start, _ := parseDateOrToday(contract.StartDate)

	applyPaid := func() int {
		store.resetRasulContractForImportLocked(contract)
		schedule := buildSchedule(contract, start)
		for _, item := range schedule {
			store.Schedules[item.ID] = item
		}
		n := 0
		for _, item := range schedule {
			summary := store.applyRasulInstallmentPaidLocked(contract, item, item.TotalAmount, now)
			if summary.PrincipalPaid+summary.InstallmentIncome <= 0 {
				continue
			}
			store.clearRasulImportPaymentForScheduleLocked(contract.ID, item.ID)
			payment := &Payment{
				ID:         newID(),
				ContractID: contract.ID,
				ScheduleID: item.ID,
				Status:     "completed",
				Method:     "import",
				Amount:     summary.PrincipalPaid + summary.InstallmentIncome,
				CreatedAt:  now,
			}
			store.Payments[payment.ID] = payment
			n++
		}
		return n
	}

	first := applyPaid()
	second := applyPaid()
	if first != 3 || second != 3 {
		t.Fatalf("payments per import: first=%d second=%d want 3", first, second)
	}
	if len(store.Payments) != 3 {
		t.Fatalf("total payments %d want 3", len(store.Payments))
	}
}
