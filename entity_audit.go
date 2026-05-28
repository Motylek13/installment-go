package main

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

type EntityAuditEntry struct {
	ID         string         `json:"id"`
	MerchantID string         `json:"merchant_id"`
	EntityType string         `json:"entity_type"`
	EntityID   string         `json:"entity_id"`
	Action     string         `json:"action"`
	UserID     string         `json:"user_id"`
	UserEmail  string         `json:"user_email,omitempty"`
	UserName   string         `json:"user_name,omitempty"`
	Message    string         `json:"message"`
	Meta       map[string]any `json:"meta,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

func (s *Store) ensureAuditMaps() {
	if s.EntityAuditLogs == nil {
		s.EntityAuditLogs = map[string]*EntityAuditEntry{}
	}
}

func (s *Store) recordEntityAuditLocked(r *http.Request, user *User, merchantID, entityType, entityID, action, message string, meta map[string]any) *EntityAuditEntry {
	s.ensureAuditMaps()
	if meta == nil {
		meta = map[string]any{}
	}
	entry := &EntityAuditEntry{
		ID:         newID(),
		MerchantID: merchantID,
		EntityType: entityType,
		EntityID:   entityID,
		Action:     action,
		UserID:     "",
		Message:    strings.TrimSpace(message),
		Meta:       meta,
		CreatedAt:  time.Now().UTC(),
	}
	if user != nil {
		entry.UserID = user.ID
		entry.UserEmail = user.Email
		entry.UserName = strings.TrimSpace(user.FirstName + " " + user.LastName)
	}
	s.EntityAuditLogs[entry.ID] = entry
	auditLog("entity_"+action, "info", message, r, entry.UserID, map[string]any{
		"merchant_id": merchantID,
		"entity_type": entityType,
		"entity_id":   entityID,
		"meta":        meta,
	})
	return entry
}

func (s *Store) contractAuditListLocked(merchantID, contractID string, limit int) []map[string]any {
	s.ensureAuditMaps()
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows := make([]*EntityAuditEntry, 0)
	for _, row := range s.EntityAuditLogs {
		if row == nil || row.EntityType != "contract" || row.EntityID != contractID {
			continue
		}
		if merchantID != "" && row.MerchantID != merchantID {
			continue
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].CreatedAt.After(rows[j].CreatedAt) })
	if len(rows) > limit {
		rows = rows[:limit]
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"id":          row.ID,
			"action":      row.Action,
			"message":     row.Message,
			"user_id":     row.UserID,
			"user_email":  row.UserEmail,
			"user_name":   row.UserName,
			"meta":        row.Meta,
			"created_at":  row.CreatedAt,
		})
	}
	return out
}

func (s *Store) pruneEntityAuditLogsLocked(keepDays int) {
	if keepDays <= 0 {
		return
	}
	s.ensureAuditMaps()
	cutoff := time.Now().UTC().AddDate(0, 0, -keepDays)
	for id, row := range s.EntityAuditLogs {
		if row != nil && row.CreatedAt.Before(cutoff) {
			delete(s.EntityAuditLogs, id)
		}
	}
}
