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
		found.FirstName = firstName
		found.LastName = lastName
		found.PasswordHash = hashPassword(password)
		found.UpdatedAt = now
		log.Printf("bootstrap admin: updated %s", email)
	}
	if err := a.store.saveLocked(); err != nil {
		log.Printf("bootstrap admin: save failed: %v", err)
	}
}
