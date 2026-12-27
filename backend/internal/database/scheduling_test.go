package database

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"smartcampaigncomposer/internal/approval"
	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/segment"
)

func TestScheduleBoundaries(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	r := approval.Request{Key: key, Revision: strings.Repeat("a", 64), Rule: segment.Rule{City: "Ankara"},
		Templates: content.Templates{SMS: "s", Subject: "t", Body: "b"}}
	for _, at := range []time.Time{now.Add(time.Nanosecond), now.In(time.FixedZone("offset", 3600)), now.AddDate(8000, 0, 0)} {
		r.ScheduledAt = &at
		if _, err := r.Normalize(); err != approval.ErrRequest {
			t.Errorf("accepted %v: %v", at, err)
		}
	}
	r.ScheduledAt = &now
	if r.ValidateSchedule(now) != approval.ErrSchedule || r.ValidateSchedule(now.Add(-time.Microsecond)) != nil {
		t.Fatal("schedule must be strictly later than approval")
	}
}

func TestScheduleValidationAndImmediateDelivery(t *testing.T) {
	f := setupApproval(t)
	body := f.body(t)
	with := func(value string) string { return strings.TrimSuffix(body, "}") + `,"scheduled_at":` + value + "}" }
	for _, value := range []string{`null`, `""`, `123`, `"2030-01-01"`, `"2030-01-01T00:00:00"`,
		`"2030-02-30T12:00:00Z"`, `"2030-01-01T12:00:00+03:00"`, `"2030-01-01T12:00:00.1234567Z"`,
		`"2030-01-01T12:00:00Z","scheduled_at":"2031-01-01T12:00:00Z"`} {
		if w := f.post(with(value), key); w.Code != 400 {
			t.Errorf("%s: %d", value, w.Code)
		}
	}
	if w := f.post(with(`"2000-01-01T00:00:00Z"`), key); w.Code != 422 || !strings.Contains(w.Body.String(), "invalid_schedule") {
		t.Fatalf("past: %d %s", w.Code, w.Body)
	}
	f.empty(t)
	if w := f.post(body, key); w.Code != 201 || strings.Contains(w.Body.String(), "scheduled_at") {
		t.Fatalf("send now: %d %s", w.Code, w.Body)
	}
	assertSQL(t, f.db, `SELECT count(*)=4 FROM delivery_jobs j CROSS JOIN campaigns c WHERE c.scheduled_at IS NULL AND j.available_at=c.approved_at`)
	if w := f.post(with(`"2099-01-01T00:00:00Z"`), key); w.Code != 409 {
		t.Fatal("changed immediate approval to scheduled")
	}
	if _, err := f.db.Exec(t.Context(), "UPDATE campaigns SET scheduled_at=approved_at"); err == nil {
		t.Fatal("database accepted non-future schedule")
	}
}

func TestScheduledDeliveryAndLateReplay(t *testing.T) {
	f := setupApproval(t)
	q := DeliveryStore{DB: f.pool}
	w := workerFor(q, providerServer(t, f.pool, "success"))
	ctx := t.Context()
	body := f.body(t)
	var at time.Time
	if err := f.db.QueryRow(ctx, "SELECT statement_timestamp() + interval '2 seconds'").Scan(&at); err != nil {
		t.Fatal(err)
	}
	with := func(d time.Time) string {
		return strings.TrimSuffix(body, "}") + `,"scheduled_at":"` + d.UTC().Format(time.RFC3339Nano) + `"}`
	}
	intent := with(at)
	first := f.post(intent, key)
	var receipt approval.Receipt
	if first.Code != 201 || json.Unmarshal(first.Body.Bytes(), &receipt) != nil || receipt.ScheduledAt == nil || !receipt.ScheduledAt.Equal(at) {
		t.Fatalf("approval: %d %s", first.Code, first.Body)
	}
	if found, err := w.Step(ctx); found || err != nil {
		t.Fatalf("early claim: %v %v", found, err)
	}
	p, err := q.Progress(ctx, receipt.ID)
	if err != nil || p.ScheduledAt == nil || !p.ScheduledAt.Equal(at) || p.StartsInMS <= 0 || p.Total.Pending != 4 || p.Total.ProviderRequests != 0 {
		t.Fatalf("scheduled progress: %+v %v", p, err)
	}
	assertSQL(t, f.db, `SELECT count(*)=4 FROM delivery_jobs j CROSS JOIN campaigns c WHERE j.available_at=c.scheduled_at AND j.status='pending'`)
	f.exec(t, `UPDATE users SET sms_opt_in=false,first_name='Changed' WHERE id=1;
		UPDATE users SET city='Ankara' WHERE id=5`)
	for _, changed := range []string{body, with(at.Add(time.Microsecond))} {
		if res := f.post(changed, key); res.Code != 409 || !strings.Contains(res.Body.String(), "idempotency_conflict") {
			t.Fatal("schedule changed on replay")
		}
	}
	// Wait on the database's clock, outside any transaction.
	deadline := time.Now().Add(5 * time.Second)
	for p.StartsInMS > 0 {
		if time.Now().After(deadline) {
			t.Fatal("schedule never became due")
		}
		time.Sleep(time.Duration(min(p.StartsInMS, 2000)) * time.Millisecond)
		p, err = q.Progress(ctx, receipt.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	for range 4 {
		runOne(t, w)
	}
	if replay := f.post(intent, key); replay.Code != 200 || replay.Body.String() != first.Body.String() {
		t.Fatalf("late replay: %d %s", replay.Code, replay.Body)
	}
	p, err = q.Progress(ctx, receipt.ID)
	if err != nil || p.StartsInMS != 0 || p.Terminal != 4 || p.SMS.Skipped != 1 || p.Total.ProviderAccepted != 3 || p.Total.ProviderRequests != 3 {
		t.Fatalf("finished progress: %+v %v", p, err)
	}
	assertSQL(t, f.db, `SELECT count(*)=3 AND bool_and(received_at>=scheduled_at) FROM mock_provider_attempts CROSS JOIN campaigns`)
	assertSQL(t, f.db, `SELECT count(*)=4 AND bool_and(user_id<>5) AND bool_or(user_id=1 AND body='Selam'||chr(10)||'Çağrı') FROM campaign_recipients`)
}
