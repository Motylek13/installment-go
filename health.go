package main

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func (a *App) handleHealthRoutes(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/health":
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return true
	case "/health/ready":
		a.handleHealthReady(w, r)
		return true
	case "/metrics":
		a.handleMetrics(w, r)
		return true
	default:
		return false
	}
}

func (a *App) handleHealthReady(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{"app": "ok"}
	ok := true

	if a.store.useDB && a.store.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := a.store.db.PingContext(ctx); err != nil {
			checks["postgres"] = err.Error()
			ok = false
		} else {
			checks["postgres"] = "ok"
		}
	} else {
		checks["postgres"] = "file"
	}

	switch a.shared.(type) {
	case *redisSharedKV:
		if rkv, yes := a.shared.(*redisSharedKV); yes && rkv.client != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := rkv.client.Ping(ctx).Err(); err != nil {
				checks["redis"] = err.Error()
				ok = false
			} else {
				checks["redis"] = "ok"
			}
		}
	default:
		checks["redis"] = "memory"
	}

	status := http.StatusOK
	label := "ready"
	if !ok {
		status = http.StatusServiceUnavailable
		label = "degraded"
	}
	writeJSON(w, status, map[string]any{
		"status": label,
		"checks": checks,
	})
}

func reconcileInterval() time.Duration {
	raw := strings.TrimSpace(os.Getenv("RECONCILE_INTERVAL_MIN"))
	if raw == "" {
		return 15 * time.Minute
	}
	min, err := strconv.Atoi(raw)
	if err != nil || min < 1 {
		return 15 * time.Minute
	}
	return time.Duration(min) * time.Minute
}
