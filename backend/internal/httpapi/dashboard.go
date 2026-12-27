package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"smartcampaigncomposer/internal/delivery"
	"smartcampaigncomposer/internal/health"
)

type Dashboard struct {
	Progress func(context.Context, string) (delivery.Progress, error)
	Metrics  func(context.Context) (delivery.Metrics, error)
	Services health.Delivery
}

func (d Dashboard) Register(r chi.Router) {
	r.Get("/api/campaigns/{id}/progress", d.progress)
	r.Get("/api/delivery/health", func(w http.ResponseWriter, r *http.Request) {
		dashboardHeaders(w)
		_ = json.NewEncoder(w).Encode(d.Services.Check(r.Context()))
	})
	r.Get("/api/metrics", func(w http.ResponseWriter, r *http.Request) {
		dashboardHeaders(w)
		if d.Metrics == nil {
			fail(w, 503, "metrics_unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		m, err := d.Metrics(ctx)
		if err != nil || ctx.Err() != nil {
			fail(w, 503, "metrics_unavailable")
			return
		}
		_ = json.NewEncoder(w).Encode(m)
	})
}

func dashboardHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
}

func (d Dashboard) progress(w http.ResponseWriter, r *http.Request) {
	dashboardHeaders(w)
	id := chi.URLParam(r, "id")
	if !delivery.ValidID(id) {
		fail(w, 400, "invalid_campaign_id")
		return
	}
	if d.Progress == nil {
		fail(w, 503, "progress_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	p, err := d.Progress(ctx, id)
	switch {
	case errors.Is(err, delivery.ErrNotFound):
		fail(w, 404, "campaign_not_found")
	case err != nil || ctx.Err() != nil:
		fail(w, 503, "progress_unavailable")
	default:
		_ = json.NewEncoder(w).Encode(p)
	}
}
