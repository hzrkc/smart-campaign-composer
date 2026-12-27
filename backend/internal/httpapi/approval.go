package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"smartcampaigncomposer/internal/approval"
	"smartcampaigncomposer/internal/segment"
	"smartcampaigncomposer/internal/strictjson"
)

var scheduleUTC = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,6})?Z$`)

type ApproveCampaign func(context.Context, approval.Request) (approval.Receipt, error)

func approveCampaign(approve ApproveCampaign) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Allow space for the revision in addition to the validation payload.
		raw, ok := readJSON(w, r, 65)
		if !ok {
			return
		}
		var request approval.Request
		var rule json.RawMessage
		var schedule string
		fields := map[string]any{
			"scheduled_at": &schedule, "segment": &rule, "audience_revision": &request.Revision,
			"sms": &request.SMS, "email_subject": &request.Subject, "email_body": &request.Body,
		}
		if len(r.Header.Values("Idempotency-Key")) != 1 || strictjson.DecodeFields(raw, fields) != nil {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if _, omitted := fields["scheduled_at"]; !omitted {
			at, err := time.Parse(time.RFC3339, schedule)
			if err != nil || !scheduleUTC.MatchString(schedule) {
				fail(w, http.StatusBadRequest, "invalid_request")
				return
			}
			request.ScheduledAt = &at
		}
		delete(fields, "scheduled_at")
		if len(fields) != 0 {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if len(rule) > 8<<10 {
			fail(w, http.StatusRequestEntityTooLarge, "segment exceeds 8 KiB")
			return
		}
		parsed, err := segment.Parse(rule)
		if err != nil {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		request.Key = r.Header.Get("Idempotency-Key")
		request.Rule = parsed
		if approve == nil {
			fail(w, http.StatusServiceUnavailable, "approval_unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		receipt, err := approve(ctx, request)
		switch {
		case errors.Is(err, approval.ErrRequest):
			fail(w, http.StatusBadRequest, approval.ErrRequest.Error())
		case errors.Is(err, approval.ErrSchedule):
			fail(w, http.StatusUnprocessableEntity, approval.ErrSchedule.Error())
		case errors.Is(err, approval.ErrContent):
			fail(w, http.StatusUnprocessableEntity, approval.ErrContent.Error())
		case errors.Is(err, approval.ErrEmpty):
			fail(w, http.StatusUnprocessableEntity, approval.ErrEmpty.Error())
		case errors.Is(err, approval.ErrChanged):
			fail(w, http.StatusConflict, approval.ErrChanged.Error())
		case errors.Is(err, approval.ErrConflict):
			fail(w, http.StatusConflict, approval.ErrConflict.Error())
		case err != nil:
			fail(w, http.StatusServiceUnavailable, "approval_unavailable")
		default:
			if !receipt.Replay {
				w.WriteHeader(http.StatusCreated)
			}
			_ = json.NewEncoder(w).Encode(receipt)
		}
	}
}
