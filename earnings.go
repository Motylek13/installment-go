package main

import (
	"net/http"
	"sort"
)

type earningsMonthRow struct {
	Month  string `json:"month"`
	Amount Money  `json:"amount"`
}

type earningsSummaryPayload struct {
	Lifetime Money              `json:"lifetime"`
	ByMonth  []earningsMonthRow `json:"by_month"`
}

func paymentMonthKey(payment *Payment) string {
	if payment == nil {
		return ""
	}
	if payment.PaidDate != nil && !payment.PaidDate.IsZero() {
		return payment.PaidDate.UTC().Format("2006-01")
	}
	return payment.CreatedAt.UTC().Format("2006-01")
}

func monthRowsFromMap(byMonth map[string]Money) []earningsMonthRow {
	rows := make([]earningsMonthRow, 0, len(byMonth))
	for month, amount := range byMonth {
		if month == "" || amount <= 0 {
			continue
		}
		rows = append(rows, earningsMonthRow{Month: month, Amount: amount})
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Month > rows[j].Month
	})
	return rows
}

func (s *Store) aggregateSellerEarningsLocked(user *User) earningsSummaryPayload {
	byMonth := map[string]Money{}
	var lifetime Money
	for _, payment := range s.Payments {
		if payment.Status != "completed" {
			continue
		}
		contract := s.Contracts[payment.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		sellerPart := payment.InstallmentIncome + payment.PenaltyPaid
		if sellerPart <= 0 {
			continue
		}
		month := paymentMonthKey(payment)
		byMonth[month] += sellerPart
		lifetime += sellerPart
	}
	return earningsSummaryPayload{Lifetime: lifetime, ByMonth: monthRowsFromMap(byMonth)}
}

func (s *Store) aggregateInvestorEarningsLocked(user *User, investorID string) earningsSummaryPayload {
	byMonth := map[string]Money{}
	var lifetime Money
	investor := s.Investors[investorID]
	if investor == nil || !s.investorAccessibleLocked(user, investor) {
		return earningsSummaryPayload{}
	}
	for _, payment := range s.Payments {
		if payment.Status != "completed" {
			continue
		}
		contract := s.Contracts[payment.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		income := s.investorIncomeShareFromPaymentLocked(contract, payment, investorID)
		if income <= 0 {
			continue
		}
		month := paymentMonthKey(payment)
		byMonth[month] += income
		lifetime += income
	}
	return earningsSummaryPayload{Lifetime: lifetime, ByMonth: monthRowsFromMap(byMonth)}
}

func (s *Store) aggregateAllInvestorsEarningsLocked(user *User) (lifetime Money, byMonth map[string]Money, perInvestor []map[string]any) {
	totalByMonth := map[string]Money{}
	perInvestor = make([]map[string]any, 0)
	for _, investor := range s.Investors {
		if !s.investorAccessibleLocked(user, investor) {
			continue
		}
		summary := s.aggregateInvestorEarningsLocked(user, investor.ID)
		lifetime += summary.Lifetime
		for _, row := range summary.ByMonth {
			totalByMonth[row.Month] += row.Amount
		}
		perInvestor = append(perInvestor, map[string]any{
			"investor_id": investor.ID,
			"name":        investor.Name,
			"lifetime":    summary.Lifetime,
			"by_month":    summary.ByMonth,
		})
	}
	sort.Slice(perInvestor, func(i, j int) bool {
		return perInvestor[i]["lifetime"].(Money) > perInvestor[j]["lifetime"].(Money)
	})
	return lifetime, totalByMonth, perInvestor
}

func (a *App) handleEarnings(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if isAdmin(user) {
		writeError(w, http.StatusForbidden, "not available for admin")
		return
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()

	if len(parts) == 4 && parts[2] == "investors" {
		investorID := parts[3]
		summary := a.store.aggregateInvestorEarningsLocked(user, investorID)
		investor := a.store.Investors[investorID]
		if investor == nil || !a.store.investorAccessibleLocked(user, investor) {
			writeError(w, http.StatusNotFound, "investor not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"investor_id": investor.ID,
			"name":        investor.Name,
			"lifetime":    summary.Lifetime,
			"by_month":    summary.ByMonth,
		})
		return
	}

	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	seller := a.store.aggregateSellerEarningsLocked(user)
	investorsLifetime, investorsByMonth, investors := a.store.aggregateAllInvestorsEarningsLocked(user)
	writeJSON(w, http.StatusOK, map[string]any{
		"seller": map[string]any{
			"lifetime": seller.Lifetime,
			"by_month": seller.ByMonth,
		},
		"investors": map[string]any{
			"lifetime_total": investorsLifetime,
			"by_month_total": monthRowsFromMap(investorsByMonth),
			"items":          investors,
		},
	})
}
