package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

func userAccountEnabled(u *User) bool {
	return u != nil && !u.Deactivated
}

// adminPlatformUser — все аккаунты платформы для админки (email подтверждён или нет).
func adminPlatformUser(u *User) bool {
	if u == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(u.Role)) {
	case "admin", "seller":
		return true
	case "buyer":
		if isPlaceholderBuyerEmail(u.Email) && strings.TrimSpace(u.PendingEmail) == "" {
			return false
		}
		if pending := strings.TrimSpace(u.PendingEmail); pending != "" && isPlaceholderBuyerEmail(pending) {
			return false
		}
		return true
	default:
		return false
	}
}

// platformMemberUser — аккаунт платформы (саморегистрация / админ / продавец), не карточка клиента у продавца.
func platformMemberUser(u *User) bool {
	if u == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(u.Role)) {
	case "admin", "seller":
		return true
	case "buyer":
		if isPlaceholderBuyerEmail(u.Email) {
			return false
		}
		if !u.EmailVerified {
			return false
		}
		if strings.TrimSpace(u.PasswordHash) == "" && !userHasGoogleLogin(u) && u.VKID == "" && u.TelegramID == "" {
			return false
		}
		return true
	default:
		return false
	}
}

func (s *Store) adminCountLocked() int {
	n := 0
	for _, u := range s.Users {
		if u != nil && u.Role == "admin" {
			n++
		}
	}
	return n
}

func (s *Store) merchantIDsForUserLocked(userID string) []string {
	var ids []string
	for _, merchant := range s.Merchants {
		if merchant != nil && merchant.UserID == userID {
			ids = append(ids, merchant.ID)
		}
	}
	return ids
}

func (s *Store) userContractNumbersLocked(userID string) []string {
	seen := map[string]bool{}
	var numbers []string
	merchantSet := map[string]bool{}
	for _, id := range s.merchantIDsForUserLocked(userID) {
		merchantSet[id] = true
	}
	for _, contract := range s.Contracts {
		if contract == nil {
			continue
		}
		linked := contract.ClientID == userID
		if !linked && merchantSet[contract.MerchantID] {
			linked = true
		}
		if !linked || seen[contract.ID] {
			continue
		}
		seen[contract.ID] = true
		numbers = append(numbers, contract.Number)
	}
	return numbers
}

func (s *Store) userDeleteBlockReasonLocked(userID string) string {
	if userID == "" {
		return "не указан пользователь"
	}
	user := s.Users[userID]
	if user == nil {
		return "пользователь не найден"
	}
	if user.Role == "admin" && s.adminCountLocked() <= 1 {
		return "нельзя удалить единственного администратора"
	}
	if numbers := s.userContractNumbersLocked(userID); len(numbers) > 0 {
		if len(numbers) > 5 {
			numbers = append(numbers[:5], "…")
		}
		return fmt.Sprintf("есть договоры: %s", strings.Join(numbers, ", "))
	}
	for _, investor := range s.Investors {
		if investor == nil {
			continue
		}
		merchantIDs := s.merchantIDsForUserLocked(userID)
		linked := false
		for _, mid := range merchantIDs {
			if investor.MerchantID == mid {
				linked = true
				break
			}
		}
		if !linked {
			continue
		}
		if reason := s.investorDeleteBlockReasonLocked(investor.ID); reason != "" {
			return fmt.Sprintf("инвестор «%s»: %s", investor.Name, reason)
		}
	}
	return ""
}

func (s *Store) setUserDeactivatedLocked(userID string, deactivated bool) error {
	user := s.Users[userID]
	if user == nil {
		return errors.New("user not found")
	}
	if user.Role == "admin" && deactivated && s.adminCountLocked() <= 1 {
		return errors.New("нельзя деактивировать единственного администратора")
	}
	user.Deactivated = deactivated
	user.UpdatedAt = time.Now().UTC()
	for _, merchant := range s.Merchants {
		if merchant != nil && merchant.UserID == userID {
			merchant.Active = !deactivated
			merchant.UpdatedAt = time.Now().UTC()
		}
	}
	return nil
}

