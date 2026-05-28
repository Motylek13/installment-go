package main

import (
	"net/http"
)

// PlatformFeatures holds feature flags that admins can toggle at runtime.
// All features default to true (enabled) when not explicitly set.
type PlatformFeatures struct {
	RegistrationOpen bool `json:"registration_open"`
	OAuthEnabled     bool `json:"oauth_enabled"`
	ScoringEnabled   bool `json:"scoring_enabled"`
	InvestorsEnabled bool `json:"investors_enabled"`
	ExcelEnabled     bool `json:"excel_enabled"`
	CashEnabled      bool `json:"cash_enabled"`
	CardsEnabled     bool `json:"cards_enabled"`
	DealsEnabled     bool `json:"deals_enabled"`
}

func defaultPlatformFeatures() *PlatformFeatures {
	return &PlatformFeatures{
		RegistrationOpen: false, // conservative default: registration closed
		OAuthEnabled:     true,
		ScoringEnabled:   true,
		InvestorsEnabled: true,
		ExcelEnabled:     true,
		CashEnabled:      true,
		CardsEnabled:     true,
		DealsEnabled:     true,
	}
}

func (a *App) handleAdminFeatures(w http.ResponseWriter, r *http.Request, user *User) {
	if !isAdmin(user) {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		writeJSON(w, http.StatusOK, a.store.platformFeaturesLocked())
	case http.MethodPatch:
		var req PlatformFeatures
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		if a.store.PlatformFeatures == nil {
			a.store.PlatformFeatures = defaultPlatformFeatures()
		}
		a.store.PlatformFeatures.RegistrationOpen = req.RegistrationOpen
		a.store.PlatformFeatures.OAuthEnabled = req.OAuthEnabled
		a.store.PlatformFeatures.ScoringEnabled = req.ScoringEnabled
		a.store.PlatformFeatures.InvestorsEnabled = req.InvestorsEnabled
		a.store.PlatformFeatures.ExcelEnabled = req.ExcelEnabled
		a.store.PlatformFeatures.CashEnabled = req.CashEnabled
		a.store.PlatformFeatures.CardsEnabled = req.CardsEnabled
		a.store.PlatformFeatures.DealsEnabled = req.DealsEnabled
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, a.store.PlatformFeatures)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Store) platformFeaturesLocked() *PlatformFeatures {
	if s.PlatformFeatures == nil {
		return defaultPlatformFeatures()
	}
	return s.PlatformFeatures
}
