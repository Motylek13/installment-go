package main

import (
	"log"
	"os"
	"strings"
	"time"
)

func registrationEnabled() bool {
	v := strings.TrimSpace(os.Getenv("ALLOW_REGISTRATION"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

// oauthLoginEnabled: вход/привязка Google/VK/Telegram без открытой регистрации по email.
// OAUTH_LOGIN_ENABLED=false явно отключает новых пользователей через OAuth.
func oauthLoginEnabled() bool {
	if registrationEnabled() {
		return true
	}
	v := strings.TrimSpace(os.Getenv("OAUTH_LOGIN_ENABLED"))
	if v == "0" || strings.EqualFold(v, "false") || strings.EqualFold(v, "no") {
		return false
	}
	return true
}

func adminForceResetPassword() bool {
	v := strings.TrimSpace(os.Getenv("ADMIN_FORCE_RESET_PASSWORD"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func (a *App) ensureBootstrapAdmin() {
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	password := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD"))
	if email == "" || password == "" {
		log.Printf("bootstrap admin: skipped (set ADMIN_EMAIL and ADMIN_PASSWORD)")
		return
	}
	firstName := strings.TrimSpace(getenv("ADMIN_FIRST_NAME", "Admin"))
	lastName := strings.TrimSpace(getenv("ADMIN_LAST_NAME", ""))
	if lastName == "" {
		lastName = "Panel"
	}

	a.store.mu.Lock()
	defer a.store.mu.Unlock()

	var found *User
	for _, u := range a.store.Users {
		if strings.EqualFold(u.Email, email) {
			found = u
			break
		}
	}
	now := time.Now().UTC()
	if found == nil {
		found = &User{
			ID:            newID(),
			Email:         email,
			PasswordHash:  hashPassword(password),
			Role:          "admin",
			FirstName:     firstName,
			LastName:      lastName,
			EmailVerified: true,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		a.store.Users[found.ID] = found
		log.Printf("bootstrap admin: created %s", email)
	} else {
		found.Role = "admin"
		found.EmailVerified = true
		if strings.TrimSpace(found.FirstName) == "" {
			found.FirstName = firstName
		}
		if strings.TrimSpace(found.LastName) == "" {
			found.LastName = lastName
		}
		if adminForceResetPassword() || strings.TrimSpace(found.PasswordHash) == "" {
			found.PasswordHash = hashPassword(password)
			found.UpdatedAt = now
			if adminForceResetPassword() {
				log.Printf("bootstrap admin: password reset from env for %s (ADMIN_FORCE_RESET_PASSWORD)", email)
			} else {
				log.Printf("bootstrap admin: restored password from env for %s (password_hash was missing in store)", email)
			}
		} else {
			log.Printf("bootstrap admin: kept existing password for %s (чтобы применить ADMIN_PASSWORD из .env: ADMIN_FORCE_RESET_PASSWORD=true и перезапуск app)", email)
		}
	}
	if err := a.store.persistLocked(); err != nil {
		log.Printf("bootstrap admin: persist failed: %v", err)
	}
}
