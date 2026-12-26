package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/segment"
	"smartcampaigncomposer/internal/strictjson"
)

type LoadRecipients func(context.Context, segment.Rule, time.Time) ([]content.Recipient, error)

func validateContent(load LoadRecipients) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := readJSON(w, r, 64)
		if !ok {
			return
		}
		var ruleJSON json.RawMessage
		var templates content.Templates
		fields := map[string]any{
			"segment": &ruleJSON, "sms": &templates.SMS,
			"email_subject": &templates.Subject, "email_body": &templates.Body,
		}
		if err := strictjson.DecodeFields(raw, fields); err != nil || len(fields) != 0 {
			fail(w, http.StatusBadRequest, "expected segment, sms, email_subject and email_body")
			return
		}
		if len(ruleJSON) > 8<<10 {
			fail(w, http.StatusRequestEntityTooLarge, "segment exceeds 8 KiB")
			return
		}
		rule, err := segment.Parse(ruleJSON)
		if err != nil {
			fail(w, http.StatusBadRequest, "invalid segment")
			return
		}
		if load == nil {
			fail(w, http.StatusServiceUnavailable, "content validation unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		recipients, err := load(ctx, rule, segment.NormalizeAsOf(time.Now()))
		if err != nil || ctx.Err() != nil {
			fail(w, http.StatusServiceUnavailable, "content validation unavailable")
			return
		}
		_ = json.NewEncoder(w).Encode(content.Validate(templates, recipients))
	}
}
