package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"smartcampaigncomposer/internal/httpapi"
)

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	httpapi.NewRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok"}` {
		t.Fatalf("unexpected health response: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected headers: %v", rec.Header())
	}
}

func TestHealthRejectsPost(t *testing.T) {
	rec := httptest.NewRecorder()
	httpapi.NewRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/health", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST health returned %d", rec.Code)
	}
}
