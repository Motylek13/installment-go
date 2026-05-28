package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func supportReportApplyDefaults(report *SupportReport) {
	if report == nil {
		return
	}
	if report.Status == "" {
		report.Status = SupportStatusOpen
	}
	if report.Priority == "" {
		report.Priority = SupportPriorityNormal
	}
	if report.DueAt == nil && !report.CreatedAt.IsZero() {
		due := supportReportDueAt(report.CreatedAt, report.Priority)
		report.DueAt = &due
	}
	if report.Replies == nil {
		report.Replies = []SupportReportReply{}
	}
}

func encodeSupportReplies(replies []SupportReportReply) ([]byte, error) {
	if replies == nil {
		replies = []SupportReportReply{}
	}
	return json.Marshal(replies)
}

func decodeSupportReplies(raw []byte) []SupportReportReply {
	if len(raw) == 0 {
		return []SupportReportReply{}
	}
	var replies []SupportReportReply
	if err := json.Unmarshal(raw, &replies); err != nil {
		return []SupportReportReply{}
	}
	return replies
}

func (a *App) adminUpdateSupportReport(w http.ResponseWriter, r *http.Request, admin *User, reportID string) {
	var req struct {
		Status   string `json:"status"`
		Priority string `json:"priority"`
	}
	if !decode(w, r, &req) {
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	report, err := a.store.getSupportReportMetaLocked(reportID)
	if err != nil {
		writeError(w, http.StatusNotFound, "отчёт не найден")
		return
	}
	now := time.Now().UTC()
	if status := normalizeSupportStatus(req.Status); status != "" {
		report.Status = status
		if status == SupportStatusResolved || status == SupportStatusClosed {
			if report.ResolvedAt == nil {
				report.ResolvedAt = &now
			}
		}
	}
	if priority := normalizeSupportPriority(req.Priority); req.Priority != "" {
		report.Priority = priority
		report.DueAt = ptrTime(supportReportDueAt(report.CreatedAt, report.Priority))
	}
	if err := a.store.saveSupportReportMetaLocked(report); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить")
		return
	}
	auditLog("support_report_updated", "info", "admin updated support report", r, admin.ID, map[string]any{
		"report_id": report.ID,
		"status":    report.Status,
		"priority":  report.Priority,
	})
	writeJSON(w, http.StatusOK, map[string]any{"report": supportReportAPIPayload(report)})
}

func (a *App) adminReplySupportReport(w http.ResponseWriter, r *http.Request, admin *User, reportID string) {
	var req struct {
		Message string `json:"message"`
	}
	if !decode(w, r, &req) {
		return
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}
	if len(message) > 4000 {
		writeError(w, http.StatusBadRequest, "message too long")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	report, err := a.store.getSupportReportMetaLocked(reportID)
	if err != nil {
		writeError(w, http.StatusNotFound, "отчёт не найден")
		return
	}
	now := time.Now().UTC()
	if report.FirstResponseAt == nil {
		report.FirstResponseAt = &now
	}
	reply := SupportReportReply{
		ID:          newID(),
		AdminUserID: admin.ID,
		AdminEmail:  admin.Email,
		Message:     message,
		CreatedAt:   now,
	}
	seller := a.store.Users[report.UserID]
	if seller != nil {
		reply.TelegramSent = a.notifySellerSupportReply(seller, report, message)
	}
	report.Replies = append(report.Replies, reply)
	report.Status = SupportStatusWaitingUser
	if err := a.store.saveSupportReportMetaLocked(report); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить ответ")
		return
	}
	auditLog("support_report_reply", "info", "admin replied to support report", r, admin.ID, map[string]any{
		"report_id":     report.ID,
		"telegram_sent": reply.TelegramSent,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"report":  supportReportAPIPayload(report),
		"reply":   reply,
		"message": "Ответ сохранён",
	})
}

func ptrTime(t time.Time) *time.Time {
	return &t
}

func (s *Store) getSupportReportMetaLocked(id string) (*SupportReport, error) {
	if s.db != nil {
		report, err := s.getSupportReportMeta(id)
		if err != nil {
			return nil, err
		}
		supportReportApplyDefaults(report)
		return report, nil
	}
	item := s.SupportReports[id]
	if item == nil {
		return nil, sql.ErrNoRows
	}
	copy := *item
	supportReportApplyDefaults(&copy)
	return &copy, nil
}

func (s *Store) saveSupportReportMetaLocked(report *SupportReport) error {
	if s.db != nil {
		repliesJSON, err := encodeSupportReplies(report.Replies)
		if err != nil {
			return err
		}
		_, err = s.db.Exec(`
			UPDATE support_reports SET
				status = $2, priority = $3, due_at = $4,
				first_response_at = $5, resolved_at = $6, replies = $7
			WHERE id = $1
		`, report.ID, normalizeSupportStatus(report.Status), normalizeSupportPriority(report.Priority),
			report.DueAt, report.FirstResponseAt, report.ResolvedAt, repliesJSON)
		return err
	}
	s.SupportReports[report.ID] = report
	return s.persistLocked()
}
