package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"smartcampaigncomposer/internal/segment"
)

type CountAudience func(context.Context, segment.Rule, time.Time) (segment.Preview, error)

func previewSegment(count CountAudience) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := readJSON(w, r, 8)
		if !ok {
			return
		}
		rule, err := segment.Parse(raw)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}

		if count == nil {
			fail(w, http.StatusServiceUnavailable, "audience preview unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		asOf := segment.NormalizeAsOf(time.Now())
		reach, err := count(ctx, rule, asOf)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "audience preview unavailable")
			return
		}
		_ = json.NewEncoder(w).Encode(struct {
			segment.Preview
			Total   int       `json:"total_planned_messages"`
			Summary string    `json:"summary"`
			AsOf    time.Time `json:"as_of"`
		}{reach, reach.PlannedMessages(), rule.Summary(), asOf})
	}
}
