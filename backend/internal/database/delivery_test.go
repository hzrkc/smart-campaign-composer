package database

import (
	"context"
	"errors"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"smartcampaigncomposer/internal/delivery"
)

func deliveryFixture(t *testing.T) (approvalFixture, DeliveryStore) {
	t.Helper()
	f := setupApproval(t)
	if w := f.post(f.body(t), key); w.Code != 201 {
		t.Fatalf("approval returned %d", w.Code)
	}
	return f, DeliveryStore{DB: f.pool}
}

var bothChannels = delivery.Channels{SMS: true, Email: true}

func alwaysAvailable(context.Context) (delivery.Channels, error) { return bothChannels, nil }

// Queue tests isolate pacing. The multi-worker integration suite uses real Redis.
func immediatePermit(context.Context, delivery.Lease) (delivery.Permit, error) {
	return delivery.Permit{
		Reset:    func(context.Context) error { return nil },
		Cooldown: func(context.Context, string) error { return nil },
		Check:    func(context.Context) error { return nil },
		Release:  func() {},
	}, nil
}

func workerFor(queue DeliveryStore, s *httptest.Server) delivery.Worker {
	return delivery.Worker{
		Queue: queue, Acquire: immediatePermit, Available: alwaysAvailable,
		Send: delivery.NewSender(s.URL + "/messages"),
	}
}

func claim(t *testing.T, q DeliveryStore) delivery.Lease {
	t.Helper()
	l, found, err := q.Claim(t.Context(), bothChannels)
	if err != nil || !found || l.RecipientID == 0 || l.Token == "" {
		t.Fatalf("claim failed: %v", err)
	}
	return l
}

func onlyFirstJob(t *testing.T, f approvalFixture) {
	t.Helper()
	f.exec(t, `UPDATE delivery_jobs SET available_at=now()+interval '1 day'
        WHERE recipient_id<>(SELECT min(recipient_id) FROM delivery_jobs)`)
}

func expire(t *testing.T, f approvalFixture) {
	t.Helper()
	f.exec(t, `UPDATE delivery_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE status='processing'`)
}

func TestDeliveryConcurrentWorkers(t *testing.T) {
	f, q := deliveryFixture(t)
	server := providerServer(t, f.pool, "success")
	const clients = 8
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range clients {
		w := workerFor(q, server)
		wg.Go(func() {
			<-start
			for {
				found, err := w.Step(t.Context())
				if err != nil {
					t.Errorf("worker error: %v", err)
					return
				}
				if !found {
					return
				}
			}
		})
	}
	close(start)
	wg.Wait()
	assertSQL(t, f.db, "SELECT count(*)=4 AND count(DISTINCT provider_key)=4 FROM delivery_jobs WHERE status='accepted' AND lease_token IS NULL")
	assertSQL(t, f.db, "SELECT count(*)=4 AND count(DISTINCT recipient_id)=4 FROM delivery_attempts WHERE http_status=202 AND outcome='accepted'")
	assertSQL(t, f.db, "SELECT count(*)=4 FROM mock_provider_attempts")
	assertSQL(t, f.db, `SELECT count(*)=4 FROM delivery_attempts a JOIN mock_provider_keys k ON k.message_id=a.provider_message_id
        JOIN delivery_jobs j ON j.recipient_id=a.recipient_id WHERE k.key_hash=sha256(convert_to(j.provider_key::text,'UTF8'))`)
}

func TestDeliveryClaimSkipsLockedHead(t *testing.T) {
	f, q := deliveryFixture(t)
	tx, err := f.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(t.Context())
	var locked int64
	if err := tx.QueryRow(t.Context(), `SELECT recipient_id FROM delivery_jobs
        ORDER BY available_at, recipient_id LIMIT 1 FOR UPDATE`).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	next, ok, err := q.Claim(ctx, bothChannels)
	if err != nil || !ok || next.RecipientID == locked {
		t.Fatalf("failed to skip the locked row: %v", err)
	}
}

