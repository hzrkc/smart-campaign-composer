package delivery

import (
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	MaxAttempts   = 3
	serviceWindow = time.Hour
)

// ServiceStatuses is shared by the HTTP adapter, worker and SQL history query.
func ServiceStatuses() []int {
	return []int{http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout}
}

func serviceSignal(status int) bool {
	return slices.Contains(ServiceStatuses(), status)
}

type History struct {
	Count             int // All authorizations drive the per-job backoff.
	ServiceRejections int
	FirstAttempt      time.Time
	Accepted          bool
	Uncertain         bool
}

// A crash has no status and spends a normal attempt. Check the service
// window only on a new rejection, so even a long Retry-After gets a probe.
func (h History) exhausted() bool { return h.Count-h.ServiceRejections >= MaxAttempts }

// StopBeforeSend also bounds recovery after repeated worker crashes.
func (h History) StopBeforeSend(allowed bool) string {
	switch {
	case !allowed:
		return "skipped_opted_out"
	case h.Accepted:
		return "accepted"
	case h.exhausted():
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
	expired := serviceSignal(r.Status) && !now.Before(h.FirstAttempt.Add(serviceWindow))
	if r.Outcome == "failed" || h.exhausted() || expired {
		if h.Uncertain || r.Outcome == "unknown" {
			return "unknown", time.Time{}
		}
		return "failed", time.Time{}
	}
	// Saturate before shifting. A long outage can generate many probes.
	backoff := min(time.Second<<min(6, max(0, h.Count-1)), maxCooldown)
	jitter := rand.N(250 * time.Millisecond)
	if floor := retryFloor(now, r.RetryAfter); floor.After(now.Add(backoff)) {
		return "retry_pending", floor.Add(jitter)
	}
	return "retry_pending", now.Add(min(backoff+jitter, maxCooldown))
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
