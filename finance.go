package main

import (
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

type CashEntry struct {
	ID          string    `json:"id"`
	MerchantID  string    `json:"merchant_id"`
	UserID      string    `json:"user_id"`
	Kind        string    `json:"kind"` // in | out | transfer
	Amount      Money     `json:"amount"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type CashSettings struct {
	UserID         string    `json:"user_id"`
	OpeningBalance Money     `json:"opening_balance"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type CardEntry struct {
	ID          string    `json:"id"`
	MerchantID  string    `json:"merchant_id"`
	UserID      string    `json:"user_id"`
	Date        string    `json:"date"`
	Income      Money     `json:"income"`
	Expense     Money     `json:"expense"`
	CardLabel   string    `json:"card_label,omitempty"`
	Transfers   Money     `json:"transfers"`
	Notes       string    `json:"notes,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type DealAnalyticsRow struct {
	ContractID    string  `json:"contract_id"`
	Number        string  `json:"number"`
	ClientName    string  `json:"client_name"`
	ProductName   string  `json:"product_name"`
	DealDate      string  `json:"deal_date"`
	Cost          Money   `json:"cost"`
	Revenue       Money   `json:"revenue"`
	Expense       Money   `json:"expense"`
	MarginPercent float64 `json:"margin_percent"`
	Discount      Money   `json:"discount"`
	Spent         Money   `json:"spent"`
	TotalAmount   Money   `json:"total_amount"`
	Remaining     Money   `json:"remaining_amount"`
	Status        string  `json:"status"`
}

func (a *App) handleFinance(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	// parts = ["api", "finance", <sub>, ...]
	if len(parts) < 3 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch parts[2] {
	case "cash":
		a.handleFinanceCash(w, r, parts[3:], user)
	case "cards":
		a.handleFinanceCards(w, r, parts[3:], user)
	case "deals":
		a.handleFinanceDeals(w, r, parts[3:], user)
	case "messages":
		a.handleFinanceMessages(w, r, parts[3:], user)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) handleFinanceCash(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	switch {
	case len(parts) == 0 && r.Method == http.MethodGet:
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		writeJSON(w, http.StatusOK, a.store.cashOverviewLocked(user))
	case len(parts) == 0 && r.Method == http.MethodPost:
		if !a.requirePaidSubscription(w, user, "Касса доступна по тарифу 500 ₽/мес") {
			return
		}
		var req struct {
			Kind        string `json:"kind"`
			Amount      Money  `json:"amount"`
			Description string `json:"description"`
		}
		if !decode(w, r, &req) {
			return
		}
		req.Kind = strings.TrimSpace(strings.ToLower(req.Kind))
		if req.Kind != "in" && req.Kind != "out" && req.Kind != "transfer" {
			writeError(w, http.StatusBadRequest, "kind must be in, out or transfer")
			return
		}
		if !req.Amount.IsPositive() {
			writeError(w, http.StatusBadRequest, "amount must be positive")
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		merchant := a.store.merchantForSellerAccessLocked(user)
		if merchant == nil || !a.store.requireMerchantPermLocked(w, user, merchant.ID, PermFinance) {
			return
		}
		entry := a.store.addCashEntryLocked(user, req.Kind, req.Amount, req.Description)
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	case len(parts) == 1 && parts[0] == "opening" && r.Method == http.MethodPut:
		if !a.requirePaidSubscription(w, user, "Касса доступна по тарифу 500 ₽/мес") {
			return
		}
		var req struct {
			OpeningBalance Money `json:"opening_balance"`
		}
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		merchant := a.store.merchantForSellerAccessLocked(user)
		if merchant == nil || !a.store.requireMerchantPermLocked(w, user, merchant.ID, PermFinance) {
			return
		}
		settings := a.store.cashSettingsLocked(user.ID)
		settings.OpeningBalance = req.OpeningBalance
		settings.UpdatedAt = time.Now().UTC()
		a.store.CashSettings[user.ID] = settings
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, settings)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) handleFinanceCards(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	switch {
	case len(parts) == 0 && r.Method == http.MethodGet:
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		writeJSON(w, http.StatusOK, a.store.cardOverviewLocked(user))
	case len(parts) == 0 && r.Method == http.MethodPost:
		if !a.requirePaidSubscription(w, user, "Учёт карт доступен по тарифу 500 ₽/мес") {
			return
		}
		var req struct {
			Date      string `json:"date"`
			Income    Money  `json:"income"`
			Expense   Money  `json:"expense"`
			CardLabel string `json:"card_label"`
			Transfers Money  `json:"transfers"`
			Notes     string `json:"notes"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Date == "" {
			req.Date = time.Now().UTC().Format("2006-01-02")
		}
		if _, err := time.Parse("2006-01-02", req.Date); err != nil {
			writeError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
			return
		}
		if req.Income <= 0 && req.Expense <= 0 && req.Transfers <= 0 {
			writeError(w, http.StatusBadRequest, "income, expense or transfers required")
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		merchant := a.store.merchantForSellerAccessLocked(user)
		if merchant == nil || !a.store.requireMerchantPermLocked(w, user, merchant.ID, PermFinance) {
			return
		}
		entry := a.store.addCardEntryLocked(user, req.Date, req.Income, req.Expense, req.CardLabel, req.Transfers, req.Notes)
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) handleFinanceDeals(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 0 || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"month": month,
		"rows":  a.store.dealAnalyticsLocked(user, month),
		"totals": a.store.dealAnalyticsTotalsLocked(user, month),
	})
}

func (a *App) handleFinanceMessages(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 1 || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	contractID := parts[0]
	channel := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("channel")))
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	contract := a.store.Contracts[contractID]
	if contract == nil || !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
		writeError(w, http.StatusNotFound, "contract not found")
		return
	}
	client := a.store.Users[contract.ClientID]
	product := a.store.Products[contract.ProductID]
	schedule := a.store.scheduleByContractLocked(contractID)
	guarantor := a.store.guarantorByContractIDLocked(contractID)
	payload := buildMessageTemplates(contract, client, product, schedule, guarantor)
	if channel == "whatsapp" {
		writeJSON(w, http.StatusOK, map[string]any{"channel": "whatsapp", "text": payload.WhatsApp})
		return
	}
	if channel == "telegram" {
		writeJSON(w, http.StatusOK, map[string]any{"channel": "telegram", "text": payload.Telegram})
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

type messageTemplates struct {
	WhatsApp string `json:"whatsapp"`
	Telegram string `json:"telegram"`
}

func guarantorDisplay(g *Guarantor) (name, phone, passport, address string) {
	if g == nil {
		return "", "", "", ""
	}
	name = strings.TrimSpace(g.FirstName + " " + g.LastName)
	phones := normalizeClientPhones(g.Phones, g.Phone)
	if len(phones) > 0 {
		phone = strings.Join(phones, ", ")
	}
	passport = g.Passport
	address = g.RegistrationAddress
	return name, phone, passport, address
}

func buildMessageTemplates(contract *Contract, client *User, product *Product, schedule []*ScheduleItem, guarantor *Guarantor) messageTemplates {
	clientName := strings.TrimSpace(fmt.Sprintf("%s %s", clientFirst(client), clientLast(client)))
	guarantorName, guarantorPhone, guarantorPassport, guarantorAddr := guarantorDisplay(guarantor)
	if guarantorName == "" {
		guarantorName, guarantorPhone = parseGuarantorFromNotes(contract.Notes)
	}
	productName := "-"
	if product != nil {
		productName = product.Name
	}
	cost := Money(0)
	if product != nil {
		cost = product.Price
	}
	nextDue := nextScheduleDue(schedule)
	monthLabel := russianMonthYear(nextDue)
	remaining := contract.Remaining

	wa := strings.Builder{}
	wa.WriteString(fmt.Sprintf("Договор %s\n", contract.Number))
	if contract.StartDate != "" {
		wa.WriteString(fmt.Sprintf("Дата: %s\n", formatRussianDate(contract.StartDate)))
	}
	wa.WriteString(fmt.Sprintf("Покупатель: %s\n", clientName))
	if client != nil {
		if client.Address != "" || client.RegistrationAddress != "" {
			wa.WriteString(fmt.Sprintf("Адрес: %s\n", firstNonEmpty(client.Address, client.RegistrationAddress)))
		}
		if client.Phone != "" {
			wa.WriteString(fmt.Sprintf("Телефон: %s\n", client.Phone))
		}
	}
	if guarantorName != "" {
		wa.WriteString(fmt.Sprintf("Поручитель: %s", guarantorName))
		if guarantorPhone != "" {
			wa.WriteString(fmt.Sprintf(" (%s)", guarantorPhone))
		}
		wa.WriteString("\n")
		if guarantorPassport != "" {
			wa.WriteString(fmt.Sprintf("Паспорт поручителя: %s\n", guarantorPassport))
		}
		if guarantorAddr != "" {
			wa.WriteString(fmt.Sprintf("Адрес поручителя: %s\n", guarantorAddr))
		}
	}
	wa.WriteString(fmt.Sprintf("Товар: %s\n", productName))
	wa.WriteString(fmt.Sprintf("Закуп: %s ₽\n", formatRublesDisplay(cost)))
	wa.WriteString(fmt.Sprintf("Рассрочка: %s ₽\n", formatRublesDisplay(contract.TotalAmount)))
	wa.WriteString(fmt.Sprintf("Ежемесячно: %s ₽\n", formatRublesDisplay(contract.MonthlyPayment)))
	if nextDue != "" {
		wa.WriteString(fmt.Sprintf("Следующий платёж: %s\n", formatRussianDate(nextDue)))
	}
	wa.WriteString(fmt.Sprintf("Остаток: %s ₽ · срок %d мес.", formatRublesDisplay(remaining), contract.TermMonths))

	tg := strings.Builder{}
	tg.WriteString(clientName)
	if guarantorName != "" {
		tg.WriteString(fmt.Sprintf("\n%s", guarantorName))
	}
	tg.WriteString(fmt.Sprintf("\n%s ₽", formatRublesDisplay(remaining)))
	if monthLabel != "" {
		tg.WriteString(fmt.Sprintf("\nкрупно оформлен до %s", monthLabel))
	}

	return messageTemplates{WhatsApp: strings.TrimSpace(wa.String()), Telegram: strings.TrimSpace(tg.String())}
}

func clientFirst(client *User) string {
	if client == nil {
		return ""
	}
	return client.FirstName
}

func clientLast(client *User) string {
	if client == nil {
		return ""
	}
	return client.LastName
}

func parseGuarantorFromNotes(notes string) (string, string) {
	notes = strings.TrimSpace(notes)
	if notes == "" {
		return "", ""
	}
	re := regexp.MustCompile(`(?i)Поручитель:\s*([^(\n]+)(?:\s*\(([^)]+)\))?`)
	m := re.FindStringSubmatch(notes)
	if len(m) < 2 {
		return "", ""
	}
	name := strings.TrimSpace(m[1])
	phone := ""
	if len(m) > 2 {
		phone = strings.TrimSpace(m[2])
	}
	return name, phone
}

func nextScheduleDue(schedule []*ScheduleItem) string {
	for _, item := range schedule {
		if item.Status != "paid" {
			return item.DueDate
		}
	}
	return ""
}

func russianMonthYear(isoDate string) string {
	t, err := time.Parse("2006-01-02", isoDate)
	if err != nil {
		return ""
	}
	months := []string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"}
	return fmt.Sprintf("%s %d г.", months[int(t.Month())-1], t.Year())
}

func formatRussianDate(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	months := []string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}
	return fmt.Sprintf("%d %s %d", t.Day(), months[int(t.Month())-1], t.Year())
}

