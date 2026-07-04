package main

// admin_account_lifecycle.go — приглашения, бесплатный доступ, отложенное удаление аккаунтов.

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// ─── Invite token ────────────────────────────────────────────────────────────

const invitePurpose = "invite"
const inviteExpiry = 7 * 24 * time.Hour

// issueInviteCodeLocked генерирует токен приглашения, сохраняет в AuthCodes и
// возвращает plainToken для вставки в ссылку письма.
func (a *App) issueInviteCodeLocked(userID, email string) (string, error) {
	a.store.purgeExpiredAuthCodesLocked()
	// Удалим старые приглашения для этого пользователя.
	for id, entry := range a.store.AuthCodes {
		if entry.UserID == userID && entry.Purpose == invitePurpose {
			delete(a.store.AuthCodes, id)
		}
	}

	plainToken := randomHex(24) // 48-char hex, достаточно безопасен для URL
	now := time.Now().UTC()
	entry := &AuthCode{
		ID:        newID(),
		UserID:    userID,
		Email:     strings.ToLower(strings.TrimSpace(email)),
		Code:      a.hashAuthCode(plainToken),
		Purpose:   invitePurpose,
		ExpiresAt: now.Add(inviteExpiry),
		CreatedAt: now,
	}
	a.store.AuthCodes[entry.ID] = entry
	return plainToken, nil
}

// sendInviteEmail отправляет письмо-приглашение новому пользователю.
func (a *App) sendInviteEmail(email, firstName, token string) {
	base := strings.TrimRight(appBaseURL(), "/")
	link := fmt.Sprintf("%s/#/accept-invite?token=%s&email=%s", base, token, email)
	name := strings.TrimSpace(firstName)
	if name == "" {
		name = "Пользователь"
	}
	subject := "Приглашение в InstallmentGo"
	body := fmt.Sprintf(
		"Здравствуйте, %s!\n\n"+
			"Для вас создан аккаунт в системе учёта рассрочек InstallmentGo.\n\n"+
			"Для активации аккаунта и установки пароля перейдите по ссылке:\n%s\n\n"+
			"Ссылка действует %d часов.\n\n"+
			"Если вы не ожидали это письмо — просто проигнорируйте его.",
		name, link, int(inviteExpiry.Hours()),
	)
	if err := a.sendEmail(email, subject, body); err != nil {
		log.Printf("invite email send error to %s: %v", email, err)
	}
}

// handleResendInvite — POST /api/users/:id/resend-invite (admin).
// Перевыпускает токен приглашения и повторно отправляет письмо. Полезно, когда
// ссылка истекла, была использована или письмо не дошло.
func (a *App) handleResendInvite(w http.ResponseWriter, r *http.Request, user *User, targetID string) {
	if !isAdmin(user) {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	a.store.mu.Lock()
	target := a.store.Users[targetID]
	if target == nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusNotFound, "пользователь не найден")
		return
	}
	email := strings.ToLower(strings.TrimSpace(target.Email))
	if email == "" {
		email = strings.ToLower(strings.TrimSpace(target.PendingEmail))
	}
	if email == "" {
		a.store.mu.Unlock()
		writeError(w, http.StatusBadRequest, "у пользователя не указан email")
		return
	}
	target.InvitePending = true
	target.UpdatedAt = time.Now().UTC()
	token, _ := a.issueInviteCodeLocked(target.ID, email)
	if err := a.store.persistLocked(); err != nil {
		a.store.mu.Unlock()
		writeError(w, http.StatusInternalServerError, "не удалось сохранить")
		return
	}
	firstName := target.FirstName
	a.store.mu.Unlock()

	a.sendInviteEmail(email, firstName, token)
	auditLog("invite_resent", "info", "admin resent invite", r, user.ID, map[string]any{"target_user_id": targetID, "email": email})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "email": email})
}