func (s *Store) deleteUserLocked(userID string) error {
	if userID == "" {
		return errors.New("user id is required")
	}
	if reason := s.userDeleteBlockReasonLocked(userID); reason != "" {
		return fmt.Errorf("нельзя удалить: %s", reason)
	}
	user := s.Users[userID]
	if user == nil {
		return errors.New("user not found")
	}
	merchantIDs := s.merchantIDsForUserLocked(userID)
	merchantSet := map[string]bool{}
	for _, id := range merchantIDs {
		merchantSet[id] = true
	}

	for _, investor := range s.Investors {
		if investor == nil || !merchantSet[investor.MerchantID] {
			continue
		}
		if err := s.deleteInvestorLocked(investor.ID); err != nil {
			return err
		}
	}

	var productIDs []string
	for id, product := range s.Products {
		if product != nil && merchantSet[product.MerchantID] {
			productIDs = append(productIDs, id)
		}
	}
	for _, id := range productIDs {
		delete(s.Products, id)
	}

	for id, merchant := range s.Merchants {
		if merchant != nil && merchant.UserID == userID {
			delete(s.Merchants, id)
		}
	}

	if s.SellerClientLinks != nil {
		for id, link := range s.SellerClientLinks {
			if link != nil && (link.SellerID == userID || link.ClientID == userID) {
				delete(s.SellerClientLinks, id)
			}
		}
	}
	if s.ClientDataChanges != nil {
		for id, change := range s.ClientDataChanges {
			if change != nil && change.ClientID == userID {
				delete(s.ClientDataChanges, id)
			}
		}
	}
	if s.GlobalClientVerifications != nil {
		for id, item := range s.GlobalClientVerifications {
			if item != nil && item.ClientID == userID {
				delete(s.GlobalClientVerifications, id)
			}
		}
	}
	if s.ClientPortalShares != nil {
		for id, share := range s.ClientPortalShares {
			if share != nil && (share.ClientID == userID || share.SellerID == userID) {
				delete(s.ClientPortalShares, id)
			}
		}
	}
	if s.ClientReviews != nil {
		for id, review := range s.ClientReviews {
			if review != nil && review.ClientID == userID {
				delete(s.ClientReviews, id)
			}
		}
	}
	if s.SellerReviews != nil {
		for id, review := range s.SellerReviews {
			if review != nil && (review.ClientID == userID || review.SellerID == userID) {
				delete(s.SellerReviews, id)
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

	delete(s.Users, userID)
	return nil
}

func (s *Store) adminSetUserEmailLocked(target *User, email string) error {
	if target == nil {
		return errors.New("пользователь не найден")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if !isValidEmail(email) {
		return errors.New("укажите корректный email")
	}
	for _, u := range s.Users {
		if u == nil || u.ID == target.ID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(u.Email), email) {
			return errors.New("этот email уже используется")
		}
		if strings.EqualFold(strings.TrimSpace(u.PendingEmail), email) {
			return errors.New("этот email уже ожидает подтверждения у другого пользователя")
		}
	}
	target.Email = email
	target.PendingEmail = ""
	target.EmailVerified = true
	target.IsTest = isTestEmail(email)
	applyGoogleLinkAfterEmailVerifyLocked(target, email)
	target.UpdatedAt = time.Now().UTC()
	if merchant := s.merchantForUserLocked(target.ID); merchant != nil {
		merchant.Email = email
		merchant.UpdatedAt = target.UpdatedAt
	}
	return nil
}

func (s *Store) userAdminPayloadLocked(u *User) map[string]any {
	raw, _ := json.Marshal(publicUser(u))
	var payload map[string]any
	_ = json.Unmarshal(raw, &payload)
	if payload == nil {
		payload = map[string]any{}
	}
	if reason := s.userDeleteBlockReasonLocked(u.ID); reason != "" {
		payload["deletable"] = false
		payload["delete_block_reason"] = reason
	} else {
		payload["deletable"] = true
	}
	return payload
}
