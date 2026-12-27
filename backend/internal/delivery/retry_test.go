package delivery

import (
	"net/http"
	"testing"
	"time"
)

func TestRetrySchedule(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		count  int
		header string
		floor  time.Duration
	}{
		{1, "", time.Second}, {2, "", 2 * time.Second}, {1, "0", time.Second}, {2, " 9 ", 9 * time.Second},
		{1, "-1", time.Second}, {1, "1.5", time.Second}, {1, "+7", time.Second},
		{1, now.Add(-time.Hour).Format(http.TimeFormat), time.Second},
		{1, now.Add(time.Hour).Format(http.TimeFormat), time.Hour},
	} {
		state, due := (History{Count: tc.count}).Next(now, Result{Outcome: "retry_pending", RetryAfter: tc.header})
		delta := due.Sub(now) - tc.floor
		if state != "retry_pending" || delta < 0 || delta >= 250*time.Millisecond {
			t.Errorf("%q: %s %s", tc.header, state, due)
		}
	}
	if retryFloor(now, "18446744073709551616").Year() != 9999 {
		t.Error("delay overflow")
	}
}

func TestRetryExhaustion(t *testing.T) {
	for _, tc := range []struct {
		h             History
		outcome, want string
	}{
		{History{Count: 3}, "retry_pending", "failed"},
		{History{Count: 3, Uncertain: true}, "retry_pending", "unknown"},
		{History{Count: 3}, "unknown", "unknown"},
		{History{Count: 1}, "failed", "failed"},
		{History{Count: 2, Uncertain: true}, "failed", "unknown"},
		{History{Count: 3, Uncertain: true}, "accepted", "accepted"},
	} {
		state, due := tc.h.Next(time.Now(), Result{Outcome: tc.outcome})
		if state != tc.want || !due.IsZero() {
			t.Errorf("%+v: %s %s", tc, state, due)
		}
	}
}
