package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type telegramAPIUser struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

type telegramAPIChat struct {
	ID int64 `json:"id"`
}

type telegramAPIMessage struct {
	MessageID int64           `json:"message_id"`
	From      *telegramAPIUser `json:"from"`
	Chat      telegramAPIChat `json:"chat"`
	Text      string          `json:"text"`
}

type telegramAPIUpdate struct {
	UpdateID int64               `json:"update_id"`
	Message  *telegramAPIMessage `json:"message"`
}

type telegramBotInfo struct {
	Username string `json:"username"`
}

func telegramGetMe(token string) (*telegramBotInfo, error) {
	body, err := telegramAPICall(token, "getMe", nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		OK          bool            `json:"ok"`
		Result      telegramBotInfo `json:"result"`
		Description string          `json:"description"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	if !resp.OK {
		if resp.Description != "" {
			return nil, errors.New(resp.Description)
		}
		return nil, errors.New("telegram getMe failed")
	}
	return &resp.Result, nil
}

func telegramSetWebhook(token, webhookURL string) error {
	values := url.Values{}
	values.Set("url", webhookURL)
	values.Set("drop_pending_updates", "true")
	body, err := telegramAPICall(token, "setWebhook", values)
	if err != nil {
		return err
	}
	var resp struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return err
	}
	if !resp.OK {
		if resp.Description != "" {
			return errors.New(resp.Description)
		}
		return errors.New("telegram setWebhook failed")
	}
	return nil
}

func telegramAPICall(token, method string, values url.Values) ([]byte, error) {
	if values == nil {
		values = url.Values{}
	}
	endpoint := "https://api.telegram.org/bot" + token + "/" + method
	var req *http.Request
	var err error
	if len(values) > 0 {
		req, err = http.NewRequest(http.MethodPost, endpoint, strings.NewReader(values.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req, err = http.NewRequest(http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
	}
	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("telegram HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func telegramSendMessage(token string, chatID int64, text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	const maxLen = 3900
	for len(text) > 0 {
		chunk := text
		if len(chunk) > maxLen {
			chunk = text[:maxLen]
			text = text[maxLen:]
		} else {
			text = ""
		}
		values := url.Values{}
		values.Set("chat_id", strconv.FormatInt(chatID, 10))
		values.Set("text", chunk)
		body, err := telegramAPICall(token, "sendMessage", values)
		if err != nil {
			return err
		}
		var resp struct {
			OK          bool   `json:"ok"`
			Description string `json:"description"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return err
		}
		if !resp.OK {
			if resp.Description != "" {
				return errors.New(resp.Description)
			}
			return errors.New("telegram sendMessage failed")
		}
	}
	return nil
}

