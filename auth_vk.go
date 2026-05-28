package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

func vkOAuthRedirectURI() string {
	if u := strings.TrimSpace(os.Getenv("VK_REDIRECT_URI")); u != "" {
		return strings.TrimRight(u, "/")
	}
	return appBaseURL() + "/api/auth/oauth/vk/callback"
}

func vkOAuthScope() string {
	return strings.TrimSpace(os.Getenv("VK_OAUTH_SCOPE"))
}

func oauthStateToken() string {
	return randomHex(32)
}

// vkUsesIDProtocol: новые приложения VK ID (id.vk.com) имеют буквенно-цифровой client_id;
// legacy oauth.vk.com — только цифры.
func vkUsesIDProtocol(clientID string) bool {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return false
	}
	for _, c := range clientID {
		if c < '0' || c > '9' {
			return true
		}
	}
	return false
}

func oauthPKCEVerifier() string {
	return randomHex(32)
}

func oauthPKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func vkOAuthAuthorizeURL(state string, entry *oauthState) (string, error) {
	clientID := strings.TrimSpace(os.Getenv("VK_CLIENT_ID"))
	if clientID == "" {
		return "", fmt.Errorf("VK OAuth не настроен")
	}
	redirectURI := vkOAuthRedirectURI()
	if vkUsesIDProtocol(clientID) {
		if entry.CodeVerifier == "" {
			entry.CodeVerifier = oauthPKCEVerifier()
		}
		q := url.Values{}
		q.Set("response_type", "code")
		q.Set("client_id", clientID)
		q.Set("redirect_uri", redirectURI)
		q.Set("state", state)
		q.Set("code_challenge", oauthPKCEChallenge(entry.CodeVerifier))
		q.Set("code_challenge_method", "S256")
		if scope := vkOAuthScope(); scope != "" {
			q.Set("scope", scope)
		}
		return "https://id.vk.ru/authorize?" + q.Encode(), nil
	}
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("scope", "email")
	q.Set("state", state)
	q.Set("v", "5.131")
	return "https://oauth.vk.com/authorize?" + q.Encode(), nil
}

func (a *App) fetchVKProfile(ctx context.Context, code, deviceID, state string, entry oauthState) (oauthProfile, error) {
	clientID := strings.TrimSpace(os.Getenv("VK_CLIENT_ID"))
	if vkUsesIDProtocol(clientID) {
		return a.fetchVKIDProfile(ctx, code, deviceID, state, entry)
	}
	return fetchVKLegacyProfile(code)
}

