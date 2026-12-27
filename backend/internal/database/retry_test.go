package database

import (
	"context"
	"net/http"
	"testing"
	"time"

	"smartcampaigncomposer/internal/delivery"
)

func retryNow(t *testing.T, f approvalFixture) {
	t.Helper()
	f.exec(t, "UPDATE delivery_jobs SET available_at=clock_timestamp() WHERE status='retry_pending'")
}

func runOne(t *testing.T, w delivery.Worker) {
	t.Helper()
	if found, err := w.Step(t.Context()); !found || err != nil {
		t.Fatalf("expected a job, got %v %v", found, err)
	}
}

func TestRetryAfterAtProvider(t *testing.T) {
	for _, mode := range []string{"rate_seconds", "rate_date"} {
		t.Run(mode, func(t *testing.T) {
			f, q := deliveryFixture(t)
			onlyFirstJob(t, f)
			server := providerServer(t, f.pool, mode)
			w := workerFor(q, server)
			send := w.Send
			var header string
			w.Send = func(ctx context.Context, p delivery.Payload) delivery.Result {
				result := send(ctx, p)
				header = result.RetryAfter
				return result
			}
			runOne(t, w)
			var due, finished time.Time
			err := f.db.QueryRow(t.Context(), `SELECT j.available_at,a.finished_at FROM delivery_jobs j
              JOIN delivery_attempts a USING(recipient_id) WHERE j.status='retry_pending' AND a.http_status=429`).Scan(&due, &finished)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "rate_seconds" {
				if header != "2" || due.Before(finished.Add(2*time.Second)) {
					t.Fatal("ignored seconds")
				}
			} else if floor, err := http.ParseTime(header); err != nil || due.Before(floor) {
				t.Fatal("ignored date")
			}
			// A replacement worker has only the persisted schedule.
			replacement := workerFor(q, server)
			ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
			defer cancel()
			for {
				found, err := replacement.Step(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if found {
					break
				}
				time.Sleep(25 * time.Millisecond)
			}
			var arrival time.Time
			err = f.db.QueryRow(t.Context(), "SELECT received_at FROM mock_provider_attempts WHERE outcome='accepted'").Scan(&arrival)
			if err != nil || arrival.Before(due) {
				t.Fatalf("early or missing request %s, due %s: %v", arrival, due, err)
			}
			assertSQL(t, f.db, "SELECT count(*)=2 AND count(DISTINCT key_hash)=1 FROM mock_provider_attempts")
			assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='accepted'")
		})
	}
}

func TestRetryLostAcceptance(t *testing.T) {
	for _, out := range []bool{false, true} {
		f, q := deliveryFixture(t)
		onlyFirstJob(t, f)
		server := providerServer(t, f.pool, "disconnect")
		w := workerFor(q, server)
		runOne(t, w)
		assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_attempts WHERE outcome='unknown' AND finished_at IS NOT NULL")
		assertSQL(t, f.db, "SELECT count(*)=1 FROM mock_provider_keys WHERE accepted_at IS NOT NULL")
		f.exec(t, "UPDATE users SET first_name='Changed',phone='changed' WHERE id=1")
		if out {
			f.exec(t, "UPDATE users SET sms_opt_in=false WHERE id=1")
		}
		retryNow(t, f)
		runOne(t, workerFor(q, server))
		if out {
			assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='skipped_opted_out'")
			assertSQL(t, f.db, "SELECT count(*)=1 FROM mock_provider_attempts")
			assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_attempts WHERE outcome='unknown'")
		} else {
			assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='accepted'")
			assertSQL(t, f.db, "SELECT count(*)=2 AND count(DISTINCT key_hash)=1 FROM mock_provider_attempts")
			assertSQL(t, f.db, `SELECT count(*)=1 FROM delivery_attempts a JOIN mock_provider_keys k
                ON a.provider_message_id=k.message_id WHERE a.http_status=200`)
		}
		assertSQL(t, f.db, "SELECT count(*)=1 FROM mock_provider_keys WHERE accepted_at IS NOT NULL")
	}
}

func TestRetryBoundedAcrossRestarts(t *testing.T) {
	for _, mode := range []string{"transient", "lost", "crash"} {
		t.Run(mode, func(t *testing.T) {
			f, q := deliveryFixture(t)
			onlyFirstJob(t, f)
			w := delivery.Worker{Queue: q, Acquire: immediatePermit, Ready: func(context.Context) error { return nil }, Send: func(context.Context, delivery.Payload) delivery.Result {
				if mode == "lost" {
					return delivery.Result{Outcome: "unknown"}
				}
				return delivery.Result{Outcome: "retry_pending", Status: 500}
			}}
			for i := 0; i < 3; i++ {
				if mode == "crash" {
					if _, ok, err := q.Authorize(t.Context(), claim(t, q)); !ok || err != nil {
						t.Fatal("authorization failed")
					}
					expire(t, f)
				} else {
					runOne(t, w)
					retryNow(t, f)
				}
			}
			if mode == "crash" {
				runOne(t, w)
			}
			if found, err := w.Step(t.Context()); found || err != nil {
				t.Fatal("fourth attempt after exhaustion")
			}
			assertSQL(t, f.db, "SELECT count(*)=3 FROM delivery_attempts")
			if mode == "transient" {
				assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='failed'")
			} else {
				assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='unknown'")
			}
		})
	}
}
