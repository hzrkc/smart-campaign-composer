package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"time"

	"smartcampaigncomposer/internal/strictjson"
)

var receiptID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

// NewSender returns a single-attempt client. The executable supplies a fixed
// private provider endpoint. Tests supply a loopback server.
func NewSender(endpoint string) func(context.Context, Payload) Result {
	client := &http.Client{
		Transport:     &http.Transport{IdleConnTimeout: 30 * time.Second},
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
		resp, err := client.Do(req)
		if err != nil {
			return unknown
		}
		defer resp.Body.Close()
		status := resp.StatusCode
		if status > 599 {
			return unknown
		}
		unknown.Status = status
		const limit = 4096
		raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || len(raw) > limit {
			return unknown
		}
		switch status {
		case http.StatusAccepted, http.StatusOK:
			var id string
			if strictjson.DecodeFields(raw, map[string]any{"message_id": &id}) == nil && receiptID.MatchString(id) {
				return Result{Outcome: "accepted", Status: status, MessageID: id}
			}
		case http.StatusBadRequest, http.StatusConflict, http.StatusRequestEntityTooLarge,
			http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
			return Result{Outcome: "failed", Status: status}
		case http.StatusTooManyRequests, http.StatusInternalServerError:
			return Result{Outcome: "retry_pending", Status: status}
		}
		return unknown
	}
}
