package main

import (
	"context"
	"log"
	"time"
)

func (a *App) startBackgroundWorkers(ctx context.Context) {
	interval := reconcileInterval()
	go a.reconcileWorker(ctx, interval)
	log.Printf("background worker: reconcile every %s", interval)
	if a.store.useDB && (entityTablesEnabled() || entityRowTablesEnabled()) {
		go a.entityIndexSyncWorker(ctx, entityIndexSyncInterval())
		log.Printf("background worker: entity sync every %s", entityIndexSyncInterval())
	}
	if a.store.useDB && appStateSnapshotsEnabled() {
		go a.appStateSnapshotWorker(ctx, snapshotInterval())
		log.Printf("background worker: app_state snapshots every %s", snapshotInterval())
	}
	go a.clientReminderWorker(ctx, clientReminderWorkerInterval())
	log.Printf("background worker: client reminders every %s (run hour %d local)", clientReminderWorkerInterval(), clientReminderRunHour())
	a.startDeletionSchedulerWorker(ctx)
}

func (a *App) appStateSnapshotWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.store.mu.RLock()
			a.store.runAppStateSnapshotRLocked()
			a.store.mu.RUnlock()
		}
	}
}

func (a *App) entityIndexSyncWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.store.mu.RLock()
			synced := a.store.runEntityIndexSyncIfStaleRLocked()
			a.store.mu.RUnlock()
			if synced {
				a.store.mu.Lock()
				if a.store.indexStale {
					a.store.indexStale = false
				}
				a.store.mu.Unlock()
			}
		}
	}
}

func (a *App) reconcileWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.runBackgroundReconcile()
		}
	}
}

func (a *App) clientReminderWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var lastRunDate string
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now()
			if now.Hour() != clientReminderRunHour() {
				continue
			}
			today := now.Format("2006-01-02")
			if lastRunDate == today {
				continue
			}
			lastRunDate = today
			a.runClientReminders()
			a.runSellerOverduePush()
		}
	}
}

func (a *App) runBackgroundReconcile() {
	a.store.mu.Lock()
	for contractID := range a.store.Contracts {
		a.store.refreshOverdueLocked(contractID)
	}
	report := a.store.reconcileLocked()
	a.store.mu.Unlock()
	a.persistStoreAsync()
	if report.UsersFixed > 0 || report.ContractsFixed > 0 || report.SchedulesCreated > 0 || report.OrphansRemoved > 0 {
		log.Printf("background reconcile: %+v", report)
	}
}
