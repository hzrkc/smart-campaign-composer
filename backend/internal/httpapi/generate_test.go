package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
	"smartcampaigncomposer/internal/segment"
)

func generate(body string, service *generation.Service) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/drafts/generate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	rec := httptest.NewRecorder()
	httpapi.NewRouter(health.Checker{}, nil, nil, service, nil).ServeHTTP(rec, req)
	return rec
}

func TestDraftRequestBoundaries(t *testing.T) {
	const body = `{"brief":"Merhaba"}`
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{}`, 400}, {`{"brief":"  "}`, 400}, {`{"brief":null}`, 400},
		{`{"brief":"one","brief":"two"}`, 400}, {`{"brief":"hello","provider":"claude"}`, 400},
		{`{"brief":"` + strings.Repeat("x", 8193) + `"}`, 400},
		{body + strings.Repeat(" ", (16<<10)-len(body)), 503},
		{body + strings.Repeat(" ", (16<<10)-len(body)+1), 413},
	} {
		rec := generate(tc.body, nil)
		if rec.Code != tc.code || !json.Valid(rec.Body.Bytes()) {
			t.Errorf("status %d, want %d", rec.Code, tc.code)
		}
	}
}

func TestDraftEventContract(t *testing.T) {
	provider, _ := generation.NewProvider("mock", "", "")
	s := &generation.Service{
		Provider: provider,
		Cities:   func(context.Context) ([]string, error) { return []string{"İstanbul"}, nil },
		Recipients: func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error) {
			return []content.Recipient{{FirstName: "Private", SMS: true}}, nil
		},
	}
	const body = `{"brief":"Istanbul için hatırlatma gönder."}`
	for _, tc := range []struct{ body, event, contains string }{
		{body, "complete", `"segment":{"city":"İstanbul"}`},
		{strings.Replace(body, "Istanbul", "Berlin", 1), "needs_clarification", "unsupported_or_ambiguous_city"},
		{`{"brief":"age=20"}`, "needs_clarification", "unsupported_or_ambiguous_brief"},
	} {
		rec := generate(tc.body, s)
		stream := rec.Body.String()
		if rec.Code != 200 || !rec.Flushed || rec.Header().Get("Content-Type") != "text/event-stream" ||
			rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(stream, "Private") {
			t.Fatalf("invalid response %d %s", rec.Code, stream)
		}
		frames := strings.Split(strings.TrimSuffix(stream, "\n\n"), "\n\n")
		if len(frames) < 3 || frames[0] != "event: start\ndata: {\"provider\":\"mock\"}" {
			t.Fatal(stream)
		}
		for i, frame := range frames[1:] {
			want := "delta"
			if i == len(frames)-2 {
				want = tc.event
			}
			event, payload, ok := strings.Cut(frame, "\ndata: ")
			if !ok || event != "event: "+want || !json.Valid([]byte(payload)) || (want != "delta" && !strings.Contains(payload, tc.contains)) {
				t.Fatalf("unexpected frame %s", frame)
			}
		}
	}
	s.Recipients = func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error) {
		return nil, errors.New("Private")
	}
	stream := generate(body, s).Body.String()
	if strings.Contains(stream, "Private") || strings.Contains(stream, "event: complete") ||
		!strings.HasSuffix(stream, "event: error\ndata: {\"code\":\"audience_unavailable\"}\n\n") {
		t.Fatal(stream)
	}
}

func TestFailureLogsExcludeRequestAndDependencyDetails(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	defer slog.SetDefault(old)
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	const body = `{"brief":"private-brief"}`
	generate(body, nil)
	p, _ := generation.NewProvider("mock", "", "")
	generate(body, &generation.Service{
		Provider:   p,
		Cities:     func(context.Context) ([]string, error) { return nil, errors.New("private-connection") },
		Recipients: func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error) { return nil, nil },
	})
	if !strings.Contains(logs.String(), "status=503") || !strings.Contains(logs.String(), "audience_unavailable") || strings.Contains(logs.String(), "private-") {
		t.Fatal("missing or unsafe failure logs")
	}
	if generation.Code(generation.Failure("private-upstream")) != generation.ProviderError {
		t.Fatal("unrecognized failure leaked")
	}
}
