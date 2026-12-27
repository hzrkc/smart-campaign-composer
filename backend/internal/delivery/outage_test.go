package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync"
	"testing"
	"time"
)

func TestOutageExactWindowAndBackoffCap(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	r := Result{Outcome: "retry_pending", Status: 503}
	h := History{Count: 100, ServiceRejections: 100, FirstAttempt: now.Add(-time.Hour)}
	if state, due := h.Next(now.Add(-time.Microsecond), r); state != "retry_pending" || !due.Equal(now.Add(time.Minute-time.Microsecond)) {
		t.Fatalf("last eligible microsecond: %s %s", state, due)
	}
	if stop := h.StopBeforeSend(true); stop != "" {
		t.Fatal("window blocked a probe before its result")
	}
	if state, _ := h.Next(now, r); state != "failed" {
		t.Fatalf("at one hour: %s", state)
	}
	h.Uncertain = true
	if state, _ := h.Next(now, r); state != "unknown" {
		t.Fatalf("at one hour with uncertainty: %s", state)
	}
}

func TestOutageBeforeAndAfterConnect(t *testing.T) {
	t.Run("stalled DNS", func(t *testing.T) {
		// Pause the real transport at lookup until Do has returned. No
		// external resolver, global transport change or live provider is needed.
		started := make(chan struct{})
		release := make(chan struct{})
		defer close(release)
		var once sync.Once
		ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
			DNSStart: func(httptrace.DNSStartInfo) { once.Do(func() { close(started) }); <-release },
		})
		ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		defer cancel()
		got := NewSender("http://localhost:1/messages")(ctx, testPayload())
		select {
		case <-started:
		default:
			t.Fatal("DNS lookup did not begin")
		}
		if ctx.Err() != context.DeadlineExceeded || got.Outcome != "unsent" {
			t.Fatalf("before connection: %+v", got)
		}
	})
	t.Run("connected then dropped", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
		defer s.Close()
		if got := NewSender(s.URL)(t.Context(), testPayload()); got.Outcome != "unknown" {
			t.Fatalf("after connection: %+v", got)
		}
	})
}
