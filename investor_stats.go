package main

import (
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

func parseForecastMonths(r *http.Request) int {
	raw := strings.TrimSpace(r.URL.Query().Get("forecast_months"))
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get("months"))
	}
	months, err := strconv.Atoi(raw)
	if err != nil || months < 1 {
		months = 6
	}
	if months > 60 {
		months = 60
	}
	return months
}

func forecastPeriodBounds(months int) (time.Time, time.Time) {
	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, months, 0)
	return start, end
}

func dueDateInPeriod(dueDate string, start, end time.Time) bool {
	d, err := time.Parse("2006-01-02", strings.TrimSpace(dueDate))
	if err != nil {
		return false
	}
	return !d.Before(start) && d.Before(end)
}

func scheduleRemainingPrincipalInterest(item *ScheduleItem) (Money, Money) {
	if item == nil || item.Status == "paid" {
		return 0, 0
	}
	totalDue := item.TotalAmount + item.PenaltyAmount - item.PaidAmount
	if totalDue <= 0 {
		return 0, 0
	}
	penaltyDue := item.PenaltyAmount
	if item.PaidAmount > item.TotalAmount {
		penaltyDue = item.TotalAmount + item.PenaltyAmount - item.PaidAmount
	}
	if penaltyDue < 0 {
		penaltyDue = 0
	}
	remainingRegular := totalDue - penaltyDue
	if remainingRegular <= 0 {
		return 0, 0
	}
	principalDue := item.PrincipalAmount
	interestDue := item.InterestAmount
	alreadyRegular := minMoney(item.PaidAmount, item.TotalAmount)
	if alreadyRegular > 0 {
		principalPaidBefore := minMoney(alreadyRegular, principalDue)
		principalDue -= principalPaidBefore
		interestDue -= alreadyRegular - principalPaidBefore
		if interestDue < 0 {
			interestDue = 0
		}
	}
	principalRem := minMoney(principalDue, remainingRegular)
	interestRem := remainingRegular - principalRem
	if interestRem > interestDue {
		interestRem = interestDue
	}
	return principalRem, interestRem
}

func investorIncomeFromInterest(contract *Contract, interest Money, investorID string, earned map[string]Money) Money {
	return investorIncomeShareFromInterest(contract, interest, investorID, earned)
}

func investorPrincipalFromPayment(contract *Contract, principal Money, investorID string) Money {
	if contract == nil || principal <= 0 {
		return 0
	}
	allocs := normalizedContractInvestorAllocations(contract)
	totalFunded := contractInvestorTotalFunded(contract, allocs)
	if totalFunded <= 0 {
		return 0
	}
	var out Money
	for _, alloc := range allocs {
		if alloc.InvestorID != investorID {
			continue
		}
		out += Money(math.Round(float64(principal) * allocationFundingWeight(alloc, totalFunded)))
	}
	return out
}

func (s *Store) investorPayoutTotalsLocked(investorID string) (Money, int) {
	var total Money
	count := 0
	for _, payout := range s.InvestorPayouts {
		if payout.InvestorID == investorID {
			total += payout.Amount
			count++
		}
	}
	return total, count
}

func (s *Store) investorEarnedLifetimeLocked(investor *Investor) Money {
	if investor == nil {
		return 0
	}
	earned := investor.EarnedBalance
	for _, payout := range s.InvestorPayouts {
		if payout.InvestorID == investor.ID {
			earned += payout.FromEarned
		}
	}
	return earned
}

type investorContractRow struct {
	ContractID        string  `json:"contract_id"`
	ContractNumber    string  `json:"contract_number"`
	Status            string  `json:"status"`
	FundedAmount      Money   `json:"funded_amount"`
	IncomeMode        string  `json:"income_mode"`
	IncomePercent     float64 `json:"income_percent"`
	FixedIncomeAmount Money   `json:"fixed_income_amount"`
	IncomeLabel       string  `json:"income_label"`
	EarnedLifetime    Money   `json:"earned_lifetime"`
	ForecastIncome    Money   `json:"forecast_income"`
	ForecastPrincipal Money   `json:"forecast_principal_return"`
}

