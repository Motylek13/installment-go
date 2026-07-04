package main

import (
	"net/http"
	"strings"
	"time"
)

// MobileDeviceToken stores an APNs device token for push notifications.
type MobileDeviceToken struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Platform  string    `json:"platform"`
	Token     string    `json:"token"`
	BundleID  string    `json:"bundle_id,omitempty"`
	Active    bool      `json:"active"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedAt time.Time `json:"created_at"`
}

func (a *App) handleMobile(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) < 3 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch parts[2] {
	case "device-token":
		a.handleMobileDeviceToken(w, r, parts, user)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) handleMobileDeviceToken(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			Token    string `json:"token"`
			Platform string `json:"platform"`
			BundleID string `json:"bundle_id"`
		}
		if !decode(w, r, &req) {
			return
		}
		token := strings.TrimSpace(req.Token)
		if token == "" {
			writeError(w, http.StatusBadRequest, "token is required")
			return
		}
		platform := strings.TrimSpace(req.Platform)
		if platform == "" {
			platform = "ios"
		}
		now := time.Now().UTC()
		a.store.mu.Lock()
		if a.store.MobileDeviceTokens == nil {
			a.store.MobileDeviceTokens = map[string]*MobileDeviceToken{}
		}
		recordID := user.ID + ":" + platform + ":" + token[:min(32, len(token))]
		rec := &MobileDeviceToken{
			ID:        recordID,
			UserID:    user.ID,
			Platform:  platform,
			Token:     token,
			BundleID:  strings.TrimSpace(req.BundleID),
			Active:    true,
			UpdatedAt: now,
			CreatedAt: now,
		}
		if existing := a.store.MobileDeviceTokens[recordID]; existing != nil {
			rec.CreatedAt = existing.CreatedAt
		}
		a.store.MobileDeviceTokens[recordID] = rec
		if err := a.store.saveLocked(); err != nil {
			a.store.mu.Unlock()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.store.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"registered": true,
			"id":         recordID,
		})
	case http.MethodDelete:
		token := strings.TrimSpace(r.URL.Query().Get("token"))
		a.store.mu.Lock()
		for id, rec := range a.store.MobileDeviceTokens {
			if rec.UserID == user.ID && (token == "" || rec.Token == token) {
				rec.Active = false
				rec.UpdatedAt = time.Now().UTC()
				a.store.MobileDeviceTokens[id] = rec
			}
		}
		_ = a.store.saveLocked()
		a.store.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// maybePushForEvent отправляет мгновенный push продавцу по важным событиям.
func (a *App) maybePushForEvent(userID, typ string, payload map[string]any) {
	if apnsFromEnv() == nil || strings.TrimSpace(userID) == "" {
		return
	}
	switch typ {
	case "payment.completed":
		cid, _ := payload["contract_id"].(string)
		body := "Новый платёж по договору"
		if amt, ok := payload["amount"].(Money); ok && amt > 0 {
			body = "Платёж " + formatRublesDisplay(amt)
		}
		go a.sendMobilePush(userID, "Installment Go", body, map[string]any{
			"kind":        typ,
			"contract_id": cid,
		})
	}
}

// notifyMobileOverdue отправляет push пользователю через APNs (если настроены APNS_* env).
func (a *App) notifyMobileOverdue(userID, title, body, contractID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	payload := map[string]any{"kind": "overdue"}
	if cid := strings.TrimSpace(contractID); cid != "" {
		payload["contract_id"] = cid
	}
	go a.sendMobilePush(userID, title, body, payload)
}
