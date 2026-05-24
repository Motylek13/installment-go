package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	InvestorIncomeProfitPercent = "profit_percent"
	InvestorIncomeFixedAmount   = "fixed_amount"
)

func normalizedInvestorIncomeMode(mode string) string {
	if strings.TrimSpace(mode) == InvestorIncomeFixedAmount {
		return InvestorIncomeFixedAmount
	}
	return InvestorIncomeProfitPercent
}

func allocationIncomeMode(alloc ContractInvestorAllocation) string {
	if alloc.IncomeMode != "" {
		return normalizedInvestorIncomeMode(alloc.IncomeMode)
	}
	return InvestorIncomeProfitPercent
}

func applyInvestorIncomeDefaults(store *Store, alloc *ContractInvestorAllocation, input contractInvestorAmountInput) {
	if alloc == nil {
		return
	}
	investor := store.Investors[alloc.InvestorID]
	mode := InvestorIncomeProfitPercent
	if investor != nil && investor.IncomeMode != "" {
		mode = normalizedInvestorIncomeMode(investor.IncomeMode)
	}
	if strings.TrimSpace(input.IncomeMode) != "" {
		mode = normalizedInvestorIncomeMode(input.IncomeMode)
	}
	alloc.IncomeMode = mode

	if mode == InvestorIncomeFixedAmount {
		fixed := input.FixedIncomeAmount
		if fixed <= 0 && investor != nil {
			fixed = investor.FixedIncomeAmount
		}
		alloc.FixedIncomeAmount = fixed
		alloc.IncomePercent = 0
		return
	}

	pct := input.IncomePercent
	if pct <= 0 && investor != nil && investor.DefaultIncomePercent > 0 {
		pct = investor.DefaultIncomePercent
	}
	if pct <= 0 {
		pct = 100
	}
	alloc.IncomePercent = normalizedIncomePercent(pct)
	alloc.FixedIncomeAmount = 0
}

func contractMarkupTotal(contract *Contract) Money {
	if contract == nil {
		return 0
	}
	return contract.Commission
}

// splitContractInterestIncome распределяет наценку (проценты) в платеже.
// Для fixed_amount: FixedIncomeAmount — потолок выплаты инвестору по договору;
// пока накопленный доход ниже потолка, инвестору идёт вся наценка из платежа, остаток — продавцу;
// после достижения потолка вся наценка — продавцу.
// earned обновляется (накопленный доход инвесторов по договору до этого платежа).
func splitContractInterestIncome(contract *Contract, interestPaid Money, earned map[string]Money) map[string]Money {
	incomes := map[string]Money{}
	if contract == nil || interestPaid <= 0 {
		return incomes
	}
	if earned == nil {
		earned = map[string]Money{}
	}
	allocs := normalizedContractInvestorAllocations(contract)
	if len(allocs) == 0 {
		return incomes
	}

	remaining := interestPaid
	for _, alloc := range allocs {
		if allocationIncomeMode(alloc) != InvestorIncomeFixedAmount || alloc.FixedIncomeAmount <= 0 {
			continue
		}
		already := earned[alloc.InvestorID]
		room := alloc.FixedIncomeAmount - already
		if room <= 0 {
			continue
		}
		take := minMoney(remaining, room)
		if take <= 0 {
			continue
		}
		earned[alloc.InvestorID] = already + take
		incomes[alloc.InvestorID] += take
		remaining -= take
	}

	totalFunded := contractInvestorTotalFunded(contract, allocs)
	if remaining > 0 && totalFunded > 0 {
		for _, alloc := range allocs {
			if allocationIncomeMode(alloc) == InvestorIncomeFixedAmount {
				continue
			}
			share := float64(alloc.Amount) / float64(totalFunded) * normalizedIncomePercent(alloc.IncomePercent) / 100
			part := Money(math.Round(float64(remaining) * share))
			incomes[alloc.InvestorID] += part
		}
	}

	return incomes
}

