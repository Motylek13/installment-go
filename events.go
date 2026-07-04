package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type platformEvent struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	UserID    string         `json:"user_id,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
	Payload   map[string]any `json:"payload,omitempty"`
}

type eventHub struct {
	mu     sync.Mutex
	events []platformEvent
	max    int
}

func newEventHub(max int) *eventHub {
	if max < 16 {
		max = 128
	}
	return &eventHub{max: max}
}

func (h *eventHub) publish(ev platformEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, ev)
	if len(h.events) > h.max {
		h.events = h.events[len(h.events)-h.max:]
	}
}

func (h *eventHub) since(userID string, after time.Time) []platformEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]platformEvent, 0)
	for _, ev := range h.events {
		if ev.UserID != "" && ev.UserID != userID {
			continue
		}
		if !ev.CreatedAt.After(after) {
			continue
		}
		out = append(out, ev)
	}
	return out
}

func (a *App) publishSellerEvent(userID, typ string, payload map[string]any) {
	if a.events == nil || userID == "" {
		return
	}
	a.events.publish(platformEvent{
		ID:        newID(),
		Type:      typ,
		UserID:    userID,
		CreatedAt: time.Now().UTC(),
		Payload:   payload,
	})
	a.maybePushForEvent(userID, typ, payload)
}

func (a *App) handleEvents(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if a.events == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if len(parts) == 3 && parts[2] == "recent" && r.Method == http.MethodGet {
		since := time.Time{}
		if raw := r.URL.Query().Get("since"); raw != "" {
			if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
				since = parsed
			}
		}
		events := a.events.since(user.ID, since)
		writeJSON(w, http.StatusOK, map[string]any{"events": events})
		return
	}
	if len(parts) == 3 && parts[2] == "stream" && r.Method == http.MethodGet {
		if user.Role != "seller" && !isAdmin(user) {
			writeError(w, http.StatusForbidden, "only for sellers")
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeError(w, http.StatusInternalServerError, "streaming not supported")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		last := time.Now().UTC().Add(-2 * time.Second)
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		ctx := r.Context()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				events := a.events.since(user.ID, last)
				for _, ev := range events {
					data, _ := json.Marshal(ev)
					fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, data)
					last = ev.CreatedAt
				}
				flusher.Flush()
			}
		}
	}
	writeError(w, http.StatusNotFound, "not found")
}
