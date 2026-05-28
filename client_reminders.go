package main

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type ClientReminderLog struct {
	ID         string    `json:"id"`
	MerchantID string    `json:"merchant_id"`
	ScheduleID string    `json:"schedule_id"`
	Channel    string    `json:"channel"`
	Kind       string    `json:"kind"`
	DueDate    string    `json:"due_date"`
	Status     string    `json:"status"`
	Error      string    `json:"error,omitempty"`
	SentAt     time.Time `json:"sent_at"`
}

type clientReminderMessages struct {
	SMS      string `json:"sms"`
	Telegram string `json:"telegram"`
	WhatsApp string `json:"whatsapp"`
}

type clientReminderSendResult struct {
	Channel string `json:"channel"`
	Status  string `json:"status"`
	Error   string `json:"error,omitempty"`
	URL     string `json:"url,omitempty"`
}

func defaultClientReminderDays(merchant *Merchant) int {
	if merchant == nil || merchant.ClientReminderDaysBefore <= 0 {
		return 3
	}
	return merchant.ClientReminderDaysBefore
}

func merchantReminderChannels(merchant *Merchant) []string {
	if merchant == nil || len(merchant.ClientReminderChannels) == 0 {
		return []string{"sms", "telegram"}
	}
	out := make([]string, 0, len(merchant.ClientReminderChannels))
	seen := map[string]bool{}
	for _, ch := range merchant.ClientReminderChannels {
		ch = strings.ToLower(strings.TrimSpace(ch))
		if ch == "" || seen[ch] {
			continue
		}
		seen[ch] = true
		out = append(out, ch)
	}
	return out
}

func (a *App) clientReminderSettingsPayload(merchant *Merchant) map[string]any {
	payload := map[string]any{
		"enabled":            false,
		"days_before":        3,
		"channels":           []string{"sms", "telegram"},
		"send_overdue":       false,
		"sms_configured":     smsEnabled(),
		"sms_provider":       smsProvider(),
		"telegram_bot_ready": false,
	}
	if merchant == nil {
		return payload
	}
	payload["enabled"] = merchant.ClientRemindersEnabled
	payload["days_before"] = defaultClientReminderDays(merchant)
	payload["channels"] = merchantReminderChannels(merchant)
	payload["send_overdue"] = merchant.ClientReminderSendOverdue
	payload["telegram_bot_ready"] = strings.TrimSpace(merchant.TelegramBotToken) != ""
	return payload
}

func (a *App) handleSettingsClientReminders(w http.ResponseWriter, r *http.Request, user *User) {
	if user.Role != "seller" && !isAdmin(user) {
		writeError(w, http.StatusForbidden, "только для продавцов")
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.store.mu.RLock()
		merchant := a.sellerMerchantLocked(user)
		payload := a.clientReminderSettingsPayload(merchant)
		a.store.mu.RUnlock()
		if merchant == nil {
			writeError(w, http.StatusNotFound, "магазин не найден")
			return
		}
		writeJSON(w, http.StatusOK, payload)
	case http.MethodPut, http.MethodPatch:
		var req struct {
			Enabled      *bool    `json:"enabled"`
			DaysBefore   *int     `json:"days_before"`
			Channels     []string `json:"channels"`
			SendOverdue  *bool    `json:"send_overdue"`
		}
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		merchant := a.sellerMerchantLocked(user)
		if merchant == nil {
			writeError(w, http.StatusNotFound, "магазин не найден")
			return
		}
		if !a.store.requireMerchantPermLocked(w, user, merchant.ID, PermSettings) {
			return
		}
		if req.Enabled != nil {
			merchant.ClientRemindersEnabled = *req.Enabled
		}
		if req.DaysBefore != nil {
			if *req.DaysBefore < 0 || *req.DaysBefore > 30 {
				writeError(w, http.StatusBadRequest, "days_before must be 0..30")
				return
			}
			merchant.ClientReminderDaysBefore = *req.DaysBefore
		}
		if req.Channels != nil {
			merchant.ClientReminderChannels = normalizeReminderChannels(req.Channels)
		}
		if req.SendOverdue != nil {
			merchant.ClientReminderSendOverdue = *req.SendOverdue
		}
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, "не удалось сохранить")
			return
		}
		writeJSON(w, http.StatusOK, a.clientReminderSettingsPayload(merchant))
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func normalizeReminderChannels(channels []string) []string {
	allowed := map[string]bool{"sms": true, "telegram": true, "whatsapp": true}
	out := make([]string, 0, 3)
	seen := map[string]bool{}
	for _, ch := range channels {
		ch = strings.ToLower(strings.TrimSpace(ch))
		if !allowed[ch] || seen[ch] {
			continue
		}
		seen[ch] = true
		out = append(out, ch)
	}
	if len(out) == 0 {
		return []string{"sms", "telegram"}
	}
	return out
}

