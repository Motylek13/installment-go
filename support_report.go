package main

import (
	"database/sql"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	supportReportMaxMessage = 8000
	supportReportMaxHAR     = 8 << 20
	supportReportMaxAttach  = 24 << 20
	supportReportRetention  = 200
)

type SupportReport struct {
	ID              string               `json:"id"`
	UserID          string               `json:"user_id,omitempty"`
	UserEmail       string               `json:"user_email,omitempty"`
	Message         string               `json:"message"`
	PageURL         string               `json:"page_url"`
	AppPage         string               `json:"app_page,omitempty"`
	UserAgent       string               `json:"user_agent"`
	IP              string               `json:"ip,omitempty"`
	HARPath         string               `json:"har_path,omitempty"`
	AttachmentPath  string               `json:"attachment_path,omitempty"`
	AttachmentName  string               `json:"attachment_name,omitempty"`
	AttachmentMIME  string               `json:"attachment_mime,omitempty"`
	HARSize         int64                `json:"har_size,omitempty"`
	AttachmentSize  int64                `json:"attachment_size,omitempty"`
	Status          string               `json:"status,omitempty"`
	Priority        string               `json:"priority,omitempty"`
	DueAt           *time.Time           `json:"due_at,omitempty"`
	FirstResponseAt *time.Time           `json:"first_response_at,omitempty"`
	ResolvedAt      *time.Time           `json:"resolved_at,omitempty"`
	Replies         []SupportReportReply `json:"replies,omitempty"`
	CreatedAt       time.Time            `json:"created_at"`
}

func supportReportsRoot() string {
	base := strings.TrimSpace(os.Getenv("INSTALLMENT_DATA"))
	if base == "" {
		base = filepath.Join("data", "store.json")
	}
	return filepath.Join(filepath.Dir(base), "support-reports")
}

func supportNotifyEmail() string {
	if v := strings.TrimSpace(os.Getenv("SUPPORT_EMAIL")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
}

func (s *Store) ensureSupportReportSchema() error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS support_reports (
			id TEXT PRIMARY KEY,
			user_id TEXT,
			user_email TEXT,
			message TEXT NOT NULL,
			page_url TEXT,
			app_page TEXT,
			user_agent TEXT,
			ip TEXT,
			har BYTEA NOT NULL,
			attachment BYTEA NOT NULL,
			attachment_name TEXT NOT NULL,
			attachment_mime TEXT,
			created_at TIMESTAMPTZ NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_support_reports_created ON support_reports(created_at DESC);
	`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		ALTER TABLE support_reports ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'open';
		ALTER TABLE support_reports ADD COLUMN IF NOT EXISTS priority TEXT NOT NULL DEFAULT 'normal';
		ALTER TABLE support_reports ADD COLUMN IF NOT EXISTS due_at TIMESTAMPTZ;
		ALTER TABLE support_reports ADD COLUMN IF NOT EXISTS first_response_at TIMESTAMPTZ;
		ALTER TABLE support_reports ADD COLUMN IF NOT EXISTS resolved_at TIMESTAMPTZ;
		ALTER TABLE support_reports ADD COLUMN IF NOT EXISTS replies JSONB NOT NULL DEFAULT '[]';
	`)
	return err
}

