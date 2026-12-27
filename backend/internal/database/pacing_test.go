package database

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"smartcampaigncomposer/internal/delivery"
)

func testPacer(t *testing.T) delivery.Pacer {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("requires Redis test service")
	}
	c := redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1, ContextTimeoutEnabled: true, DB: 12})
	t.Cleanup(func() { _ = c.Close() })
	return delivery.Pacer{Redis: c}
}

func TestPacingIndependentChannelsAndLostOwner(t *testing.T) {
	p := testPacer(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	acquire := func(channel, token string) delivery.Permit {
		t.Helper()
		permit, err := p.Acquire(ctx, delivery.Lease{Channel: channel, Token: token})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(permit.Release)
		return permit
	}
	old := acquire("sms", "old")
	email := acquire("email", "other")
	if err := email.Check(ctx); err != nil {
		t.Fatal(err)
	}
	blocked, stop := context.WithTimeout(ctx, 30*time.Millisecond)
	defer stop()
	if _, err := p.Acquire(blocked, delivery.Lease{Channel: "sms", Token: "busy"}); err == nil {
		t.Fatal("overlapping permit")
	}
	// Simulate loss of the pacing key in the dedicated test Redis instance.
	if err := p.Redis.Del(ctx, "composer:dispatch:sms").Err(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	next := acquire("sms", "new")
	if time.Since(start) < 10*time.Millisecond {
		t.Fatal("recovery skipped pacing")
	}
	if old.Check(ctx) == nil {
		t.Fatal("stale owner allowed")
	}
	old.Release()
	if err := next.Check(ctx); err != nil {
		t.Fatal("late release deleted new permit")
	}
	if _, err := p.Acquire(ctx, delivery.Lease{Channel: "other", Token: "invalid"}); err == nil {
		t.Fatal("unrecognized channel")
	}
}

func TestPacingLossBeforePOST(t *testing.T) {
	f, q := deliveryFixture(t)
	onlyFirstJob(t, f)
	w := workerFor(q, providerServer(t, f.pool, "temporary"))
	p := testPacer(t)
	var held delivery.Lease
	loseAt := 2
	losePermit := func(ctx context.Context, l delivery.Lease) (delivery.Permit, error) {
		held = l
		permit, err := p.Acquire(ctx, l)
		if err != nil {
			return permit, err
		}
		check := permit.Check
		checks := 0
		permit.Check = func(ctx context.Context) error {
			checks++
			if checks == loseAt {
				if err := p.Redis.Del(ctx, "composer:dispatch:"+l.Channel).Err(); err != nil {
					return err
				}
			}
			return check(ctx)
		}
		return permit, nil
	}
	w.Acquire = losePermit
	for range 3 {
		if found, err := w.Step(t.Context()); !found || err == nil {
			t.Fatal("lost coordination was ignored")
		}
	}
	assertSQL(t, f.db, "SELECT count(*)=4 FROM delivery_jobs WHERE status='pending'")
	assertSQL(t, f.db, "SELECT count(*)=0 FROM mock_provider_attempts")
	assertSQL(t, f.db, "SELECT count(*)=0 FROM delivery_attempts")

	// A real 500 changes the job's history. Lose Redis both before and
	// after authorization without consuming another attempt or hiding the retry.
	w.Available, w.Acquire = p.Available, p.Acquire
	runOne(t, w)
	retryNow(t, f)
	w.Acquire = losePermit
	for check := 1; check <= 2; check++ {
		loseAt = check
		if found, err := w.Step(t.Context()); !found || err == nil {
			t.Fatal("expected coordination loss on retry")
		}
		assertSQL(t, f.db, `SELECT count(*)=1 FROM delivery_jobs j
			JOIN delivery_attempts a USING (recipient_id)
			WHERE j.status='retry_pending' AND j.lease_token IS NULL AND a.http_status=500`)
		assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_attempts")
		assertSQL(t, f.db, "SELECT count(*)=1 FROM mock_provider_attempts")
	}
	w.Available, w.Acquire = p.Available, p.Acquire
	runOne(t, w)
	if err := q.ReturnUnsent(t.Context(), held); !errors.Is(err, delivery.ErrLeaseLost) {
		t.Fatal("stale worker requeued accepted job")
	}
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_attempts WHERE outcome='accepted'")
	assertSQL(t, f.db, "SELECT count(*)=2 AND count(DISTINCT key_hash)=1 FROM mock_provider_attempts")
}

func TestPacingConsentDuringWait(t *testing.T) {
	f, q := deliveryFixture(t)
	w := workerFor(q, providerServer(t, f.pool, "success"))
	p := testPacer(t)
	w.Acquire = func(ctx context.Context, l delivery.Lease) (delivery.Permit, error) {
		f.exec(t, "SELECT recipient_id FROM delivery_jobs WHERE status='processing' FOR UPDATE NOWAIT")
		f.exec(t, "UPDATE users SET sms_opt_in=false,email_opt_in=false")
		return p.Acquire(ctx, l)
	}
	runOne(t, w)
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='skipped_opted_out'")
	assertSQL(t, f.db, "SELECT count(*)=0 FROM mock_provider_attempts")
}

// The measurements come from the provider, across both campaigns and retries.
// Two campaigns x 30 per channel x two requests = 120 arrivals per channel.
func TestPacingAtProvider(t *testing.T) {
	f := setupApproval(t)
	f.exec(t, `UPDATE users SET city='Other';
        INSERT INTO users SELECT i,'Test','Ankara','phone-'||i, i||'@example.test',true,true
        FROM generate_series(10,39) i`)
	for _, k := range []string{key, "a1111111-1111-4111-8111-111111111111"} {
		if res := f.post(f.body(t), k); res.Code != 201 {
			t.Fatalf("approval %d", res.Code)
		}
	}
	server := providerServer(t, f.pool, "temporary")
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	var wg sync.WaitGroup
	for range 6 {
		w := workerFor(DeliveryStore{DB: f.pool}, server)
		p := testPacer(t)
		w.Available, w.Acquire = p.Available, p.Acquire
		wg.Go(func() {
			for ctx.Err() == nil {
				found, err := w.Step(ctx)
				if err != nil {
					if ctx.Err() == nil {
						t.Errorf("worker step: %v", err)
					}
					return
				}
				if !found {
					time.Sleep(25 * time.Millisecond)
				}
			}
		})
	}
	defer wg.Wait()
	defer cancel()
	for {
		var done bool
		err := f.db.QueryRow(ctx, "SELECT count(*)=120 FROM delivery_jobs WHERE status='accepted'").Scan(&done)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	// Results are committed before the final job becomes accepted.
	rows, err := f.db.Query(ctx, `SELECT channel,received_at FROM mock_provider_attempts ORDER BY received_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	byChannel := map[string][]time.Time{}
	for rows.Next() {
		var channel string
		var at time.Time
		if err := rows.Scan(&channel, &at); err != nil {
			t.Fatal(err)
		}
		byChannel[channel] = append(byChannel[channel], at)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, channel := range []string{"sms", "email"} {
		times := byChannel[channel]
		if len(times) != 120 {
			t.Fatalf("%s: %d attempts", channel, len(times))
		}
		for i := 1; i < len(times); i++ {
			if times[i].Sub(times[i-1]) < 10*time.Millisecond {
				t.Fatalf("%s burst at %d: %v", channel, i, times[i].Sub(times[i-1]))
			}
			if i >= 100 && times[i].Sub(times[i-100]) < time.Second {
				t.Fatalf("%s exceeded rolling limit", channel)
			}
		}
	}
	assertSQL(t, f.db, `SELECT count(*)=120 AND count(accepted_at)=120 FROM mock_provider_keys`)
}
