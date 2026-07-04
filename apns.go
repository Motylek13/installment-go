package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// APNs delivery via HTTP/2 + JWT (ES256, ключ .p8 из Apple Developer).
//
// Env:
//   APNS_KEY_FILE — путь к AuthKey_XXXXXXXXXX.p8 (или APNS_KEY с PEM-содержимым)
//   APNS_KEY_ID   — Key ID из Apple Developer
//   APNS_TEAM_ID  — Team ID
//   APNS_TOPIC    — bundle id приложения (по умолчанию ru.nomadus.installmentgo)
//   APNS_ENV      — production | sandbox (по умолчанию production)

type apnsClient struct {
	keyID   string
	teamID  string
	topic   string
	host    string
	key     *ecdsa.PrivateKey
	client  *http.Client
	mu      sync.Mutex
	jwt     string
	jwtTime time.Time
}

var (
	apnsOnce   sync.Once
	apnsShared *apnsClient
)

func apnsFromEnv() *apnsClient {
	apnsOnce.Do(func() {
		keyID := strings.TrimSpace(os.Getenv("APNS_KEY_ID"))
		teamID := strings.TrimSpace(os.Getenv("APNS_TEAM_ID"))
		if keyID == "" || teamID == "" {
			return
		}
		pemData := []byte(os.Getenv("APNS_KEY"))
		if len(bytes.TrimSpace(pemData)) == 0 {
			path := strings.TrimSpace(os.Getenv("APNS_KEY_FILE"))
			if path == "" {
				return
			}
			data, err := os.ReadFile(path)
			if err != nil {
				log.Printf("apns: cannot read key file: %v", err)
				return
			}
			pemData = data
		}
		block, _ := pem.Decode(pemData)
		if block == nil {
			log.Printf("apns: invalid PEM in key")
			return
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			log.Printf("apns: parse key: %v", err)
			return
		}
		ecKey, ok := parsed.(*ecdsa.PrivateKey)
		if !ok {
			log.Printf("apns: key is not ECDSA")
			return
		}
		topic := strings.TrimSpace(os.Getenv("APNS_TOPIC"))
		if topic == "" {
			topic = "ru.nomadus.installmentgo"
		}
		host := "https://api.push.apple.com"
		if strings.EqualFold(strings.TrimSpace(os.Getenv("APNS_ENV")), "sandbox") {
			host = "https://api.sandbox.push.apple.com"
		}
		apnsShared = &apnsClient{
			keyID:  keyID,
			teamID: teamID,
			topic:  topic,
			host:   host,
			key:    ecKey,
			client: &http.Client{Timeout: 15 * time.Second},
		}
		log.Printf("apns: configured (topic=%s env=%s)", topic, host)
	})
	return apnsShared
}

func base64URL(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

// bearerToken возвращает JWT, кэшированный на ~50 минут (Apple требует обновление раз в 20–60 мин).
func (c *apnsClient) bearerToken() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jwt != "" && time.Since(c.jwtTime) < 50*time.Minute {
		return c.jwt, nil
	}
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": c.keyID})
	claims, _ := json.Marshal(map[string]any{"iss": c.teamID, "iat": time.Now().Unix()})
	signing := base64URL(header) + "." + base64URL(claims)
	digest := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, c.key, digest[:])
	if err != nil {
		return "", err
	}
	// JWT ES256: r и s в фиксированных 32-байтовых блоках.
	sig := make([]byte, 64)
	rBytes, sBytes := r.Bytes(), s.Bytes()
	copy(sig[32-len(rBytes):32], rBytes)
	copy(sig[64-len(sBytes):], sBytes)
	c.jwt = signing + "." + base64URL(sig)
	c.jwtTime = time.Now()
	return c.jwt, nil
}

type apnsPushResult struct {
	Status     int
	Reason     string
	BadToken   bool // токен мёртв — можно деактивировать
}

