package main

import (
	"net/http"
	"strings"
	"time"
)

type MerchantMember struct {
	ID         string    `json:"id"`
	MerchantID string    `json:"merchant_id"`
	Email      string    `json:"email"`
	Role       string    `json:"role"`
	CreatedAt  time.Time `json:"created_at"`
}

func (a *App) handleMerchantMembers(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 4 || parts[3] != "members" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	merchantID := parts[2]
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	merchant := a.store.Merchants[merchantID]
	if merchant == nil || !a.store.userOwnsMerchantLocked(user, merchant.ID) {
		writeError(w, http.StatusNotFound, "merchant not found")
		return
	}
	switch r.Method {
	case http.MethodGet:
		members := a.store.merchantMembersListLocked(merchant.ID)
		writeJSON(w, http.StatusOK, members)
	case http.MethodPost:
		if merchant.UserID != user.ID {
			writeError(w, http.StatusForbidden, "only merchant owner can invite members")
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
		role := strings.TrimSpace(req.Role)
		if role == "" {
			role = "manager"
		}
		switch role {
		case "manager", "accountant":
		default:
			writeError(w, http.StatusBadRequest, "role must be manager or accountant")
			return
		}
		member := &MerchantMember{
			ID:         newID(),
			MerchantID: merchant.ID,
			Email:      email,
			Role:       role,
			CreatedAt:  time.Now().UTC(),
		}
		if a.store.MerchantMembers == nil {
			a.store.MerchantMembers = map[string]*MerchantMember{}
		}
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
		writeJSON(w, http.StatusCreated, member)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Store) merchantMembersListLocked(merchantID string) []map[string]any {
	owner := ""
	for _, m := range s.Merchants {
		if m.ID == merchantID {
			if u := s.Users[m.UserID]; u != nil {
				owner = u.Email
			}
			break
		}
	}
	out := []map[string]any{{
		"id":          "owner",
		"merchant_id": merchantID,
		"email":       owner,
		"role":        "owner",
		"status":      "active",
	}}
	for _, member := range s.MerchantMembers {
		if member == nil || member.MerchantID != merchantID {
			continue
		}
		out = append(out, map[string]any{
			"id":          member.ID,
			"merchant_id": member.MerchantID,
			"email":       member.Email,
			"role":        member.Role,
			"status":      "invited",
		})
	}
	return out
}

func (s *Store) ensureMerchantOwnerMemberLocked(merchant *Merchant) {
	if merchant == nil {
		return
	}
	if s.MerchantMembers == nil {
		s.MerchantMembers = map[string]*MerchantMember{}
	}
}
