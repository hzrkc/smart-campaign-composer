package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"smartcampaigncomposer/internal/httpapi"
	"smartcampaigncomposer/internal/mockprovider"
)

const smsJSON = `{"channel":"sms","destination":"private","body":"Selam"}`

func TestProviderHTTPBoundary(t *testing.T) {
	record := func(ctx context.Context, a mockprovider.Attempt) (mockprovider.Result, error) {
		if _, ok := ctx.Deadline(); !ok || a.ReceivedAt.IsZero() {
			t.Fatal("missing deadline or arrival")
		}
		if _, _, err := a.Fingerprints(); err != nil {
			return mockprovider.Result{}, err
		}
		return mockprovider.Result{}, errors.New("private store error")
	}
	handler := httpapi.NewMockProvider(record, 0)
	for _, tc := range []struct {
		json, media  string
		keys, status int
	}{
		{smsJSON, "text/plain", 1, 415},
		{smsJSON, "application/json", 0, 400},
		{smsJSON, "application/json", 2, 400},
		{`{"channel":"sms","channel":"email"}`, "application/json", 1, 400},
		{strings.Replace(smsJSON, "}", `,"scenario":"success"}`, 1), "application/json", 1, 400},
		{strings.Replace(smsJSON, "}", `,"subject":null}`, 1), "application/json", 1, 400},
		{smsJSON + strings.Repeat(" ", (1<<20)-len(smsJSON)), "application/json", 1, 503},
		{smsJSON + strings.Repeat(" ", (1<<20)-len(smsJSON)+1), "application/json", 1, 413},
	} {
		r := httptest.NewRequest("POST", "/messages", strings.NewReader(tc.json))
		r.Header.Set("Content-Type", tc.media)
		for range tc.keys {
			r.Header.Add("Idempotency-Key", "a")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "private") || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("unexpected response %d for expected %d", w.Code, tc.status)
		}
	}
	r := httptest.NewRequest("POST", "/messages", strings.NewReader(smsJSON))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "a")
	w := httptest.NewRecorder()
	httpapi.NewMockProvider(nil, 0).ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatal("nil record function")
	}
}

func TestProviderResponseDelay(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/messages", strings.NewReader(smsJSON))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "a")
		var recorded time.Time
		record := func(context.Context, mockprovider.Attempt) (mockprovider.Result, error) {
			recorded = time.Now()
			if cancelled {
				cancel()
			}
			return mockprovider.Result{Outcome: mockprovider.Accepted, MessageID: "receipt"}, nil
		}
		w := httptest.NewRecorder()
		const delay = 25 * time.Millisecond
		httpapi.NewMockProvider(record, delay).ServeHTTP(w, r)
		cancel()
		if recorded.IsZero() {
			t.Fatal("request not recorded")
		}
		if cancelled && w.Body.Len() != 0 {
			t.Fatal("response written after cancellation")
		}
		if !cancelled && (w.Code != 202 || time.Since(recorded) < delay) {
			t.Fatal("missing response delay")
		}
	}
}
