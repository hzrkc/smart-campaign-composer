package database

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"smartcampaigncomposer/internal/delivery"
)

const smsPause = "composer:cooldown:sms"

func clearPause(t *testing.T, p delivery.Pacer) {
	t.Helper()
	t.Cleanup(func() {
		if err := p.Redis.Del(context.Background(), smsPause, smsFailures).Err(); err != nil {
			t.Error(err)
		}
	})
}

func TestClaimSkipsBusyChannel(t *testing.T) {
	f, q := deliveryFixture(t)
	ctx := t.Context()
	p := testPacer(t)
	held, err := p.Acquire(ctx, delivery.Lease{Channel: "sms", Token: "other-worker"})
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	w := workerFor(q, providerServer(t, f.pool, "success"))
	w.Acquire = p.Acquire
	// Force one stale availability read. Losing the permit race must
	// release the SMS claim without an attempt or an outage backoff.
	runOne(t, w)
	assertSQL(t, f.db, "SELECT count(*)=4 FROM delivery_jobs WHERE status='pending'")
	assertSQL(t, f.db, "SELECT count(*)=0 FROM delivery_attempts")
	w.Available = p.Available
	runOne(t, w)
	runOne(t, w)
	if found, err := w.Step(ctx); found || err != nil {
		t.Fatalf("claimed blocked SMS: %v %v", found, err)
	}
	assertSQL(t, f.db, `SELECT count(*)=2 AND bool_and(channel='email') FROM mock_provider_attempts`)
	assertSQL(t, f.db, `SELECT count(*)=2 FROM delivery_jobs WHERE status='pending' AND lease_token IS NULL`)
	held.Release()
	runOne(t, w)
	assertSQL(t, f.db, `SELECT count(*)=1 FROM mock_provider_attempts WHERE channel='sms'`)
}

func TestSharedCooldownAfter429(t *testing.T) {
	f, q := deliveryFixture(t)
	p, other := testPacer(t), testPacer(t)
	clearPause(t, p)
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	w := workerFor(q, providerServer(t, f.pool, "rate_seconds"))
	w.Available, w.Acquire = p.Available, p.Acquire
	runOne(t, w)
	assertSQL(t, f.db, `SELECT count(*)=1 FROM delivery_attempts WHERE http_status=429`)

	// A separate worker with a separate Redis connection can still send
	// both emails, even though another SMS is already due.
	next := workerFor(q, providerServer(t, f.pool, "success"))
	next.Available, next.Acquire = other.Available, other.Acquire
	runOne(t, next)
	runOne(t, next)
	if found, err := next.Step(ctx); found || err != nil {
		t.Fatalf("unexpected claim during cooldown: %v %v", found, err)
	}
	assertSQL(t, f.db, `SELECT count(*)=2 FROM mock_provider_attempts WHERE channel='email' AND outcome='accepted'`)
	assertSQL(t, f.db, `SELECT count(*)=1 FROM mock_provider_attempts WHERE channel='sms'`)
	assertSQL(t, f.db, `SELECT count(*)=1 FROM delivery_jobs WHERE status='pending' AND lease_token IS NULL`)
	for {
		found, err := next.Step(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if found {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	assertSQL(t, f.db, `SELECT count(*)=2 AND count(DISTINCT key_hash)=2 AND max(received_at)-min(received_at)>=interval '2 seconds'
		FROM mock_provider_attempts WHERE channel='sms'`)
}

func TestCooldownFencesInFlightPermit(t *testing.T) {
	f, q := deliveryFixture(t)
	p := testPacer(t)
	clearPause(t, p)
	ctx := t.Context()
	prior, err := p.Acquire(ctx, delivery.Lease{Channel: "sms", Token: "prior"})
	if err != nil {
		t.Fatal(err)
	}
	prior.Release()
	w := workerFor(q, providerServer(t, f.pool, "success"))
	w.Available = p.Available
	w.Acquire = func(ctx context.Context, l delivery.Lease) (delivery.Permit, error) {
		permit, err := p.Acquire(ctx, l)
		if err != nil {
			return permit, err
		}
		check := permit.Check
		checks := 0
		permit.Check = func(ctx context.Context) error {
			checks++
			if checks == 2 {
				if err := prior.Cooldown(ctx, time.Now().Add(30*time.Second).UTC().Format(http.TimeFormat)); err != nil {
					return err
				}
			}
			return check(ctx)
		}
		return permit, nil
	}
	runOne(t, w)
	assertSQL(t, f.db, "SELECT count(*)=0 FROM delivery_attempts")
	assertSQL(t, f.db, "SELECT count(*)=4 FROM delivery_jobs WHERE status='pending'")
	assertSQL(t, f.db, "SELECT count(*)=0 FROM mock_provider_attempts")
	if _, err := p.Acquire(ctx, delivery.Lease{Channel: "sms", Token: "racer"}); err == nil {
		t.Fatal("stale claim bypassed cooldown")
	}
	if ttl := p.Redis.PTTL(ctx, smsPause).Val(); ttl < 25*time.Second || ttl > 30*time.Second {
		t.Fatalf("HTTP date cooldown: %s", ttl)
	}
	for _, value := range []string{"9999999999999999999999999", "1", "invalid", "0"} {
		if err := prior.Cooldown(ctx, value); err != nil {
			t.Fatal(err)
		}
	}
	if ttl := p.Redis.PTTL(ctx, smsPause).Val(); ttl < 55*time.Second || ttl > time.Minute {
		t.Fatalf("cooldown shortened or unbounded: %s", ttl)
	}
}

func TestCooldownFailureStillSavesRetry(t *testing.T) {
	f, q := deliveryFixture(t)
	w := workerFor(q, providerServer(t, f.pool, "rate_seconds"))
	pauseFailure := errors.New("redis unavailable")
	w.Acquire = func(ctx context.Context, l delivery.Lease) (delivery.Permit, error) {
		permit, err := immediatePermit(ctx, l)
		permit.Cooldown = func(context.Context, string) error { return pauseFailure }
		return permit, err
	}
	if found, err := w.Step(t.Context()); !found || !errors.Is(err, pauseFailure) {
		t.Fatalf("missing cooldown error: %v", err)
	}
	assertSQL(t, f.db, `SELECT count(*)=1 FROM delivery_jobs j JOIN delivery_attempts a USING(recipient_id)
		WHERE j.status='retry_pending' AND a.http_status=429 AND j.available_at>=a.finished_at+interval '2 seconds'`)
}
