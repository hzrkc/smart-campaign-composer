package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"smartcampaigncomposer/internal/delivery"
)

func TestReportFailureRedactsDetails(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	defer slog.SetDefault(old)
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	for _, err := range []error{delivery.ErrLeaseLost, context.DeadlineExceeded, errors.New("private-connection")} {
		reportFailure(err)
	}
	for _, reason := range []string{"lease_lost", "timeout", "dependency_failure"} {
		if !strings.Contains(logs.String(), reason) || strings.Contains(logs.String(), "private-") {
			t.Fatal("missing or unsafe worker failure log")
		}
	}
}