func TestDeliveryCancellationSavesEvidence(t *testing.T) {
	f, q := deliveryFixture(t)
	w := workerFor(q, providerServer(t, f.pool, "success"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	send := w.Send
	w.Send = func(ctx context.Context, p delivery.Payload) delivery.Result {
		result := send(ctx, p)
		cancel()
		return result
	}
	w.Run(ctx, nil)
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='accepted'")
	assertSQL(t, f.db, "SELECT count(*)=3 FROM delivery_jobs WHERE status='pending'")
	assertSQL(t, f.db, "SELECT count(*)=1 FROM mock_provider_attempts")
}

func TestDeliveryConsentAfterClaim(t *testing.T) {
	f, q := deliveryFixture(t)
	// The first recipient has both channels. Revoke just SMS after claiming it.
	l := claim(t, q)
	f.exec(t, `UPDATE users SET sms_opt_in=false,first_name='Edited',email='new@example.test' WHERE id=1`)
	p, allowed, err := q.Authorize(t.Context(), l)
	if err != nil || allowed || p.Key != "" {
		t.Fatalf("opt-out leaked a payload: %v", err)
	}
	w := workerFor(q, providerServer(t, f.pool, "success"))
	// Inspect the frozen email at the last boundary before HTTP. Updating the
	// same job from another session also proves no claim lock is still held.
	send := w.Send
	checked := false
	w.Send = func(ctx context.Context, p delivery.Payload) delivery.Result {
		if p.Message.Destination == "one@example.test" {
			checked = true
			if p.Message.Subject == nil || *p.Message.Subject != "İyi günler Çağrı" || p.Message.Body != "Selam\nÇağrı" {
				t.Fatal("changed snapshot")
			}
			f.exec(t, `SELECT recipient_id FROM delivery_jobs WHERE status='processing' FOR UPDATE NOWAIT`)
		}
		return send(ctx, p)
	}
	for range 3 {
		if found, err := w.Step(t.Context()); !found || err != nil {
			t.Fatalf("worker: %v", err)
		}
	}
	if !checked {
		t.Error("failed to send the frozen email")
	}
	assertSQL(t, f.db, `SELECT count(*)=1 FROM delivery_jobs j JOIN campaign_recipients r ON j.recipient_id=r.id
        WHERE r.channel='sms' AND r.user_id=1 AND j.status='skipped_opted_out'`)
	assertSQL(t, f.db, "SELECT count(*)=3 FROM delivery_attempts")
	assertSQL(t, f.db, "SELECT count(*)=3 AND count(*) FILTER(WHERE channel='sms')=1 FROM mock_provider_attempts")
}

func TestDeliveryLeaseRecovery(t *testing.T) {
	f, q := deliveryFixture(t)
	onlyFirstJob(t, f)
	old := claim(t, q)
	if _, found, err := q.Claim(t.Context(), bothChannels); err != nil || found {
		t.Fatal("stole active or future job")
	}
	expire(t, f)
	if _, ok, err := q.Authorize(t.Context(), old); ok || !errors.Is(err, delivery.ErrLeaseLost) {
		t.Fatal("expired authorization")
	}
	l := claim(t, q)
	if l.Token == old.Token || l.RecipientID != old.RecipientID {
		t.Fatal("incorrect recovery token")
	}
	p, allowed, err := q.Authorize(t.Context(), l)
	if err != nil || !allowed {
		t.Fatal("missing permission")
	}
	w := workerFor(q, providerServer(t, f.pool, "success"))
	accepted := w.Send(t.Context(), p)
	if accepted.Outcome != "accepted" {
		t.Fatal("missing first acceptance")
	}
	// Simulate death after the provider commits but before the worker records it.
	expire(t, f)
	if found, err := w.Step(t.Context()); !found || err != nil {
		t.Fatalf("recovery: %v", err)
	}
	assertSQL(t, f.db, "SELECT count(*)=2 AND count(*) FILTER (WHERE outcome='replay')=1 FROM mock_provider_attempts")
	assertSQL(t, f.db, "SELECT count(*)=1 FROM mock_provider_keys WHERE accepted_at IS NOT NULL")
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_attempts WHERE http_status=200 AND outcome='accepted'")
	if err := q.Finish(t.Context(), l, delivery.Result{Outcome: "failed", Status: 422}); !errors.Is(err, delivery.ErrLeaseLost) {
		t.Fatal("stale update won")
	}
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='accepted'")
}

func TestDeliveryLateReceiptAfterOptOut(t *testing.T) {
	f, q := deliveryFixture(t)
	onlyFirstJob(t, f)
	w := workerFor(q, providerServer(t, f.pool, "success"))
	old := claim(t, q)
	p, ok, err := q.Authorize(t.Context(), old)
	if !ok || err != nil {
		t.Fatal("authorization failed")
	}
	result := w.Send(t.Context(), p)
	expire(t, f)
	f.exec(t, `UPDATE users SET sms_opt_in=false,email_opt_in=false`)
	if found, err := w.Step(t.Context()); !found || err != nil {
		t.Fatalf("opt-out: %v", err)
	}
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_attempts WHERE outcome='unknown'")
	if err := q.Finish(t.Context(), old, result); !errors.Is(err, delivery.ErrLeaseLost) {
		t.Fatal("late worker took ownership")
	}
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='skipped_opted_out'")
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_attempts WHERE outcome='accepted' AND provider_message_id IS NOT NULL")
	assertSQL(t, f.db, "SELECT count(*)=1 FROM mock_provider_attempts")
}

func TestDeliveryFailureStates(t *testing.T) {
	for _, tc := range []struct{ scenario, want string }{
		{"disconnect", "unknown"}, {"permanent", "failed"}, {"temporary", "retry_pending"}, {"rate_date", "retry_pending"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			f, q := deliveryFixture(t)
			onlyFirstJob(t, f)
			w := workerFor(q, providerServer(t, f.pool, tc.scenario))
			if found, err := w.Step(t.Context()); !found || err != nil {
				t.Fatalf("step: %v", err)
			}
			if found, err := w.Step(t.Context()); found || err != nil {
				t.Fatal("retry claimed before its deadline")
			}
			var status, outcome string
			var code *int
			var message *string
			err := f.db.QueryRow(t.Context(), `SELECT j.status,a.outcome,a.http_status,a.provider_message_id::text
                FROM delivery_attempts a JOIN delivery_jobs j USING (recipient_id)`).Scan(&status, &outcome, &code, &message)
			expectedStatus := tc.want
			if tc.want == "unknown" {
				expectedStatus = "retry_pending"
			}
			if err != nil || status != expectedStatus || outcome != tc.want || message != nil || (code == nil) != (tc.scenario == "disconnect") {
				t.Fatalf("unexpected state: %v %s %s", err, status, outcome)
			}
			assertSQL(t, f.db, "SELECT count(*)=1 FROM mock_provider_attempts")
		})
	}
}

func TestDeliveryUnavailable(t *testing.T) {
	f, q := deliveryFixture(t)
	w := workerFor(q, providerServer(t, f.pool, "success"))
	w.Available = func(context.Context) (delivery.Channels, error) {
		return delivery.Channels{}, errors.New("redis unavailable")
	}
	if found, err := w.Step(t.Context()); found || err == nil {
		t.Fatal("claimed while unavailable")
	}
	assertSQL(t, f.db, "SELECT count(*)=4 FROM delivery_jobs WHERE status='pending'")
	if _, found, err := (DeliveryStore{}).Claim(t.Context(), bothChannels); found || err == nil {
		t.Fatal("nil DB returned empty queue")
	}
	l := claim(t, q)
	f.exec(t, "ALTER TABLE users RENAME COLUMN sms_opt_in TO unavailable")
	if _, allowed, err := q.Authorize(t.Context(), l); allowed || err == nil {
		t.Fatal("consent error treated as a decision")
	}
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='processing'")
	assertSQL(t, f.db, "SELECT count(*)=0 FROM delivery_attempts")
	assertSQL(t, f.db, "SELECT count(*)=0 FROM mock_provider_attempts")
}
