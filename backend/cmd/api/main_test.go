package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestExplicitClaudeRequiresKeyAtStartup(t *testing.T) {
	t.Setenv("LLM_PROVIDER", "claude")
	t.Setenv("ANTHROPIC_API_KEY", "")
	handler, closeClients, err := newHandler("postgres://localhost/composer_test", "localhost:6379")
	if closeClients != nil {
		defer closeClients()
	}
	if handler != nil || err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") {
		t.Fatal("missing key did not block startup")
	}
}

func TestReadinessWithRealClients(t *testing.T) {
	db, redis := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_ADDR")
	if db == "" || redis == "" {
		t.Skip("requires PostgreSQL and Redis test services")
	}

	// Unreachable loopback endpoints exercise real client errors without
	// shutting down services shared by other tests.
	const offlineDB = "postgres://postgres@127.0.0.1:1/composer_test?sslmode=disable"
	const offlineRedis = "127.0.0.1:1"
	for _, tc := range []struct {
		name, databaseURL, redisAddr string
		code                         int
		body                         string
	}{
		{"ready", db, redis, 200, `{"status":"ok","checks":{"postgres":true,"redis":true}}`},
		{"redis down", db, offlineRedis, 503, `{"status":"unavailable","checks":{"postgres":true,"redis":false}}`},
		{"postgres down", offlineDB, redis, 503, `{"status":"unavailable","checks":{"postgres":false,"redis":true}}`},
		{"both down", offlineDB, offlineRedis, 503, `{"status":"unavailable","checks":{"postgres":false,"redis":false}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, closeClients, err := newHandler(tc.databaseURL, tc.redisAddr)
			if err != nil {
				t.Fatal(err)
			}
			defer closeClients()
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
			if rec.Code != tc.code || strings.TrimSpace(rec.Body.String()) != tc.body {
				t.Fatalf("unexpected health response: %d %s", rec.Code, rec.Body)
			}
			if rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected headers: %v", rec.Header())
			}
		})
	}
}
