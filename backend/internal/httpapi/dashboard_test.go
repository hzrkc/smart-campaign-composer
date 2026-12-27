package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"smartcampaigncomposer/internal/delivery"
	"smartcampaigncomposer/internal/health"
)

func TestDeliveryOutageDoesNotChangeReadiness(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("private cause") }
	r := NewRouter(health.Checker{Postgres: ok, Redis: ok}, nil, nil, nil, nil)
	Dashboard{
		Services: health.Delivery{Worker: down, Provider: down, Redis: ok},
		Metrics:  func(ctx context.Context) (delivery.Metrics, error) { return delivery.Metrics{}, down(ctx) },
	}.Register(r)
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/api/live", 200, `{"status":"ok"}`},
		{"/api/health", 200, `{"status":"ok","checks":{"postgres":true,"redis":true}}`},
		{"/api/delivery/health", 200, `{"worker":false,"provider":false,"redis":true}`},
		{"/api/metrics", 503, `{"error":"metrics_unavailable"}`},
		{"/api/campaigns/33824150-bae4-4eeb-82a1-2265f9b1eb01/progress", 503, `{"error":"progress_unavailable"}`},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.body || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
}
