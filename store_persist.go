package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func (s *Store) persistLocked() error {
	if err := s.saveLocked(); err != nil {
		log.Printf("ERROR: store persist failed: %v", err)
		return err
	}
	return nil
}

func (a *App) runGracefulShutdown(stop context.CancelFunc) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("shutdown signal: %v — flushing store", sig)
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
