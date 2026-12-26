package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
	"smartcampaigncomposer/internal/segment"
)

func preview(t *testing.T, body, mediaType string, count httpapi.CountAudience) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/segments/preview", strings.NewReader(body))
	req.Header.Set("Content-Type", mediaType)
	rec := httptest.NewRecorder()
	httpapi.NewRouter(health.Checker{}, count, nil, nil, nil).ServeHTTP(rec, req)
	return rec
}

func TestSegmentPreview(t *testing.T) {
	var reference time.Time
	count := func(ctx context.Context, rule segment.Rule, at time.Time) (segment.Preview, error) {
		if _, ok := ctx.Deadline(); !ok || rule.City != "İstanbul" || at.IsZero() || at != at.UTC().Truncate(time.Microsecond) {
			t.Fatal("invalid query input")
		}
		reference = at
		return segment.Preview{Reach: segment.Reach{Matched: 5, SMS: 3, Email: 4}, Revision: strings.Repeat("a", 64)}, nil
	}
	rec := preview(t, `{"city":"İstanbul"}`, "application/json; charset=utf-8", count)
	var result map[string]any
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil ||
		len(result) != 7 || result["audience_revision"] != strings.Repeat("a", 64) || result["as_of"] != reference.Format(time.RFC3339Nano) ||
		result["summary"] != `City is "İstanbul"` || result["matched_users"] != 5.0 ||
		result["sms_reachable"] != 3.0 || result["email_reachable"] != 4.0 || result["total_planned_messages"] != 7.0 {
		t.Fatalf("unexpected preview: %d %s", rec.Code, rec.Body)
	}
}

func TestInvalidSegmentDoesNotQuery(t *testing.T) {
	for _, tc := range []struct {
		body, contentType string
		want              int
	}{
		{`{"city":"İstanbul","age":20}`, "application/json", 400},
		{`{"events":[{"type":"purchase","operator":"exists","days":366}]}`, "application/json", 400},
		{`{"city":"İstanbul"}`, "text/plain", 415},
		{strings.Repeat(" ", 8193), "application/json", 413},
	} {
		rec := preview(t, tc.body, tc.contentType, func(context.Context, segment.Rule, time.Time) (segment.Preview, error) {
			t.Fatal("unexpected database call")
			return segment.Preview{}, nil
		})
		if rec.Code != tc.want || !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("%d: %s", rec.Code, rec.Body)
		}
	}
}

func TestMissingCountReturnsServiceUnavailable(t *testing.T) {
	rec := preview(t, `{"city":"Ankara"}`, "application/json", nil)
	if rec.Code != http.StatusServiceUnavailable || strings.TrimSpace(rec.Body.String()) != `{"error":"audience preview unavailable"}` {
		t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body)
	}
}

func TestUnavailableAudienceIsNotAnEmptySegment(t *testing.T) {
	rec := preview(t, `{"city":"İzmir"}`, "application/json", func(context.Context, segment.Rule, time.Time) (segment.Preview, error) {
		return segment.Preview{}, errors.New("internal database detail")
	})
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "internal") || strings.Contains(rec.Body.String(), "matched_users") {
		t.Fatalf("unexpected error: %d %s", rec.Code, rec.Body)
	}
}