func (a *App) handlePublicSupport(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) != 4 || parts[3] != "report" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch r.Method {
	case http.MethodPost:
		a.createSupportReport(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handleAdminSupportReports(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if !isAdmin(user) {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	if len(parts) == 3 && parts[2] == "support-reports" && r.Method == http.MethodGet {
		filter := supportReportListFilterFromQuery(r.URL.Query().Get("status"))
		items, err := a.store.listSupportReports(filter)
		if err != nil {
			log.Printf("support reports list: %v", err)
			writeError(w, http.StatusInternalServerError, "не удалось загрузить отчёты")
			return
		}
		counts, err := a.store.supportReportStatusCounts()
		if err != nil {
			log.Printf("support reports counts: %v", err)
			counts = map[string]int{}
		}
		out := make([]map[string]any, 0, len(items))
		for i := range items {
			out = append(out, supportReportAPIPayload(&items[i]))
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":  out,
			"filter": filter.Mode,
			"counts": counts,
		})
		return
	}
	if len(parts) >= 4 && parts[2] == "support-reports" {
		reportID := parts[3]
		if len(parts) == 4 && (r.Method == http.MethodPatch || r.Method == http.MethodPut) {
			a.adminUpdateSupportReport(w, r, user, reportID)
			return
		}
		if len(parts) == 5 && parts[4] == "reply" && r.Method == http.MethodPost {
			a.adminReplySupportReport(w, r, user, reportID)
			return
		}
	}
	if len(parts) >= 4 && parts[2] == "support-reports" && r.Method == http.MethodGet {
		reportID := parts[3]
		if len(parts) == 4 {
			report, err := a.store.getSupportReportMeta(reportID)
			if err != nil {
				writeError(w, http.StatusNotFound, "отчёт не найден")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"report": supportReportAPIPayload(report)})
			return
		}
		if len(parts) == 5 {
			data, filename, contentType, err := a.store.getSupportReportFile(reportID, parts[4])
			if err != nil {
				writeError(w, http.StatusNotFound, "файл не найден")
				return
			}
			if filename == "" {
				filename = parts[4]
			}
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
			return
		}
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (s *Store) supportReportStatusCounts() (map[string]int, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.supportReportStatusCountsLocked(), nil
	}
	rows, err := s.db.Query(`
		SELECT COALESCE(status, 'open'), COUNT(*)::int
		FROM support_reports
		GROUP BY COALESCE(status, 'open')
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{
		"active":  0,
		"archive": 0,
		"all":     0,
	}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		status = normalizeSupportStatus(status)
		counts[status] = n
		counts["all"] += n
		if supportReportIsArchived(status) {
			counts["archive"] += n
		} else {
			counts["active"] += n
		}
	}
	return counts, rows.Err()
}

func (s *Store) supportReportStatusCountsLocked() map[string]int {
	counts := map[string]int{
		"active":  0,
		"archive": 0,
		"all":     0,
	}
	for _, item := range s.SupportReports {
		if item == nil {
			continue
		}
		status := normalizeSupportStatus(item.Status)
		counts[status]++
		counts["all"]++
		if supportReportIsArchived(status) {
			counts["archive"]++
		} else {
			counts["active"]++
		}
	}
	return counts
}

func sortSupportReportsByCreatedDesc(items []SupportReport) {
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
}

func (s *Store) listSupportReports(filter SupportReportListFilter) ([]SupportReport, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		items := make([]SupportReport, 0, len(s.SupportReports))
		for _, item := range s.SupportReports {
			if item != nil {
				copy := *item
				supportReportApplyDefaults(&copy)
				if filter.matchesReport(&copy) {
					items = append(items, copy)
				}
			}
		}
		sortSupportReportsByCreatedDesc(items)
		return items, nil
	}
	statusArg := 2
	where, err := filter.sqlWhereClause(&statusArg)
	if err != nil {
		return nil, err
	}
	query := `
		SELECT id, COALESCE(user_id, ''), COALESCE(user_email, ''), message,
			COALESCE(page_url, ''), COALESCE(app_page, ''), COALESCE(user_agent, ''), COALESCE(ip, ''),
			COALESCE(attachment_name, ''), COALESCE(attachment_mime, ''),
			COALESCE(length(har), 0), COALESCE(length(attachment), 0), created_at,
			COALESCE(status, 'open'), COALESCE(priority, 'normal'), due_at, first_response_at, resolved_at,
			COALESCE(replies, '[]')
		FROM support_reports
	` + where + `
		ORDER BY created_at DESC
		LIMIT $1
	`
	var rows *sql.Rows
	if filter.Mode == "status" {
		rows, err = s.db.Query(query, supportReportRetention, filter.Status)
	} else {
		rows, err = s.db.Query(query, supportReportRetention)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]SupportReport, 0)
	for rows.Next() {
		var item SupportReport
		var dueAt, firstResp, resolvedAt sql.NullTime
		var repliesRaw []byte
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.UserEmail, &item.Message,
			&item.PageURL, &item.AppPage, &item.UserAgent, &item.IP,
			&item.AttachmentName, &item.AttachmentMIME,
			&item.HARSize, &item.AttachmentSize, &item.CreatedAt,
			&item.Status, &item.Priority, &dueAt, &firstResp, &resolvedAt, &repliesRaw,
		); err != nil {
			return nil, err
		}
		if dueAt.Valid {
			item.DueAt = &dueAt.Time
		}
		if firstResp.Valid {
			item.FirstResponseAt = &firstResp.Time
		}
		if resolvedAt.Valid {
			item.ResolvedAt = &resolvedAt.Time
		}
		item.Replies = decodeSupportReplies(repliesRaw)
		supportReportApplyDefaults(&item)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) getSupportReportMeta(id string) (*SupportReport, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		item := s.SupportReports[id]
		if item == nil {
			return nil, sql.ErrNoRows
		}
		copy := *item
		supportReportApplyDefaults(&copy)
		return &copy, nil
	}
	var item SupportReport
	var dueAt, firstResp, resolvedAt sql.NullTime
	var repliesRaw []byte
	err := s.db.QueryRow(`
		SELECT id, COALESCE(user_id, ''), COALESCE(user_email, ''), message,
			COALESCE(page_url, ''), COALESCE(app_page, ''), COALESCE(user_agent, ''), COALESCE(ip, ''),
			COALESCE(attachment_name, ''), COALESCE(attachment_mime, ''),
			COALESCE(length(har), 0), COALESCE(length(attachment), 0), created_at,
			COALESCE(status, 'open'), COALESCE(priority, 'normal'), due_at, first_response_at, resolved_at,
			COALESCE(replies, '[]')
		FROM support_reports WHERE id = $1
	`, id).Scan(
		&item.ID, &item.UserID, &item.UserEmail, &item.Message,
		&item.PageURL, &item.AppPage, &item.UserAgent, &item.IP,
		&item.AttachmentName, &item.AttachmentMIME,
		&item.HARSize, &item.AttachmentSize, &item.CreatedAt,
		&item.Status, &item.Priority, &dueAt, &firstResp, &resolvedAt, &repliesRaw,
	)
	if err != nil {
		return nil, err
	}
	if dueAt.Valid {
		item.DueAt = &dueAt.Time
	}
	if firstResp.Valid {
		item.FirstResponseAt = &firstResp.Time
	}
	if resolvedAt.Valid {
		item.ResolvedAt = &resolvedAt.Time
	}
	item.Replies = decodeSupportReplies(repliesRaw)
	supportReportApplyDefaults(&item)
	return &item, nil
}

func (s *Store) getSupportReportFile(id, kind string) ([]byte, string, string, error) {
	switch kind {
	case "har", "attachment":
	default:
		return nil, "", "", fmt.Errorf("unknown kind")
	}
	if s.db != nil {
		var data []byte
		if kind == "har" {
			err := s.db.QueryRow(`SELECT har FROM support_reports WHERE id = $1`, id).Scan(&data)
			if err != nil {
				return nil, "", "", err
			}
			return data, "session.har", "application/json", nil
		}
		var name, mime string
		err := s.db.QueryRow(`SELECT attachment, attachment_name, COALESCE(attachment_mime, 'application/octet-stream') FROM support_reports WHERE id = $1`, id).Scan(&data, &name, &mime)
		if err != nil {
			return nil, "", "", err
		}
		return data, name, mime, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	item := s.SupportReports[id]
	if item == nil {
		return nil, "", "", sql.ErrNoRows
	}
	if kind == "har" {
		if item.HARPath == "" {
			return nil, "", "", sql.ErrNoRows
		}
		data, err := os.ReadFile(item.HARPath)
		return data, "session.har", "application/json", err
	}
	if item.AttachmentPath == "" {
		return nil, "", "", sql.ErrNoRows
	}
	data, err := os.ReadFile(item.AttachmentPath)
	name := item.AttachmentName
	if name == "" {
		name = "attachment.bin"
	}
	mime := item.AttachmentMIME
	if mime == "" {
		mime = "application/octet-stream"
	}
	return data, name, mime, err
}

func (a *App) userFromRequestOptional(r *http.Request) *User {
	token := sessionTokenFromRequest(r)
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if token == "" {
		return nil
	}
	userID, err := a.parseToken(token)
	if err != nil {
		return nil
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	return a.store.Users[userID]
}

func (a *App) createSupportReport(w http.ResponseWriter, r *http.Request) {
	if !a.rateLimit(w, r, "support", "support", 8, time.Hour) {
		return
	}
	if err := r.ParseMultipartForm(supportReportMaxAttach + supportReportMaxHAR + (1 << 20)); err != nil {
		writeError(w, http.StatusBadRequest, "не удалось прочитать форму")
		return
	}
	message := strings.TrimSpace(r.FormValue("message"))
	if message == "" {
		writeError(w, http.StatusBadRequest, "опишите проблему")
		return
	}
	if len(message) > supportReportMaxMessage {
		writeError(w, http.StatusBadRequest, "слишком длинное описание")
		return
	}
	pageURL := strings.TrimSpace(r.FormValue("page_url"))
	appPage := strings.TrimSpace(r.FormValue("app_page"))

	harFile, harHeader, err := r.FormFile("har")
	if err != nil {
		writeError(w, http.StatusBadRequest, "HAR-файл обязателен")
		return
	}
	defer harFile.Close()
	if harHeader.Size > supportReportMaxHAR {
		writeError(w, http.StatusBadRequest, "HAR слишком большой")
		return
	}

	var attachFile multipart.File
	var attachHeader *multipart.FileHeader
	if f, h, err := r.FormFile("attachment"); err == nil {
		attachFile = f
		attachHeader = h
	}
	if attachFile == nil {
		writeError(w, http.StatusBadRequest, "прикрепите скриншот или видео ошибки")
		return
	}
	defer attachFile.Close()
	if attachHeader.Size > supportReportMaxAttach {
		writeError(w, http.StatusBadRequest, "файл слишком большой (макс. 24 МБ)")
		return
	}
	attachContentType := attachHeader.Header.Get("Content-Type")
	if !supportAttachmentAllowed(attachHeader.Filename, attachContentType) {
		writeError(w, http.StatusBadRequest, "можно прикрепить только изображение или видео")
		return
	}

	harBytes, err := readUploadLimited(harFile, supportReportMaxHAR)
	if err != nil {
		writeError(w, http.StatusBadRequest, "не удалось прочитать HAR")
		return
	}
	attachBytes, err := readUploadLimited(attachFile, supportReportMaxAttach)
	if err != nil {
		writeError(w, http.StatusBadRequest, "не удалось прочитать вложение")
		return
	}

	user := a.userFromRequestOptional(r)
	reportID := newID()
	attachName := sanitizeFilename(attachHeader.Filename)
	if attachName == "" {
		attachName = "attachment.bin"
	}
	now := time.Now().UTC()
	priority := SupportPriorityNormal
	due := supportReportDueAt(now, priority)
	report := &SupportReport{
		ID:             reportID,
		Message:        message,
		PageURL:        pageURL,
		AppPage:        appPage,
		UserAgent:      r.UserAgent(),
		IP:             a.clientIP(r),
		AttachmentName: attachName,
		AttachmentMIME: attachContentType,
		Status:         SupportStatusOpen,
		Priority:       priority,
		DueAt:          &due,
		Replies:        []SupportReportReply{},
		CreatedAt:      now,
	}
	if user != nil {
		report.UserID = user.ID
		report.UserEmail = user.Email
	}

	if a.store.useDB && a.store.db != nil {
		if err := a.store.ensureSupportReportSchema(); err != nil {
			log.Printf("support report schema: %v", err)
			writeError(w, http.StatusInternalServerError, "не удалось сохранить отчёт")
			return
		}
		if err := a.store.insertSupportReport(report, harBytes, attachBytes); err != nil {
			log.Printf("support report save: %v", err)
			writeError(w, http.StatusInternalServerError, "не удалось сохранить отчёт")
			return
		}
		if err := a.store.pruneSupportReportsDB(); err != nil {
			log.Printf("support report prune: %v", err)
		}
	} else {
		dir := filepath.Join(supportReportsRoot(), reportID)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			log.Printf("support report mkdir: %v", err)
			writeError(w, http.StatusInternalServerError, "не удалось сохранить отчёт")
			return
		}
		harPath := filepath.Join(dir, "session.har")
		if err := writeUploadFile(harPath, harBytes); err != nil {
			_ = os.RemoveAll(dir)
			log.Printf("support report har file: %v", err)
			writeError(w, http.StatusBadRequest, "не удалось сохранить HAR")
			return
		}
		attachPath := filepath.Join(dir, attachName)
		if err := writeUploadFile(attachPath, attachBytes); err != nil {
			_ = os.RemoveAll(dir)
			log.Printf("support report attach file: %v", err)
			writeError(w, http.StatusBadRequest, "не удалось сохранить вложение")
			return
		}
		report.HARPath = harPath
		report.AttachmentPath = attachPath
		a.store.mu.Lock()
		if a.store.SupportReports == nil {
			a.store.SupportReports = map[string]*SupportReport{}
		}
		a.store.SupportReports[report.ID] = report
		a.store.pruneSupportReportsLocked()
		if err := a.store.persistLocked(); err != nil {
			a.store.mu.Unlock()
			log.Printf("support report persist: %v", err)
			writeError(w, http.StatusInternalServerError, "не удалось сохранить отчёт")
			return
		}
		a.store.mu.Unlock()
	}

	auditLog("support_report", "info", "user submitted support report", r, report.UserID, map[string]any{
		"report_id": report.ID,
		"app_page":  report.AppPage,
	})
	a.notifySupportReport(report)

	writeJSON(w, http.StatusOK, map[string]any{
		"message":   "Спасибо! Мы получили отчёт и скоро разберёмся.",
		"report_id": report.ID,
	})
}

func (s *Store) insertSupportReport(report *SupportReport, har, attachment []byte) error {
	if s.db == nil {
		return sql.ErrConnDone
	}
	repliesJSON, err := encodeSupportReplies(report.Replies)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO support_reports (
			id, user_id, user_email, message, page_url, app_page, user_agent, ip,
			har, attachment, attachment_name, attachment_mime, created_at,
			status, priority, due_at, first_response_at, resolved_at, replies
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
	`, report.ID, nullString(report.UserID), nullString(report.UserEmail), report.Message,
		report.PageURL, report.AppPage, report.UserAgent, report.IP,
		har, attachment, report.AttachmentName, report.AttachmentMIME, report.CreatedAt,
		normalizeSupportStatus(report.Status), normalizeSupportPriority(report.Priority),
		report.DueAt, report.FirstResponseAt, report.ResolvedAt, repliesJSON)
	return err
}

func (s *Store) pruneSupportReportsDB() error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.Exec(`
		DELETE FROM support_reports
		WHERE id NOT IN (
			SELECT id FROM support_reports ORDER BY created_at DESC LIMIT $1
		)
	`, supportReportRetention)
	return err
}

func readUploadLimited(src io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(src, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("file too large")
	}
	return data, nil
}

func writeUploadFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func supportAttachmentAllowed(name, contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "video/") {
		return true
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".heic", ".heif",
		".mp4", ".webm", ".mov", ".m4v", ".avi", ".mkv":
		return true
	default:
		return false
	}
}

