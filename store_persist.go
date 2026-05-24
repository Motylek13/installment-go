package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func (s *Store) persistLocked() error {
	if err := s.saveLocked(); err != nil {
		log.Printf("ERROR: store persist failed: %v", err)
		return err
	}
	return nil
}

func (s *Store) saveFileBytesLocked(data []byte) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (a *App) persistStoreAsync() {
	a.persistWG.Add(1)
	go func() {
		defer a.persistWG.Done()
		a.persistMu.Lock()
		defer a.persistMu.Unlock()
		a.store.mu.Lock()
		err := a.store.saveLocked()
		a.store.mu.Unlock()
		if err != nil {
			log.Printf("async persist failed: %v", err)
		}
	}()
}

func (a *App) waitPersistAsync() {
	a.persistWG.Wait()
}

func (a *App) runGracefulShutdown(stop context.CancelFunc) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("shutdown signal: %v — flushing store", sig)
		a.waitPersistAsync()
		a.store.mu.Lock()
		if err := a.store.persistLocked(); err != nil {
			log.Printf("shutdown persist error: %v", err)
		} else {
			log.Printf("store flushed before exit")
		}
		a.store.mu.Unlock()
		stop()
	}()
}

func logStoreLoaded(store *Store) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	users := len(store.Users)
	contracts := len(store.Contracts)
	if store.useDB {
		log.Printf("store loaded from postgres: users=%d contracts=%d", users, contracts)
		return
	}
	log.Printf("store loaded from file: users=%d contracts=%d path=%s", users, contracts, store.path)
}
