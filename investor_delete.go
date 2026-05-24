package main

import (
	"errors"
	"fmt"
	"strings"
)

func (s *Store) investorContractNumbersLocked(investorID string) []string {
	seen := map[string]bool{}
	var numbers []string
	for _, contract := range s.Contracts {
		linked := contract.InvestorID == investorID
		if !linked {
			for _, alloc := range normalizedContractInvestorAllocations(contract) {
				if alloc.InvestorID == investorID {
					linked = true
					break
				}
			}
		}
		if !linked || seen[contract.ID] {
			continue
		}
		seen[contract.ID] = true
		numbers = append(numbers, contract.Number)
	}
	return numbers
}

func (s *Store) investorDeleteBlockReasonLocked(investorID string) string {
	if investorID == "" {
		return "не указан инвестор"
	}
	investor := s.Investors[investorID]
	if investor == nil {
		return "инвестор не найден"
	}
	if numbers := s.investorContractNumbersLocked(investorID); len(numbers) > 0 {
		if len(numbers) > 5 {
			numbers = append(numbers[:5], "…")
		}
		return fmt.Sprintf("указан в договорах %s", strings.Join(numbers, ", "))
	}
	if exposure := s.investorActiveExposureLocked(investorID); exposure > 0 {
		return fmt.Sprintf("в активных договорах остаётся %s — закройте договоры или снимите инвестора", formatRublesDisplay(exposure))
	}
	if investor.Balance > 0 || investor.EarnedBalance > 0 {
		return fmt.Sprintf("на счёте осталось %s — сначала оформите выплату", formatRublesDisplay(investor.Balance))
	}
	return ""
}

func (s *Store) deleteInvestorLocked(investorID string) error {
	if investorID == "" {
		return errors.New("investor id is required")
	}
	investor := s.Investors[investorID]
	if investor == nil {
		return errors.New("investor not found")
	}
	if reason := s.investorDeleteBlockReasonLocked(investorID); reason != "" {
		return fmt.Errorf("нельзя удалить: %s", reason)
	}
	delete(s.Investors, investorID)
	if s.InvestorPayouts != nil {
		for id, payout := range s.InvestorPayouts {
			if payout.InvestorID == investorID {
				delete(s.InvestorPayouts, id)
			}
		}
	}
	return nil
}