func (s *Store) computeInvestorStatsLocked(investor *Investor, user *User, forecastMonths int) map[string]any {
	start, end := forecastPeriodBounds(forecastMonths)
	var contractsTotal, contractsActive, contractsCompleted, contractsCancelled, contractsOverdue int
	var forecastIncome Money
	var forecastPrincipal Money
	var totalFunded Money

	if investor == nil {
		return map[string]any{
			"contracts_total":           0,
			"contracts_active":          0,
			"contracts_completed":       0,
			"contracts_cancelled":       0,
			"contracts_overdue":         0,
			"total_funded_lifetime":     Money(0),
			"earned_lifetime":           Money(0),
			"payouts_total":             Money(0),
			"payouts_count":             0,
			"forecast_months":           forecastMonths,
			"forecast_from":             start.Format("2006-01-02"),
			"forecast_to":               end.Format("2006-01-02"),
			"forecast_income":           Money(0),
			"forecast_principal_return": Money(0),
			"forecast_total_cashflow":   Money(0),
			"contracts":                 []investorContractRow{},
		}
	}

	payoutsTotal, payoutsCount := s.investorPayoutTotalsLocked(investor.ID)
	earnedLifetime := s.investorEarnedLifetimeLocked(investor)
	earningsAccrued := s.aggregateInvestorEarningsLocked(user, investor.ID)

	contractRows := make([]investorContractRow, 0)
	seenContracts := map[string]struct{}{}

	for _, contract := range s.Contracts {
		if !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		allocs := normalizedContractInvestorAllocations(contract)
		var investorAlloc *ContractInvestorAllocation
		for i := range allocs {
			if allocs[i].InvestorID == investor.ID {
				investorAlloc = &allocs[i]
				break
			}
		}
		if investorAlloc == nil {
			continue
		}
		if _, ok := seenContracts[contract.ID]; !ok {
			seenContracts[contract.ID] = struct{}{}
			contractsTotal++
			switch contract.Status {
			case "active":
				contractsActive++
			case "completed":
				contractsCompleted++
			case "cancelled":
				contractsCancelled++
			case "overdue":
				contractsOverdue++
			}
		}

		totalFunded += investorAlloc.Amount
		earnedTrack := s.investorInterestEarnedOnContractLocked(contract.ID)
		earnedOnContract := earnedTrack[investor.ID]

		var contractForecastIncome Money
		var contractForecastPrincipal Money
		if allocationIncomeMode(*investorAlloc) == InvestorIncomeFixedAmount {
			contractForecastIncome = investorFixedIncomeRemaining(contract, investor.ID, earnedOnContract)
		}
		forecastEarned := cloneInvestorEarnedMap(earnedTrack)
		for _, item := range s.scheduleByContractLocked(contract.ID) {
			if !dueDateInPeriod(item.DueDate, start, end) {
				continue
			}
			p, i := scheduleRemainingPrincipalInterest(item)
			contractForecastPrincipal += investorPrincipalFromPayment(contract, p, investor.ID)
			if allocationIncomeMode(*investorAlloc) != InvestorIncomeFixedAmount {
				contractForecastIncome += investorIncomeFromInterest(contract, i, investor.ID, forecastEarned)
			}
		}
		forecastIncome += contractForecastIncome
		forecastPrincipal += contractForecastPrincipal

		contractRows = append(contractRows, investorContractRow{
			ContractID:        contract.ID,
			ContractNumber:    contract.Number,
			Status:            contract.Status,
			FundedAmount:      investorAlloc.Amount,
			IncomeMode:        allocationIncomeMode(*investorAlloc),
			IncomePercent:     investorAlloc.IncomePercent,
			FixedIncomeAmount: investorAlloc.FixedIncomeAmount,
			IncomeLabel:       allocationIncomeLabel(*investorAlloc),
			EarnedLifetime:    earnedOnContract,
			ForecastIncome:    contractForecastIncome,
			ForecastPrincipal: contractForecastPrincipal,
		})
	}

	sort.Slice(contractRows, func(i, j int) bool {
		return contractRows[i].ContractNumber > contractRows[j].ContractNumber
	})

	return map[string]any{
		"contracts_total":           contractsTotal,
		"contracts_active":          contractsActive,
		"contracts_completed":       contractsCompleted,
		"contracts_cancelled":       contractsCancelled,
		"contracts_overdue":         contractsOverdue,
		"total_funded_lifetime":     totalFunded,
		"earned_lifetime":           earnedLifetime,
		"earnings_lifetime":         earningsAccrued.Lifetime,
		"earnings_by_month":         earningsAccrued.ByMonth,
		"payouts_total":             payoutsTotal,
		"payouts_count":             payoutsCount,
		"forecast_months":           forecastMonths,
		"forecast_from":             start.Format("2006-01-02"),
		"forecast_to":               end.Format("2006-01-02"),
		"forecast_income":           forecastIncome,
		"forecast_principal_return": forecastPrincipal,
		"forecast_total_cashflow":   forecastIncome + forecastPrincipal,
		"contracts":                 contractRows,
	}
}

