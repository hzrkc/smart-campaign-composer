package delivery

import (
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Count authorizations, including attempts interrupted by a crash.
const MaxAttempts = 3

type History struct {
	Count     int
	Accepted  bool
	Uncertain bool
}

// StopBeforeSend also bounds recovery after repeated worker crashes.
func (h History) StopBeforeSend(allowed bool) string {
	switch {
	case !allowed:
		return "skipped_opted_out"
	case h.Accepted:
		return "accepted"
	case h.Count >= MaxAttempts:
		if h.Uncertain {
			return "unknown"
		}
		return "failed"
	}
	return ""
}

// Next decides job state separately from the individual attempt outcome.
// now is the database clock after the response. Waiting happens in the queue.
func (h History) Next(now time.Time, r Result) (string, time.Time) {
	if h.Accepted || r.Outcome == "accepted" {
		return "accepted", time.Time{}
	}
	if r.Outcome == "failed" || h.Count >= MaxAttempts {
		if h.Uncertain || r.Outcome == "unknown" {
			return "unknown", time.Time{}
		}
		return "failed", time.Time{}
	}
	backoff := time.Second << max(0, h.Count-1)
	earliest := now.Add(backoff)
	if floor := retryFloor(now, r.RetryAfter); floor.After(earliest) {
		earliest = floor
	}
	return "retry_pending", earliest.Add(rand.N(250 * time.Millisecond))
}

func retryFloor(now time.Time, value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return now
	}
	if date, err := http.ParseTime(value); err == nil {
		return date
	}
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return now
		}
	}
	seconds, err := strconv.ParseUint(value, 10, 63)
	// Never wrap a very large delay into an immediate retry.
	if err != nil || seconds > uint64((1<<63-1)/time.Second) {
		return time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	}
	return now.Add(time.Duration(seconds) * time.Second)
}
