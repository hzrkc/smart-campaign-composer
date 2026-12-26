package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"smartcampaigncomposer/internal/approval"
	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
)

func TestApprovalBoundaries(t *testing.T) {
	const key = "a5d71717-c46f-4780-87ff-01dd1571fd01"
	const rule = `{"city":"Ankara"}`
	body := `{"segment":` + rule + `,"sms":"S","email_subject":"A","email_body":"B","audience_revision":"` + strings.Repeat("b", 64) + `"}`
	approvalAPI := func(ctx context.Context, request approval.Request) (approval.Receipt, error) {
		if _, ok := ctx.Deadline(); !ok || request.Key != key || request.Rule.City != "Ankara" {
			t.Error("missing deadline or request data")
		}
		return approval.Receipt{}, errors.New("private database details")
	}
	for _, tc := range []struct {
		body         string
		mediaType    string
		duplicateKey bool
		status       int
	}{
		{body, "text/plain", false, 415},
		{body, "application/json", true, 400},
		{body + strings.Repeat(" ", (65<<10)-len(body)), "application/json", false, 503},
		{body + strings.Repeat(" ", (65<<10)-len(body)+1), "application/json", false, 413},
		{strings.Replace(body, rule, strings.Replace(rule, "}", strings.Repeat(" ", (8<<10)-len(rule))+"}", 1), 1), "application/json", false, 503},
		{strings.Replace(body, rule, strings.Replace(rule, "}", strings.Repeat(" ", (8<<10)-len(rule)+1)+"}", 1), 1), "application/json", false, 413},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/campaigns/approve", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.mediaType)
		req.Header.Set("Idempotency-Key", key)
		if tc.duplicateKey {
			req.Header.Add("Idempotency-Key", key)
		}
		httpapi.NewRouter(health.Checker{}, nil, nil, nil, approvalAPI).ServeHTTP(rec, req)
		if rec.Code != tc.status || strings.Contains(rec.Body.String(), "private") || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("got %d %s, want %d", rec.Code, rec.Body, tc.status)
		}
	}
}