func (s *Store) cashSettingsLocked(userID string) *CashSettings {
	if s.CashSettings == nil {
		s.CashSettings = map[string]*CashSettings{}
	}
	settings := s.CashSettings[userID]
	if settings == nil {
		settings = &CashSettings{UserID: userID, OpeningBalance: 0, UpdatedAt: time.Now().UTC()}
		s.CashSettings[userID] = settings
	}
	return settings
}

func (s *Store) addCashEntryLocked(user *User, kind string, amount Money, description string) *CashEntry {
	merchant := s.merchantForUserLocked(user.ID)
	merchantID := ""
	if merchant != nil {
		merchantID = merchant.ID
	}
	now := time.Now().UTC()
	entry := &CashEntry{
		ID:          newID(),
		MerchantID:  merchantID,
		UserID:      user.ID,
		Kind:        kind,
		Amount:      amount,
		Description: strings.TrimSpace(description),
		CreatedAt:   now,
	}
	if s.CashEntries == nil {
		s.CashEntries = map[string]*CashEntry{}
	}
	s.CashEntries[entry.ID] = entry
	return entry
}

func (s *Store) cashOverviewLocked(user *User) map[string]any {
	settings := s.cashSettingsLocked(user.ID)
	var taken, deposited, transfers Money
	entries := make([]*CashEntry, 0)
	for _, entry := range s.CashEntries {
		if entry.UserID != user.ID {
			continue
		}
		entries = append(entries, entry)
		switch entry.Kind {
		case "in":
			deposited += entry.Amount
		case "out":
			taken += entry.Amount
		case "transfer":
			transfers += entry.Amount
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].CreatedAt.After(entries[j].CreatedAt) })

	balance := settings.OpeningBalance + deposited - taken - transfers

	active, closed, overdue := 0, 0, 0
	var todayPlan, todayFact Money
	todayPlanCount, todayFactCount := 0, 0
	now := time.Now().UTC()
	today := now.Format("2006-01-02")

	for _, contract := range s.Contracts {
		if !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		switch contract.Status {
		case "completed":
			closed++
		case "overdue":
			overdue++
			active++
		case "active":
			active++
		}
		for _, item := range s.Schedules {
			if item.ContractID != contract.ID || item.Status == "paid" {
				continue
			}
			if item.DueDate == today {
				todayPlan += item.TotalAmount + item.PenaltyAmount - item.PaidAmount
				todayPlanCount++
			}
		}
	}
	for _, payment := range s.Payments {
		contract := s.Contracts[payment.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		if payment.PaidDate != nil && payment.PaidDate.Format("2006-01-02") == today && payment.Status == "completed" {
			todayFact += payment.Amount
			todayFactCount++
		}
	}

	return map[string]any{
		"opening_balance":    settings.OpeningBalance,
		"balance":            balance,
		"taken":              taken,
		"deposited":          deposited,
		"transfers":          transfers,
		"entries":            entries,
		"contracts_active":   active,
		"contracts_closed":   closed,
		"contracts_overdue":  overdue,
		"contracts_delta":    active - closed,
		"today_plan_amount":  todayPlan,
		"today_plan_count":   todayPlanCount,
		"today_fact_amount":  todayFact,
		"today_fact_count":   todayFactCount,
	}
}