func investorIncomeFromInterestPaid(contract *Contract, interestPaid Money, earned map[string]Money) Money {
	split := splitContractInterestIncome(contract, interestPaid, earned)
	var total Money
	for _, part := range split {
		total += part
	}
	if total > interestPaid {
		return interestPaid
	}
	return total
}

func investorIncomeShareFromInterest(contract *Contract, interest Money, investorID string, earned map[string]Money) Money {
	if contract == nil || interest <= 0 || investorID == "" {
		return 0
	}
	split := splitContractInterestIncome(contract, interest, earned)
	return split[investorID]
}

func investorFixedIncomeRemaining(contract *Contract, investorID string, earned Money) Money {
	allocs := normalizedContractInvestorAllocations(contract)
	var cap Money
	for _, alloc := range allocs {
		if alloc.InvestorID != investorID {
			continue
		}
		if allocationIncomeMode(alloc) == InvestorIncomeFixedAmount {
			cap += alloc.FixedIncomeAmount
		}
	}
	if earned >= cap {
		return 0
	}
	return cap - earned
}

func allocationIncomeLabel(alloc ContractInvestorAllocation) string {
	if allocationIncomeMode(alloc) == InvestorIncomeFixedAmount {
		return "выплата до " + formatRublesDisplay(alloc.FixedIncomeAmount)
	}
	pct := normalizedIncomePercent(alloc.IncomePercent)
	if pct == float64(int(pct)) {
		return fmt.Sprintf("%.0f%% прибыли", pct)
	}
	return fmt.Sprintf("%.1f%% прибыли", pct)
}

func paymentEarnedSortKey(p *Payment) string {
	if p == nil {
		return ""
	}
	date := strings.TrimSpace(p.DueDate)
	if p.PaidDate != nil {
		date = p.PaidDate.UTC().Format("2006-01-02")
	}
	return date + "|" + p.ID
}

func cloneInvestorEarnedMap(src map[string]Money) map[string]Money {
	if len(src) == 0 {
		return map[string]Money{}
	}
	out := make(map[string]Money, len(src))
	for id, amount := range src {
		out[id] = amount
	}
	return out
}

func (s *Store) investorIncomeShareFromPaymentLocked(contract *Contract, payment *Payment, investorID string) Money {
	if contract == nil || payment == nil || investorID == "" {
		return 0
	}
	interest := payment.InvestorIncome + payment.InstallmentIncome
	if interest <= 0 {
		return 0
	}
	earned := map[string]Money{}
	payments := make([]*Payment, 0)
	for _, p := range s.Payments {
		if p != nil && p.ContractID == payment.ContractID && p.Status == "completed" {
			payments = append(payments, p)
		}
	}
	sort.Slice(payments, func(i, j int) bool {
		return paymentEarnedSortKey(payments[i]) < paymentEarnedSortKey(payments[j])
	})
	for _, p := range payments {
		if p.ID == payment.ID {
			break
		}
		intr := p.InvestorIncome + p.InstallmentIncome
		if intr > 0 {
			investorIncomeFromInterestPaid(contract, intr, earned)
		}
	}
	return investorIncomeShareFromInterest(contract, interest, investorID, earned)
}

func (s *Store) investorInterestEarnedOnContractLocked(contractID string) map[string]Money {
	earned := map[string]Money{}
	contract := s.Contracts[contractID]
	if contract == nil {
		return earned
	}
	payments := make([]*Payment, 0)
	for _, p := range s.Payments {
		if p == nil || p.ContractID != contractID || p.Status != "completed" {
			continue
		}
		payments = append(payments, p)
	}
	sort.Slice(payments, func(i, j int) bool {
		return paymentEarnedSortKey(payments[i]) < paymentEarnedSortKey(payments[j])
	})
	for _, p := range payments {
		interest := p.InvestorIncome + p.InstallmentIncome
		if interest <= 0 {
			continue
		}
		investorIncomeFromInterestPaid(contract, interest, earned)
	}
	return earned
}
