package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type auditEvent struct {
	Timestamp  string         `json:"ts"`
	Type       string         `json:"type"`
	Severity   string         `json:"severity"`
	UserID     string         `json:"user_id,omitempty"`
	IP         string         `json:"ip,omitempty"`
	RequestID  string         `json:"request_id,omitempty"`
	Path       string         `json:"path,omitempty"`
	Method     string         `json:"method,omitempty"`
	Status     int            `json:"status,omitempty"`
	Message    string         `json:"message,omitempty"`
	Meta       map[string]any `json:"meta,omitempty"`
}

func auditLog(eventType, severity, message string, r *http.Request, userID string, meta map[string]any) {
	ev := auditEvent{
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Type:      eventType,
		Severity:  severity,
		UserID:    userID,
		Message:   message,
		Meta:      meta,
	}
	if r != nil {
		ev.IP = realClientIP(r)
		ev.Path = r.URL.Path
		ev.Method = r.Method
		if id := requestIDFromContext(r.Context()); id != "" {
			ev.RequestID = id
		}
	}
	if ev.Severity == "" {
		ev.Severity = "info"
	}
	if strings.TrimSpace(os.Getenv("AUDIT_LOG_DISABLED")) == "1" {
		return
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		log.Printf("audit marshal error: %v", err)
		return
	}
	log.Printf("AUDIT %s", string(raw))
}
