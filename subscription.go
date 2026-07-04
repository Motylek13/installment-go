package main

import (
	"net/http"
	"strings"
	"time"
)

const (
	subscriptionPriceRub  = 500
	subscriptionTrialLimit = 3
	subscriptionPlan      = "monthly"
)

func subscriptionApplies(user *User) bool {
	if user == nil || isAdmin(user) {
		return false
	}
	if user.SubscriptionFree {
		return false
	}
	return user.Role == "seller"
}

func hasActiveSubscription(user *User) bool {
	if user == nil || !subscriptionApplies(user) {
		return true
	}
	if user.IsTest || isTestEmail(user.Email) || isAdmin(user) {
		return true
	}
	if user.SubscriptionPaidUntil == nil {
		return false
	}
	return user.SubscriptionPaidUntil.After(time.Now().UTC())
}

func (s *Store) sellerContractCountLocked(user *User) int {
	count := 0
	for _, contract := range s.Contracts {
		if s.userOwnsMerchantLocked(user, contract.MerchantID) {
			count++
		}
	}
	return count
}

func (a *App) subscriptionStatus(user *User) map[string]any {
	status := map[string]any{
		"applies":                   subscriptionApplies(user),
		"active":                    false,
		"price_rub":                 subscriptionPriceRub,
		"plan":                      subscriptionPlan,
		"trial_contracts_limit":     subscriptionTrialLimit,
		"trial_contracts_used":      0,
		"trial_contracts_remaining": subscriptionTrialLimit,
		"paid_until":                nil,
	}
	if !subscriptionApplies(user) {
		status["active"] = true
		for k, v := range paymentProviderInfo() {
			status[k] = v
		}
		return status
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	return a.store.subscriptionStatusLocked(user)
}

func (s *Store) subscriptionStatusLocked(user *User) map[string]any {
	status := map[string]any{
		"applies":                   subscriptionApplies(user),
		"active":                    false,
		"price_rub":                 subscriptionPriceRub,
		"plan":                      subscriptionPlan,
		"trial_contracts_limit":     subscriptionTrialLimit,
		"trial_contracts_used":      0,
		"trial_contracts_remaining": subscriptionTrialLimit,
		"paid_until":                nil,
	}
	if !subscriptionApplies(user) {
		status["active"] = true
		for k, v := range paymentProviderInfo() {
			status[k] = v
		}
		return status
	}
	found := s.Users[user.ID]
	if found == nil {
		found = user
	}
	status["active"] = hasActiveSubscription(found)
	used := s.sellerContractCountLocked(found)
	if found.SubscriptionPaidUntil != nil && found.SubscriptionPaidUntil.After(time.Now().UTC()) {
		status["paid_until"] = found.SubscriptionPaidUntil
	}
	status["trial_contracts_used"] = used
	remaining := subscriptionTrialLimit - used
	if remaining < 0 {
		remaining = 0
	}
	status["trial_contracts_remaining"] = remaining
	status["trial_available"] = remaining > 0
	status["can_create_contract"] = hasActiveSubscription(found) || remaining > 0
	status["can_use_global_client_search"] = hasActiveSubscription(found)
	status["can_manage_catalog"] = hasActiveSubscription(found)
	for k, v := range paymentProviderInfo() {
		status[k] = v
	}
	return status
}

func (a *App) writeSubscriptionRequired(w http.ResponseWriter, message string) {
	writeJSON(w, http.StatusPaymentRequired, map[string]any{
		"error":     "subscription_required",
		"message":   message,
		"price_rub": subscriptionPriceRub,
		"plan":      subscriptionPlan,
	})
}

func (a *App) requirePaidSubscription(w http.ResponseWriter, user *User, message string) bool {
	if !subscriptionApplies(user) || hasActiveSubscription(user) {
		return true
	}
	if message == "" {
		message = "Оформите тариф 500 ₽/мес для доступа к этой функции"
	}
	a.writeSubscriptionRequired(w, message)
	return false
}

func (a *App) checkTrialContractCreate(w http.ResponseWriter, user *User, clientID string, client ClientInput) bool {
	if !subscriptionApplies(user) || hasActiveSubscription(user) {
		return true
	}
	a.store.mu.RLock()
	used := a.store.sellerContractCountLocked(user)
	a.store.mu.RUnlock()
	if used >= subscriptionTrialLimit {
		a.writeSubscriptionRequired(w, "Пробный лимит исчерпан: доступно 3 договора. Оформите тариф 500 ₽/мес.")
		return false
	}
	linkedID := strings.TrimSpace(clientID)
	if linkedID == "" {
		linkedID = strings.TrimSpace(client.ID)
	}
	if linkedID != "" {
		a.writeSubscriptionRequired(w, "На пробном тарифе клиент вводится вручную, без поиска по базе.")
		return false
	}
	if strings.TrimSpace(client.FirstName) == "" || strings.TrimSpace(client.LastName) == "" {
		writeError(w, http.StatusBadRequest, "укажите имя и фамилию клиента")
		return false
	}
	return true
}

func (a *App) handleSubscription(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) == 2 && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, a.subscriptionStatus(user))
		return
	}
	if len(parts) == 3 && parts[2] == "pay" && r.Method == http.MethodPost {
		a.subscriptionPay(w, r, user)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) subscriptionPay(w http.ResponseWriter, r *http.Request, user *User) {
	if !subscriptionApplies(user) {
		writeError(w, http.StatusBadRequest, "тариф нужен только продавцам")
		return
	}
	var req struct {
		Months int `json:"months"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if !decode(w, r, &req) {
			return
		}
	}
	if req.Months <= 0 {
		req.Months = 1
	}
	if a.subscriptionPayWithYooKassa(w, user, req.Months) {
		return
	}
	if isProduction() {
		writeError(w, http.StatusServiceUnavailable, "оплата подписки доступна только через ЮKassa")
		return
	}
	amount := subscriptionPriceRub * req.Months
	a.store.mu.Lock()
	found := a.store.Users[user.ID]
	if found == nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	now := time.Now().UTC()
	a.store.extendSubscriptionLocked(found, req.Months, now)
	if err := a.store.saveLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	userCopy := *found
	a.store.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"message":          "Подписка активирована (режим без ЮKassa)",
		"amount_rub":       amount,
		"paid_until":       found.SubscriptionPaidUntil,
		"subscription":     a.subscriptionStatus(&userCopy),
		"yookassa_enabled": false,
	})
}
