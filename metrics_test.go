package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsHTTPPath(t *testing.T) {
	cases := map[string]string{
		"/health":                              "/health",
		"/api/contracts/abc":                   "/api/contracts",
		"/api/telegram/webhook/m1":             "/api/telegram/webhook",
		"/api/yookassa/webhook":                "/api/yookassa/webhook",
		"/web/app.js":                          "/static",
	}
	for in, want := range cases {
		if got := metricsHTTPPath(in); got != want {
			t.Errorf("metricsHTTPPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMetricsAuthorized(t *testing.T) {
	t.Setenv("METRICS_TOKEN", "secret-metrics")
	r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	if metricsAuthorized(r) {
		t.Fatal("expected unauthorized without token")
	}
	r.Header.Set("Authorization", "Bearer secret-metrics")
	if !metricsAuthorized(r) {
		t.Fatal("expected authorized with bearer token")
	}
	r.Header.Del("Authorization")
	r.Header.Set("X-Metrics-Token", "secret-metrics")
	if !metricsAuthorized(r) {
		t.Fatal("expected authorized with X-Metrics-Token")
	}
}

func TestHandleMetricsEndpoint(t *testing.T) {
	t.Setenv("METRICS_ENABLED", "true")
	t.Setenv("METRICS_TOKEN", "")
	recordWebhookRequest("yookassa", "success")
	app := &App{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	app.handleMetrics(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, body)
	}
	if !strings.Contains(body, "installment_webhook_requests_total") {
		t.Fatalf("expected prometheus metrics in body, got: %s", body[:min(200, len(body))])
	}
}

func TestRecordWebhookMetrics(t *testing.T) {
	t.Setenv("METRICS_ENABLED", "true")
	recordWebhookRequest("yookassa", "success")
	recordWebhookError("telegram", "forbidden")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
