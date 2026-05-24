package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

func appStateSnapshotsEnabled() bool {
	v := strings.TrimSpace(os.Getenv("APP_STATE_SNAPSHOTS"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func snapshotInterval() time.Duration {
	raw := strings.TrimSpace(os.Getenv("APP_STATE_SNAPSHOT_HOURS"))
	hours := 24
	if raw != "" {
		if h, err := strconv.Atoi(raw); err == nil && h > 0 {
			hours = h
		}
	}
	return time.Duration(hours) * time.Hour
}

func snapshotRetentionCount() int {
	raw := strings.TrimSpace(os.Getenv("APP_STATE_SNAPSHOT_RETENTION"))
	if raw == "" {
		return 14
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 14
	}
	if n > 90 {
		return 90
	}
	return n
}

func (s *Store) ensureSnapshotSchema() error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS app_state_snapshots (
			id BIGSERIAL PRIMARY KEY,
			data JSONB NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE INDEX IF NOT EXISTS idx_app_state_snapshots_created ON app_state_snapshots(created_at DESC);
	`)
	return err
}

func (s *Store) appendAppStateSnapshotRLocked() error {
	if s.db == nil {
		return sql.ErrConnDone
	}
	if err := s.ensureSnapshotSchema(); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`INSERT INTO app_state_snapshots (data, created_at) VALUES ($1, NOW())`, data); err != nil {
		return err
	}
	retention := snapshotRetentionCount()
	_, err = s.db.Exec(`
		DELETE FROM app_state_snapshots
		WHERE id NOT IN (
			SELECT id FROM app_state_snapshots ORDER BY created_at DESC LIMIT $1
		)
	`, retention)
	return err
}

func (s *Store) listAppStateSnapshotsMeta(limit int) ([]map[string]any, error) {
	if s.db == nil {
		return nil, sql.ErrConnDone
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.db.Query(`
		SELECT id, created_at, pg_column_size(data) AS bytes
		FROM app_state_snapshots
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var created time.Time
		var bytes int
		if err := rows.Scan(&id, &created, &bytes); err != nil {
			return out, err
		}
		out = append(out, map[string]any{
			"id":         id,
			"created_at": created.UTC(),
			"bytes":      bytes,
		})
	}
	return out, rows.Err()
}

func (s *Store) runAppStateSnapshotRLocked() {
	if !s.useDB || !appStateSnapshotsEnabled() {
		return
	}
	start := time.Now()
	if err := s.appendAppStateSnapshotRLocked(); err != nil {
		log.Printf("app_state snapshot: %v", err)
		return
	}
	log.Printf("app_state snapshot: saved (retention=%d) in %s", snapshotRetentionCount(), time.Since(start).Round(time.Millisecond))
}
