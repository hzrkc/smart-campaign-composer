// Package delivery executes one durable job at a time per worker process.
package delivery

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"smartcampaigncomposer/internal/mockprovider"
)

var ErrLeaseLost = errors.New("delivery lease lost")

type Lease struct {
	RecipientID int64
	Token       string
	Channel     string
}

type Payload struct {
	Key       string
	Message   mockprovider.Message
	onArrival func()
}

type Result struct {
	Outcome    string
	Status     int
	MessageID  string
	RetryAfter string
}

type Queue interface {
	Claim(context.Context, Channels) (Lease, bool, error)
	Authorize(context.Context, Lease) (Payload, bool, error)
	ReturnUnsent(context.Context, Lease) error
	Finish(context.Context, Lease, Result) error
}

type Worker struct {
	Queue     Queue
	Observe   func(string, Result)
	Available func(context.Context) (Channels, error)
	Acquire   func(context.Context, Lease) (Permit, error)
	Send      func(context.Context, Payload) Result
}

// Step reports whether a job was claimed. A failure before finalization leaves
// the lease recoverable. Never hold a database transaction across Send.
func (w Worker) Step(ctx context.Context) (bool, error) {
	if w.Queue == nil || w.Available == nil || w.Acquire == nil || w.Send == nil {
		return false, errors.New("missing worker dependency")
	}
	// Keep the entire claim-to-send budget well inside the 15-second lease.
	work, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	channels, err := w.Available(work)
	if err != nil || (!channels.SMS && !channels.Email) {
		return false, err
	}
	lease, found, err := w.Queue.Claim(work, channels)
	if err != nil || !found {
		return false, err
	}
	// Wait outside the database. Check consent only after the channel opens.
	permit, err := w.Acquire(work, lease)
	if err != nil {
		return true, w.unsent(ctx, lease, err)
	}
	if permit.Release == nil || permit.Check == nil || permit.Cooldown == nil || permit.Reset == nil {
		return true, w.unsent(ctx, lease, errors.New("invalid channel permit"))
	}
	defer permit.Release()
	if err := permit.Check(work); err != nil {
		return true, w.unsent(ctx, lease, err)
	}
	payload, allowed, err := w.Queue.Authorize(work, lease)
	if err != nil || !allowed {
		return true, err
	}
	if err := work.Err(); err != nil {
		return true, w.unsent(ctx, lease, err)
	}
	// A Redis restart during authorization invalidates outstanding permits.
	if err := permit.Check(work); err != nil {
		return true, w.unsent(ctx, lease, err)
	}
	if err := work.Err(); err != nil {
		return true, w.unsent(ctx, lease, err)
	}
	payload.onArrival = permit.Release
	result := w.Send(work, payload)
	var pauseErr error
	if result.Outcome == "unsent" || serviceSignal(result.Status) || result.Outcome == "accepted" {
		// Preserve the PostgreSQL outcome even when Redis fails after Send.
		update, stop := context.WithTimeout(context.WithoutCancel(ctx), 500*time.Millisecond)
		if result.Outcome == "accepted" {
			pauseErr = permit.Reset(update)
		} else {
			pauseErr = permit.Cooldown(update, result.RetryAfter)
		}
		stop()
	}
	permit.Release()
	if result.Outcome == "unsent" {
		slog.Warn("Delivery deferred", "reason", "provider_unreachable", "channel", lease.Channel)
		return true, w.unsent(ctx, lease, pauseErr)
	}
	// Persist evidence even when SIGTERM cancelled an in-flight request.
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer stop()
	err = w.Queue.Finish(finish, lease, result)
	if err == nil && w.Observe != nil {
		w.Observe(lease.Channel, result)
	}
	return true, errors.Join(err, pauseErr)
}

// Only safe when no request was sent, including a failed connection attempt.
func (w Worker) unsent(ctx context.Context, lease Lease, cause error) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if errors.Is(cause, errChannelBusy) {
		// Normal contention. Poll again immediately for the other channel.
		return w.Queue.ReturnUnsent(cleanup, lease)
	}
	return errors.Join(cause, w.Queue.ReturnUnsent(cleanup, lease))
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
