package main

import (
	"net/http"
	"testing"
	"time"
)

func TestAcceptInviteFlow(t *testing.T) {
	app := newTestApp(t)
	email := "invited@gmail.com"

	// Создаём приглашённого пользователя как при admin-создании с send_invite.
	app.store.mu.Lock()
	now := time.Now().UTC()
	u := &User{
		ID:            newID(),
		Email:         email,
		Role:          "seller",
		FirstName:     "Иван",
		EmailVerified: false,
		InvitePending: true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	app.store.Users[u.ID] = u
	token, err := app.issueInviteCodeLocked(u.ID, email)
	if err != nil {
		app.store.mu.Unlock()
		t.Fatalf("issueInvite: %v", err)
	}
	_ = app.store.saveLocked()
	app.store.mu.Unlock()

	if len(token) != 48 {
		t.Fatalf("ожидался 48-символьный токен, получено %d", len(token))
	}

	// Принимаем приглашение.
	rec := apiRequest(t, app, http.MethodPost, "/api/auth/accept-invite", "", map[string]any{
		"email":    email,
		"token":    token,
		"password": "secret123",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("accept-invite вернул %d, тело: %s", rec.Code, rec.Body.String())
	}

	app.store.mu.RLock()
	got := app.store.Users[u.ID]
	app.store.mu.RUnlock()
	if got.PasswordHash == "" {
		t.Fatal("пароль не установлен")
	}
	if got.InvitePending {
		t.Fatal("InvitePending должен сброситься")
	}
	if !checkPassword(got.PasswordHash, "secret123") {
		t.Fatal("новый пароль не проходит проверку")
	}

	// Повторное использование того же токена должно провалиться (одноразовый).
	rec2 := apiRequest(t, app, http.MethodPost, "/api/auth/accept-invite", "", map[string]any{
		"email":    email,
		"token":    token,
		"password": "secret999",
	})
	if rec2.Code == http.StatusOK {
		t.Fatal("токен должен быть одноразовым, но принят повторно")
	}
}

func TestResendInvite(t *testing.T) {
	app := newTestApp(t)
	// admin
	app.store.mu.Lock()
	now := time.Now().UTC()
	admin := &User{ID: newID(), Email: "admin@local", Role: "admin", EmailVerified: true, IsTest: true, PasswordHash: hashPassword("secret123"), CreatedAt: now, UpdatedAt: now}
	app.store.Users[admin.ID] = admin
	invited := &User{ID: newID(), Email: "person@gmail.com", Role: "seller", InvitePending: true, CreatedAt: now, UpdatedAt: now}
	app.store.Users[invited.ID] = invited
	_ = app.store.saveLocked()
	app.store.mu.Unlock()
	token := app.issueAccessToken(admin.ID, "", legacyTokenTTL)

	rec := apiRequest(t, app, http.MethodPost, "/api/users/"+invited.ID+"/resend-invite", token, map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("resend-invite вернул %d: %s", rec.Code, rec.Body.String())
	}
	// должен появиться свежий invite-код для приглашённого
	app.store.mu.RLock()
	found := false
	for _, c := range app.store.AuthCodes {
		if c.UserID == invited.ID && c.Purpose == invitePurpose {
			found = true
		}
	}
	app.store.mu.RUnlock()
	if !found {
		t.Fatal("после resend не найден invite-код")
	}

	// не-админ не может
	sellerTok := app.issueAccessToken(invited.ID, "", legacyTokenTTL)
	rec2 := apiRequest(t, app, http.MethodPost, "/api/users/"+invited.ID+"/resend-invite", sellerTok, map[string]any{})
	if rec2.Code == http.StatusOK {
		t.Fatal("не-админ не должен иметь доступ к resend-invite")
	}
}

func TestAcceptInviteWrongToken(t *testing.T) {
	app := newTestApp(t)
	email := "u2@gmail.com"
	app.store.mu.Lock()
	now := time.Now().UTC()
	u := &User{ID: newID(), Email: email, Role: "seller", InvitePending: true, CreatedAt: now, UpdatedAt: now}
	app.store.Users[u.ID] = u
	_, _ = app.issueInviteCodeLocked(u.ID, email)
	_ = app.store.saveLocked()
	app.store.mu.Unlock()

	rec := apiRequest(t, app, http.MethodPost, "/api/auth/accept-invite", "", map[string]any{
		"email":    email,
		"token":    "deadbeef" + "00000000000000000000000000000000000000",
		"password": "secret123",
	})
	if rec.Code == http.StatusOK {
		t.Fatal("неверный токен не должен приниматься")
	}
}
