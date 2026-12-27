package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/health"
)

func NewRouter(checker health.Checker, count CountAudience, recipients LoadRecipients, generator *generation.Service, approve ApproveCampaign) chi.Router {
	router := chi.NewRouter()
	router.Post("/api/campaigns/approve", approveCampaign(approve))
	router.Post("/api/drafts/generate", generateDraft(generator))
	router.Post("/api/segments/preview", previewSegment(count))
	router.Post("/api/content/validate", validateContent(recipients))
	router.Get("/api/live", func(w http.ResponseWriter, _ *http.Request) {
		writeHealth(w, http.StatusOK, "ok", nil)
	})
	router.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		checks := checker.Check(r.Context())
		if !checks.Postgres || !checks.Redis {
			slog.Warn("API readiness failed", "postgres", checks.Postgres, "redis", checks.Redis)
			writeHealth(w, http.StatusServiceUnavailable, "unavailable", &checks)
			return
		}
		writeHealth(w, http.StatusOK, "ok", &checks)
	})
	return router
}

func writeHealth(w http.ResponseWriter, code int, status string, checks *health.Checks) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(struct {
		Status string         `json:"status"`
		Checks *health.Checks `json:"checks,omitempty"`
	}{status, checks})
}
