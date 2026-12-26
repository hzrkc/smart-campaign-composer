package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"smartcampaigncomposer/internal/segment"
)

type CountAudience func(context.Context, segment.Rule, time.Time) (segment.Reach, error)

func previewSegment(count CountAudience) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		encoder := json.NewEncoder(w)
		fail := func(code int, message string) {
			w.WriteHeader(code)
			_ = encoder.Encode(map[string]string{"error": message})
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			fail(http.StatusUnsupportedMediaType, "expected application/json")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<10))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				fail(http.StatusRequestEntityTooLarge, "segment exceeds 8 KiB")
			} else {
				fail(http.StatusBadRequest, "could not read segment")
			}
			return
		}
		rule, err := segment.Parse(raw)
		if err != nil {
			fail(http.StatusBadRequest, err.Error())
			return
		}

		if count == nil {
			fail(http.StatusServiceUnavailable, "audience preview unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		asOf := segment.NormalizeAsOf(time.Now())
		reach, err := count(ctx, rule, asOf)
		if err != nil {
			fail(http.StatusServiceUnavailable, "audience preview unavailable")
			return
		}
		_ = encoder.Encode(struct {
			segment.Reach
			Total   int       `json:"total_planned_messages"`
			Summary string    `json:"summary"`
			AsOf    time.Time `json:"as_of"`
		}{reach, reach.PlannedMessages(), rule.Summary(), asOf})
	}
}