func sanitizeFilename(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	base = strings.Map(func(r rune) rune {
		if r == '/' || r == 0 {
			return -1
		}
		return r
	}, base)
	if base == "" || base == "." {
		return ""
	}
	return base
}

func (s *Store) pruneSupportReportsLocked() {
	if len(s.SupportReports) <= supportReportRetention {
		return
	}
	type pair struct {
		id string
		at time.Time
	}
	list := make([]pair, 0, len(s.SupportReports))
	for id, rep := range s.SupportReports {
		if rep == nil {
			continue
		}
		list = append(list, pair{id: id, at: rep.CreatedAt})
	}
	for len(list) > supportReportRetention {
		oldestIdx := 0
		for i := 1; i < len(list); i++ {
			if list[i].at.Before(list[oldestIdx].at) {
				oldestIdx = i
			}
		}
		id := list[oldestIdx].id
		if rep := s.SupportReports[id]; rep != nil {
			dir := filepath.Join(supportReportsRoot(), id)
			_ = os.RemoveAll(dir)
		}
		delete(s.SupportReports, id)
		list = append(list[:oldestIdx], list[oldestIdx+1:]...)
	}
}

func (a *App) notifySupportReport(report *SupportReport) {
	to := supportNotifyEmail()
	if to == "" {
		log.Printf("support report %s saved (no SUPPORT_EMAIL/ADMIN_EMAIL for notification)", report.ID)
		return
	}
	storage := "postgres"
	if report.HARPath != "" {
		storage = report.HARPath
	}
	subject := fmt.Sprintf("[Installment Go] Проблема #%s", report.ID[:8])
	body := fmt.Sprintf(
		"Новый отчёт о проблеме\n\nID: %s\nВремя: %s\nПользователь: %s (%s)\nСтраница: %s\nРаздел: %s\nIP: %s\n\nОписание:\n%s\n\nФайлы: %s\nВложение: %s\n",
		report.ID,
		report.CreatedAt.Format(time.RFC3339),
		report.UserEmail,
		report.UserID,
		report.PageURL,
		report.AppPage,
		report.IP,
		report.Message,
		storage,
		report.AttachmentName,
	)
	if err := a.sendEmail(to, subject, body); err != nil {
		log.Printf("support report email failed: %v", err)
	}
}
