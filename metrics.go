package main

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "installment_http_requests_total",
		Help: "Total HTTP requests processed by the app.",
	}, []string{"method", "path", "status"})

	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "installment_http_request_duration_seconds",
		Help:    "HTTP request latency in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "path"})

	webhookRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "installment_webhook_requests_total",
		Help: "Webhook calls by provider and result.",
	}, []string{"provider", "result"})

	webhookErrorsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "installment_webhook_errors_total",
		Help: "Webhook errors by provider and reason.",
	}, []string{"provider", "reason"})
)

func metricsEnabled() bool {
	raw := strings.TrimSpace(os.Getenv("METRICS_ENABLED"))
	if raw == "" {
		return true
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return true
	}
	return v
}

func metricsAuthorized(r *http.Request) bool {
	token := strings.TrimSpace(os.Getenv("METRICS_TOKEN"))
	if token == "" {
		// In production, deny access when METRICS_TOKEN is not configured to
		// prevent accidental exposure of application internals. In development
		// the endpoint is open for convenience.
		return !isProduction()
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(auth[7:])), []byte(token)) == 1
	}
	return subtle.ConstantTimeCompare([]byte(strings.TrimSpace(r.Header.Get("X-Metrics-Token"))), []byte(token)) == 1
}

func metricsHTTPPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	switch path {
	case "/health", "/health/ready", "/metrics":
		return path
	}
	if strings.HasPrefix(path, "/api/telegram/webhook/") {
		return "/api/telegram/webhook"
	}
	if strings.HasPrefix(path, "/api/yookassa/") {
		return "/api/yookassa/webhook"
	}
	if strings.HasPrefix(path, "/api/") {
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) >= 3 && parts[0] == "api" {
			switch parts[1] + "/" + parts[2] {
			case "telegram/webhook", "yookassa/webhook":
				return "/api/" + parts[1] + "/" + parts[2]
			}
		}
		if len(parts) >= 2 && parts[0] == "api" {
			return "/api/" + parts[1]
		}
		return "/api"
	}
	if isWebAsset(path) {
		return "/static"
	}
	return "/app"
}

type statusResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (a *App) metricsMiddleware(next http.Handler) http.Handler {
	if !metricsEnabled() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		path := metricsHTTPPath(r.URL.Path)
		status := strconv.Itoa(rec.status)
		httpRequestsTotal.WithLabelValues(r.Method, path, status).Inc()
		httpRequestDuration.WithLabelValues(r.Method, path).Observe(time.Since(start).Seconds())
	})
}

func (a *App) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !metricsEnabled() {
		http.NotFound(w, r)
		return
	}
	if !metricsAuthorized(r) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	promhttp.Handler().ServeHTTP(w, r)
}

func recordWebhookRequest(provider, result string) {
	if !metricsEnabled() {
		return
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	result = strings.ToLower(strings.TrimSpace(result))
	if provider == "" {
		provider = "unknown"
	}
	if result == "" {
		result = "unknown"
	}
	webhookRequestsTotal.WithLabelValues(provider, result).Inc()
}

func recordWebhookError(provider, reason string) {
	if !metricsEnabled() {
		return
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	reason = strings.ToLower(strings.TrimSpace(reason))
	if provider == "" {
		provider = "unknown"
	}
	if reason == "" {
		reason = "unknown"
	}
	webhookErrorsTotal.WithLabelValues(provider, reason).Inc()
	recordWebhookRequest(provider, "error")
}
