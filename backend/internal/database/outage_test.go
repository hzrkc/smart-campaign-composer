package database

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"smartcampaigncomposer/internal/delivery"
)

const smsFailures = "composer:failures:sms"

// Advance only the test clock boundaries. Each probe still claims, authorizes,
// sends and records its result through the real worker.
func nextProbe(t *testing.T, f approvalFixture, p delivery.Pacer) {
	t.Helper()
	retryNow(t, f)
	if err := p.Redis.Del(t.Context(), smsPause).Err(); err != nil {
		t.Fatal(err)
	}
}

func outageWorker(t *testing.T) (approvalFixture, delivery.Worker, delivery.Pacer) {
	t.Helper()
	f, q := deliveryFixture(t)
	onlyFirstJob(t, f)
	p := testPacer(t)
	clearPause(t, p)
	w := workerFor(q, providerServer(t, f.pool, "success"))
	w.Available, w.Acquire = p.Available, p.Acquire
	return f, w, p
}

func reject(status int, header string) func(context.Context, delivery.Payload) delivery.Result {
	return func(context.Context, delivery.Payload) delivery.Result {
		return delivery.Result{Outcome: "retry_pending", Status: status, RetryAfter: header}
	}
}

func checkPause(t *testing.T, p delivery.Pacer, seconds int) {
	t.Helper()
	ttl, err := p.Redis.PTTL(t.Context(), smsPause).Result()
	want := time.Duration(seconds) * time.Second
	if err != nil || ttl > want || ttl < want-700*time.Millisecond {
		t.Fatalf("want %v channel pause, got %v (%v)", want, ttl, err)
	}
}

func TestOutageProbes(t *testing.T) {
	for _, status := range []int{429, 502, 503, 504} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			f, w, p := outageWorker(t)
			accept := w.Send
			late, err := p.Acquire(t.Context(), delivery.Lease{Channel: "sms", Token: "previous"})
			if err != nil {
				t.Fatal(err)
			}
			late.Release()
			for i, seconds := range []int{1, 2, 4, 8, 16, 32, 60, 60} {
				nextProbe(t, f, p)
				w.Send = reject(status, "")
				runOne(t, w)
				checkPause(t, p, seconds)
				if i == 0 {
					before := p.Redis.PTTL(t.Context(), smsPause).Val()
					time.Sleep(30 * time.Millisecond)
					var wg sync.WaitGroup
					for range 5 {
						wg.Go(func() {
							// Late responses may arrive after their permits were released.
							if err := late.Cooldown(t.Context(), ""); err != nil {
								t.Error(err)
							}
						})
					}
					wg.Wait()
					if p.Redis.PTTL(t.Context(), smsPause).Val() >= before {
						t.Fatal("late failures extended pause")
					}
				}
				var delay float64
				if err := f.db.QueryRow(t.Context(), `SELECT extract(epoch FROM j.available_at-a.finished_at)::float8
       FROM delivery_jobs j JOIN delivery_attempts a USING(recipient_id)
       WHERE j.status='retry_pending' ORDER BY a.finished_at DESC LIMIT 1`).Scan(&delay); err != nil || delay < float64(seconds)-0.01 || delay > min(60.01, float64(seconds)+0.27) {
					t.Fatalf("probe %d delay %f: %v", i, delay, err)
				}
			}
			if ttl := p.Redis.TTL(t.Context(), smsFailures).Val(); ttl <= time.Minute {
				t.Fatal("failure counter must expire after the longest pause")
			}
			nextProbe(t, f, p)
			w.Send = accept
			runOne(t, w)
			if p.Redis.Exists(t.Context(), smsFailures).Val() != 0 {
				t.Fatal("acceptance did not clear counter")
			}
			f.exec(t, `UPDATE delivery_jobs j SET available_at=now() FROM campaign_recipients r
                WHERE j.recipient_id=r.id AND j.status='pending' AND r.channel='sms'`)
			w.Send = reject(status, "")
			runOne(t, w)
			checkPause(t, p, 1)
		})
	}
}

func TestOutageRetryAfter(t *testing.T) {
	for _, header := range []string{"bad", "0", time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat), "7200"} {
		t.Run(header, func(t *testing.T) {
			f, w, p := outageWorker(t)
			accept := w.Send
			w.Send = reject(503, header)
			runOne(t, w)
			if header == "7200" {
				checkPause(t, p, 60)
				assertSQL(t, f.db, `SELECT count(*)=1 FROM delivery_jobs j JOIN delivery_attempts a USING(recipient_id) WHERE j.available_at>=a.finished_at+interval '2 hours'`)
				f.exec(t, "UPDATE delivery_attempts SET started_at=now()-interval '2 hours'")
				nextProbe(t, f, p)
				w.Send = accept
				runOne(t, w)
				assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='accepted'")
			} else {
				checkPause(t, p, 1)
			}
		})
	}
}

