package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

func entityIndexSyncEager() bool {
	v := strings.TrimSpace(os.Getenv("ENTITY_INDEX_SYNC_EAGER"))
	return v == "1" || strings.EqualFold(v, "true")
}

func entityIndexSyncInterval() time.Duration {
	raw := strings.TrimSpace(os.Getenv("ENTITY_INDEX_SYNC_SEC"))
	if raw == "" {
		return 30 * time.Second
	}
	sec, err := strconv.Atoi(raw)
	if err != nil || sec < 5 {
		return 30 * time.Second
	}
	return time.Duration(sec) * time.Second
}

func (s *Store) markIndexStaleLocked() {
	if s.useDB && (entityTablesEnabled() || entityRowTablesEnabled()) {
		s.indexStale = true
	}
}

func (s *Store) runEntityIndexSyncIfStaleLocked() {
	if !s.useDB || !s.indexStale {
		return
	}
	if !entityTablesEnabled() && !entityRowTablesEnabled() {
		s.indexStale = false
		return
	}
	start := time.Now()
	if entityTablesEnabled() {
		s.syncEntityIndexTablesLocked()
	}
	if entityRowTablesEnabled() {
		s.syncEntityRowTablesLocked()
	}
	s.indexStale = false
	log.Printf("entity sync: background sync in %s", time.Since(start).Round(time.Millisecond))
}

// runEntityIndexSyncIfStaleRLocked reads store maps only; caller must clear indexStale under Lock after RUnlock.
func (s *Store) runEntityIndexSyncIfStaleRLocked() bool {
	if !s.useDB || !s.indexStale {
		return false
	}
	if !entityTablesEnabled() && !entityRowTablesEnabled() {
		return true
	}
	start := time.Now()
	if entityTablesEnabled() {
		s.syncEntityIndexTablesLocked()
	}
	if entityRowTablesEnabled() {
		s.syncEntityRowTablesLocked()
	}
	log.Printf("entity sync: background sync in %s", time.Since(start).Round(time.Millisecond))
	return true
}
