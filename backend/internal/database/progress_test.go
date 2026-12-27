package database

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"smartcampaigncomposer/internal/delivery"
	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
)

func TestProgressFromApprovalToProvider(t *testing.T) {
	for _, optOut := range []bool{false, true} {
		f, q := deliveryFixture(t)
		var id string
		if err := f.db.QueryRow(t.Context(), "SELECT id::text FROM campaigns").Scan(&id); err != nil {
			t.Fatal(err)
		}
		router := httpapi.NewRouter(health.Checker{}, nil, nil, nil, nil)
		httpapi.Dashboard{Progress: q.Progress, Metrics: q.Metrics}.Register(router)
		get := func(path string, code int, data any) {
			t.Helper()
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != code || w.Header().Get("Cache-Control") != "no-store" || (data != nil && json.Unmarshal(w.Body.Bytes(), data) != nil) {
				t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
			}
			for _, private := range []string{"Çağrı", "phone-", "@example", "provider_key", "recipient_id", "audience_revision", key} {
				if strings.Contains(w.Body.String(), private) {
					t.Fatal("private data in progress")
				}
			}
		}
		get("/api/campaigns/bad/progress", 400, nil)
		get("/api/campaigns/"+key+"/progress", 404, nil)
		read := func() delivery.Progress {
			var p delivery.Progress
			get("/api/campaigns/"+id+"/progress", 200, &p)
			return p
		}
		p := read()
		if p.ID != id || p.Matched != 4 || p.SMS.Pending != 2 || p.Email.Pending != 2 || p.Total.Planned != 4 || p.Terminal != 0 ||
			p.Copy.Subject != "İyi günler {{first_name}}" || p.ApprovedAt.IsZero() || !strings.Contains(p.Summary, "Ankara") {
			t.Fatalf("initial: %+v", p)
		}
		onlyFirstJob(t, f)
		w := workerFor(q, providerServer(t, f.pool, "disconnect"))
		runOne(t, w)
		if p = read(); p.SMS.Retrying != 1 || p.Total.Attempts != 1 || p.Total.ProviderRequests != 1 || p.Total.ProviderAccepted != 1 || p.Terminal != 0 {
			t.Fatalf("retry: %+v", p)
		}
		if optOut {
			f.exec(t, "UPDATE users SET sms_opt_in=false WHERE id=1")
		}
		retryNow(t, f)
		runOne(t, w)
		p = read()
		if p.Terminal != 1 || p.SMS.ProviderAccepted != 1 || p.Email.ProviderRequests != 0 || p.Total.Attempts != p.Total.ProviderRequests ||
			(optOut && (p.SMS.Skipped != 1 || p.Total.Attempts != 1)) || (!optOut && (p.SMS.Accepted != 1 || p.Total.Attempts != 2)) {
			t.Fatalf("replay: %+v", p)
		}
		f.exec(t, "UPDATE delivery_jobs SET available_at=now() WHERE status='pending'")
		remaining := workerFor(q, providerServer(t, f.pool, "permanent"))
		for range 3 {
			runOne(t, remaining)
		}
		p = read()
		var m delivery.Metrics
		get("/api/metrics", 200, &m)
		if p.Terminal != 4 || p.Total.Failed != 3 || m.Campaigns != 1 || m.Jobs != 4 || m.Failed != 3 || m.Active != 0 || m.Attempts != p.Total.Attempts {
			t.Fatalf("final: %+v %+v", p, m)
		}
		f.exec(t, "UPDATE campaigns SET sms_reachable=1")
		get("/api/campaigns/"+id+"/progress", 503, nil)
	}
}

func TestProgressSingleChannelAndHeartbeat(t *testing.T) {
	f := setupApproval(t)
	q := DeliveryStore{DB: f.pool}
	if q.CheckWorker(t.Context()) == nil || q.Beat(t.Context()) != nil || q.Beat(t.Context()) != nil || q.CheckWorker(t.Context()) != nil {
		t.Fatal("heartbeat upsert failed")
	}
	f.exec(t, "UPDATE worker_heartbeat SET last_seen=now()-interval '16 seconds'")
	if q.CheckWorker(t.Context()) == nil {
		t.Fatal("stale worker")
	}
	f.exec(t, "UPDATE users SET sms_opt_in=false")
	if f.post(f.body(t), key).Code != 201 {
		t.Fatal("approval failed")
	}
	var id string
	if err := f.db.QueryRow(t.Context(), "SELECT id::text FROM campaigns").Scan(&id); err != nil {
		t.Fatal(err)
	}
	_ = claim(t, q)
	p, err := q.Progress(t.Context(), id)
	if err != nil || p.SMS != (delivery.Counts{}) || p.Email.Processing != 1 || p.Email.Pending != 1 || p.Total != p.Email {
		t.Fatalf("single channel: %+v %v", p, err)
	}
	f.exec(t, "UPDATE delivery_jobs SET status='unknown', lease_token=NULL, lease_until=NULL")
	if p, err = q.Progress(t.Context(), id); err != nil || p.Terminal != 2 || p.Total.Unknown != 2 || p.Total.Accepted != 0 {
		t.Fatalf("uncertain terminal jobs: %+v %v", p, err)
	}
	if _, err = q.Progress(t.Context(), "invalid"); !errors.Is(err, delivery.ErrInvalidID) {
		t.Fatal("invalid ID not rejected")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = q.Progress(ctx, id); err == nil {
		t.Fatal("cancelled query succeeded")
	}
	empty := DeliveryStore{}
	if _, err = empty.Progress(t.Context(), id); err == nil {
		t.Fatal("unavailable DB returned a result")
	}
}