func (s *Store) addCardEntryLocked(user *User, date string, income, expense Money, cardLabel string, transfers Money, notes string) *CardEntry {
	merchant := s.merchantForUserLocked(user.ID)
	merchantID := ""
	if merchant != nil {
		merchantID = merchant.ID
	}
	now := time.Now().UTC()
	entry := &CardEntry{
		ID:          newID(),
		MerchantID:  merchantID,
		UserID:      user.ID,
		Date:        date,
		Income:      income,
		Expense:     expense,
		CardLabel:   strings.TrimSpace(cardLabel),
		Transfers:   transfers,
		Notes:       strings.TrimSpace(notes),
		CreatedAt:   now,
	}
	if s.CardEntries == nil {
		s.CardEntries = map[string]*CardEntry{}
	}
	s.CardEntries[entry.ID] = entry
	return entry
}

func (s *Store) cardOverviewLocked(user *User) map[string]any {
	var totalIncome, totalExpense, totalTransfers Money
	entries := make([]*CardEntry, 0)
	for _, entry := range s.CardEntries {
		if entry.UserID != user.ID {
			continue
		}
		entries = append(entries, entry)
		totalIncome += entry.Income
		totalExpense += entry.Expense
		totalTransfers += entry.Transfers
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Date == entries[j].Date {
			return entries[i].CreatedAt.After(entries[j].CreatedAt)
		}
		return entries[i].Date > entries[j].Date
	})
	return map[string]any{
		"total_income":    totalIncome,
		"total_expense":   totalExpense,
		"total_transfers": totalTransfers,
		"net":             totalIncome - totalExpense - totalTransfers,
		"entries":         entries,
	}
}

