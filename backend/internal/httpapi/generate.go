package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/strictjson"
)

func generateDraft(service *generation.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := readJSON(w, r, 16)
		if !ok {
			return
		}
		var brief string
		if strictjson.DecodeFields(raw, map[string]any{"brief": &brief}) != nil || !generation.ValidBrief(brief) {
			fail(w, http.StatusBadRequest, "expected a nonblank brief up to 8 KiB")
			return
		}
		if service == nil || service.Provider == nil {
			fail(w, http.StatusServiceUnavailable, "generation unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Accel-Buffering", "no")
		controller := http.NewResponseController(w)
		send := func(event string, data any) error {
			payload, err := json.Marshal(data)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
				return err
			}
			return controller.Flush()
		}
		if send("start", map[string]string{"provider": service.Provider.Name()}) != nil {
			return
		}
		draft, err := service.Generate(ctx, brief, func(text string) error {
			return send("delta", map[string]string{"text": text})
		})
		if r.Context().Err() != nil {
			return
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			code := generation.Code(err)
			event := "error"
			if code == generation.Clarify || code == generation.UnknownCity {
				event = "needs_clarification"
			} else {
				slog.Error("Draft generation failed", "reason", code)
			}
			_ = send(event, map[string]generation.Failure{"code": code})
			return
		}
		_ = send("complete", draft)
	}
}