func (a *App) handleTelegramPublic(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 4 || parts[2] != "webhook" || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	merchantID := parts[3]
	secret := strings.TrimSpace(r.URL.Query().Get("secret"))
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	merchant := a.store.Merchants[merchantID]
	if merchant == nil || strings.TrimSpace(merchant.TelegramBotToken) == "" {
		recordWebhookError("telegram", "not_found")
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	stored := merchant.TelegramBotWebhookSecret
	if secret == "" || stored == "" ||
		subtle.ConstantTimeCompare([]byte(secret), []byte(stored)) != 1 {
		recordWebhookError("telegram", "forbidden")
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	var update telegramAPIUpdate
	if !decode(w, r, &update) {
		recordWebhookError("telegram", "bad_request")
		return
	}
	if update.Message == nil || update.Message.From == nil {
		recordWebhookRequest("telegram", "ignored")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	seller := a.store.Users[merchant.UserID]
	text := a.store.handleTelegramBotMessageLocked(merchant, seller, update.Message)
	if strings.TrimSpace(text) != "" {
		if err := telegramSendMessage(merchant.TelegramBotToken, update.Message.Chat.ID, text); err != nil {
			recordWebhookError("telegram", "send_failed")
		}
	}
	recordWebhookRequest("telegram", "success")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Store) handleTelegramBotMessageLocked(merchant *Merchant, seller *User, msg *telegramAPIMessage) string {
	if merchant == nil || msg == nil || msg.From == nil {
		return ""
	}
	if !telegramAllowedIDsContains(merchant.TelegramAllowedUserIDs, msg.From.ID) {
		return "Нет доступа к боту этого магазина.\n\nДобавьте ваш Telegram ID в Настройки → Telegram-бот:\n" +
			formatTelegramUserID(msg.From.ID) + "\n\nУзнать ID: напишите @userinfobot в Telegram."
	}
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return telegramBotHelpText()
	}
	if strings.HasPrefix(text, "/") {
		fields := strings.Fields(text)
		cmd := strings.ToLower(strings.TrimPrefix(fields[0], "/"))
		if i := strings.Index(cmd, "@"); i >= 0 {
			cmd = cmd[:i]
		}
		args := strings.TrimSpace(strings.TrimPrefix(text, fields[0]))
		switch cmd {
		case "start", "help", "помощь":
			return telegramBotHelpText()
		case "client", "клиент":
			return s.telegramBotClientCommandLocked(merchant, seller, args)
		case "link", "ссылка":
			return s.telegramBotLinkCommandLocked(merchant, seller, args)
		case "contracts", "договоры":
			return s.telegramBotContractsCommandLocked(merchant, seller, args)
		default:
			return "Неизвестная команда.\n\n" + telegramBotHelpText()
		}
	}
	return s.telegramBotClientCommandLocked(merchant, seller, text)
}

func telegramBotHelpText() string {
	return `Installment Go — бот магазина

Команды:
/client <телефон или имя> — карточка клиента, остаток, договоры
/link <телефон или имя> — ссылка в личный кабинет клиента
/contracts <телефон или имя> — только договоры

Можно просто отправить телефон или ФИО без команды.

Пример:
/client 79001234567
/link Иванов`
}

func (s *Store) telegramBotResolveClientLocked(seller *User, query string) (*User, string) {
	query = strings.TrimSpace(query)
	if query == "" || seller == nil {
		return nil, "укажите телефон, имя или ID клиента"
	}
	hits := s.searchClientsForSellerLocked(seller, query, 5)
	if len(hits) == 0 {
		return nil, "клиент не найден"
	}
	if len(hits) > 1 {
		var b bytes.Buffer
		b.WriteString("Найдено несколько клиентов, уточните запрос:\n")
		for _, hit := range hits {
			b.WriteString("• ")
			b.WriteString(hit.Label)
			if hit.Hint != "" {
				b.WriteString(" — ")
				b.WriteString(hit.Hint)
			}
			b.WriteString("\n")
		}
		return nil, b.String()
	}
	client := s.Users[hits[0].ID]
	if client == nil {
		return nil, "клиент не найден"
	}
	return client, ""
}

func (s *Store) telegramBotClientSummaryLocked(merchant *Merchant, seller *User, client *User) string {
	if client == nil {
		return "клиент не найден"
	}
	name := strings.TrimSpace(client.FirstName + " " + client.LastName)
	if name == "" {
		name = client.Email
	}
	if name == "" {
		name = "Клиент"
	}
	phones := client.Phones
	if len(phones) == 0 && client.Phone != "" {
		phones = []string{client.Phone}
	}
	debt := s.clientDebtLocked(client.ID)
	var b bytes.Buffer
	fmt.Fprintf(&b, "👤 %s\n", name)
	if client.Email != "" {
		fmt.Fprintf(&b, "Email: %s\n", client.Email)
	}
	if len(phones) > 0 {
		fmt.Fprintf(&b, "Тел: %s\n", strings.Join(phones, ", "))
	}
	fmt.Fprintf(&b, "Остаток по активным договорам: %s\n", formatRublesDisplay(debt))
	contracts := s.contractsForClientSellerLocked(client.ID, merchant, seller)
	if len(contracts) == 0 {
		b.WriteString("\nДоговоров нет.")
		return b.String()
	}
	b.WriteString("\nДоговоры:\n")
	for _, c := range contracts {
		fmt.Fprintf(&b, "• %s — остаток %s, %s/мес, статус %s\n",
			c.Number,
			formatRublesDisplay(c.Remaining),
			formatRublesDisplay(c.MonthlyPayment),
			telegramContractStatusLabel(c.Status),
		)
	}
	return b.String()
}

func (s *Store) contractsForClientSellerLocked(clientID string, merchant *Merchant, seller *User) []*Contract {
	out := make([]*Contract, 0)
	for _, contract := range s.Contracts {
		if contract == nil || contract.ClientID != clientID {
			continue
		}
		if merchant != nil && contract.MerchantID != merchant.ID {
			continue
		}
		if seller != nil && !s.userOwnsMerchantLocked(seller, contract.MerchantID) {
			continue
		}
		out = append(out, contract)
	}
	return out
}

func telegramContractStatusLabel(status string) string {
	switch status {
	case "active":
		return "активен"
	case "overdue":
		return "просрочен"
	case "completed":
		return "завершён"
	case "cancelled":
		return "отменён"
	default:
		return status
	}
}

func (s *Store) telegramBotClientCommandLocked(merchant *Merchant, seller *User, query string) string {
	client, errText := s.telegramBotResolveClientLocked(seller, query)
	if errText != "" {
		return errText
	}
	return s.telegramBotClientSummaryLocked(merchant, seller, client)
}

func (s *Store) telegramBotContractsCommandLocked(merchant *Merchant, seller *User, query string) string {
	client, errText := s.telegramBotResolveClientLocked(seller, query)
	if errText != "" {
		return errText
	}
	contracts := s.contractsForClientSellerLocked(client.ID, merchant, seller)
	if len(contracts) == 0 {
		return "У клиента нет договоров."
	}
	var b bytes.Buffer
	name := strings.TrimSpace(client.FirstName + " " + client.LastName)
	fmt.Fprintf(&b, "Договоры: %s\n\n", name)
	for _, c := range contracts {
		fmt.Fprintf(&b, "%s\n  Остаток: %s\n  Платёж: %s\n  Статус: %s\n\n",
			c.Number,
			formatRublesDisplay(c.Remaining),
			formatRublesDisplay(c.MonthlyPayment),
			telegramContractStatusLabel(c.Status),
		)
	}
	return strings.TrimSpace(b.String())
}

func (s *Store) telegramBotLinkCommandLocked(merchant *Merchant, seller *User, query string) string {
	client, errText := s.telegramBotResolveClientLocked(seller, query)
	if errText != "" {
		return errText
	}
	if seller == nil {
		return "продавец не найден"
	}
	share := s.getOrCreatePortalShareLocked(seller.ID, client.ID, merchant.ID)
	_ = s.saveLocked()
	base := strings.TrimRight(appBaseURL(), "/")
	name := strings.TrimSpace(client.FirstName + " " + client.LastName)
	debt := s.clientDebtLocked(client.ID)
	return fmt.Sprintf("Ссылка для %s\n\n%s\n\nОстаток по договорам: %s\nКлиент увидит рассрочки и график платежей.",
		name,
		base+"/#/public/"+share.ID,
		formatRublesDisplay(debt),
	)
}
