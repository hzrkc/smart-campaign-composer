package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptrace"
	"regexp"
	"sync/atomic"
	"time"

	"smartcampaigncomposer/internal/strictjson"
)

var uuidFormat = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// NewSender returns a single-attempt client. The executable supplies a fixed
// private provider endpoint. Tests supply a loopback server.
func NewSender(endpoint string) func(context.Context, Payload) Result {
	client := &http.Client{
		Transport:     &http.Transport{IdleConnTimeout: 30 * time.Second, ExpectContinueTimeout: time.Second},
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(ctx context.Context, p Payload) Result {
		unknown := Result{Outcome: "unknown"}
		body, err := json.Marshal(p.Message)
		if err != nil {
			return unknown
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return unknown
		}
		// A replayable body plus Idempotency-Key lets net/http silently retry
		// on a reused connection, bypassing consent and attempt accounting.
		req.GetBody = nil
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", p.Key)
		// Even a DNS timeout can be wrapped as a context error. Only GotConn
		// tells us whether the transport obtained a connection for this POST.
		var connected atomic.Bool
		trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }}
		if p.onArrival != nil {
			// The Go provider emits 100 Continue on its first body read, after
			// recording arrival. Other servers keep the permit until Do returns.
			req.Header.Set("Expect", "100-continue")
			trace.Got100Continue = p.onArrival
		}
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
		resp, err := client.Do(req)
		if err != nil {
			if !connected.Load() {
				return Result{Outcome: "unsent"}
			}
			return unknown
		}
		defer resp.Body.Close()
		status := resp.StatusCode
		if status > 599 {
			return unknown
		}
		// Publish throttling promptly even if the error body stalls.
		if serviceSignal(status) {
			return Result{Outcome: "retry_pending", Status: status, RetryAfter: resp.Header.Get("Retry-After")}
		}
		unknown.Status = status
		const limit = 4096
		raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		switch {
		case status == http.StatusAccepted || status == http.StatusOK:
			if err != nil || len(raw) > limit {
				return unknown
			}
			var id string
			if strictjson.DecodeFields(raw, map[string]any{"message_id": &id}) == nil && uuidFormat.MatchString(id) {
				return Result{Outcome: "accepted", Status: status, MessageID: id}
			}
		case status == http.StatusRequestTimeout || status >= 500:
			return Result{Outcome: "retry_pending", Status: status, RetryAfter: resp.Header.Get("Retry-After")}
		case status >= 400:
			return Result{Outcome: "failed", Status: status}
		}
		return unknown
	}
}
