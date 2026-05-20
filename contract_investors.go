package main

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

type ContractInvestorAllocation struct {
	InvestorID     string  `json:"investor_id"`
	Amount         Money   `json:"amount"`
	IncomePercent  float64 `json:"income_percent"`
}

type contractInvestorAmountInput struct {
	InvestorID    string  `json:"investor_id"`
	Amount        Money   `json:"amount"`
	Share         float64 `json:"share,omitempty"`
	IncomePercent float64 `json:"income_percent,omitempty"`
}

func normalizedIncomePercent(percent float64) float64 {
	if percent <= 0 {
		return 100
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func contractInvestorTotalFunded(contract *Contract, allocs []ContractInvestorAllocation) Money {
	total := contract.InvestorFunded
	if total > 0 {
		return total
	}
	for _, alloc := range allocs {
		total += alloc.Amount
	}
	return total
}

func allocationIncomeWeight(alloc ContractInvestorAllocation, totalFunded Money) float64 {
	if totalFunded <= 0 {
		return 0
	}
	return float64(alloc.Amount) / float64(totalFunded) * normalizedIncomePercent(alloc.IncomePercent) / 100
}

func allocationFundingWeight(alloc ContractInvestorAllocation, totalFunded Money) float64 {
	if totalFunded <= 0 {
		return 0
	}
	return float64(alloc.Amount) / float64(totalFunded)
}

func contractPrincipalAmount(contract *Contract) Money {
	if contract == nil {
		return 0
	}
	return contract.TotalAmount - contract.Commission
}

func normalizedContractInvestorAllocations(contract *Contract) []ContractInvestorAllocation {
	if contract == nil {
		return nil
	}
	if len(contract.InvestorAllocations) > 0 {
		out := make([]ContractInvestorAllocation, len(contract.InvestorAllocations))
		copy(out, contract.InvestorAllocations)
		return out
	}
	if contract.InvestorID != "" && contract.InvestorFunded > 0 {
		incomePercent := contract.InvestorIncomePercent
		if incomePercent <= 0 {
			incomePercent = 100
		}
		return []ContractInvestorAllocation{{
			InvestorID:    contract.InvestorID,
			Amount:        contract.InvestorFunded,
			IncomePercent: incomePercent,
		}}
	}
	return nil
}

func migrateContractInvestorAllocations(contract *Contract) {
	if contract == nil {
		return
	}
	if len(contract.InvestorAllocations) == 0 && contract.InvestorID != "" && contract.InvestorFunded > 0 {
		incomePercent := contract.InvestorIncomePercent
		if incomePercent <= 0 {
			incomePercent = 100
		}
		contract.InvestorAllocations = []ContractInvestorAllocation{{
			InvestorID:    contract.InvestorID,
			Amount:        contract.InvestorFunded,
			IncomePercent: incomePercent,
		}}
	}
	for i := range contract.InvestorAllocations {
		contract.InvestorAllocations[i].IncomePercent = normalizedIncomePercent(contract.InvestorAllocations[i].IncomePercent)
	}
	syncContractInvestorSummary(contract)
}

func syncContractInvestorSummary(contract *Contract) {
	if contract == nil {
		return
	}
	allocs := contract.InvestorAllocations
	var total Money
	for _, alloc := range allocs {
		total += alloc.Amount
	}
	contract.InvestorFunded = total
	principal := contractPrincipalAmount(contract)
	if principal > 0 && total > 0 {
		contract.InvestorShare = float64(total) * 100 / float64(principal)
	} else if len(allocs) == 0 {
		contract.InvestorShare = 0
		contract.InvestorFunded = 0
		contract.InvestorID = ""
	}
	if len(allocs) == 1 {
		contract.InvestorID = allocs[0].InvestorID
	} else if len(allocs) == 0 {
		contract.InvestorID = ""
	}
	contract.InvestorIncomePercent = contractInvestorIncomePercent(contract)
}

func contractInvestorIncomePercent(contract *Contract) float64 {
	allocs := normalizedContractInvestorAllocations(contract)
	if len(allocs) == 0 {
		return 0
	}
	totalFunded := contractInvestorTotalFunded(contract, allocs)
	var weight float64
	for _, alloc := range allocs {
		weight += allocationIncomeWeight(alloc, totalFunded)
	}
	return weight * 100
}

func contractInvestorSharePercent(contract *Contract) float64 {
	if contract == nil {
		return 0
	}
	principal := contractPrincipalAmount(contract)
	if principal > 0 && contract.InvestorFunded > 0 {
		return float64(contract.InvestorFunded) * 100 / float64(principal)
	}
	return contract.InvestorShare
}

func (s *Store) resolveContractInvestorAllocations(
	user *User,
	principal Money,
	inputs []contractInvestorAmountInput,
	legacyInvestorID string,
	legacyShare float64,
	legacyIncomePercent float64,
) ([]ContractInvestorAllocation, error) {
	if principal <= 0 {
		return nil, errors.New("principal must be positive to allocate investor funds")
	}
	if len(inputs) > 0 {
		seen := map[string]struct{}{}
		out := make([]ContractInvestorAllocation, 0, len(inputs))
		var total Money
		for i, input := range inputs {
			investorID := strings.TrimSpace(input.InvestorID)
			if investorID == "" {
				return nil, fmt.Errorf("investor_allocations[%d].investor_id is required", i)
			}
			if _, ok := seen[investorID]; ok {
				return nil, fmt.Errorf("investor %s is listed more than once", investorID)
			}
			seen[investorID] = struct{}{}
			investor := s.Investors[investorID]
			if investor == nil {
				return nil, fmt.Errorf("investor_id %s does not exist", investorID)
			}
			if !s.investorAccessibleLocked(user, investor) {
				return nil, errors.New("investor belongs to another seller")
			}
			amount := input.Amount
			if amount <= 0 {
				share := input.Share
				if share <= 0 {
					return nil, fmt.Errorf("investor_allocations[%d].amount must be positive", i)
				}
				if share > 100 {
					return nil, errors.New("investor_allocations share cannot be above 100")
				}
				amount = Money(math.Round(float64(principal) * share / 100))
			}
			if amount <= 0 {
				return nil, fmt.Errorf("investor_allocations[%d].amount must be positive", i)
			}
			if investor.Balance < amount {
				return nil, fmt.Errorf("investor %s balance is not enough", investor.Name)
			}
			out = append(out, ContractInvestorAllocation{
				InvestorID:    investorID,
				Amount:        amount,
				IncomePercent: normalizedIncomePercent(input.IncomePercent),
			})
			total += amount
		}
		if total > principal {
			return nil, errors.New("total investor amount exceeds contract principal")
		}
		return out, nil
	}

	legacyInvestorID = strings.TrimSpace(legacyInvestorID)
	if legacyInvestorID == "" {
		return nil, nil
	}
	investor := s.Investors[legacyInvestorID]
	if investor == nil {
		return nil, errors.New("investor_id does not exist")
	}
	if !s.investorAccessibleLocked(user, investor) {
		return nil, errors.New("investor belongs to another seller")
	}
	if legacyShare <= 0 {
		legacyShare = 100
	}
	if legacyShare > 100 {
		return nil, errors.New("investor_share cannot be above 100")
	}
	amount := Money(math.Round(float64(principal) * legacyShare / 100))
	if amount <= 0 {
		return nil, errors.New("investor amount must be positive")
	}
	if investor.Balance < amount {
		return nil, errors.New("investor balance is not enough")
	}
	return []ContractInvestorAllocation{{
		InvestorID:    legacyInvestorID,
		Amount:        amount,
		IncomePercent: normalizedIncomePercent(legacyIncomePercent),
	}}, nil
}

func (s *Store) fundContractInvestorsLocked(allocations []ContractInvestorAllocation, now time.Time) error {
	for _, alloc := range allocations {
		investor := s.Investors[alloc.InvestorID]
		if investor == nil {
			return fmt.Errorf("investor %s not found", alloc.InvestorID)
		}
		if investor.Balance < alloc.Amount {
			return fmt.Errorf("investor %s balance is not enough", investor.Name)
		}
		investor.Balance -= alloc.Amount
		investor.UpdatedAt = now
	}
	return nil
}

func (s *Store) creditContractInvestorsLocked(contract *Contract, summary paymentSummary, paidAt time.Time) {
	allocs := normalizedContractInvestorAllocations(contract)
	if len(allocs) == 0 {
		return
	}
	totalFunded := contractInvestorTotalFunded(contract, allocs)
	if totalFunded <= 0 {
		return
	}
	var incomeWeightSum float64
	for _, alloc := range allocs {
		incomeWeightSum += allocationIncomeWeight(alloc, totalFunded)
	}
	for _, alloc := range allocs {
		investor := s.Investors[alloc.InvestorID]
		if investor == nil {
			continue
		}
		fundingWeight := allocationFundingWeight(alloc, totalFunded)
		principalReturn := Money(math.Round(float64(summary.PrincipalPaid) * fundingWeight))
		incomeShare := 0.0
		if incomeWeightSum > 0 {
			incomeShare = allocationIncomeWeight(alloc, totalFunded) / incomeWeightSum
		}
		income := Money(math.Round(float64(summary.InvestorIncome) * incomeShare))
		investor.Balance += principalReturn + income
		if income > 0 {
			investor.EarnedBalance += income
		}
		investor.UpdatedAt = paidAt
	}
}

func contractInvestorDetails(store *Store, contract *Contract) []map[string]any {
	allocs := normalizedContractInvestorAllocations(contract)
	out := make([]map[string]any, 0, len(allocs))
	for _, alloc := range allocs {
		item := map[string]any{
			"investor_id":    alloc.InvestorID,
			"amount":         alloc.Amount,
			"income_percent": alloc.IncomePercent,
		}
		if investor := store.Investors[alloc.InvestorID]; investor != nil {
			item["name"] = investor.Name
			item["email"] = investor.Email
		}
		out = append(out, item)
	}
	return out
}

func migrateAllContractInvestors(store *Store) {
	for _, contract := range store.Contracts {
		migrateContractInvestorAllocations(contract)
	}
}
