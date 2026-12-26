package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"smartcampaigncomposer/internal/mockprovider"
	"smartcampaigncomposer/internal/strictjson"
)

type RecordAttempt func(context.Context, mockprovider.Attempt) (mockprovider.Result, error)

// NewMockProvider runs on its own listener, outside the public API router.
func NewMockProvider(record RecordAttempt, delay time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /live", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /messages", func(w http.ResponseWriter, r *http.Request) {
		a := mockprovider.Attempt{ReceivedAt: time.Now().UTC(), Key: r.Header.Get("Idempotency-Key")}
		raw, ok := readJSON(w, r, 1024)
		if !ok {
			return
		}
		m := &a.Message
		fields := map[string]any{
			"channel": &m.Channel, "destination": &m.Destination,
			"subject": &m.Subject, "body": &m.Body,
		}
		if len(r.Header.Values("Idempotency-Key")) != 1 || strictjson.DecodeFields(raw, fields) != nil {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if record == nil {
			fail(w, http.StatusServiceUnavailable, "provider_unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		result, err := record(ctx, a)
		cancel()
		if errors.Is(err, mockprovider.ErrInvalid) {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "provider_unavailable")
			return
		}
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-r.Context().Done():
				return
			case <-timer.C:
			}
		}
		writeProviderResult(w, result)
	})
	return mux
}

func writeProviderResult(w http.ResponseWriter, result mockprovider.Result) {
	switch result.Outcome {
	case mockprovider.Disconnect:
		// net/http closes the connection without a response or a panic log.
		panic(http.ErrAbortHandler)
	case mockprovider.Conflict:
		fail(w, http.StatusConflict, "idempotency_conflict")
	case mockprovider.Permanent:
		fail(w, http.StatusUnprocessableEntity, "rejected")
	case mockprovider.Temporary:
		fail(w, http.StatusInternalServerError, "temporary_failure")
	case mockprovider.RateSeconds, mockprovider.RateDate:
		retry := "2"
		if result.Outcome == mockprovider.RateDate {
			retry = time.Now().UTC().Add(2 * time.Second).Format(http.TimeFormat)
		}
		w.Header().Set("Retry-After", retry)
		fail(w, http.StatusTooManyRequests, "rate_limited")
	case mockprovider.Accepted, mockprovider.Replay:
		if result.MessageID == "" {
			fail(w, http.StatusServiceUnavailable, "provider_unavailable")
			return
		}
		if result.Outcome == mockprovider.Accepted {
			w.WriteHeader(http.StatusAccepted)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"message_id": result.MessageID})
	default:
		fail(w, http.StatusServiceUnavailable, "provider_unavailable")
	}
}
