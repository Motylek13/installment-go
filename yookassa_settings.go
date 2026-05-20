package main

import (
	"net/http"
	"strings"
)

func merchantPublic(merchant *Merchant) *Merchant {
	if merchant == nil {
		return nil
	}
	copy := *merchant
	copy.YooKassaSecretKey = ""
	return &copy
}

func merchantYooKassaCreds(merchant *Merchant) (shopID, secret string, ok bool) {
	if merchant == nil {
		return "", "", false
	}
	shopID = strings.TrimSpace(merchant.YooKassaShopID)
	secret = strings.TrimSpace(merchant.YooKassaSecretKey)
	if shopID == "" || secret == "" {
		return "", "", false
	}
	return shopID, secret, true
}

func merchantYooKassaInstallmentsReady(merchant *Merchant) bool {
	if merchant == nil || !merchant.YooKassaInstallmentsEnabled {
		return false
	}
	_, _, ok := merchantYooKassaCreds(merchant)
	return ok
}

func yookassaWebhookURL() string {
	return appBaseURL() + "/api/yookassa/webhook"
}

func (a *App) sellerMerchantLocked(user *User) *Merchant {
	if user == nil {
		return nil
	}
	return a.store.merchantForUserLocked(user.ID)
}

func (a *App) yookassaSettingsPayload(merchant *Merchant) map[string]any {
	payload := map[string]any{
		"webhook_url":                      yookassaWebhookURL(),
		"platform_subscription_yookassa":   yookassaEnabled(),
		"yookassa_installments_enabled":    false,
		"yookassa_shop_id":                 "",
		"yookassa_secret_configured":       false,
		"yookassa_installments_ready":      false,
		"merchant_id":                      "",
	}
	if merchant == nil {
		return payload
	}
	payload["merchant_id"] = merchant.ID
	payload["yookassa_shop_id"] = strings.TrimSpace(merchant.YooKassaShopID)
	payload["yookassa_secret_configured"] = strings.TrimSpace(merchant.YooKassaSecretKey) != ""
	payload["yookassa_installments_enabled"] = merchant.YooKassaInstallmentsEnabled
	payload["yookassa_installments_ready"] = merchantYooKassaInstallmentsReady(merchant)
	return payload
}

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 3 || parts[2] != "yookassa" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if user.Role != "seller" {
		writeError(w, http.StatusForbidden, "только для продавцов")
		return
	}
	switch r.Method {
	case http.MethodGet:
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		merchant := a.sellerMerchantLocked(user)
		if merchant == nil {
			writeError(w, http.StatusNotFound, "магазин не найден")
			return
		}
		writeJSON(w, http.StatusOK, a.yookassaSettingsPayload(merchant))
	case http.MethodPut, http.MethodPatch:
		var req struct {
			ShopID              string `json:"shop_id"`
			SecretKey           string `json:"secret_key"`
			InstallmentsEnabled *bool  `json:"installments_enabled"`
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
		if req.InstallmentsEnabled != nil {
			merchant.YooKassaInstallmentsEnabled = *req.InstallmentsEnabled
		}
		if strings.TrimSpace(req.ShopID) != "" {
			merchant.YooKassaShopID = strings.TrimSpace(req.ShopID)
		}
		if strings.TrimSpace(req.SecretKey) != "" {
			merchant.YooKassaSecretKey = strings.TrimSpace(req.SecretKey)
		}
		if merchant.YooKassaInstallmentsEnabled {
			if _, _, ok := merchantYooKassaCreds(merchant); !ok {
				writeError(w, http.StatusBadRequest, "укажите shopId и секретный ключ ЮKassa")
				return
			}
		}
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, "не удалось сохранить настройки")
			return
		}
		writeJSON(w, http.StatusOK, a.yookassaSettingsPayload(merchant))
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
