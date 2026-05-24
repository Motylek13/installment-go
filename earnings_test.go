package main

import (
	"testing"
	"time"
)

func TestAggregateSellerEarningsByMonth(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	paid := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	store := &Store{
		Merchants: map[string]*Merchant{"m1": {ID: "m1", UserID: "seller"}},
		Users:     map[string]*User{"seller": {ID: "seller", Role: "seller"}},
		Contracts: map[string]*Contract{
			"c1": {ID: "c1", MerchantID: "m1", Status: "active"},
		},
		Payments: map[string]*Payment{
			"p1": {
				ID: "p1", ContractID: "c1", Status: "completed",
				PaidDate: &paid, InstallmentIncome: 700, PenaltyPaid: 100,
				CreatedAt: now,
			},
		},
	}
	user := &User{ID: "seller", Role: "seller"}
	summary := store.aggregateSellerEarningsLocked(user)
	if summary.Lifetime != 800 {
		t.Fatalf("lifetime %v", summary.Lifetime)
	}
	if len(summary.ByMonth) != 1 || summary.ByMonth[0].Month != "2026-03" || summary.ByMonth[0].Amount != 800 {
		t.Fatalf("by month %#v", summary.ByMonth)
	}
}
