package delivery

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"smartcampaigncomposer/internal/mockprovider"
)

const messageID = "33824150-bae4-4eeb-82a1-2265f9b1eb03"
const receipt = `{"message_id":"` + messageID + `"}`

func testPayload() Payload {
	return Payload{Key: "same", Message: mockprovider.Message{Channel: "sms", Destination: "phone", Body: "Merhaba"}}
}

func TestDeliverySender(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{200, receipt, "accepted"}, {202, receipt, "accepted"},
		{202, "{}", "unknown"}, {200, `{"message_id":"invalid"}`, "unknown"},
		{200, receipt + strings.Repeat(" ", 4096-len(receipt)), "accepted"},
		{200, receipt + strings.Repeat(" ", 4097-len(receipt)), "unknown"},
		{409, "", "failed"}, {422, "", "failed"}, {429, "", "retry_pending"},
		{500, "", "retry_pending"}, {503, "", "retry_pending"}, {408, "", "retry_pending"}, {502, "", "retry_pending"}, {401, "", "failed"}, {307, "", "unknown"},
	} {
		var hits atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			if r.Method != "POST" || r.Header.Get("Idempotency-Key") != "same" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("missing provider contract")
			}
			if tc.status == 307 {
				w.Header().Set("Location", "/elsewhere")
			}
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		got := NewSender(server.URL)(t.Context(), testPayload())
		server.Close()
		if hits.Load() != 1 || got.Outcome != tc.want || got.Status != tc.status || (got.MessageID == messageID) != (tc.want == "accepted") {
			t.Errorf("status %d result %+v hits %d", tc.status, got, hits.Load())
		}
	}
}

func TestDeliveryNoHiddenRetryOnReusedConnection(t *testing.T) {
	var hits atomic.Int32
	var firstConnection atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			firstConnection.Store(r.RemoteAddr)
		} else if hits.Load() == 2 {
			if firstConnection.Load() != r.RemoteAddr {
				t.Error("expected a reused connection")
			}
			panic(http.ErrAbortHandler)
		}
		_, _ = w.Write([]byte(receipt))
	}))
	defer server.Close()
	send := NewSender(server.URL)
	if got := send(t.Context(), testPayload()); got.Outcome != "accepted" {
		t.Fatal("warmup failed")
	}
	if got := send(t.Context(), testPayload()); got.Outcome != "unknown" || hits.Load() != 2 {
		t.Fatalf("hidden transport retry: %+v, hits=%d", got, hits.Load())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := send(ctx, testPayload()); got.Outcome != "unknown" || hits.Load() != 2 {
		t.Fatal("cancelled request was sent")
	}
}

func TestPacingReleasesOnProviderArrival(t *testing.T) {
	var arrived atomic.Bool
	var released atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Expect") != "100-continue" {
			t.Error("missing arrival handshake")
		}
		arrived.Store(true)
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		if !released.Load() {
			t.Error("permit held through provider processing")
		}
		_, _ = w.Write([]byte(receipt))
	}))
	defer server.Close()
	p := testPayload()
	p.onArrival = func() {
		if !arrived.Load() || released.Swap(true) {
			t.Error("unexpected permit release")
		}
	}
	if result := NewSender(server.URL)(t.Context(), p); result.Outcome != "accepted" {
		t.Fatal("missing provider receipt")
	}
}

func TestDeliveryOutOfRangeStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(600)
	}))
	defer server.Close()
	if got := NewSender(server.URL)(t.Context(), testPayload()); got != (Result{Outcome: "unknown"}) {
		t.Fatal("invalid status would prevent persistence")
	}
}

func TestDeliveryTimeoutIsUnknown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			t.Error("client did not close the request")
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	got := NewSender(server.URL)(ctx, testPayload())
	if ctx.Err() != context.DeadlineExceeded || got != (Result{Outcome: "unknown"}) {
		t.Fatalf("unexpected timeout result %+v", got)
	}
}

func TestThrottleDoesNotWaitForErrorBody(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
		w.(http.Flusher).Flush()
		<-release
	}))
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	result := NewSender(server.URL)(ctx, testPayload())
	if ctx.Err() != nil || result.Status != 429 || result.RetryAfter != "5" {
		t.Fatal("throttling headers were blocked by the response body")
	}
}
