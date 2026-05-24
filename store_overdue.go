package main

import (
	"math"
	"time"
)

// refreshOverdueLocked updates schedule penalties and contract status for overdue items.
// Returns true if any entity was mutated (caller may persist).
func (s *Store) refreshOverdueLocked(contractID string) bool {
	now := time.Now().UTC()
	contract := s.Contracts[contractID]
	dirty := false
	hasOverdue := false
	for _, item := range s.Schedules {
		if item.ContractID != contractID || item.Status == "paid" {
			continue
		}
		due, err := time.Parse("2006-01-02", item.DueDate)
		if err != nil || !due.Before(now) {
			continue
		}
		newDays := int(now.Sub(due).Hours() / 24)
		newPenalty := Money(math.Round(float64(item.TotalAmount) * 0.001 * float64(newDays)))
		if item.DaysOverdue != newDays || item.PenaltyAmount != newPenalty {
			item.DaysOverdue = newDays
			item.PenaltyAmount = newPenalty
			dirty = true
		}
		if item.Status == "pending" {
			item.Status = "overdue"
			dirty = true
		}
		hasOverdue = true
	}
	if contract != nil && contract.Status == "active" && hasOverdue {
		contract.Status = "overdue"
		contract.UpdatedAt = now
		dirty = true
	}
	return dirty
}

func (s *Store) refreshOverdueForUserLocked(user *User) bool {
	if user == nil {
		return false
	}
	dirty := false
	for contractID, contract := range s.Contracts {
		if user.Role == "buyer" {
			if contract.ClientID != user.ID {
				continue
			}
		} else if !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		if s.refreshOverdueLocked(contractID) {
			dirty = true
		}
	}
	return dirty
}

// persistOverdueRefreshLocked refreshes overdue state only; caller must persist (prefer App.refreshOverduePersist).
func (s *Store) persistOverdueRefreshLocked(user *User) error {
	s.refreshOverdueForUserLocked(user)
	return nil
}
