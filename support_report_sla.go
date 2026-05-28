package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	SupportStatusOpen        = "open"
	SupportStatusInProgress  = "in_progress"
	SupportStatusWaitingUser = "waiting_user"
	SupportStatusResolved    = "resolved"
	SupportStatusClosed      = "closed"

	SupportPriorityNormal = "normal"
	SupportPriorityUrgent = "urgent"

	SupportSLAStateOK      = "ok"
	SupportSLAStateWarning = "warning"
	SupportSLAStateBreached = "breached"
)

type SupportReportReply struct {
	ID           string    `json:"id"`
	AdminUserID  string    `json:"admin_user_id,omitempty"`
	AdminEmail   string    `json:"admin_email,omitempty"`
	Message      string    `json:"message"`
	TelegramSent bool      `json:"telegram_sent"`
	CreatedAt    time.Time `json:"created_at"`
}

func supportSLAHours(priority string) time.Duration {
	if strings.EqualFold(strings.TrimSpace(priority), SupportPriorityUrgent) {
		if raw := strings.TrimSpace(os.Getenv("SUPPORT_SLA_HOURS_URGENT")); raw != "" {
			if h, err := strconv.Atoi(raw); err == nil && h > 0 {
				return time.Duration(h) * time.Hour
			}
		}
		return 4 * time.Hour
	}
	if raw := strings.TrimSpace(os.Getenv("SUPPORT_SLA_HOURS_NORMAL")); raw != "" {
		if h, err := strconv.Atoi(raw); err == nil && h > 0 {
			return time.Duration(h) * time.Hour
		}
	}
	return 24 * time.Hour
}

func supportReportDueAt(createdAt time.Time, priority string) time.Time {
	return createdAt.UTC().Add(supportSLAHours(priority))
}

func normalizeSupportStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case SupportStatusOpen:
		return SupportStatusOpen
	case SupportStatusInProgress, "in-progress", "progress":
		return SupportStatusInProgress
	case SupportStatusWaitingUser, "waiting", "waiting_seller":
		return SupportStatusWaitingUser
	case SupportStatusResolved:
		return SupportStatusResolved
	case SupportStatusClosed:
		return SupportStatusClosed
	default:
		return ""
	}
}

func normalizeSupportPriority(priority string) string {
	switch strings.ToLower(strings.TrimSpace(priority)) {
	case SupportPriorityUrgent, "high":
		return SupportPriorityUrgent
	default:
		return SupportPriorityNormal
	}
}

func supportReportIsArchived(status string) bool {
	switch normalizeSupportStatus(status) {
	case SupportStatusResolved, SupportStatusClosed:
		return true
	default:
		return false
	}
}

// SupportReportListFilter — фильтр списка в админке.
type SupportReportListFilter struct {
	Mode   string // active, archive, all, status
	Status string // при Mode == status
}

func supportReportListFilterFromQuery(statusParam string) SupportReportListFilter {
	statusParam = strings.TrimSpace(strings.ToLower(statusParam))
	switch statusParam {
	case "", "active":
		return SupportReportListFilter{Mode: "active"}
	case "archive", "archived":
		return SupportReportListFilter{Mode: "archive"}
	case "all":
		return SupportReportListFilter{Mode: "all"}
	default:
		if st := normalizeSupportStatus(statusParam); st != "" {
			return SupportReportListFilter{Mode: "status", Status: st}
		}
		return SupportReportListFilter{Mode: "active"}
	}
}

func (f SupportReportListFilter) matchesReport(report *SupportReport) bool {
	if report == nil {
		return false
	}
	status := normalizeSupportStatus(report.Status)
	switch f.Mode {
	case "all":
		return true
	case "archive":
		return supportReportIsArchived(status)
	case "status":
		return status == f.Status
	default:
		return !supportReportIsArchived(status)
	}
}

