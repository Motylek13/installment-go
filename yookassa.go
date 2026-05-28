package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const yookassaAPIURL = "https://api.yookassa.ru/v3/payments"

// yookassaHTTPClient has an explicit timeout so payment API calls cannot
// hang indefinitely if the YooKassa API is slow or unresponsive.
var yookassaHTTPClient = &http.Client{Timeout: 30 * time.Second}

type CheckoutPayment struct {
	ID              string     `json:"id"`
	YooKassaID      string     `json:"yookassa_id,omitempty"`
	UserID          string     `json:"user_id"`
	MerchantID      string     `json:"merchant_id,omitempty"`
	Purpose         string     `json:"purpose"`
	ContractID      string     `json:"contract_id,omitempty"`
	ScheduleID      string     `json:"schedule_id,omitempty"`
	Amount          Money      `json:"amount"`
	Currency        string     `json:"currency"`
	Status          string     `json:"status"`
	Months          int        `json:"months,omitempty"`
	ConfirmationURL string     `json:"confirmation_url,omitempty"`
	Description     string     `json:"description,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	PaidAt          *time.Time `json:"paid_at,omitempty"`
}

func yookassaEnabled() bool {
	return strings.TrimSpace(os.Getenv("YOOKASSA_SHOP_ID")) != "" &&
		strings.TrimSpace(os.Getenv("YOOKASSA_SECRET_KEY")) != ""
}

func yookassaReturnURL(query string) string {
	return appBaseURL() + "/?" + query
}

func moneyToYooKassa(amount Money) string {
	return fmt.Sprintf("%.2f", float64(amount)/100)
}

func yookassaAuthHeaderFor(shopID, secret string) string {
	token := base64.StdEncoding.EncodeToString([]byte(shopID + ":" + secret))
	return "Basic " + token
}

func (a *App) yookassaAuthHeader() string {
	shopID, secret, ok := platformYooKassaCreds()
	if !ok {
		return ""
	}
	return yookassaAuthHeaderFor(shopID, secret)
}

func platformYooKassaCreds() (shopID, secret string, ok bool) {
	shopID = strings.TrimSpace(os.Getenv("YOOKASSA_SHOP_ID"))
	secret = strings.TrimSpace(os.Getenv("YOOKASSA_SECRET_KEY"))
	if shopID == "" || secret == "" {
		return "", "", false
	}
	return shopID, secret, true
}

func (a *App) yookassaCredsForCheckoutLocked(checkout *CheckoutPayment) (shopID, secret string, ok bool) {
	if checkout == nil {
		return "", "", false
	}
	if checkout.MerchantID != "" {
		return merchantYooKassaCreds(a.store.Merchants[checkout.MerchantID])
	}
	if checkout.Purpose == "subscription" {
		return platformYooKassaCreds()
	}
	return "", "", false
}

type yookassaCreateRequest struct {
	Amount struct {
		Value    string `json:"value"`
		Currency string `json:"currency"`
	} `json:"amount"`
	Capture      bool `json:"capture"`
	Confirmation struct {
		Type      string `json:"type"`
		ReturnURL string `json:"return_url"`
	} `json:"confirmation"`
	Description string            `json:"description"`
	Metadata    map[string]string `json:"metadata"`
}

type yookassaPaymentResponse struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Description  string `json:"description"`
	Confirmation struct {
		Type            string `json:"type"`
		ConfirmationURL string `json:"confirmation_url"`
	} `json:"confirmation"`
	Amount struct {
		Value    string `json:"value"`
		Currency string `json:"currency"`
	} `json:"amount"`
	Metadata map[string]string `json:"metadata"`
}

type yookassaWebhookNotification struct {
	Type   string `json:"type"`
	Event  string `json:"event"`
	Object struct {
		ID       string            `json:"id"`
		Status   string            `json:"status"`
		Metadata map[string]string `json:"metadata"`
	} `json:"object"`
}

func (a *App) createYooKassaPayment(user *User, purpose string, amount Money, description, returnQuery string, metadata map[string]string) (*CheckoutPayment, error) {
	shopID, secret, ok := platformYooKassaCreds()
	if !ok {
		return nil, fmt.Errorf("yookassa is not configured")
	}
	return a.createYooKassaPaymentWithCreds(shopID, secret, "", user, purpose, amount, description, returnQuery, metadata)
}

func (a *App) createYooKassaPaymentWithCreds(shopID, secret, merchantID string, user *User, purpose string, amount Money, description, returnQuery string, metadata map[string]string) (*CheckoutPayment, error) {
	shopID = strings.TrimSpace(shopID)
	secret = strings.TrimSpace(secret)
	if shopID == "" || secret == "" {
		return nil, fmt.Errorf("yookassa is not configured")
	}
	if metadata == nil {
		metadata = map[string]string{}
	}
	now := time.Now().UTC()
	checkout := &CheckoutPayment{
		ID:          newID(),
		UserID:      user.ID,
		MerchantID:  merchantID,
		Purpose:     purpose,
		Amount:      amount,
		Currency:    defaultCurrency,
		Status:      "pending",
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	metadata["internal_id"] = checkout.ID
	metadata["purpose"] = purpose
	metadata["user_id"] = user.ID

	reqBody := yookassaCreateRequest{}
	reqBody.Amount.Value = moneyToYooKassa(amount)
	reqBody.Amount.Currency = defaultCurrency
	reqBody.Capture = true
	reqBody.Confirmation.Type = "redirect"
	reqBody.Confirmation.ReturnURL = yookassaReturnURL(returnQuery + "&checkout_id=" + checkout.ID)
	reqBody.Description = description
	reqBody.Metadata = metadata

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequest(http.MethodPost, yookassaAPIURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", yookassaAuthHeaderFor(shopID, secret))
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotence-Key", checkout.ID)

	resp, err := yookassaHTTPClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("yookassa create payment failed: %s", strings.TrimSpace(string(body)))
	}
	var created yookassaPaymentResponse
	if err := json.Unmarshal(body, &created); err != nil {
		return nil, err
	}
	checkout.YooKassaID = created.ID
	checkout.ConfirmationURL = created.Confirmation.ConfirmationURL
	checkout.Status = created.Status
	if checkout.Status == "" {
		checkout.Status = "pending"
	}
	return checkout, nil
}

func (a *App) fetchYooKassaPayment(yookassaID, shopID, secret string) (*yookassaPaymentResponse, error) {
	httpReq, err := http.NewRequest(http.MethodGet, yookassaAPIURL+"/"+yookassaID, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", yookassaAuthHeaderFor(shopID, secret))
	resp, err := yookassaHTTPClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("yookassa fetch payment failed: %s", strings.TrimSpace(string(body)))
	}
	var payment yookassaPaymentResponse
	if err := json.Unmarshal(body, &payment); err != nil {
		return nil, err
	}
	return &payment, nil
}

func (a *App) handleYooKassaPublic(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) >= 3 && parts[2] == "webhook" && r.Method == http.MethodPost {
		a.yookassaWebhook(w, r)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handleCheckout(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 3 || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a.store.mu.RLock()
	checkout := a.store.CheckoutPayments[parts[2]]
	a.store.mu.RUnlock()
	if checkout == nil || checkout.UserID != user.ID {
		writeError(w, http.StatusNotFound, "payment not found")
		return
	}
	if checkout.Status == "pending" && checkout.YooKassaID != "" {
		a.store.mu.RLock()
		shopID, secret, ok := a.yookassaCredsForCheckoutLocked(checkout)
		a.store.mu.RUnlock()
		if ok {
			if remote, err := a.fetchYooKassaPayment(checkout.YooKassaID, shopID, secret); err == nil && remote.Status == "succeeded" {
				_ = a.completeCheckoutPayment(checkout.ID, checkout.YooKassaID)
				a.store.mu.RLock()
				checkout = a.store.CheckoutPayments[parts[2]]
				a.store.mu.RUnlock()
			}
		}
	}
	writeJSON(w, http.StatusOK, checkout)
}

func (a *App) yookassaWebhook(w http.ResponseWriter, r *http.Request) {
	if !a.guardYooKassaWebhook(w, r) {
		return
	}
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		recordWebhookError("yookassa", "bad_request")
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	var notification yookassaWebhookNotification
	if err := json.Unmarshal(body, &notification); err != nil {
		recordWebhookError("yookassa", "bad_request")
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if notification.Event != "payment.succeeded" {
		recordWebhookRequest("yookassa", "ignored")
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		return
	}
	yookassaID := notification.Object.ID
	if yookassaID == "" {
		recordWebhookError("yookassa", "bad_request")
		writeError(w, http.StatusBadRequest, "missing payment id")
		return
	}
	internalID := notification.Object.Metadata["internal_id"]
	a.store.mu.RLock()
	var checkout *CheckoutPayment
	if internalID != "" {
		checkout = a.store.CheckoutPayments[internalID]
	} else {
		for _, payment := range a.store.CheckoutPayments {
			if payment.YooKassaID == yookassaID {
				checkout = payment
				internalID = payment.ID
				break
			}
		}
	}
	shopID, secret, credsOK := a.yookassaCredsForCheckoutLocked(checkout)
	a.store.mu.RUnlock()
	if internalID == "" || !credsOK {
		recordWebhookError("yookassa", "not_found")
		writeError(w, http.StatusBadRequest, "unknown payment")
		return
	}
	remote, err := a.fetchYooKassaPayment(yookassaID, shopID, secret)
	if err != nil {
		log.Printf("yookassa webhook verify failed: %v", err)
		recordWebhookError("yookassa", "verify_failed")
		writeError(w, http.StatusBadGateway, "cannot verify payment")
		return
	}
	if remote.Status != "succeeded" {
		recordWebhookRequest("yookassa", "ignored")
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		return
	}
	if err := a.completeCheckoutPayment(internalID, yookassaID); err != nil {
		log.Printf("yookassa complete payment failed: %v", err)
		recordWebhookError("yookassa", "processing_failed")
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	recordWebhookRequest("yookassa", "success")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) completeCheckoutPayment(internalID, yookassaID string) error {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	checkout := a.store.CheckoutPayments[internalID]
	if checkout == nil {
		return fmt.Errorf("checkout payment not found")
	}
	if checkout.Status == "succeeded" {
		return nil
	}
	if yookassaID != "" {
		checkout.YooKassaID = yookassaID
	}
	now := time.Now().UTC()
	switch checkout.Purpose {
	case "subscription":
		user := a.store.Users[checkout.UserID]
		if user == nil {
			return fmt.Errorf("user not found")
		}
		months := checkout.Months
		if months <= 0 {
			months = 1
		}
		a.store.extendSubscriptionLocked(user, months, now)
	case "installment":
		if err := a.store.completeInstallmentCheckoutLocked(checkout, now); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown checkout purpose")
	}
	checkout.Status = "succeeded"
	checkout.PaidAt = &now
	checkout.UpdatedAt = now
	notifySellerID := ""
	notifyPayload := map[string]any{"purpose": checkout.Purpose}
	if checkout.Purpose == "installment" {
		if contract := a.store.Contracts[checkout.ContractID]; contract != nil {
			notifyPayload["contract_id"] = contract.ID
			notifyPayload["amount"] = checkout.Amount
			notifyPayload["method"] = "yookassa"
			if merchant := a.store.Merchants[contract.MerchantID]; merchant != nil {
				notifySellerID = merchant.UserID
			}
		}
	}
	if err := a.store.saveLocked(); err != nil {
		return err
	}
	if notifySellerID != "" {
		a.publishSellerEvent(notifySellerID, "payment.completed", notifyPayload)
	}
	return nil
}

func (s *Store) extendSubscriptionLocked(user *User, months int, now time.Time) {
	base := now
	if user.SubscriptionPaidUntil != nil && user.SubscriptionPaidUntil.After(now) {
		base = *user.SubscriptionPaidUntil
	}
	paidUntil := base.AddDate(0, months, 0)
	user.SubscriptionPaidUntil = &paidUntil
	user.UpdatedAt = now
}

func (s *Store) completeInstallmentCheckoutLocked(checkout *CheckoutPayment, now time.Time) error {
	contract := s.Contracts[checkout.ContractID]
	item := s.Schedules[checkout.ScheduleID]
	if contract == nil || item == nil || item.ContractID != contract.ID {
		return fmt.Errorf("contract or schedule not found")
	}
	if contract.ClientID != checkout.UserID {
		return fmt.Errorf("payment does not belong to client")
	}
	if contract.Status == "cancelled" || contract.Status == "completed" {
		return fmt.Errorf("contract is not payable")
	}
	for _, existing := range s.Payments {
		if existing.ScheduleID == checkout.ScheduleID && existing.Status == "completed" && existing.Method == "yookassa" {
			// allow idempotent retry if same checkout already processed via Payment notes? skip for simplicity
		}
	}
	summary, err := s.applyPaymentLocked(contract, item.ID, checkout.Amount, "next_month", now)
	if err != nil {
		return err
	}
	contract.TotalPaid += summary.PrincipalPaid + summary.InstallmentIncome + summary.InvestorIncome
	if contract.TotalPaid >= contract.TotalAmount || contract.Remaining <= 0 {
		contract.TotalPaid = contract.TotalAmount
		contract.Remaining = 0
		contract.Status = "completed"
	} else {
		contract.Remaining = contract.TotalAmount - contract.TotalPaid
		contract.Status = "active"
	}
	contract.UpdatedAt = now
	payment := &Payment{
		ID:                newID(),
		Number:            "P-" + now.Format("20060102") + "-" + strings.ToUpper(randomHex(3)),
		ContractID:        contract.ID,
		ClientID:          contract.ClientID,
		ScheduleID:        item.ID,
		Amount:            checkout.Amount,
		Currency:          contract.Currency,
		Type:              "installment",
		Method:            "yookassa",
		Status:            "completed",
		DueDate:           item.DueDate,
		PaidDate:          &now,
		InvestorIncome:    summary.InvestorIncome,
		InstallmentIncome: summary.InstallmentIncome,
		PrincipalPaid:     summary.PrincipalPaid,
		PenaltyPaid:       summary.PenaltyPaid,
		OverpaymentMode:   "next_month",
		Notes:             "Оплата через ЮKassa, checkout " + checkout.ID,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	s.Payments[payment.ID] = payment
	return nil
}

func (a *App) handleClientPayments(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if user.Role != "buyer" {
		writeError(w, http.StatusForbidden, "client only")
		return
	}
	if len(parts) == 1 && parts[0] == "yookassa" && r.Method == http.MethodPost {
		a.clientCreateYooKassaPayment(w, r, user)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) clientCreateYooKassaPayment(w http.ResponseWriter, r *http.Request, user *User) {
	var req struct {
		ContractID string `json:"contract_id"`
		ScheduleID string `json:"schedule_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.ContractID == "" || req.ScheduleID == "" {
		writeError(w, http.StatusBadRequest, "contract_id and schedule_id are required")
		return
	}
	a.store.mu.RLock()
	contract := a.store.Contracts[req.ContractID]
	item := a.store.Schedules[req.ScheduleID]
	merchant := (*Merchant)(nil)
	if contract != nil {
		merchant = a.store.Merchants[contract.MerchantID]
	}
	a.store.mu.RUnlock()
	if contract == nil || item == nil || item.ContractID != contract.ID {
		writeError(w, http.StatusBadRequest, "contract or schedule item not found")
		return
	}
	if contract.ClientID != user.ID {
		writeError(w, http.StatusForbidden, "contract belongs to another client")
		return
	}
	if contract.Status == "cancelled" || contract.Status == "completed" {
		writeError(w, http.StatusConflict, "contract is not payable")
		return
	}
	if item.Status == "paid" {
		writeError(w, http.StatusConflict, "schedule item already paid")
		return
	}
	amount := item.TotalAmount + item.PenaltyAmount - item.PaidAmount
	if !amount.IsPositive() {
		writeError(w, http.StatusBadRequest, "nothing to pay")
		return
	}
	if !merchantYooKassaInstallmentsReady(merchant) {
		writeError(w, http.StatusServiceUnavailable, "продавец не подключил оплату рассрочки через ЮKassa")
		return
	}
	shopID, secret, _ := merchantYooKassaCreds(merchant)

	description := fmt.Sprintf("Платеж по договору %s, взнос #%d", contract.Number, item.InstallmentNumber)
	metadata := map[string]string{
		"contract_id": req.ContractID,
		"schedule_id": req.ScheduleID,
	}
	checkout, err := a.createYooKassaPaymentWithCreds(shopID, secret, contract.MerchantID, user, "installment", amount, description, "payment=return&purpose=installment", metadata)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	checkout.ContractID = req.ContractID
	checkout.ScheduleID = req.ScheduleID

	a.store.mu.Lock()
	a.store.CheckoutPayments[checkout.ID] = checkout
	if err := a.store.persistLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a.store.mu.Unlock()

	writeJSON(w, http.StatusCreated, map[string]any{
		"checkout_id":       checkout.ID,
		"confirmation_url":  checkout.ConfirmationURL,
		"amount":            checkout.Amount,
		"status":            checkout.Status,
		"yookassa_enabled":  true,
	})
}

func (a *App) subscriptionPayWithYooKassa(w http.ResponseWriter, user *User, months int) bool {
	if !yookassaEnabled() {
		return false
	}
	amount := Money(int64(subscriptionPriceRub * months * 100))
	description := fmt.Sprintf("Подписка Installment Go %d мес.", months)
	metadata := map[string]string{
		"months": fmt.Sprintf("%d", months),
	}
	checkout, err := a.createYooKassaPayment(user, "subscription", amount, description, "payment=return&purpose=subscription", metadata)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return true
	}
	checkout.Months = months
	a.store.mu.Lock()
	a.store.CheckoutPayments[checkout.ID] = checkout
	if err := a.store.persistLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, err.Error())
		return true
	}
	a.store.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"checkout_id":      checkout.ID,
		"confirmation_url": checkout.ConfirmationURL,
		"amount_rub":       subscriptionPriceRub * months,
		"status":           "pending",
		"yookassa_enabled": true,
		"message":          "Перейдите на страницу оплаты ЮKassa",
	})
	return true
}

func paymentProviderInfo() map[string]any {
	return map[string]any{
		"yookassa_enabled": yookassaEnabled(),
		"provider":         "yookassa",
	}
}
