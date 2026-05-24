package main

import (
	"sort"
	"time"
)

func (s *Store) sellerMonthlyAnalyticsLocked(user *User, monthsBack int) []map[string]any {
	if monthsBack < 1 {
		monthsBack = 6
	}
	if monthsBack > 24 {
		monthsBack = 24
	}
	now := time.Now().UTC()
	keys := make([]string, 0, monthsBack)
	for i := 0; i < monthsBack; i++ {
		t := now.AddDate(0, -i, 0)
		keys = append(keys, t.Format("2006-01"))
	}
	sort.Strings(keys)

	type acc struct {
		cash, investorIncome, installmentIncome, penaltyIncome float64
		payments, overduePayments, newContracts, activeContracts, newClients int
		investorInvested, outstanding, investorTurnover                      float64
	}
	byMonth := map[string]*acc{}
	for _, k := range keys {
		byMonth[k] = &acc{}
	}

	for _, payment := range s.Payments {
		contract := s.Contracts[payment.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		key := paymentMonthKey(payment)
		a, ok := byMonth[key]
		if !ok {
			continue
		}
		a.payments++
		a.cash += float64(payment.Amount)
		a.investorIncome += float64(payment.InvestorIncome)
		a.installmentIncome += float64(payment.InstallmentIncome)
		a.penaltyIncome += float64(payment.PenaltyPaid)
	}

	for _, contract := range s.Contracts {
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		startKey := ""
		if contract.StartDate != "" {
			if t, err := time.Parse("2006-01-02", contract.StartDate); err == nil {
				startKey = t.Format("2006-01")
			}
		}
		if startKey == "" {
			startKey = contract.CreatedAt.UTC().Format("2006-01")
		}
		if a, ok := byMonth[startKey]; ok {
			a.newContracts++
			a.investorInvested += float64(contract.InvestorFunded)
		}
	}

	for _, client := range s.clientsRelatedToSellerLocked(user) {
		if client == nil {
			continue
		}
		key := client.CreatedAt.UTC().Format("2006-01")
		if a, ok := byMonth[key]; ok {
			a.newClients++
		}
	}

	for _, item := range s.Schedules {
		if item.Status != "overdue" {
			continue
		}
		contract := s.Contracts[item.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		due, err := time.Parse("2006-01-02", item.DueDate)
		if err != nil {
			continue
		}
		key := due.Format("2006-01")
		if a, ok := byMonth[key]; ok {
			a.overduePayments++
		}
	}

	out := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		a := byMonth[key]
		if a == nil {
			continue
		}
		out = append(out, map[string]any{
			"month":              key,
			"cash":               Money(a.cash),
			"investor_income":    Money(a.investorIncome),
			"installment_income": Money(a.installmentIncome),
			"penalty_income":     Money(a.penaltyIncome),
			"total_income":       Money(a.investorIncome + a.installmentIncome + a.penaltyIncome),
			"payments":           a.payments,
			"overdue_payments":   a.overduePayments,
			"new_contracts":      a.newContracts,
			"active_contracts":   a.activeContracts,
			"new_clients":        a.newClients,
			"investor_invested":  Money(a.investorInvested),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["month"].(string) > out[j]["month"].(string)
	})
	return out
}

func (s *Store) recentContractsForUserLocked(user *User, limit int) []*Contract {
	items := make([]*Contract, 0)
	for _, contract := range s.Contracts {
		if contract != nil && s.userOwnsMerchantLocked(user, contract.MerchantID) {
			items = append(items, contract)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func (s *Store) recentPaymentsForUserLocked(user *User, limit int) []*Payment {
	items := make([]*Payment, 0)
	for _, payment := range s.Payments {
		contract := s.Contracts[payment.ContractID]
		if contract != nil && s.userOwnsMerchantLocked(user, contract.MerchantID) {
			items = append(items, payment)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}
