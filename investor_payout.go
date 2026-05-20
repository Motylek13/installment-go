package main

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

type InvestorPayout struct {
	ID             string    `json:"id"`
	InvestorID     string    `json:"investor_id"`
	MerchantID     string    `json:"merchant_id,omitempty"`
	Amount         Money     `json:"amount"`
	FromEarned     Money     `json:"from_earned"`
	FromPrincipal  Money     `json:"from_principal"`
	Notes          string    `json:"notes,omitempty"`
	CreatedBy      string    `json:"created_by,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type investorFundsView struct {
	Balance            Money `json:"balance"`
	EarnedBalance      Money `json:"earned_balance"`
	PrincipalAvailable Money `json:"principal_available"`
	InvestedActive     Money `json:"invested_active"`
}

func investorIncomeShareFromPayment(contract *Contract, payment *Payment, investorID string) Money {
	if contract == nil || payment == nil || payment.InvestorIncome <= 0 {
		return 0
	}
	allocs := normalizedContractInvestorAllocations(contract)
	totalFunded := contractInvestorTotalFunded(contract, allocs)
	if totalFunded <= 0 {
		return 0
	}
	var incomeWeightSum float64
	for _, alloc := range allocs {
		incomeWeightSum += allocationIncomeWeight(alloc, totalFunded)
	}
	var income Money
	for _, alloc := range allocs {
		if alloc.InvestorID != investorID {
			continue
		}
		share := 0.0
		if incomeWeightSum > 0 {
			share = allocationIncomeWeight(alloc, totalFunded) / incomeWeightSum
		}
		income += Money(math.Round(float64(payment.InvestorIncome) * share))
	}
	return income
}

func (s *Store) investorPrincipalReturnedLocked(investorID, contractID string) Money {
	contract := s.Contracts[contractID]
	if contract == nil {
		return 0
	}
	allocs := normalizedContractInvestorAllocations(contract)
	totalFunded := contractInvestorTotalFunded(contract, allocs)
	if totalFunded <= 0 {
		return 0
	}
	var returned Money
	for _, payment := range s.Payments {
		if payment.ContractID != contractID || payment.Status != "completed" || payment.PrincipalPaid <= 0 {
			continue
		}
		for _, alloc := range allocs {
			if alloc.InvestorID != investorID {
				continue
			}
			returned += Money(math.Round(float64(payment.PrincipalPaid) * allocationFundingWeight(alloc, totalFunded)))
		}
	}
	return returned
}

func (s *Store) investorActiveExposureLocked(investorID string) Money {
	var locked Money
	for _, contract := range s.Contracts {
		if contract.Status == "cancelled" || contract.Status == "completed" {
			continue
		}
		for _, alloc := range normalizedContractInvestorAllocations(contract) {
			if alloc.InvestorID != investorID {
				continue
			}
			returned := s.investorPrincipalReturnedLocked(investorID, contract.ID)
			atRisk := alloc.Amount - returned
			if atRisk > 0 {
				locked += atRisk
			}
		}
	}
	return locked
}

func (s *Store) investorFundsViewLocked(investor *Investor) investorFundsView {
	view := investorFundsView{
		Balance:       investor.Balance,
		EarnedBalance: investor.EarnedBalance,
	}
	if view.EarnedBalance > view.Balance {
		view.EarnedBalance = view.Balance
	}
	view.PrincipalAvailable = view.Balance - view.EarnedBalance
	if view.PrincipalAvailable < 0 {
		view.PrincipalAvailable = 0
	}
	view.InvestedActive = s.investorActiveExposureLocked(investor.ID)
	return view
}

func (s *Store) syncInvestorEarnedBalancesLocked() {
	for _, investor := range s.Investors {
		investor.EarnedBalance = 0
	}
	for _, payment := range s.Payments {
		if payment.Status != "completed" || payment.InvestorIncome <= 0 {
			continue
		}
		contract := s.Contracts[payment.ContractID]
		if contract == nil {
			continue
		}
		seen := map[string]struct{}{}
		for _, alloc := range normalizedContractInvestorAllocations(contract) {
			if _, ok := seen[alloc.InvestorID]; ok {
				continue
			}
			seen[alloc.InvestorID] = struct{}{}
			investor := s.Investors[alloc.InvestorID]
			if investor == nil {
				continue
			}
			investor.EarnedBalance += investorIncomeShareFromPayment(contract, payment, alloc.InvestorID)
		}
	}
	if s.InvestorPayouts == nil {
		return
	}
	for _, payout := range s.InvestorPayouts {
		investor := s.Investors[payout.InvestorID]
		if investor == nil {
			continue
		}
		investor.EarnedBalance -= payout.FromEarned
		if investor.EarnedBalance < 0 {
			investor.EarnedBalance = 0
		}
	}
	for _, investor := range s.Investors {
		if investor.EarnedBalance > investor.Balance {
			investor.EarnedBalance = investor.Balance
		}
	}
}

func (s *Store) payoutInvestorLocked(investor *Investor, amount Money, notes, createdBy string, now time.Time) (*InvestorPayout, error) {
	if amount <= 0 {
		return nil, fmt.Errorf("сумма выплаты должна быть больше нуля")
	}
	if investor.Balance < amount {
		return nil, fmt.Errorf("недостаточно средств: доступно %s", formatRublesDisplay(investor.Balance))
	}
	fromEarned := amount
	if fromEarned > investor.EarnedBalance {
		fromEarned = investor.EarnedBalance
	}
	fromPrincipal := amount - fromEarned

	investor.EarnedBalance -= fromEarned
	investor.Balance -= amount
	investor.UpdatedAt = now

	if s.InvestorPayouts == nil {
		s.InvestorPayouts = map[string]*InvestorPayout{}
	}
	payout := &InvestorPayout{
		ID:            newID(),
		InvestorID:    investor.ID,
		MerchantID:    investor.MerchantID,
		Amount:        amount,
		FromEarned:    fromEarned,
		FromPrincipal: fromPrincipal,
		Notes:         strings.TrimSpace(notes),
		CreatedBy:     createdBy,
		CreatedAt:     now,
	}
	s.InvestorPayouts[payout.ID] = payout
	return payout, nil
}

func investorPayoutsForInvestor(store *Store, investorID string) []*InvestorPayout {
	out := make([]*InvestorPayout, 0)
	for _, payout := range store.InvestorPayouts {
		if payout.InvestorID == investorID {
			out = append(out, payout)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func investorAPIPayloadLocked(store *Store, investor *Investor, user *User, forecastMonths int) map[string]any {
	if investor == nil {
		return nil
	}
	funds := store.investorFundsViewLocked(investor)
	payload := map[string]any{
		"id":                  investor.ID,
		"merchant_id":         investor.MerchantID,
		"name":                investor.Name,
		"email":               investor.Email,
		"phone":               investor.Phone,
		"balance":             investor.Balance,
		"earned_balance":      funds.EarnedBalance,
		"principal_available": funds.PrincipalAvailable,
		"invested_active":     funds.InvestedActive,
		"is_test":             investor.IsTest,
		"created_at":          investor.CreatedAt,
		"updated_at":          investor.UpdatedAt,
	}
	if user != nil && forecastMonths > 0 {
		payload["stats"] = store.computeInvestorStatsLocked(investor, user, forecastMonths)
	}
	return payload
}

func (a *App) handleInvestorPayout(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if !a.requirePaidSubscription(w, user, "Выплаты инвесторам доступны по тарифу 500 ₽/мес") {
		return
	}
	investorID := parts[2]
	var req struct {
		Amount Money  `json:"amount"`
		Notes  string `json:"notes"`
	}
	if !decode(w, r, &req) {
		return
	}
	now := time.Now().UTC()
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	investor := a.store.Investors[investorID]
	if investor == nil || !a.store.investorAccessibleLocked(user, investor) {
		writeError(w, http.StatusNotFound, "investor not found")
		return
	}
	payout, err := a.store.payoutInvestorLocked(investor, req.Amount, req.Notes, user.ID, now)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.store.persistLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить выплату")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"payout":   payout,
		"investor": investorAPIPayloadLocked(a.store, investor, user, parseForecastMonths(r)),
	})
}

func (a *App) handleInvestorPayoutsList(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	investorID := parts[2]
	months := parseForecastMonths(r)
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	investor := a.store.Investors[investorID]
	if investor == nil || !a.store.investorAccessibleLocked(user, investor) {
		writeError(w, http.StatusNotFound, "investor not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"investor": investorAPIPayloadLocked(a.store, investor, user, months),
		"payouts":  investorPayoutsForInvestor(a.store, investorID),
	})
}
