package main

import (
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"
)

var errInvalidNotificationDays = errors.New("invalid notification days")

func (s *Store) computeStatsOverviewLocked(user *User) map[string]any {
	var outstanding, paid, cash, investorIncome, installmentIncome, penaltyIncome, investorInvested, investorInTurnover Money
	active := 0
	overdue := 0
	overduePayments := 0
	contractsCount := 0
	paymentsCount := 0
	productsCount := 0
	investorsCount := 0
	merchantsCount := 0
	for _, contract := range s.Contracts {
		if !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		contractsCount++
		outstanding += contract.Remaining
		paid += contract.TotalPaid
		investorInvested += contract.InvestorFunded
		if contract.Status == "active" || contract.Status == "overdue" {
			investorInTurnover += Money(math.Round(float64(contract.Remaining) * contract.InvestorShare / 100))
		}
		if contract.Status == "active" {
			active++
		}
		if contract.Status == "overdue" {
			overdue++
		}
	}
	for _, schedule := range s.Schedules {
		contract := s.Contracts[schedule.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		if schedule.Status == "overdue" {
			overduePayments++
		}
	}
	for _, payment := range s.Payments {
		contract := s.Contracts[payment.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		paymentsCount++
		cash += payment.Amount
		investorIncome += payment.InvestorIncome
		installmentIncome += payment.InstallmentIncome
		penaltyIncome += payment.PenaltyPaid
	}
	for _, product := range s.Products {
		if s.userOwnsMerchantLocked(user, product.MerchantID) {
			productsCount++
		}
	}
	for _, investor := range s.Investors {
		if s.investorAccessibleLocked(user, investor) {
			investorsCount++
		}
	}
	for _, merchant := range s.Merchants {
		if s.userOwnsMerchantLocked(user, merchant.ID) {
			merchantsCount++
		}
	}
	clientsCount := len(s.clientsRelatedToSellerLocked(user))
	return map[string]any{
		"users":                clientsCount,
		"merchants":            merchantsCount,
		"investors":            investorsCount,
		"products":             productsCount,
		"contracts":            contractsCount,
		"active_contracts":     active,
		"overdue_contracts":    overdue,
		"overdue_payments":     overduePayments,
		"payments":             paymentsCount,
		"total_outstanding":    outstanding,
		"total_paid":           paid,
		"cash_balance":         cash,
		"total_income":         investorIncome + installmentIncome + penaltyIncome,
		"investor_invested":    investorInvested,
		"investor_in_turnover": investorInTurnover,
		"income_breakdown": map[string]Money{
			"investor_income":    investorIncome,
			"installment_income": installmentIncome,
			"penalty_income":     penaltyIncome,
		},
	}
}

func (s *Store) buildNotificationsLocked(user *User, days int) []map[string]any {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	until := today.AddDate(0, 0, days)
	notifications := make([]map[string]any, 0)
	for _, item := range s.Schedules {
		if item.Status == "paid" {
			continue
		}
		due, err := time.Parse("2006-01-02", item.DueDate)
		if err != nil {
			continue
		}
		contract := s.Contracts[item.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		kind := ""
		if due.Before(today) {
			kind = "overdue"
		} else if !due.After(until) {
			kind = "upcoming"
		}
		if kind == "" {
			continue
		}
		notifications = append(notifications, map[string]any{
			"type":               kind,
			"contract_id":        contract.ID,
			"contract_number":    contract.Number,
			"client_id":          contract.ClientID,
			"schedule_id":        item.ID,
			"installment_number": item.InstallmentNumber,
			"due_date":           item.DueDate,
			"amount_due":         item.TotalAmount + item.PenaltyAmount - item.PaidAmount,
			"days_overdue":       item.DaysOverdue,
			"message":            notificationMessage(kind, contract, item),
		})
	}
	sort.Slice(notifications, func(i, j int) bool {
		ti, _ := notifications[i]["due_date"].(string)
		tj, _ := notifications[j]["due_date"].(string)
		return ti < tj
	})
	return notifications
}

func parseNotificationDays(r *http.Request) (int, error) {
	days := 3
	if raw := r.URL.Query().Get("days"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return 0, errInvalidNotificationDays
		}
		days = parsed
	}
	return days, nil
}
