package main

import (
	"net/http"
	"strconv"
	"strings"
)

func telegramBotWebhookURL(merchantID, secret string) string {
	base := strings.TrimRight(appBaseURL(), "/")
	return base + "/api/telegram/webhook/" + merchantID + "?secret=" + secret
}

func parseTelegramAllowedIDs(raw string) []string {
	raw = strings.ReplaceAll(raw, ";", ",")
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		id := strings.TrimSpace(part)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func telegramAllowedIDsContains(ids []string, telegramUserID int64) bool {
	if telegramUserID == 0 {
		return false
	}
	key := formatTelegramUserID(telegramUserID)
	for _, id := range ids {
		if id == key {
			return true
		}
	}
	return false
}

func formatTelegramUserID(id int64) string {
	return strings.TrimSpace(strings.TrimPrefix(strconv.FormatInt(id, 10), "+"))
}

func (a *App) telegramSettingsPayload(merchant *Merchant, user *User) map[string]any {
	payload := map[string]any{
		"merchant_id":              "",
		"bot_configured":           false,
		"bot_username":             "",
		"token_configured":         false,
		"webhook_url":              "",
		"allowed_user_ids":         []string{},
		"seller_telegram_id":       "",
		"webhook_register_error":   "",
	}
	if merchant == nil {
		return payload
	}
	payload["merchant_id"] = merchant.ID
	payload["bot_username"] = strings.TrimSpace(merchant.TelegramBotUsername)
	payload["token_configured"] = strings.TrimSpace(merchant.TelegramBotToken) != ""
	payload["bot_configured"] = payload["token_configured"].(bool) && strings.TrimSpace(merchant.TelegramBotWebhookSecret) != ""
	payload["allowed_user_ids"] = append([]string(nil), merchant.TelegramAllowedUserIDs...)
	if user != nil && strings.TrimSpace(user.TelegramID) != "" {
		payload["seller_telegram_id"] = user.TelegramID
	}
	if strings.TrimSpace(merchant.TelegramBotToken) != "" && strings.TrimSpace(merchant.TelegramBotWebhookSecret) != "" {
		payload["webhook_url"] = telegramBotWebhookURL(merchant.ID, merchant.TelegramBotWebhookSecret)
	}
	return payload
}

func (a *App) handleSettingsTelegram(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if user.Role != "seller" && !isAdmin(user) {
		writeError(w, http.StatusForbidden, "только для продавцов")
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.store.mu.RLock()
		merchant := a.sellerMerchantLocked(user)
		payload := a.telegramSettingsPayload(merchant, user)
		a.store.mu.RUnlock()
		if merchant == nil {
			writeError(w, http.StatusNotFound, "магазин не найден")
			return
		}
		writeJSON(w, http.StatusOK, payload)
	case http.MethodPut, http.MethodPatch:
		var req struct {
			BotToken       string  `json:"bot_token"`
			AllowedUserIDs *string `json:"allowed_user_ids"`
			RegisterHook   *bool   `json:"register_webhook"`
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
		if req.AllowedUserIDs != nil {
			merchant.TelegramAllowedUserIDs = parseTelegramAllowedIDs(*req.AllowedUserIDs)
		}
		if strings.TrimSpace(user.TelegramID) != "" && !telegramAllowedIDsContains(merchant.TelegramAllowedUserIDs, parseTelegramID(user.TelegramID)) {
			merchant.TelegramAllowedUserIDs = append(merchant.TelegramAllowedUserIDs, strings.TrimSpace(user.TelegramID))
		}
		token := strings.TrimSpace(req.BotToken)
		if token != "" {
			me, err := telegramGetMe(token)
			if err != nil {
				writeError(w, http.StatusBadRequest, "не удалось проверить токен бота: "+err.Error())
				return
			}
			merchant.TelegramBotToken = token
			if me.Username != "" {
				merchant.TelegramBotUsername = me.Username
			}
		}
		if strings.TrimSpace(merchant.TelegramBotWebhookSecret) == "" {
			merchant.TelegramBotWebhookSecret = randomToken(24)
		}
		register := true
		if req.RegisterHook != nil {
			register = *req.RegisterHook
		}
		payload := a.telegramSettingsPayload(merchant, user)
		if register && strings.TrimSpace(merchant.TelegramBotToken) != "" {
			if err := telegramSetWebhook(merchant.TelegramBotToken, telegramBotWebhookURL(merchant.ID, merchant.TelegramBotWebhookSecret)); err != nil {
				payload["webhook_register_error"] = err.Error()
			}
		}
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, "не удалось сохранить настройки")
			return
		}
		writeJSON(w, http.StatusOK, payload)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func parseTelegramID(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	var n int64
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return 0
		}
		n = n*10 + int64(ch-'0')
	}
	return n
}
