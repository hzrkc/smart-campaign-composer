package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
)

func TestLivenessDoesNotPingDependencies(t *testing.T) {
	rec := httptest.NewRecorder()
	httpapi.NewRouter(health.Checker{}, nil, nil, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/live", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("unexpected liveness response: %d %s", rec.Code, rec.Body)
	}
}

func TestReadinessBoundsSlowDependency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		finished := make(chan struct{})
		router := httpapi.NewRouter(health.Checker{
			Postgres: func(context.Context) error { return nil },
			Redis: func(ctx context.Context) error {
				defer close(finished)
				<-ctx.Done()
				// Even a driver that takes time to clean up must not stall the response.
				time.Sleep(time.Second)
				return ctx.Err()
			},
		}, nil, nil, nil, nil)
		rec := httptest.NewRecorder()
		start := time.Now()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
		elapsed := time.Since(start)
		<-finished
		if elapsed != time.Second {
			t.Fatalf("expected a one-second budget, got %s", elapsed)
		}
		if rec.Code != http.StatusServiceUnavailable ||
			strings.TrimSpace(rec.Body.String()) != `{"status":"unavailable","checks":{"postgres":true,"redis":false}}` {
			t.Fatalf("unexpected timeout response: %d %s", rec.Code, rec.Body)
		}
	})
}

func TestHealthRejectsPost(t *testing.T) {
	rec := httptest.NewRecorder()
	httpapi.NewRouter(health.Checker{}, nil, nil, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/health", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST health returned %d", rec.Code)
	}
}