func (a *App) handleSendClientReminder(w http.ResponseWriter, r *http.Request, user *User) {
	var req struct {
		ScheduleID string   `json:"schedule_id"`
		Channels   []string `json:"channels"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.ScheduleID) == "" {
		writeError(w, http.StatusBadRequest, "schedule_id required")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	item := a.store.Schedules[req.ScheduleID]
	if item == nil {
		writeError(w, http.StatusNotFound, "schedule item not found")
		return
	}
	contract := a.store.Contracts[item.ContractID]
	if contract == nil || !a.store.userCanAccessMerchantLocked(user, contract.MerchantID) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !a.store.requireMerchantPermLocked(w, user, contract.MerchantID, PermRemind) {
		return
	}
	merchant := a.store.Merchants[contract.MerchantID]
	client := a.store.Users[contract.ClientID]
	if client == nil {
		writeError(w, http.StatusBadRequest, "client not found")
		return
	}
	kind := reminderKindForItem(item)
	channels := normalizeReminderChannels(req.Channels)
	if len(req.Channels) == 0 {
		channels = merchantReminderChannels(merchant)
	}
	product := a.store.Products[contract.ProductID]
	schedule := a.store.scheduleByContractLocked(contract.ID)
	guarantor := a.store.guarantorByContractIDLocked(contract.ID)
	payURL, portalURL, _ := a.installmentPaymentLinksLocked(merchant, contract, item, client)
	messages := buildClientReminderMessages(kind, contract, client, product, item, schedule, guarantor, payURL, portalURL)
	results := a.store.sendClientReminderLocked(a, merchant, contract, item, client, kind, channels, true)
	if err := a.store.persistLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	phone := clientReminderPhone(client)
	writeJSON(w, http.StatusOK, map[string]any{
		"schedule_id":   req.ScheduleID,
		"kind":          kind,
		"results":       results,
		"messages":      messages,
		"whatsapp_url":  whatsappReminderURL(phone, messages.WhatsApp),
		"payment_url":   payURL,
		"portal_url":    portalURL,
	})
}

func reminderKindForItem(item *ScheduleItem) string {
	if item == nil {
		return "upcoming"
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	due, err := time.Parse("2006-01-02", item.DueDate)
	if err != nil {
		return "upcoming"
	}
	if due.Before(today) {
		return "overdue"
	}
	return "upcoming"
}

func (s *Store) ensureReminderMaps() {
	if s.ClientReminderLogs == nil {
		s.ClientReminderLogs = map[string]*ClientReminderLog{}
	}
}

func (s *Store) reminderAlreadySentLocked(merchantID, scheduleID, channel, kind, dueDate string) bool {
	s.ensureReminderMaps()
	today := time.Now().UTC().Format("2006-01-02")
	for _, row := range s.ClientReminderLogs {
		if row == nil {
			continue
		}
		if row.MerchantID != merchantID || row.ScheduleID != scheduleID || row.Channel != channel ||
			row.Kind != kind || row.DueDate != dueDate || row.Status != "sent" {
			continue
		}
		if kind == "overdue" {
			if row.SentAt.UTC().Format("2006-01-02") == today {
				return true
			}
			continue
		}
		return true
	}
	return false
}

func (s *Store) logClientReminderLocked(merchantID, scheduleID, channel, kind, dueDate, status, errText string) {
	s.ensureReminderMaps()
	row := &ClientReminderLog{
		ID:         newID(),
		MerchantID: merchantID,
		ScheduleID: scheduleID,
		Channel:    channel,
		Kind:       kind,
		DueDate:    dueDate,
		Status:     status,
		Error:      errText,
		SentAt:     time.Now().UTC(),
	}
	s.ClientReminderLogs[row.ID] = row
}

func (s *Store) sendClientReminderLocked(app *App, merchant *Merchant, contract *Contract, item *ScheduleItem, client *User, kind string, channels []string, force bool) []clientReminderSendResult {
	results := make([]clientReminderSendResult, 0, len(channels))
	if merchant == nil || contract == nil || item == nil || client == nil || item.Status == "paid" {
		return results
	}
	product := s.Products[contract.ProductID]
	schedule := s.scheduleByContractLocked(contract.ID)
	guarantor := s.guarantorByContractIDLocked(contract.ID)
	payURL, portalURL, payErr := app.installmentPaymentLinksLocked(merchant, contract, item, client)
	messages := buildClientReminderMessages(kind, contract, client, product, item, schedule, guarantor, payURL, portalURL)
	for _, channel := range channels {
		res := clientReminderSendResult{Channel: channel, Status: "skipped"}
		if !force && s.reminderAlreadySentLocked(merchant.ID, item.ID, channel, kind, item.DueDate) {
			res.Error = "already sent"
			results = append(results, res)
			continue
		}
		switch channel {
		case "sms":
			if !smsEnabled() {
				res.Error = "SMS не настроен на сервере (SMS_PROVIDER)"
			} else if payErr != nil && payURL == "" {
				res.Error = payErr.Error()
			} else {
				phone := clientReminderPhone(client)
				if phone == "" {
					res.Error = "у клиента нет телефона"
				} else if err := sendSMS(phone, messages.SMS); err != nil {
					res.Status = "failed"
					res.Error = err.Error()
				} else {
					res.Status = "sent"
				}
			}
		case "telegram":
			if strings.TrimSpace(merchant.TelegramBotToken) == "" {
				res.Error = "не настроен Telegram-бот магазина"
			} else if strings.TrimSpace(client.TelegramID) == "" {
				res.Error = "у клиента нет Telegram (вход через Telegram или укажите ID)"
			} else if err := telegramSendMessage(merchant.TelegramBotToken, parseTelegramID(client.TelegramID), messages.Telegram); err != nil {
				res.Status = "failed"
				res.Error = err.Error()
			} else {
				res.Status = "sent"
			}
		case "whatsapp":
			if messages.WhatsApp == "" {
				res.Error = "empty message"
			} else {
				phone := clientReminderPhone(client)
				if phone == "" {
					res.Error = "у клиента нет телефона"
				} else {
					res.Status = "link"
					res.URL = whatsappReminderURL(phone, messages.WhatsApp)
				}
			}
		default:
			res.Error = "unknown channel"
		}
		if res.Status == "sent" || res.Status == "link" || res.Status == "manual" {
			s.logClientReminderLocked(merchant.ID, item.ID, channel, kind, item.DueDate, "sent", "")
		} else if res.Status == "failed" {
			s.logClientReminderLocked(merchant.ID, item.ID, channel, kind, item.DueDate, "failed", res.Error)
		}
		results = append(results, res)
	}
	_ = portalURL
	return results
}

func clientReminderPhone(client *User) string {
	phones := normalizeClientPhones(client.Phones, client.Phone)
	if len(phones) == 0 {
		return ""
	}
	return phones[0]
}

func buildClientReminderMessages(kind string, contract *Contract, client *User, product *Product, item *ScheduleItem, schedule []*ScheduleItem, guarantor *Guarantor, payURL, portalURL string) clientReminderMessages {
	base := buildMessageTemplates(contract, client, product, schedule, guarantor)
	amount := formatRublesDisplay(item.TotalAmount + item.PenaltyAmount - item.PaidAmount)
	due := formatRussianDate(item.DueDate)
	var lead string
	if kind == "overdue" {
		lead = fmt.Sprintf("Просрочка по договору %s: платёж #%d от %s, к оплате %s ₽.",
			contract.Number, item.InstallmentNumber, due, amount)
	} else {
		lead = fmt.Sprintf("Напоминание: договор %s, платёж #%d до %s, к оплате %s ₽.",
			contract.Number, item.InstallmentNumber, due, amount)
	}
	var payBlock strings.Builder
	if payURL != "" {
		payBlock.WriteString("\n\nОплатить онлайн:\n")
		payBlock.WriteString(payURL)
	}
	if portalURL != "" {
		payBlock.WriteString("\n\nЛичный кабинет:\n")
		payBlock.WriteString(portalURL)
	}
	smsText := strings.TrimSpace(lead + payBlock.String())
	if len(smsText) > 480 {
		smsText = strings.TrimSpace(lead)
		if payURL != "" {
			smsText += "\n" + payURL
		}
	}
	wa := strings.TrimSpace(base.WhatsApp + payBlock.String())
	tg := strings.TrimSpace(base.Telegram + "\n\n" + lead + payBlock.String())
	return clientReminderMessages{SMS: smsText, Telegram: tg, WhatsApp: wa}
}

func whatsappReminderURL(phone, text string) string {
	phone = normalizePhone(phone)
	if phone == "" {
		return ""
	}
	return "https://wa.me/" + phone + "?text=" + urlQueryEscape(text)
}

func urlQueryEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func (a *App) installmentPaymentLinksLocked(merchant *Merchant, contract *Contract, item *ScheduleItem, client *User) (payURL, portalURL string, err error) {
	if merchant == nil || contract == nil || item == nil || client == nil {
		return "", "", fmt.Errorf("missing data")
	}
	seller := a.store.Users[merchant.UserID]
	if seller != nil {
		share := a.store.getOrCreatePortalShareLocked(seller.ID, client.ID, merchant.ID)
		portalURL = strings.TrimRight(appBaseURL(), "/") + "/#/public/" + share.ID
	}
	if !merchantYooKassaInstallmentsReady(merchant) {
		return "", portalURL, fmt.Errorf("ЮKassa не подключена")
	}
	checkout, cerr := a.findOrCreateInstallmentCheckoutLocked(merchant, contract, item, client)
	if cerr != nil {
		return "", portalURL, cerr
	}
	return checkout.ConfirmationURL, portalURL, nil
}

func (a *App) findOrCreateInstallmentCheckoutLocked(merchant *Merchant, contract *Contract, item *ScheduleItem, client *User) (*CheckoutPayment, error) {
	now := time.Now().UTC()
	for _, checkout := range a.store.CheckoutPayments {
		if checkout == nil || checkout.Purpose != "installment" || checkout.ScheduleID != item.ID {
			continue
		}
		if checkout.Status == "succeeded" {
			continue
		}
		if checkout.ConfirmationURL != "" && now.Sub(checkout.CreatedAt) < 48*time.Hour {
			return checkout, nil
		}
	}
	amount := item.TotalAmount + item.PenaltyAmount - item.PaidAmount
	if !amount.IsPositive() {
		return nil, fmt.Errorf("nothing to pay")
	}
	shopID, secret, _ := merchantYooKassaCreds(merchant)
	description := fmt.Sprintf("Платеж по договору %s, взнос #%d", contract.Number, item.InstallmentNumber)
	metadata := map[string]string{
		"contract_id": contract.ID,
		"schedule_id": item.ID,
	}
	checkout, err := a.createYooKassaPaymentWithCreds(shopID, secret, contract.MerchantID, client, "installment", amount, description, "payment=return&purpose=installment", metadata)
	if err != nil {
		return nil, err
	}
	checkout.ContractID = contract.ID
	checkout.ScheduleID = item.ID
	a.store.CheckoutPayments[checkout.ID] = checkout
	return checkout, nil
}

type clientReminderReport struct {
	Sent   int
	Failed int
	Skipped int
}

func (a *App) runClientReminders() {
	if strings.TrimSpace(os.Getenv("CLIENT_REMINDERS_DISABLED")) == "1" {
		return
	}
	a.store.mu.Lock()
	report := a.store.runClientRemindersLocked(a)
	if report.Sent > 0 || report.Failed > 0 {
		log.Printf("client reminders: sent=%d failed=%d skipped=%d", report.Sent, report.Failed, report.Skipped)
	}
	a.store.pruneClientReminderLogsLocked(120)
	a.store.mu.Unlock()
	a.persistStoreAsync()
}

func (s *Store) runClientRemindersLocked(app *App) clientReminderReport {
	report := clientReminderReport{}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for _, merchant := range s.Merchants {
		if merchant == nil || !merchant.ClientRemindersEnabled {
			continue
		}
		daysBefore := defaultClientReminderDays(merchant)
		targetUpcoming := today.AddDate(0, 0, daysBefore)
		channels := merchantReminderChannels(merchant)
		seller := s.Users[merchant.UserID]
		if seller == nil {
			continue
		}
		for _, item := range s.Schedules {
			if item == nil || item.Status == "paid" {
				continue
			}
			contract := s.Contracts[item.ContractID]
			if contract == nil || contract.MerchantID != merchant.ID {
				continue
			}
			due, err := time.Parse("2006-01-02", item.DueDate)
			if err != nil {
				continue
			}
			kind := ""
			if due.Equal(targetUpcoming) {
				kind = "upcoming"
			} else if merchant.ClientReminderSendOverdue && due.Before(today) {
				kind = "overdue"
			}
			if kind == "" {
				continue
			}
			client := s.Users[contract.ClientID]
			if client == nil {
				continue
			}
			results := s.sendClientReminderLocked(app, merchant, contract, item, client, kind, channels, false)
			for _, res := range results {
				switch res.Status {
				case "sent", "link", "manual":
					report.Sent++
				case "failed":
					report.Failed++
				default:
					report.Skipped++
				}
			}
		}
	}
	return report
}

func (s *Store) pruneClientReminderLogsLocked(keepDays int) {
	if keepDays <= 0 {
		return
	}
	s.ensureReminderMaps()
	cutoff := time.Now().UTC().AddDate(0, 0, -keepDays)
	for id, row := range s.ClientReminderLogs {
		if row != nil && row.SentAt.Before(cutoff) {
			delete(s.ClientReminderLogs, id)
		}
	}
}

func clientReminderWorkerInterval() time.Duration {
	raw := strings.TrimSpace(os.Getenv("REMINDER_WORKER_INTERVAL_MIN"))
	if raw == "" {
		return time.Hour
	}
	min, err := strconv.Atoi(raw)
	if err != nil || min < 15 {
		return time.Hour
	}
	return time.Duration(min) * time.Minute
}

func clientReminderRunHour() int {
	raw := strings.TrimSpace(os.Getenv("REMINDER_RUN_HOUR"))
	if raw == "" {
		return 9
	}
	h, err := strconv.Atoi(raw)
	if err != nil || h < 0 || h > 23 {
		return 9
	}
	return h
}