func TestOutageOtherWorkerCanSendEmail(t *testing.T) {
	f, q := deliveryFixture(t)
	p, other := testPacer(t), testPacer(t)
	clearPause(t, p)
	w := workerFor(q, providerServer(t, f.pool, "success"))
	w.Available, w.Acquire, w.Send = p.Available, p.Acquire, reject(503, "")
	runOne(t, w)
	next := workerFor(q, providerServer(t, f.pool, "success"))
	next.Available, next.Acquire = other.Available, other.Acquire
	runOne(t, next)
	runOne(t, next)
	if found, err := next.Step(t.Context()); found || err != nil {
		t.Fatalf("blocked SMS claimed: %v %v", found, err)
	}
	assertSQL(t, f.db, `SELECT count(*)=2 AND bool_and(channel='email') FROM mock_provider_attempts`)
	if p.Redis.Exists(t.Context(), smsFailures).Val() != 1 {
		t.Fatal("email reset SMS failures")
	}
}

func TestOutageBudget(t *testing.T) {
	for _, tc := range []struct {
		name  string
		codes []int
		want  string
	}{
		{"recovery", []int{503, 503, 503, 503, 503, 503, 202}, "accepted"},
		{"mixed", []int{503, 500, 503, 500, 500}, "failed"},
		{"timeouts", []int{408, 502, 408, 504, 408}, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, w, p := outageWorker(t)
			keys := make(chan string, len(tc.codes)+1)
			server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				n := len(keys)
				keys <- r.Header.Get("Idempotency-Key")
				rw.WriteHeader(tc.codes[n])
				if tc.codes[n] == 202 {
					io.WriteString(rw, `{"message_id":"33824150-bae4-4eeb-82a1-2265f9b1eb03"}`)
				}
			}))
			defer server.Close()
			w.Send = delivery.NewSender(server.URL)
			for i, code := range tc.codes {
				nextProbe(t, f, p)
				runOne(t, w)
				want := "retry_pending"
				if i == len(tc.codes)-1 {
					want = tc.want
				}
				assertSQL(t, f.db, fmt.Sprintf("SELECT count(*)=1 FROM delivery_jobs WHERE status='%s'", want))
				if (code == 500 || code == 408) && p.Redis.Exists(t.Context(), smsPause).Val() != 0 {
					t.Fatalf("%d paused the channel", code)
				}
			}
			if len(keys) != len(tc.codes) {
				t.Fatal("missing provider calls")
			}
			first := <-keys
			for len(keys) > 0 {
				if first == "" || <-keys != first {
					t.Fatal("provider key changed")
				}
			}
		})
	}
}

func TestOutageWindow(t *testing.T) {
	for _, tc := range []struct{ age, prior, want string }{
		{"59 minutes 59 seconds", "retry_pending", "retry_pending"},
		{"61 minutes", "retry_pending", "failed"},
		{"61 minutes", "unknown", "unknown"},
	} {
		t.Run(tc.age+tc.prior, func(t *testing.T) {
			f, w, p := outageWorker(t)
			w.Send = reject(503, "")
			if tc.prior == "unknown" {
				w.Send = func(context.Context, delivery.Payload) delivery.Result { return delivery.Result{Outcome: "unknown"} }
			}
			runOne(t, w)
			if tc.prior == "unknown" && p.Redis.Exists(t.Context(), smsPause).Val() != 0 {
				t.Fatal("unknown paused the channel")
			}
			f.exec(t, "UPDATE delivery_attempts SET started_at=clock_timestamp()-interval '"+tc.age+"'")
			nextProbe(t, f, p)
			w.Send = reject(503, "")
			runOne(t, w)
			assertSQL(t, f.db, "SELECT count(*)=2 FROM delivery_attempts")
			assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='"+tc.want+"'")
		})
	}
}

func TestOutageClosedPort(t *testing.T) {
	f, w, p := outageWorker(t)
	accept := w.Send
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	w.Send = delivery.NewSender("http://" + l.Addr().String() + "/messages")
	l.Close()
	for i := range 5 {
		nextProbe(t, f, p)
		runOne(t, w)
		assertSQL(t, f.db, "SELECT count(*)=0 FROM delivery_attempts")
		assertSQL(t, f.db, "SELECT count(*)=4 FROM delivery_jobs WHERE status='pending'")
		checkPause(t, p, 1<<i)
	}
	nextProbe(t, f, p)
	w.Send = accept
	runOne(t, w)
	assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_attempts WHERE outcome='accepted'")
}

func TestOutageRedisWriteFailure(t *testing.T) {
	for _, code := range []int{503, 202} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			f, w, cleanup := outageWorker(t)
			defer cleanup.Redis.Del(context.Background(), "composer:dispatch:sms")
			isolated := testPacer(t)
			w.Available, w.Acquire = isolated.Available, isolated.Acquire
			send := w.Send
			if code == 503 {
				send = reject(503, "9")
			}
			w.Send = func(ctx context.Context, p delivery.Payload) delivery.Result {
				result := send(ctx, p)
				isolated.Redis.Close()
				return result
			}
			if found, err := w.Step(t.Context()); !found || err == nil {
				t.Fatal("Redis failure not reported")
			}
			if code == 503 {
				assertSQL(t, f.db, `SELECT count(*)=1 FROM delivery_jobs j JOIN delivery_attempts a USING(recipient_id)
      WHERE status='retry_pending' AND http_status=503 AND available_at>=finished_at+interval '9 seconds'`)
			} else {
				assertSQL(t, f.db, "SELECT count(*)=1 FROM delivery_jobs WHERE status='accepted'")
			}
		})
	}
}