func (f SupportReportListFilter) sqlWhereClause(argStatus *int) (string, error) {
	switch f.Mode {
	case "all":
		return "", nil
	case "archive":
		return `WHERE COALESCE(status, 'open') IN ('resolved', 'closed')`, nil
	case "status":
		if argStatus == nil {
			return "", fmt.Errorf("status arg index required")
		}
		return fmt.Sprintf(`WHERE COALESCE(status, 'open') = $%d`, *argStatus), nil
	default:
		return `WHERE COALESCE(status, 'open') NOT IN ('resolved', 'closed')`, nil
	}
}

func supportStatusLabel(status string) string {
	switch normalizeSupportStatus(status) {
	case SupportStatusOpen:
		return "Новая"
	case SupportStatusInProgress:
		return "В работе"
	case SupportStatusWaitingUser:
		return "Ждём ответа"
	case SupportStatusResolved:
		return "Решена"
	case SupportStatusClosed:
		return "Закрыта"
	default:
		return status
	}
}

func supportPriorityLabel(priority string) string {
	if normalizeSupportPriority(priority) == SupportPriorityUrgent {
		return "Срочная"
	}
	return "Обычная"
}

func supportSLAState(report *SupportReport, now time.Time) string {
	if report == nil {
		return SupportSLAStateOK
	}
	status := normalizeSupportStatus(report.Status)
	if status == SupportStatusResolved || status == SupportStatusClosed {
		return SupportSLAStateOK
	}
	if report.FirstResponseAt != nil {
		return SupportSLAStateOK
	}
	if report.DueAt == nil {
		return SupportSLAStateOK
	}
	due := report.DueAt.UTC()
	if now.After(due) {
		return SupportSLAStateBreached
	}
	remaining := due.Sub(now)
	warningThreshold := supportSLAHours(report.Priority) / 4
	if warningThreshold < 2*time.Hour {
		warningThreshold = 2 * time.Hour
	}
	if remaining <= warningThreshold {
		return SupportSLAStateWarning
	}
	return SupportSLAStateOK
}

func supportSLALabel(state string) string {
	switch state {
	case SupportSLAStateBreached:
		return "SLA просрочен"
	case SupportSLAStateWarning:
		return "SLA скоро"
	default:
		return "SLA в норме"
	}
}

func supportReportAPIPayload(report *SupportReport) map[string]any {
	if report == nil {
		return nil
	}
	now := time.Now().UTC()
	sla := supportSLAState(report, now)
	payload := map[string]any{
		"id":                report.ID,
		"user_id":           report.UserID,
		"user_email":        report.UserEmail,
		"message":           report.Message,
		"page_url":          report.PageURL,
		"app_page":          report.AppPage,
		"user_agent":        report.UserAgent,
		"ip":                report.IP,
		"har_size":          report.HARSize,
		"attachment_size":   report.AttachmentSize,
		"attachment_name":   report.AttachmentName,
		"attachment_mime":   report.AttachmentMIME,
		"created_at":        report.CreatedAt,
		"status":            normalizeSupportStatus(report.Status),
		"status_label":      supportStatusLabel(report.Status),
		"priority":          normalizeSupportPriority(report.Priority),
		"priority_label":    supportPriorityLabel(report.Priority),
		"due_at":            report.DueAt,
		"first_response_at": report.FirstResponseAt,
		"resolved_at":       report.ResolvedAt,
		"sla_state":         sla,
		"sla_label":         supportSLALabel(sla),
		"replies":           report.Replies,
	}
	return payload
}

func (a *App) notifySellerSupportReply(user *User, report *SupportReport, replyText string) bool {
	if user == nil || report == nil {
		return false
	}
	telegramID := strings.TrimSpace(user.TelegramID)
	if telegramID == "" {
		return false
	}
	token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if token == "" {
		log.Printf("support reply: TELEGRAM_BOT_TOKEN not set, skip telegram for user %s", user.ID)
		return false
	}
	shortID := report.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	text := fmt.Sprintf(
		"Ответ поддержки Installment Go\n\nЗаявка #%s\nСтатус: %s\n\n%s",
		shortID,
		supportStatusLabel(report.Status),
		strings.TrimSpace(replyText),
	)
	if err := telegramSendMessage(token, parseTelegramID(telegramID), text); err != nil {
		log.Printf("support reply telegram failed: %v", err)
		return false
	}
	return true
}