func (s *Store) dealAnalyticsLocked(user *User, month string) []DealAnalyticsRow {
	rows := make([]DealAnalyticsRow, 0)
	for _, contract := range s.Contracts {
		if !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		if month != "" && !strings.HasPrefix(contract.StartDate, month) {
			continue
		}
		rows = append(rows, s.dealRowLocked(contract))
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].DealDate > rows[j].DealDate })
	return rows
}

func (s *Store) dealRowLocked(contract *Contract) DealAnalyticsRow {
	client := s.Users[contract.ClientID]
	product := s.Products[contract.ProductID]
	cost := Money(0)
	if product != nil {
		cost = product.Price
		if product.Cost > 0 {
			cost = product.Cost
		}
	}
	revenue := contract.Commission
	spent := Money(0)
	for _, payment := range s.Payments {
		if payment.ContractID != contract.ID {
			continue
		}
		revenue += payment.InstallmentIncome
		spent += payment.PrincipalPaid
	}
	if revenue == 0 {
		revenue = contract.TotalAmount - (cost - contract.DownPayment)
		if revenue < 0 {
			revenue = 0
		}
	}
	expense := cost
	margin := 0.0
	if cost > 0 {
		margin = math.Round(float64(revenue)/float64(cost)*10000) / 100
	}
	clientName := ""
	if client != nil {
		clientName = strings.TrimSpace(client.FirstName + " " + client.LastName)
	}
	productName := ""
	if product != nil {
		productName = product.Name
	}
	return DealAnalyticsRow{
		ContractID:    contract.ID,
		Number:        contract.Number,
		ClientName:    clientName,
		ProductName:   productName,
		DealDate:      contract.StartDate,
		Cost:          cost,
		Revenue:       revenue,
		Expense:       expense,
		MarginPercent: margin,
		Discount:      contract.DownPayment,
		Spent:         spent,
		TotalAmount:   contract.TotalAmount,
		Remaining:     contract.Remaining,
		Status:        contract.Status,
	}
}

func (s *Store) dealAnalyticsTotalsLocked(user *User, month string) map[string]any {
	rows := s.dealAnalyticsLocked(user, month)
	var revenue, cost, expense, discount, spent Money
	for _, row := range rows {
		revenue += row.Revenue
		cost += row.Cost
		expense += row.Expense
		discount += row.Discount
		spent += row.Spent
	}
	margin := 0.0
	if cost > 0 {
		margin = math.Round(float64(revenue)/float64(cost)*10000) / 100
	}
	return map[string]any{
		"contracts":      len(rows),
		"revenue":        revenue,
		"cost":           cost,
		"expense":        expense,
		"discount":       discount,
		"spent":          spent,
		"margin_percent": margin,
	}
}