func (a *App) fetchVKIDProfile(ctx context.Context, code, deviceID, state string, entry oauthState) (oauthProfile, error) {
	clientID := strings.TrimSpace(os.Getenv("VK_CLIENT_ID"))
	if entry.CodeVerifier == "" {
		return oauthProfile{}, fmt.Errorf("vk id: отсутствует code_verifier")
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code_verifier", entry.CodeVerifier)
	form.Set("redirect_uri", vkOAuthRedirectURI())
	form.Set("code", code)
	form.Set("client_id", clientID)
	form.Set("device_id", deviceID)
	form.Set("state", state)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://id.vk.ru/oauth2/auth", strings.NewReader(form.Encode()))
	if err != nil {
		return oauthProfile{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return oauthProfile{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return oauthProfile{}, err
	}
	var tokenResp struct {
		UserID      json.Number `json:"user_id"`
		AccessToken string      `json:"access_token"`
		Error       string      `json:"error"`
		ErrorDesc   string      `json:"error_description"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return oauthProfile{}, fmt.Errorf("vk id token: %w", err)
	}
	if tokenResp.Error != "" {
		msg := strings.TrimSpace(tokenResp.ErrorDesc)
		if msg == "" {
			msg = tokenResp.Error
		}
		return oauthProfile{}, fmt.Errorf("vk id: %s", msg)
	}
	if tokenResp.AccessToken == "" {
		return oauthProfile{}, fmt.Errorf("vk id: пустой access_token")
	}

	userForm := url.Values{}
	userForm.Set("client_id", clientID)
	userForm.Set("access_token", tokenResp.AccessToken)
	userReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://id.vk.ru/oauth2/user_info", strings.NewReader(userForm.Encode()))
	if err != nil {
		return oauthProfile{}, err
	}
	userReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	userResp, err := http.DefaultClient.Do(userReq)
	if err != nil {
		return oauthProfile{}, err
	}
	defer userResp.Body.Close()
	userBody, err := io.ReadAll(userResp.Body)
	if err != nil {
		return oauthProfile{}, err
	}
	var info struct {
		User struct {
			UserID    json.Number `json:"user_id"`
			FirstName string      `json:"first_name"`
			LastName  string      `json:"last_name"`
			Email     string      `json:"email"`
		} `json:"user"`
		Error     string `json:"error"`
		ErrorDesc string `json:"error_description"`
	}
	if err := json.Unmarshal(userBody, &info); err != nil {
		return oauthProfile{}, err
	}
	if info.Error != "" {
		msg := strings.TrimSpace(info.ErrorDesc)
		if msg == "" {
			msg = info.Error
		}
		return oauthProfile{}, fmt.Errorf("vk id user_info: %s", msg)
	}

	providerID := info.User.UserID.String()
	if providerID == "" {
		providerID = tokenResp.UserID.String()
	}
	email := strings.ToLower(strings.TrimSpace(info.User.Email))
	return oauthProfile{
		Provider:      "vk",
		ProviderID:    providerID,
		Email:         email,
		EmailVerified: email != "" && isGmailAddress(email),
		FirstName:     info.User.FirstName,
		LastName:      info.User.LastName,
	}, nil
}

// vkLegacyClient is a shared HTTP client with a timeout for legacy VK OAuth calls.
// http.DefaultClient has no timeout and would leave goroutines hanging on slow responses.
var vkLegacyClient = &http.Client{Timeout: 15 * time.Second}

func fetchVKLegacyProfile(code string) (oauthProfile, error) {
	clientID := strings.TrimSpace(os.Getenv("VK_CLIENT_ID"))
	clientSecret := strings.TrimSpace(os.Getenv("VK_CLIENT_SECRET"))
	redirectURI := vkOAuthRedirectURI()
	// Note: the legacy VK OAuth API requires client_id and client_secret as URL
	// query parameters — there is no supported POST-body alternative for this
	// endpoint. Credentials will appear in VK server access logs; use VK ID
	// (alphanumeric client_id) to avoid this via PKCE instead.
	tokenURL := fmt.Sprintf(
		"https://oauth.vk.com/access_token?client_id=%s&client_secret=%s&redirect_uri=%s&code=%s",
		url.QueryEscape(clientID),
		url.QueryEscape(clientSecret),
		url.QueryEscape(redirectURI),
		url.QueryEscape(code),
	)
	resp, err := vkLegacyClient.Get(tokenURL)
	if err != nil {
		return oauthProfile{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return oauthProfile{}, err
	}
	var tokenResp struct {
		UserID      int64  `json:"user_id"`
		Email       string `json:"email"`
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return oauthProfile{}, err
	}
	if tokenResp.Error != "" {
		return oauthProfile{}, fmt.Errorf("vk oauth: %s", tokenResp.ErrorDesc)
	}
	userURL := fmt.Sprintf(
		"https://api.vk.com/method/users.get?user_ids=%d&fields=first_name,last_name&access_token=%s&v=5.131",
		tokenResp.UserID, url.QueryEscape(tokenResp.AccessToken),
	)
	userResp, err := vkLegacyClient.Get(userURL)
	if err != nil {
		return oauthProfile{}, err
	}
	defer userResp.Body.Close()
	userBody, err := io.ReadAll(io.LimitReader(userResp.Body, 1<<20))
	if err != nil {
		return oauthProfile{}, err
	}
	var users struct {
		Response []struct {
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
		} `json:"response"`
	}
	if err := json.Unmarshal(userBody, &users); err != nil {
		return oauthProfile{}, err
	}
	firstName, lastName := "", ""
	if len(users.Response) > 0 {
		firstName = users.Response[0].FirstName
		lastName = users.Response[0].LastName
	}
	return oauthProfile{
		Provider:      "vk",
		ProviderID:    strconv.FormatInt(tokenResp.UserID, 10),
		Email:         strings.ToLower(strings.TrimSpace(tokenResp.Email)),
		EmailVerified: tokenResp.Email != "" && isGmailAddress(tokenResp.Email),
		FirstName:     firstName,
		LastName:      lastName,
	}, nil
}