// handleAuthAcceptInvite — POST /api/auth/accept-invite
// Тело: { "email": "...", "token": "...", "password": "..." }
func (a *App) handleAuthAcceptInvite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	// Тот же лимит, что и для смены/сброса пароля: защита от перебора токена.
	if !a.rateLimitSensitiveAuth(w, r) {
		return
	}
	var req struct {
		Email    string `json:"email"`
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	token := strings.TrimSpace(req.Token)
	password := strings.TrimSpace(req.Password)
	if email == "" || token == "" {
		writeError(w, http.StatusBadRequest, "email и token обязательны")
		return
	}
	// Единая парольная политика (в production — длина 10+ и сложность).
	if err := validatePasswordPolicy(password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	a.store.mu.Lock()
	defer a.store.mu.Unlock()

	// Найти пользователя по email.
	var user *User
	for _, u := range a.store.Users {
		if strings.EqualFold(u.Email, email) || strings.EqualFold(u.PendingEmail, email) {
			user = u
			break
		}
	}
	if user == nil {
		writeError(w, http.StatusNotFound, "аккаунт не найден")
		return
	}
	if !a.verifyAuthCodeLocked(user.ID, email, token, invitePurpose) {
		// Понятная подсказка для самого частого случая — повторный клик по уже
		// использованной ссылке (токен одноразовый).
		if user.PasswordHash != "" && !user.InvitePending {
			writeError(w, http.StatusUnauthorized, "Этот аккаунт уже активирован. Войдите по паролю или воспользуйтесь «Забыли пароль».")
			return
		}
		writeError(w, http.StatusUnauthorized, "Ссылка недействительна или устарела. Попросите администратора отправить приглашение повторно.")
		return
	}

	user.PasswordHash = hashPassword(password)
	user.InvitePending = false
	user.EmailVerified = true
	if user.PendingEmail != "" {
		user.Email = user.PendingEmail
		user.PendingEmail = ""
	}
	user.UpdatedAt = time.Now().UTC()

	if err := a.store.persistLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ─── Scheduled deletion ───────────────────────────────────────────────────────

const defaultDeletionDays = 30

// scheduleUserDeletionLocked помечает аккаунт к удалению через days дней.
func (s *Store) scheduleUserDeletionLocked(userID, requestedBy string, days int) error {
	user := s.Users[userID]
	if user == nil {
		return fmt.Errorf("пользователь не найден")
	}
	if user.Role == "admin" && s.adminCountLocked() <= 1 {
		return fmt.Errorf("нельзя запланировать удаление единственного администратора")
	}
	if days <= 0 {
		days = defaultDeletionDays
	}
	t := time.Now().UTC().AddDate(0, 0, days)
	user.DeletionScheduledAt = &t
	user.DeletionRequestedBy = requestedBy
	user.UpdatedAt = time.Now().UTC()
	return nil
}

// cancelUserDeletionLocked отменяет запланированное удаление.
func (s *Store) cancelUserDeletionLocked(userID string) error {
	user := s.Users[userID]
	if user == nil {
		return fmt.Errorf("пользователь не найден")
	}
	user.DeletionScheduledAt = nil
	user.DeletionRequestedBy = ""
	user.UpdatedAt = time.Now().UTC()
	return nil
}

// smartDeleteUserLocked удаляет аккаунт и связанные данные, сохраняя
// клиентов в общей базе. Вызывается при плановом удалении.
func (s *Store) smartDeleteUserLocked(userID string) error {
	user := s.Users[userID]
	if user == nil {
		return fmt.Errorf("пользователь не найден: %s", userID)
	}

	merchantIDs := s.merchantIDsForUserLocked(userID)
	merchantSet := map[string]bool{}
	for _, id := range merchantIDs {
		merchantSet[id] = true
	}

	// Собрать ID договоров.
	var contractIDs []string
	for id, c := range s.Contracts {
		if c != nil && merchantSet[c.MerchantID] {
			contractIDs = append(contractIDs, id)
		}
	}
	contractSet := map[string]bool{}
	for _, id := range contractIDs {
		contractSet[id] = true
	}

	// Удалить графики платежей.
	if s.Schedules != nil {
		for id, sched := range s.Schedules {
			if sched != nil && contractSet[sched.ContractID] {
				delete(s.Schedules, id)
			}
		}
	}

	// Удалить платежи.
	if s.Payments != nil {
		for id, p := range s.Payments {
			if p != nil && contractSet[p.ContractID] {
				delete(s.Payments, id)
			}
		}
	}

	// Удалить сами договоры.
	for id := range contractSet {
		delete(s.Contracts, id)
	}

	// Найти приватных клиентов (связанных только с этим продавцом и не в общей базе).
	privateClientIDs := s.findPrivateClientsForSellerLocked(userID)
	for _, clientID := range privateClientIDs {
		s.deleteUserDataLocked(clientID)
		delete(s.Users, clientID)
	}

	// Обычное удаление продавца и его данных.
	return s.deleteUserLocked(userID)
}

// findPrivateClientsForSellerLocked возвращает IDs клиентов, которые связаны
// только с данным продавцом и не верифицированы в общей базе.
func (s *Store) findPrivateClientsForSellerLocked(sellerID string) []string {
	var result []string
	for _, link := range s.SellerClientLinks {
		if link == nil || link.SellerID != sellerID {
			continue
		}
		clientID := link.ClientID
		client := s.Users[clientID]
		if client == nil || client.Role != "buyer" {
			continue
		}
		// Оставить клиентов, добавленных в общую базу.
		if v := s.GlobalClientVerifications[clientID]; v != nil && v.Status == "verified" {
			continue
		}
		// Оставить клиентов, связанных с другими продавцами.
		sharedWithOthers := false
		for _, otherLink := range s.SellerClientLinks {
			if otherLink != nil && otherLink.ClientID == clientID && otherLink.SellerID != sellerID {
				sharedWithOthers = true
				break
			}
		}
		if !sharedWithOthers {
			result = append(result, clientID)
		}
	}
	return result
}

// deleteUserDataLocked удаляет побочные записи клиента, не трогая саму запись Users.
func (s *Store) deleteUserDataLocked(userID string) {
	if s.SellerClientLinks != nil {
		for id, link := range s.SellerClientLinks {
			if link != nil && (link.ClientID == userID || link.SellerID == userID) {
				delete(s.SellerClientLinks, id)
			}
		}
	}
	if s.ClientDataChanges != nil {
		for id, ch := range s.ClientDataChanges {
			if ch != nil && ch.ClientID == userID {
				delete(s.ClientDataChanges, id)
			}
		}
	}
	if s.GlobalClientVerifications != nil {
		for id, v := range s.GlobalClientVerifications {
			if v != nil && v.ClientID == userID {
				delete(s.GlobalClientVerifications, id)
			}
		}
	}
	if s.ClientPortalShares != nil {
		for id, share := range s.ClientPortalShares {
			if share != nil && share.ClientID == userID {
				delete(s.ClientPortalShares, id)
			}
		}
	}
	if s.ClientReviews != nil {
		for id, rev := range s.ClientReviews {
			if rev != nil && rev.ClientID == userID {
				delete(s.ClientReviews, id)
			}
		}
	}
	if s.PassportDocuments != nil {
		for id, doc := range s.PassportDocuments {
			if doc != nil && doc.ClientID == userID {
				delete(s.PassportDocuments, id)
			}
		}
	}
	if s.AuthCodes != nil {
		for id, code := range s.AuthCodes {
			if code != nil && code.UserID == userID {
				delete(s.AuthCodes, id)
			}
		}
	}
}

// runScheduledDeletions проверяет и выполняет плановые удаления.
func (a *App) runScheduledDeletions() {
	now := time.Now().UTC()
	a.store.mu.Lock()
	var toDelete []string
	for id, u := range a.store.Users {
		if u != nil && u.DeletionScheduledAt != nil && !u.DeletionScheduledAt.After(now) {
			toDelete = append(toDelete, id)
		}
	}
	deleted := 0
	for _, userID := range toDelete {
		if err := a.store.smartDeleteUserLocked(userID); err != nil {
			log.Printf("scheduled deletion failed for %s: %v", userID, err)
			continue
		}
		deleted++
		log.Printf("scheduled deletion executed for user %s", userID)
	}
	if deleted > 0 {
		if err := a.store.persistLocked(); err != nil {
			log.Printf("scheduled deletion: persist error: %v", err)
		}
	}
	a.store.mu.Unlock()
}

// startDeletionSchedulerWorker запускает фоновую проверку раз в час.
func (a *App) startDeletionSchedulerWorker(ctx context.Context) {
	go func() {
		// Начальная проверка через минуту после старта.
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		a.runScheduledDeletions()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.runScheduledDeletions()
			}
		}
	}()
	log.Printf("background worker: deletion scheduler every 1h")
}
