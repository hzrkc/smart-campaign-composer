// Package generation turns a provisional provider stream into a validated draft.
package generation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/segment"
	"smartcampaigncomposer/internal/strictjson"
)

type Draft struct {
	Segment segment.Rule `json:"segment"`
	content.Templates
}

type Provider interface {
	Name() string
	Stream(ctx context.Context, brief string, cities []string, emit func(string) error) error
}

type Service struct {
	Provider   Provider
	Cities     func(context.Context) ([]string, error)
	Recipients func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error)
}

// Only fixed codes may cross the HTTP boundary.
type Failure string

func (f Failure) Error() string { return string(f) }

const (
	InvalidBrief   Failure = "invalid_brief"
	Clarify        Failure = "unsupported_or_ambiguous_brief"
	UnknownCity    Failure = "unsupported_or_ambiguous_city"
	InvalidOutput  Failure = "invalid_output"
	InvalidContent Failure = "invalid_content"
	Unavailable    Failure = "audience_unavailable"
	ProviderError  Failure = "provider_error"
	Unauthorized   Failure = "provider_auth_failed"
	RateLimited    Failure = "provider_rate_limited"
	Interrupted    Failure = "stream_interrupted"
	TimedOut       Failure = "generation_timeout"
)

func Code(err error) Failure {
	if errors.Is(err, context.DeadlineExceeded) {
		return TimedOut
	}
	var failure Failure
	if errors.As(err, &failure) {
		switch failure {
		case InvalidBrief, Clarify, UnknownCity, InvalidOutput, InvalidContent, Unavailable, ProviderError, Unauthorized, RateLimited, Interrupted, TimedOut:
			return failure
		}
	}
	return ProviderError
}

func ValidBrief(brief string) bool {
	return len(brief) <= 8<<10 && utf8.ValidString(brief) && strings.TrimSpace(brief) != ""
}

func (s Service) Generate(ctx context.Context, brief string, onDelta func(string) error) (Draft, error) {
	if err := ctx.Err(); err != nil {
		return Draft{}, err
	}
	if !ValidBrief(brief) {
		return Draft{}, InvalidBrief
	}
	if s.Provider == nil || onDelta == nil {
		return Draft{}, ProviderError
	}
	if s.Cities == nil || s.Recipients == nil {
		return Draft{}, Unavailable
	}
	dbCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	cities, err := s.Cities(dbCtx)
	expired := dbCtx.Err()
	cancel()
	if err != nil || expired != nil || len(cities) == 0 {
		return Draft{}, Unavailable
	}

	var raw strings.Builder
	err = s.Provider.Stream(ctx, brief, cities, func(delta string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(delta) > (64<<10)-raw.Len() {
			return InvalidOutput
		}
		raw.WriteString(delta)
		return onDelta(delta)
	})
	if ctx.Err() != nil {
		return Draft{}, ctx.Err()
	}
	if err != nil {
		return Draft{}, Code(err)
	}
	draft, err := parseDraft([]byte(raw.String()), cities)
	if err != nil {
		return Draft{}, err
	}
	if !content.Validate(draft.Templates, nil).Valid {
		return Draft{}, InvalidContent
	}
	dbCtx, cancel = context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := s.Recipients(dbCtx, draft.Segment, segment.NormalizeAsOf(time.Now()))
	if err != nil || dbCtx.Err() != nil {
		return Draft{}, Unavailable
	}
	if !content.Validate(draft.Templates, rows).Valid {
		return Draft{}, InvalidContent
	}
	if err := ctx.Err(); err != nil {
		return Draft{}, err
	}
	draft.Templates = draft.Templates.Normalized()
	return draft, nil
}

func parseDraft(raw []byte, cities []string) (Draft, error) {
	var draft Draft
	var status string
	var rule json.RawMessage
	fields := map[string]any{
		"status": &status, "segment": &rule, "sms": &draft.SMS,
		"email_subject": &draft.Subject, "email_body": &draft.Body,
	}
	if strictjson.DecodeFields(raw, fields) != nil {
		return Draft{}, InvalidOutput
	}
	if status == "needs_clarification" && len(fields) == 4 {
		return Draft{}, Clarify
	}
	if status != "draft" || len(fields) != 0 || len(rule) > 8<<10 {
		return Draft{}, InvalidOutput
	}
	parsed, err := segment.ParseWithCity(rule, func(value string) (string, error) {
		return resolveCity(value, cities)
	})
	if errors.Is(err, UnknownCity) {
		return Draft{}, UnknownCity
	}
	if err != nil {
		return Draft{}, InvalidOutput
	}
	draft.Segment = parsed
	return draft, nil
}
