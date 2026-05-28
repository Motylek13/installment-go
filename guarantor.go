package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Guarantor — поручитель по договору (один на договор).
type Guarantor struct {
	ID                  string    `json:"id"`
	ContractID          string    `json:"contract_id"`
	FirstName           string    `json:"first_name"`
	LastName            string    `json:"last_name"`
	Phone               string    `json:"phone,omitempty"`
	Phones              []string  `json:"phones,omitempty"`
	Passport            string    `json:"passport,omitempty"`
	PassportIssuedBy    string    `json:"passport_issued_by,omitempty"`
	PassportIssueDate   string    `json:"passport_issue_date,omitempty"`
	RegistrationAddress string    `json:"registration_address,omitempty"`
	Address             string    `json:"address,omitempty"`
	BirthDate           string    `json:"birth_date,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type GuarantorInput struct {
	FirstName           string   `json:"first_name"`
	LastName            string   `json:"last_name"`
	Phone               string   `json:"phone"`
	Phones              []string `json:"phones"`
	Passport            string   `json:"passport"`
	PassportIssuedBy    string   `json:"passport_issued_by"`
	PassportIssueDate   string   `json:"passport_issue_date"`
	RegistrationAddress string   `json:"registration_address"`
	Address             string   `json:"address"`
	BirthDate           string   `json:"birth_date"`
}

func (s *Store) ensureGuarantorMaps() {
	if s.Guarantors == nil {
		s.Guarantors = map[string]*Guarantor{}
	}
}

func guarantorInputHasData(in GuarantorInput) bool {
	return strings.TrimSpace(in.FirstName) != "" ||
		strings.TrimSpace(in.LastName) != "" ||
		strings.TrimSpace(in.Phone) != "" ||
		len(in.Phones) > 0 ||
		strings.TrimSpace(in.Passport) != "" ||
		strings.TrimSpace(in.PassportIssuedBy) != "" ||
		strings.TrimSpace(in.PassportIssueDate) != "" ||
		strings.TrimSpace(in.RegistrationAddress) != "" ||
		strings.TrimSpace(in.Address) != "" ||
		strings.TrimSpace(in.BirthDate) != ""
}

func splitPersonName(fullName string) (string, string) {
	fullName = strings.TrimSpace(fullName)
	if fullName == "" {
		return "", ""
	}
	parts := strings.Fields(fullName)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func applyGuarantorInput(g *Guarantor, in GuarantorInput) error {
	rawCount := 0
	for _, p := range in.Phones {
		if normalizePhone(strings.TrimSpace(p)) != "" {
			rawCount++
		}
	}
	if rawCount == 0 && normalizePhone(in.Phone) != "" {
		rawCount = 1
	}
	if rawCount > maxClientPhones {
		return errors.New("не более 5 номеров телефона поручителя")
	}
	phones := normalizeClientPhones(in.Phones, in.Phone)
	if strings.TrimSpace(in.FirstName) != "" {
		g.FirstName = strings.TrimSpace(in.FirstName)
	}
	if strings.TrimSpace(in.LastName) != "" {
		g.LastName = strings.TrimSpace(in.LastName)
	}
	g.Phones = phones
	if len(phones) > 0 {
		g.Phone = phones[0]
	} else {
		g.Phone = ""
	}
	g.Passport = strings.TrimSpace(in.Passport)
	g.PassportIssuedBy = strings.TrimSpace(in.PassportIssuedBy)
	g.PassportIssueDate = strings.TrimSpace(in.PassportIssueDate)
	g.RegistrationAddress = strings.TrimSpace(in.RegistrationAddress)
	g.Address = ""
	g.BirthDate = strings.TrimSpace(in.BirthDate)
	g.UpdatedAt = time.Now().UTC()
	return nil
}

func (s *Store) guarantorByContractIDLocked(contractID string) *Guarantor {
	for _, g := range s.Guarantors {
		if g.ContractID == contractID {
			return g
		}
	}
	return nil
}

func (s *Store) upsertGuarantorForContractLocked(contractID string, in GuarantorInput) (*Guarantor, error) {
	if !guarantorInputHasData(in) {
		existing := s.guarantorByContractIDLocked(contractID)
		if existing != nil {
			delete(s.Guarantors, existing.ID)
		}
		return nil, nil
	}
	if strings.TrimSpace(in.FirstName) == "" && strings.TrimSpace(in.LastName) == "" {
		return nil, errors.New("укажите имя или фамилию поручителя")
	}
	s.ensureGuarantorMaps()
	now := time.Now().UTC()
	g := s.guarantorByContractIDLocked(contractID)
	if g == nil {
		g = &Guarantor{
			ID:         newID(),
			ContractID: contractID,
			CreatedAt:  now,
		}
		s.Guarantors[g.ID] = g
	}
	if err := applyGuarantorInput(g, in); err != nil {
		return nil, err
	}
	return g, nil
}

func (s *Store) reconcileGuarantorsFromNotesLocked() int {
	s.ensureGuarantorMaps()
	fixed := 0
	for _, contract := range s.Contracts {
		if s.guarantorByContractIDLocked(contract.ID) != nil {
			continue
		}
		name, phone := parseGuarantorFromNotes(contract.Notes)
		if name == "" {
			continue
		}
		first, last := splitPersonName(name)
		_, _ = s.upsertGuarantorForContractLocked(contract.ID, GuarantorInput{
			FirstName: first,
			LastName:  last,
			Phone:     phone,
		})
		fixed++
	}
	return fixed
}

func (a *App) handleContractGuarantor(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	contractID := parts[2]
	if len(parts) != 4 || parts[3] != "guarantor" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	contract := a.store.Contracts[contractID]
	if contract == nil || !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
		writeError(w, http.StatusNotFound, "contract not found")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, a.store.guarantorByContractIDLocked(contractID))
		return
	}
	if r.Method == http.MethodPut || r.Method == http.MethodPatch {
		if !a.requirePaidSubscription(w, user, "Редактирование поручителя доступно по тарифу 500 ₽/мес") {
			return
		}
		if !a.store.requireMerchantPermLocked(w, user, contract.MerchantID, PermContractWrite) {
			return
		}
		var req GuarantorInput
		if !decode(w, r, &req) {
			return
		}
		g, err := a.store.upsertGuarantorForContractLocked(contractID, req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.store.recordEntityAuditLocked(r, user, contract.MerchantID, "contract", contract.ID, "updated",
			fmt.Sprintf("Обновлён поручитель по договору %s", contract.Number), nil)
		writeJSON(w, http.StatusOK, g)
		return
	}
	writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}
