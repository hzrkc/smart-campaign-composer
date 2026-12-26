package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
	"smartcampaigncomposer/internal/segment"
)

const contentRequest = `{"segment":{"city":"İstanbul"},"sms":"{{first_name}}","email_subject":"İyi günler","email_body":"Merhaba {{first_name}}"}`

func validate(body, media string, load httpapi.LoadRecipients) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/content/validate", strings.NewReader(body))
	req.Header.Set("Content-Type", media)
	rec := httptest.NewRecorder()
	httpapi.NewRouter(health.Checker{}, nil, load, nil, nil).ServeHTTP(rec, req)
	return rec
}

func TestContentResponseContainsOnlySummary(t *testing.T) {
	load := func(ctx context.Context, rule segment.Rule, at time.Time) ([]content.Recipient, error) {
		if _, ok := ctx.Deadline(); !ok || rule.City != "İstanbul" || at.IsZero() || at != at.UTC().Truncate(time.Microsecond) {
			t.Fatal("invalid query input")
		}
		return []content.Recipient{
			{FirstName: "İpek", SMS: true, Email: true},
			{FirstName: strings.Repeat("A", 161), SMS: true},
			{FirstName: "{{coupon}}", Email: true},
		}, nil
	}
	rec := validate(contentRequest, "application/json; charset=utf-8", load)
	const want = `{"valid":false,
		"sms":{"reachable":2,"message":{"template_length":14,"limit":160,"max_rendered_length":161,"overflow_count":1,"invalid_count":0}},
		"email":{"reachable":2,
			"subject":{"template_length":10,"limit":80,"max_rendered_length":10,"overflow_count":0,"invalid_count":0},
			"body":{"template_length":22,"max_rendered_length":12,"overflow_count":0,"invalid_count":1}}}`
	var actual, expected any
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Cache-Control") != "no-store" ||
		json.Unmarshal([]byte(want), &expected) != nil || json.Unmarshal(rec.Body.Bytes(), &actual) != nil || !reflect.DeepEqual(actual, expected) {
		t.Fatalf("unexpected summary: %d %s", rec.Code, rec.Body)
	}
}

func TestEmptyAudienceStillChecksTemplates(t *testing.T) {
	empty := func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error) { return nil, nil }
	for _, sms := range []string{"Çağrı", "{{private@example.org}}"} {
		rec := validate(strings.Replace(contentRequest, "{{first_name}}", sms, 1), "application/json", empty)
		var report content.Report
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &report) != nil || report.Valid != (sms == "Çağrı") ||
			report.SMS.Reachable != 0 || report.Email.Reachable != 0 || strings.Contains(rec.Body.String(), "@") {
			t.Fatalf("unexpected empty audience: %d %s", rec.Code, rec.Body)
		}
	}
}

func TestContentByteLimits(t *testing.T) {
	empty := func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error) { return nil, nil }
	const city = `{"city":"İstanbul"}`
	for _, extra := range []int{0, 1} {
		want := 200
		if extra == 1 {
			want = 413
		}
		segmentJSON := "{" + strings.Repeat(" ", (8<<10)-len(city)+extra) + city[1:]
		for _, body := range []string{
			strings.Replace(contentRequest, city, segmentJSON, 1),
			contentRequest + strings.Repeat(" ", (64<<10)-len(contentRequest)+extra),
		} {
			rec := validate(body, "application/json", empty)
			if rec.Code != want {
				t.Errorf("status %d, want %d: %s", rec.Code, want, rec.Body)
			}
		}
	}
}

func TestInvalidContentRequestDoesNotQueryOrEchoInput(t *testing.T) {
	replace := func(old, value string) string { return strings.Replace(contentRequest, old, value, 1) }
	for _, tc := range []struct {
		body, media string
		code        int
	}{
		{contentRequest, "text/plain", 415},
		{contentRequest + "{}", "application/json", 400},
		{replace("İstanbul", "\xff"), "application/json", 400},
		{replace(`"sms"`, `"SMS"`), "application/json", 400},
		{replace(`"sms"`, `"s\u006ds":"private","sms"`), "application/json", 400},
		{replace(`"sms"`, `"private@example.org":1,"sms"`), "application/json", 400},
		{replace(`"city"`, `"private@example.org"`), "application/json", 400},
		{replace(`"city"`, `"city":"private","city"`), "application/json", 400},
		{replace(`"İyi günler"`, "null"), "application/json", 400},
		{replace(`"İyi günler"`, "1"), "application/json", 400},
		{replace(`"email_subject":"İyi günler",`, ""), "application/json", 400},
	} {
		rec := validate(tc.body, tc.media, func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error) {
			t.Fatal("unexpected database call")
			return nil, nil
		})
		if rec.Code != tc.code || strings.Contains(rec.Body.String(), "private") {
			t.Errorf("want %d, got %d %s", tc.code, rec.Code, rec.Body)
		}
	}
}

func TestUnavailableContentAudience(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, load := range []httpapi.LoadRecipients{
			nil,
			func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error) {
				return nil, errors.New("private@example.org")
			},
			func(ctx context.Context, _ segment.Rule, _ time.Time) ([]content.Recipient, error) {
				<-ctx.Done()
				return nil, nil
			},
		} {
			rec := validate(contentRequest, "application/json", load)
			if rec.Code != 503 || strings.TrimSpace(rec.Body.String()) != `{"error":"content validation unavailable"}` {
				t.Fatalf("unexpected failure: %d %s", rec.Code, rec.Body)
			}
		}
	})
}
