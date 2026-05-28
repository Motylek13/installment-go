package main

import (
	"net/http"
	"strings"
	"time"
)

type MerchantMember struct {
	ID         string    `json:"id"`
	MerchantID string    `json:"merchant_id"`
	UserID     string    `json:"user_id,omitempty"`
	Email      string    `json:"email"`
	Role       string    `json:"role"`
	CreatedAt  time.Time `json:"created_at"`
}

func (a *App) handleMerchantMembers(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	merchantID := parts[2]
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	merchant := a.store.Merchants[merchantID]
	if merchant == nil || !a.store.userCanAccessMerchantLocked(user, merchant.ID) {
		writeError(w, http.StatusNotFound, "merchant not found")
		return
	}
	if len(parts) == 4 && parts[3] == "members" {
		switch r.Method {
		case http.MethodGet:
			if !a.store.requireMerchantPermLocked(w, user, merchant.ID, PermView) {
				return
			}
			writeJSON(w, http.StatusOK, a.store.merchantMembersListLocked(merchant.ID))
		case http.MethodPost:
			a.handleMerchantMemberInvite(w, r, user, merchant)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	if len(parts) == 5 && parts[3] == "members" {
		memberID := parts[4]
		switch r.Method {
		case http.MethodPatch, http.MethodPut:
			a.handleMerchantMemberUpdate(w, r, user, merchant, memberID)
		case http.MethodDelete:
			a.handleMerchantMemberDelete(w, r, user, merchant, memberID)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handleMerchantMemberInvite(w http.ResponseWriter, r *http.Request, user *User, merchant *Merchant) {
	if merchant.UserID != user.ID {
		writeError(w, http.StatusForbidden, "приглашать может только владелец магазина")
		return
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decode(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		writeError(w, http.StatusBadRequest, "email is required")
		return
	}
	role := normalizeMerchantMemberRole(req.Role)
	if role == "" || role == MerchantRoleOwner {
		writeError(w, http.StatusBadRequest, "role must be viewer, cashier or full")
		return
	}
	owner := a.store.Users[merchant.UserID]
	if owner != nil && strings.EqualFold(strings.TrimSpace(owner.Email), email) {
		writeError(w, http.StatusBadRequest, "нельзя пригласить владельца")
		return
	}
	for _, existing := range a.store.MerchantMembers {
		if existing != nil && existing.MerchantID == merchant.ID && strings.EqualFold(existing.Email, email) {
			writeError(w, http.StatusConflict, "этот email уже в команде")
			return
		}
	}
	member := &MerchantMember{
		ID:         newID(),
		MerchantID: merchant.ID,
		Email:      email,
		Role:       role,
		CreatedAt:  time.Now().UTC(),
	}
	for _, u := range a.store.Users {
		if u != nil && strings.EqualFold(strings.TrimSpace(u.Email), email) {
			member.UserID = u.ID
			break
		}
	}
	a.store.ensureMerchantMembers()
	a.store.MerchantMembers[member.ID] = member
	if err := a.store.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	auditLog("merchant_member_invited", "info", "team member invited", r, user.ID, map[string]any{
		"merchant_id": merchant.ID,
		"email":       email,
		"role":        role,
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":          member.ID,
		"merchant_id": member.MerchantID,
		"email":       member.Email,
		"role":        member.Role,
		"role_label":  merchantRoleLabel(member.Role),
		"status":      memberStatusLabel(member),
		"user_id":     member.UserID,
	})
}

func (a *App) handleMerchantMemberUpdate(w http.ResponseWriter, r *http.Request, user *User, merchant *Merchant, memberID string) {
	if merchant.UserID != user.ID {
		writeError(w, http.StatusForbidden, "менять роли может только владелец")
		return
	}
	if memberID == "owner" {
		writeError(w, http.StatusBadRequest, "cannot change owner role")
		return
	}
	member := a.store.MerchantMembers[memberID]
	if member == nil || member.MerchantID != merchant.ID {
		writeError(w, http.StatusNotFound, "member not found")
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if !decode(w, r, &req) {
		return
	}
	role := normalizeMerchantMemberRole(req.Role)
	if role == "" || role == MerchantRoleOwner {
		writeError(w, http.StatusBadRequest, "role must be viewer, cashier or full")
		return
	}
	member.Role = role
	if err := a.store.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	auditLog("merchant_member_updated", "info", "team member role updated", r, user.ID, map[string]any{
		"merchant_id": merchant.ID,
		"member_id":   member.ID,
		"role":        role,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"id":          member.ID,
		"email":       member.Email,
		"role":        member.Role,
		"role_label":  merchantRoleLabel(member.Role),
		"status":      memberStatusLabel(member),
	})
}

func (a *App) handleMerchantMemberDelete(w http.ResponseWriter, r *http.Request, user *User, merchant *Merchant, memberID string) {
	if merchant.UserID != user.ID {
		writeError(w, http.StatusForbidden, "удалять может только владелец")
		return
	}
	if memberID == "owner" {
		writeError(w, http.StatusBadRequest, "cannot remove owner")
		return
	}
	member := a.store.MerchantMembers[memberID]
	if member == nil || member.MerchantID != merchant.ID {
		writeError(w, http.StatusNotFound, "member not found")
		return
	}
	delete(a.store.MerchantMembers, memberID)
	if err := a.store.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	auditLog("merchant_member_removed", "info", "team member removed", r, user.ID, map[string]any{
		"merchant_id": merchant.ID,
		"member_id":   memberID,
		"email":       member.Email,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func memberStatusLabel(member *MerchantMember) string {
	if member != nil && strings.TrimSpace(member.UserID) != "" {
		return "active"
	}
	return "invited"
}

func (s *Store) merchantMembersListLocked(merchantID string) []map[string]any {
	ownerEmail := ""
	ownerName := ""
	for _, m := range s.Merchants {
		if m.ID == merchantID {
			if u := s.Users[m.UserID]; u != nil {
				ownerEmail = u.Email
				ownerName = strings.TrimSpace(u.FirstName + " " + u.LastName)
			}
			break
		}
	}
	out := []map[string]any{{
		"id":          "owner",
		"merchant_id": merchantID,
		"email":       ownerEmail,
		"name":        ownerName,
		"role":        MerchantRoleOwner,
		"role_label":  merchantRoleLabel(MerchantRoleOwner),
		"status":      "active",
	}}
	for _, member := range s.MerchantMembers {
		if member == nil || member.MerchantID != merchantID {
			continue
		}
		name := ""
		if member.UserID != "" {
			if u := s.Users[member.UserID]; u != nil {
				name = strings.TrimSpace(u.FirstName + " " + u.LastName)
			}
		}
		out = append(out, map[string]any{
			"id":          member.ID,
			"merchant_id": member.MerchantID,
			"email":       member.Email,
			"name":        name,
			"role":        normalizeMerchantMemberRole(member.Role),
			"role_label":  merchantRoleLabel(member.Role),
			"status":      memberStatusLabel(member),
			"user_id":     member.UserID,
		})
	}
	return out
}