func (c *apnsClient) send(deviceToken, title, body string, payload map[string]any) apnsPushResult {
	token, err := c.bearerToken()
	if err != nil {
		return apnsPushResult{Status: 0, Reason: err.Error()}
	}
	aps := map[string]any{
		"alert": map[string]string{"title": title, "body": body},
		"sound": "default",
	}
	full := map[string]any{"aps": aps}
	for k, v := range payload {
		full[k] = v
	}
	data, _ := json.Marshal(full)
	req, err := http.NewRequest(http.MethodPost, c.host+"/3/device/"+deviceToken, bytes.NewReader(data))
	if err != nil {
		return apnsPushResult{Status: 0, Reason: err.Error()}
	}
	req.Header.Set("Authorization", "bearer "+token)
	req.Header.Set("apns-topic", c.topic)
	req.Header.Set("apns-push-type", "alert")
	req.Header.Set("apns-priority", "10")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return apnsPushResult{Status: 0, Reason: err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return apnsPushResult{Status: 200}
	}
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var apiErr struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(respBody, &apiErr)
	bad := resp.StatusCode == http.StatusGone ||
		apiErr.Reason == "BadDeviceToken" || apiErr.Reason == "Unregistered" || apiErr.Reason == "DeviceTokenNotForTopic"
	return apnsPushResult{Status: resp.StatusCode, Reason: apiErr.Reason, BadToken: bad}
}

// sendMobilePush отправляет push всем активным iOS-токенам пользователя.
// Возвращает количество успешных доставок; мёртвые токены деактивирует.
func (a *App) sendMobilePush(userID, title, body string, payload map[string]any) int {
	client := apnsFromEnv()
	if client == nil {
		return 0
	}
	a.store.mu.RLock()
	tokens := make([]*MobileDeviceToken, 0, 2)
	for _, rec := range a.store.MobileDeviceTokens {
		if rec != nil && rec.Active && rec.UserID == userID && rec.Platform == "ios" {
			tokens = append(tokens, rec)
		}
	}
	a.store.mu.RUnlock()
	if len(tokens) == 0 {
		return 0
	}
	sent := 0
	deadIDs := make([]string, 0)
	for _, rec := range tokens {
		result := client.send(rec.Token, title, body, payload)
		switch {
		case result.Status == 200:
			sent++
		case result.BadToken:
			deadIDs = append(deadIDs, rec.ID)
		default:
			log.Printf("apns: push to user %s failed: status=%d reason=%s", userID, result.Status, result.Reason)
		}
	}
	if len(deadIDs) > 0 {
		now := time.Now().UTC()
		a.store.mu.Lock()
		for _, id := range deadIDs {
			if rec := a.store.MobileDeviceTokens[id]; rec != nil {
				rec.Active = false
				rec.UpdatedAt = now
			}
		}
		_ = a.store.saveLocked()
		a.store.mu.Unlock()
	}
	return sent
}

// runSellerOverduePush отправляет продавцам ежедневную сводку по платежам (сегодня + просрочка).
func (a *App) runSellerOverduePush() {
	if apnsFromEnv() == nil {
		return
	}
	type sellerDigest struct {
		userID  string
		overdue int
		today   int
	}
	todayStr := time.Now().UTC().Format("2006-01-02")

	a.store.mu.RLock()
	// Продавцы, у которых есть активные iOS-токены.
	sellersWithTokens := map[string]bool{}
	for _, rec := range a.store.MobileDeviceTokens {
		if rec != nil && rec.Active && rec.Platform == "ios" {
			sellersWithTokens[rec.UserID] = true
		}
	}
	digests := make([]sellerDigest, 0)
	for userID := range sellersWithTokens {
		user := a.store.Users[userID]
		if user == nil || user.Role != "seller" {
			continue
		}
		digest := sellerDigest{userID: userID}
		for _, item := range a.store.Schedules {
			if item == nil || item.Status == "paid" {
				continue
			}
			contract := a.store.Contracts[item.ContractID]
			if contract == nil || !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
				continue
			}
			if item.DueDate == todayStr {
				digest.today++
			} else if item.DueDate < todayStr {
				digest.overdue++
			}
		}
		if digest.overdue > 0 || digest.today > 0 {
			digests = append(digests, digest)
		}
	}
	a.store.mu.RUnlock()

	for _, d := range digests {
		parts := make([]string, 0, 2)
		if d.today > 0 {
			parts = append(parts, fmt.Sprintf("платежей сегодня: %d", d.today))
		}
		if d.overdue > 0 {
			parts = append(parts, fmt.Sprintf("просрочено: %d", d.overdue))
		}
		body := strings.Join(parts, ", ")
		sent := a.sendMobilePush(d.userID, "Installment Go", strings.ToUpper(body[:1])+body[1:], map[string]any{
			"kind": "daily_digest",
		})
		if sent > 0 {
			log.Printf("apns: daily digest sent to seller %s (%s)", d.userID, body)
		}
	}
}
