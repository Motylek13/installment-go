package main

import (
	"net/http"
	"strings"
)

const (
	MerchantRoleOwner   = "owner"
	MerchantRoleFull    = "full"
	MerchantRoleCashier = "cashier"
	MerchantRoleViewer  = "viewer"

	PermView           = "view"
	PermPayment        = "payment"
	PermFinance        = "finance"
	PermRemind         = "remind"
	PermContractWrite  = "contract_write"
	PermContractCancel = "contract_cancel"
	PermProductWrite   = "product_write"
	PermClientWrite    = "client_write"
	PermInvestor       = "investor"
	PermSettings       = "settings"
	PermTeam           = "team"
	PermImport         = "import"
)

func normalizeMerchantMemberRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case MerchantRoleOwner:
		return MerchantRoleOwner
	case MerchantRoleFull, "manager":
		return MerchantRoleFull
	case MerchantRoleCashier, "accountant":
		return MerchantRoleCashier
	case MerchantRoleViewer, "view", "readonly", "read_only", "read":
		return MerchantRoleViewer
	default:
		return ""
	}
}

func merchantRoleLabel(role string) string {
	switch normalizeMerchantMemberRole(role) {
	case MerchantRoleOwner:
		return "Владелец"
	case MerchantRoleFull:
		return "Полный доступ"
	case MerchantRoleCashier:
		return "Кассир"
	case MerchantRoleViewer:
		return "Только просмотр"
	default:
		return role
	}
}

func merchantPermLabel(perm string) string {
	switch perm {
	case PermView:
		return "просмотр"
	case PermPayment:
		return "запись платежей"
	case PermFinance:
		return "касса и карты"
	case PermRemind:
		return "напоминания клиентам"
	case PermContractWrite:
		return "создание и изменение договоров"
	case PermContractCancel:
		return "отмена договоров"
	case PermProductWrite:
		return "товары"
	case PermClientWrite:
		return "клиенты"
	case PermInvestor:
		return "инвесторы"
	case PermSettings:
		return "настройки магазина"
	case PermTeam:
		return "команда"
	case PermImport:
		return "импорт"
	default:
		return perm
	}
}

func roleHasPermission(role, perm string) bool {
	role = normalizeMerchantMemberRole(role)
	if role == MerchantRoleOwner {
		return true
	}
	perms := map[string]bool{PermView: true}
	switch role {
	case MerchantRoleViewer:
		// view only
	case MerchantRoleCashier:
		perms[PermPayment] = true
		perms[PermFinance] = true
		perms[PermRemind] = true
	case MerchantRoleFull:
		perms[PermPayment] = true
		perms[PermFinance] = true
		perms[PermRemind] = true
		perms[PermContractWrite] = true
		perms[PermContractCancel] = true
		perms[PermProductWrite] = true
		perms[PermClientWrite] = true
		perms[PermInvestor] = true
		perms[PermSettings] = true
		perms[PermImport] = true
	default:
		return false
	}
	return perms[perm]
}

func (s *Store) merchantMemberForUserLocked(user *User) *MerchantMember {
	if user == nil {
		return nil
	}
	s.ensureMerchantMembers()
	email := strings.ToLower(strings.TrimSpace(user.Email))
	for _, member := range s.MerchantMembers {
		if member == nil {
			continue
		}
		if member.UserID == user.ID {
			return member
		}
		if email != "" && strings.EqualFold(strings.TrimSpace(member.Email), email) {
			if member.UserID == "" {
				member.UserID = user.ID
			}
			return member
		}
	}
	return nil
}

func (s *Store) merchantRoleForUserLocked(user *User, merchantID string) string {
	if user == nil || merchantID == "" {
		return ""
	}
	if isAdmin(user) {
		return MerchantRoleOwner
	}
	merchant := s.Merchants[merchantID]
	if merchant == nil {
		return ""
	}
	if merchant.UserID == user.ID {
		return MerchantRoleOwner
	}
	member := s.merchantMemberForUserLocked(user)
	if member == nil || member.MerchantID != merchantID {
		return ""
	}
	return normalizeMerchantMemberRole(member.Role)
}

func (s *Store) userCanAccessMerchantLocked(user *User, merchantID string) bool {
	return s.merchantRoleForUserLocked(user, merchantID) != ""
}

func (s *Store) userCanMerchantPermLocked(user *User, merchantID, perm string) bool {
	role := s.merchantRoleForUserLocked(user, merchantID)
	if role == "" {
		return false
	}
	return roleHasPermission(role, perm)
}

func (s *Store) requireMerchantPermLocked(w http.ResponseWriter, user *User, merchantID, perm string) bool {
	if s.userCanMerchantPermLocked(user, merchantID, perm) {
		return true
	}
	writeError(w, http.StatusForbidden, "недостаточно прав: нужен доступ «"+merchantPermLabel(perm)+"»")
	return false
}

func (s *Store) merchantForSellerAccessLocked(user *User) *Merchant {
	if user == nil {
		return nil
	}
	if merchant := s.merchantForUserLocked(user.ID); merchant != nil {
		return merchant
	}
	member := s.merchantMemberForUserLocked(user)
	if member == nil {
		return nil
	}
	return s.Merchants[member.MerchantID]
}

func (s *Store) teamAccessPayloadLocked(user *User, merchant *Merchant) map[string]any {
	role := ""
	merchantID := ""
	if merchant != nil {
		merchantID = merchant.ID
		role = s.merchantRoleForUserLocked(user, merchant.ID)
	}
	perms := make([]string, 0, 12)
	for _, p := range []string{
		PermView, PermPayment, PermFinance, PermRemind, PermContractWrite, PermContractCancel,
		PermProductWrite, PermClientWrite, PermInvestor, PermSettings, PermTeam, PermImport,
	} {
		if role != "" && roleHasPermission(role, p) {
			perms = append(perms, p)
		}
	}
	return map[string]any{
		"merchant_id":  merchantID,
		"role":         role,
		"role_label":   merchantRoleLabel(role),
		"permissions":  perms,
		"is_owner":     role == MerchantRoleOwner,
		"can_invite":   role == MerchantRoleOwner,
	}
}

func (s *Store) ensureMerchantMembers() {
	if s.MerchantMembers == nil {
		s.MerchantMembers = map[string]*MerchantMember{}
	}
}
