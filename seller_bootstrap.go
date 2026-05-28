package main

import (
	"net/http"
	"sort"
)

func statIntFromMap(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func bootstrapSlimRequested(r *http.Request) bool {
	slim := r.URL.Query().Get("slim")
	if slim == "0" || slim == "false" {
		return false
	}
	return true
}

func (a *App) handleSeller(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if user.Role != "seller" {
		writeError(w, http.StatusForbidden, "only for sellers")
		return
	}
	if len(parts) != 3 || parts[2] != "bootstrap" || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	days, err := parseNotificationDays(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "days must be a positive number")
		return
	}
	forecastMonths := parseForecastMonths(r)
	slim := bootstrapSlimRequested(r)

	a.refreshOverduePersist(user)

	a.store.mu.RLock()
	defer a.store.mu.RUnlock()

	clientsAll := a.store.clientsListForSellerLocked(user)

	merchants := make([]*Merchant, 0)
	for _, merchant := range a.store.Merchants {
		if a.store.userOwnsMerchantLocked(user, merchant.ID) {
			merchants = append(merchants, merchantPublic(merchant))
		}
	}
	sort.Slice(merchants, func(i, j int) bool { return merchants[i].CreatedAt.After(merchants[j].CreatedAt) })

	investors := make([]map[string]any, 0)
	for _, investor := range a.store.Investors {
		if a.store.investorAccessibleLocked(user, investor) {
			investors = append(investors, investorAPIPayloadLocked(a.store, investor, user, forecastMonths))
		}
	}

	products := make([]*Product, 0)
	for _, product := range a.store.Products {
		if a.store.userOwnsMerchantLocked(user, product.MerchantID) {
			products = append(products, product)
		}
	}

	stats := a.store.computeStatsOverviewLocked(user)
	merchant := a.sellerMerchantLocked(user)
	yookassa := a.yookassaSettingsPayload(merchant)
	telegramBot := a.telegramSettingsPayload(merchant, user)
	clientReminders := a.clientReminderSettingsPayload(merchant)

	sellerEarnings := a.store.aggregateSellerEarningsLocked(user)
	investorsLifetime, investorsByMonth, investorsEarnings := a.store.aggregateAllInvestorsEarningsLocked(user)

	payload := map[string]any{
		"slim":      slim,
		"merchants": merchants,
		"investors":           investors,
		"products":            products,
		"stats":               stats,
		"notifications":       a.store.buildNotificationsLocked(user, days),
		"reviews":             a.store.sellerReviewsLocked(user),
		"yookassa_settings":   yookassa,
		"telegram_settings":       telegramBot,
		"client_reminder_settings": clientReminders,
		"platform_features":        a.store.platformFeaturesLocked(),
		"team_access":              a.store.teamAccessPayloadLocked(user, merchant),
		"investor_overview":   a.store.computeInvestorsOverviewLocked(user, forecastMonths),
		"monthly_analytics":   a.store.sellerMonthlyAnalyticsLocked(user, 6),
		"subscription":        a.store.subscriptionStatusLocked(user),
		"earnings": map[string]any{
			"seller": map[string]any{
				"lifetime": sellerEarnings.Lifetime,
				"by_month": sellerEarnings.ByMonth,
			},
			"investors": map[string]any{
				"lifetime_total": investorsLifetime,
				"by_month_total": monthRowsFromMap(investorsByMonth),
				"items":          investorsEarnings,
			},
		},
	}

	if slim {
		clientsCount := len(clientsAll)
		contractsCount := statIntFromMap(stats, "contracts")
		paymentsCount := statIntFromMap(stats, "payments")
		if a.store.useDB && entityRowReadsPrimary() {
			if idx, ok := a.store.sellerCountsFromEntityDB(user); ok {
				if idx.Clients > 0 {
					clientsCount = idx.Clients
				}
				if idx.Contracts > 0 {
					contractsCount = idx.Contracts
				}
				if idx.Payments > 0 {
					paymentsCount = idx.Payments
				}
			}
		} else if a.store.useDB && entityTablesEnabled() {
			if idx, ok := a.store.sellerCountsFromIndexDB(user); ok {
				if idx.Clients > 0 {
					clientsCount = idx.Clients
				}
				if idx.Contracts > 0 {
					contractsCount = idx.Contracts
				}
				if idx.Payments > 0 {
					paymentsCount = idx.Payments
				}
			}
		}
		payload["clients_count"] = clientsCount
		payload["recent_clients"] = a.store.recentClientsListForSellerLocked(user, 15)
		payload["recent_contracts"] = a.store.recentContractsForUserLocked(user, 10)
		payload["recent_payments"] = a.store.recentPaymentsForUserLocked(user, 10)
		payload["contracts_count"] = contractsCount
		payload["payments_count"] = paymentsCount
	} else {
		payload["clients"] = clientsAll
		contracts := make([]*Contract, 0)
		for _, contract := range a.store.Contracts {
			if a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
				contracts = append(contracts, contract)
			}
		}
		sort.Slice(contracts, func(i, j int) bool { return contracts[i].CreatedAt.After(contracts[j].CreatedAt) })

		payments := make([]*Payment, 0)
		for _, payment := range a.store.Payments {
			contract := a.store.Contracts[payment.ContractID]
			if contract != nil && a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
				payments = append(payments, payment)
			}
		}
		sort.Slice(payments, func(i, j int) bool { return payments[i].CreatedAt.After(payments[j].CreatedAt) })
		payload["contracts"] = contracts
		payload["payments"] = payments
	}

	writeJSON(w, http.StatusOK, payload)
}

func (s *Store) sellerReviewsLocked(user *User) []*ClientReview {
	reviews := make([]*ClientReview, 0)
	for _, review := range s.ClientReviews {
		merchant := s.Merchants[review.MerchantID]
		client := s.Users[review.ClientID]
		if !s.visibleMerchantLocked(user, merchant) || !s.visibleClientLocked(user, client) {
			continue
		}
		reviews = append(reviews, review)
	}
	sort.Slice(reviews, func(i, j int) bool { return reviews[i].CreatedAt.After(reviews[j].CreatedAt) })
	return reviews
}