func (s *Store) computeInvestorsOverviewLocked(user *User, forecastMonths int) map[string]any {
	start, end := forecastPeriodBounds(forecastMonths)
	byStatus := map[string]int{}
	var contractsTotal, contractsWithInvestors, contractsActive, contractsCompleted, contractsCancelled, contractsOverdue int
	var investedActive, earnedLifetime, earningsAccruedTotal, payoutsTotal, forecastIncome, forecastPrincipal Money
	var investorsCount int
	investorsEarningsByMonth := map[string]Money{}

	for _, contract := range s.Contracts {
		if !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		contractsTotal++
		byStatus[contract.Status]++
		allocs := normalizedContractInvestorAllocations(contract)
		if len(allocs) == 0 {
			continue
		}
		contractsWithInvestors++
		switch contract.Status {
		case "active":
			contractsActive++
		case "completed":
			contractsCompleted++
		case "cancelled":
			contractsCancelled++
		case "overdue":
			contractsOverdue++
		}
	}

	for _, investor := range s.Investors {
		if !s.investorAccessibleLocked(user, investor) {
			continue
		}
		investorsCount++
		investedActive += s.investorActiveExposureLocked(investor.ID)
		earnedLifetime += s.investorEarnedLifetimeLocked(investor)
		accrued := s.aggregateInvestorEarningsLocked(user, investor.ID)
		earningsAccruedTotal += accrued.Lifetime
		for _, row := range accrued.ByMonth {
			investorsEarningsByMonth[row.Month] += row.Amount
		}
		pTotal, _ := s.investorPayoutTotalsLocked(investor.ID)
		payoutsTotal += pTotal
		st := s.computeInvestorStatsLocked(investor, user, forecastMonths)
		forecastIncome += st["forecast_income"].(Money)
		forecastPrincipal += st["forecast_principal_return"].(Money)
	}

	return map[string]any{
		"forecast_months":          forecastMonths,
		"forecast_from":              start.Format("2006-01-02"),
		"forecast_to":                end.Format("2006-01-02"),
		"investors_count":            investorsCount,
		"contracts_total":            contractsTotal,
		"contracts_with_investors":   contractsWithInvestors,
		"contracts_active":           contractsActive,
		"contracts_completed":        contractsCompleted,
		"contracts_cancelled":        contractsCancelled,
		"contracts_overdue":          contractsOverdue,
		"invested_active_total":      investedActive,
		"earned_lifetime_total":      earnedLifetime,
		"earnings_accrued_total":     earningsAccruedTotal,
		"earnings_by_month_total":    monthRowsFromMap(investorsEarningsByMonth),
		"payouts_total":              payoutsTotal,
		"forecast_income_total":      forecastIncome,
		"forecast_principal_total":   forecastPrincipal,
		"forecast_cashflow_total":    forecastIncome + forecastPrincipal,
		"by_status":                  byStatus,
	}
}

func (a *App) handleInvestorsOverview(w http.ResponseWriter, r *http.Request, user *User) {
	months := parseForecastMonths(r)
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, a.store.computeInvestorsOverviewLocked(user, months))
}
