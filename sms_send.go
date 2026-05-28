package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func smsEnabled() bool {
	return strings.TrimSpace(os.Getenv("SMS_PROVIDER")) != ""
}

func smsProvider() string {
	return strings.ToLower(strings.TrimSpace(os.Getenv("SMS_PROVIDER")))
}

func sendSMS(phone, text string) error {
	phone = normalizePhone(phone)
	if phone == "" {
		return fmt.Errorf("invalid phone")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Errorf("empty message")
	}
	switch smsProvider() {
	case "smsc":
		return sendSMSViaSMSC(phone, text)
	case "smsru":
		return sendSMSViaSMSRu(phone, text)
	default:
		return fmt.Errorf("SMS_PROVIDER not configured (use smsc or smsru)")
	}
}

func sendSMSViaSMSC(phone, text string) error {
	login := strings.TrimSpace(os.Getenv("SMSC_LOGIN"))
	password := strings.TrimSpace(os.Getenv("SMSC_PASSWORD"))
	if login == "" || password == "" {
		return fmt.Errorf("SMSC_LOGIN and SMSC_PASSWORD required")
	}
	values := url.Values{}
	// Credentials are sent via POST body, not URL query, to avoid them
	// appearing in server-side access logs on smsc.ru.
	values.Set("login", login)
	values.Set("psw", password)
	values.Set("phones", phone)
	values.Set("mes", text)
	values.Set("fmt", "3")
	if sender := strings.TrimSpace(os.Getenv("SMSC_SENDER")); sender != "" {
		values.Set("sender", sender)
	}
	return smsHTTPPostJSON("https://smsc.ru/sys/send.php", values)
}

func sendSMSViaSMSRu(phone, text string) error {
	apiID := strings.TrimSpace(os.Getenv("SMSRU_API_ID"))
	if apiID == "" {
		return fmt.Errorf("SMSRU_API_ID required")
	}
	values := url.Values{}
	// api_id is sent via POST body to keep credentials out of access logs.
	values.Set("api_id", apiID)
	values.Set("to", phone)
	values.Set("msg", text)
	values.Set("json", "1")
	return smsHTTPPostJSON("https://sms.ru/sms/send", values)
}

func smsHTTPPostJSON(endpoint string, values url.Values) error {
	client := &http.Client{Timeout: 20 * time.Second}
	res, err := client.PostForm(endpoint, values)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		return fmt.Errorf("sms HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	if errText := smsResponseError(payload); errText != "" {
		return errors.New(errText)
	}
	return nil
}

func smsResponseError(payload map[string]any) string {
	if payload == nil {
		return ""
	}
	if errVal, ok := payload["error"].(string); ok && strings.TrimSpace(errVal) != "" {
		return errVal
	}
	if errCode, ok := payload["error_code"].(float64); ok && errCode != 0 {
		if msg, ok := payload["error_text"].(string); ok && msg != "" {
			return msg
		}
		return fmt.Sprintf("sms error code %.0f", errCode)
	}
	if status, ok := payload["status"].(string); ok && status == "ERROR" {
		if msg, ok := payload["status_text"].(string); ok {
			return msg
		}
		return "sms send failed"
	}
	return ""
}
