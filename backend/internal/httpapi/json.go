package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
)

func fail(w http.ResponseWriter, code int, message string) {
	// Only fixed server-side failure labels are safe to log. Validation
	// errors can contain arbitrary field names supplied by a caller.
	if code >= 500 {
		reason := "internal_error"
		switch message {
		case "metrics_unavailable", "progress_unavailable", "approval_unavailable", "provider_unavailable",
			"temporary_failure", "audience preview unavailable", "content validation unavailable", "generation unavailable":
			reason = message
		}
		slog.Error("HTTP request failed", "status", code, "reason", reason)
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func readJSON(w http.ResponseWriter, r *http.Request, limitKiB int64) ([]byte, bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "expected application/json")
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limitKiB<<10))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("request exceeds %d KiB", limitKiB))
		} else {
			fail(w, http.StatusBadRequest, "could not read request")
		}
		return nil, false
	}
	return raw, true
}
