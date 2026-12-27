// Package delivery executes one durable job at a time per worker process.
package delivery

import (
	"context"
	"errors"
	"time"

	"smartcampaigncomposer/internal/mockprovider"
)

var ErrLeaseLost = errors.New("delivery lease lost")

type Lease struct {
	RecipientID int64
	Token       string
}

type Payload struct {
	Key     string
	Message mockprovider.Message
}

type Result struct {
	Outcome    string
	Status     int
	MessageID  string
	RetryAfter string
}

type Queue interface {
	Claim(context.Context) (Lease, bool, error)
	Authorize(context.Context, Lease) (Payload, bool, error)
	Finish(context.Context, Lease, Result) error
}

type Worker struct {
	Queue Queue
	Ready func(context.Context) error
	Send  func(context.Context, Payload) Result
}

// Step reports whether a job was claimed. A failure before finalization leaves
// the lease recoverable. Never hold a database transaction across Send.
func (w Worker) Step(ctx context.Context) (bool, error) {
	if w.Queue == nil || w.Ready == nil || w.Send == nil {
		return false, errors.New("missing worker dependency")
	}
	// Keep the entire claim-to-send budget well inside the 15-second lease.
	work, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := w.Ready(work); err != nil {
		return false, err
	}
	lease, found, err := w.Queue.Claim(work)
	if err != nil || !found {
		return false, err
	}
	payload, allowed, err := w.Queue.Authorize(work, lease)
	if err != nil || !allowed {
		return true, err
	}
	if err := work.Err(); err != nil {
		return true, err
	}
	result := w.Send(work, payload)
	// Persist evidence even when SIGTERM cancelled an in-flight request.
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer stop()
	return true, w.Queue.Finish(finish, lease, result)
}

func (w Worker) Run(ctx context.Context, report func(error)) {
	for ctx.Err() == nil {
		found, err := w.Step(ctx)
		if err == nil && found {
			continue
		}
		interval := 250 * time.Millisecond
		if err != nil {
			if report != nil && ctx.Err() == nil {
				report(err)
			}
			interval = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}
