package database

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"smartcampaigncomposer/internal/approval"
	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/delivery"
	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
	"smartcampaigncomposer/internal/segment"
)

type campaignAPI struct {
	server *httptest.Server
}

func (api campaignAPI) call(t *testing.T, path string, body any, key string, status int, out any) []byte {
	t.Helper()
	method := "GET"
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
		method = "POST"
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, api.server.URL+"/api/"+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := api.server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != status {
		t.Fatalf("%s: status %d, read error %v", path, res.StatusCode, err)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	} else if res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal("expected SSE")
	}
	return raw
}

func (api campaignAPI) generate(t *testing.T) generation.Draft {
	t.Helper()
	raw := api.call(t, "drafts/generate", map[string]string{
		"brief": "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.",
	}, "", 200, nil)
	frames := strings.Split(strings.TrimSuffix(string(raw), "\n\n"), "\n\n")
	if len(frames) < 3 || frames[0] != "event: start\ndata: {\"provider\":\"mock\"}" {
		t.Fatal("missing mock start")
	}
	for _, frame := range frames[1 : len(frames)-1] {
		if !strings.HasPrefix(frame, "event: delta\ndata: ") {
			t.Fatal("unexpected intermediate event")
		}
	}
	payload, ok := strings.CutPrefix(frames[len(frames)-1], "event: complete\ndata: ")
	var draft generation.Draft
	if !ok || json.Unmarshal([]byte(payload), &draft) != nil || draft.Segment.City != "İstanbul" || !strings.Contains(draft.SMS, "%30") {
		t.Fatal("expected a complete Turkish draft")
	}
	return draft
}

type reviewedDraft struct {
	generation.Draft
	Revision string `json:"audience_revision"`
}

func (api campaignAPI) preview(t *testing.T, d generation.Draft) reviewedDraft {
	t.Helper()
	var p struct {
		segment.Preview
		Total int `json:"total_planned_messages"`
	}
	api.call(t, "segments/preview", d.Segment, "", 200, &p)
	if p.Reach != (segment.Reach{Matched: 4, SMS: 2, Email: 2}) || p.Total != 4 || len(p.Revision) != 64 {
		t.Fatalf("unexpected reach %+v", p.Reach)
	}
	return reviewedDraft{d, p.Revision}
}

func campaignStack(t *testing.T, scenario string) (approvalFixture, campaignAPI, delivery.Worker) {
	t.Helper()
	f := setupApproval(t)
	// Users 1–4 qualify, including one with neither consent. User 5 lives
	// elsewhere. Users 6–8 bought, added too long ago or only viewed.
	f.exec(t, `UPDATE users SET city='İstanbul' WHERE id<=4;
                INSERT INTO users (id,first_name,city,phone,sms_opt_in)
                SELECT i,'Other','İstanbul','phone-'||i,true FROM generate_series(6,8) i;
                INSERT INTO user_events(user_id,event_type,occurred_at)
                SELECT i,'add_to_cart',now()-interval '3 days' FROM generate_series(1,6) i;
                INSERT INTO user_events(user_id,event_type,occurred_at) VALUES
                (6,'purchase',now()-interval '1 day'),(7,'add_to_cart',now()-interval '31 days'),(8,'view_product',now()-interval '1 day')`)
	mock, err := generation.NewProvider("mock", "", "")
	if err != nil {
		t.Fatal(err)
	}
	store := AudienceStore{DB: f.pool}
	q := DeliveryStore{DB: f.pool}
	pacer := testPacer(t)
	ping := func(ctx context.Context) error { return pacer.Redis.Ping(ctx).Err() }
	generator := &generation.Service{Provider: mock, Cities: store.Cities, Recipients: store.Recipients}
	router := httpapi.NewRouter(health.Checker{Postgres: f.pool.Ping, Redis: ping}, store.Count, store.Recipients, generator, (CampaignStore{DB: f.pool}).Approve)
	httpapi.Dashboard{Progress: q.Progress, Metrics: q.Metrics}.Register(router)
	api := campaignAPI{httptest.NewServer(router)}
	t.Cleanup(api.server.Close)
	w := workerFor(q, providerServer(t, f.pool, scenario))
	w.Acquire = pacer.Acquire
	w.Available = pacer.Available
	return f, api, w
}

func TestCampaignEndToEnd(t *testing.T) {
	for _, scenario := range []string{"success", "disconnect"} {
		t.Run(scenario, func(t *testing.T) {
			f, api, w := campaignStack(t, scenario)
			review := api.preview(t, api.generate(t))
			var problem struct {
				Error string `json:"error"`
			}
			if scenario == "disconnect" {
				review.SMS = "{{coupon}}"
				var invalid content.Report
				api.call(t, "content/validate", review.Draft, "", 200, &invalid)
				if invalid.Valid || invalid.SMS.Message.TemplateError != "invalid_placeholder" {
					t.Fatal("invalid edit passed")
				}
				api.call(t, "campaigns/approve", review, key, 422, &problem)
				if problem.Error != "invalid_content" {
					t.Fatal(problem.Error)
				}
				f.empty(t)
			}
			review.SMS = "Selam {{first_name}}, %30 indirim!"
			if scenario == "disconnect" {
				// Same counts, different destination. Only a fresh preview may proceed.
				f.exec(t, "UPDATE users SET phone='new-phone' WHERE id=2")
				api.call(t, "campaigns/approve", review, key, 409, &problem)
				if problem.Error != "audience_changed" {
					t.Fatal(problem.Error)
				}
				f.empty(t)
				updated := api.preview(t, review.Draft)
				if updated.Revision == review.Revision {
					t.Fatal("stale revision")
				}
				review = updated
			}
			var report content.Report
			api.call(t, "content/validate", review.Draft, "", 200, &report)
			if !report.Valid || report.SMS.Reachable != 2 || report.Email.Reachable != 2 {
				t.Fatal("edited draft invalid")
			}
			const fresh = "ab0362ae-561f-4f8f-ac0c-19346167566a"
			var receipt approval.Receipt
			raw := api.call(t, "campaigns/approve", review, fresh, 201, &receipt)
			if receipt.Total != 4 || !delivery.ValidID(receipt.ID) {
				t.Fatal("bad approval receipt")
			}
			if scenario == "disconnect" {
				f.exec(t, `UPDATE users SET sms_opt_in=false WHERE id=1;
                    UPDATE users SET first_name='Changed',phone='later' WHERE id=2;
                    UPDATE users SET city='İstanbul' WHERE id=5`)
			}
			var replay approval.Receipt
			if !bytes.Equal(raw, api.call(t, "campaigns/approve", review, fresh, 200, &replay)) {
				t.Fatal("approval replay changed")
			}

			p := api.dispatch(t, w, receipt.ID)
			if p.Total.Planned != 4 || p.Copy.SMS != review.SMS || p.Email.Accepted != 2 || p.SMS.Planned != 2 || p.Email.Planned != 2 {
				t.Fatalf("unexpected final snapshot %+v", p.Total)
			}
			checkProviderEvidence(t, f, scenario, p)
		})
	}
}

func (api campaignAPI) dispatch(t *testing.T, w delivery.Worker, id string) delivery.Progress {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx, func(err error) { t.Errorf("worker: %v", err) })
	}()
	defer func() { stop(); <-done }()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		var p delivery.Progress
		api.call(t, "campaigns/"+id+"/progress", nil, "", 200, &p)
		if p.ID != id || p.Total.Planned != 4 {
			t.Fatal("different campaign or plan")
		}
		if p.Terminal == 4 {
			return p
		}
		select {
		case <-ctx.Done():
			t.Fatalf("dispatch timed out: %+v", p.Total)
		case <-ticker.C:
		}
	}
}

func checkProviderEvidence(t *testing.T, f approvalFixture, scenario string, p delivery.Progress) {
	t.Helper()
	accepted, attempts := 4, 4
	if scenario == "disconnect" {
		accepted, attempts = 3, 6
		if p.SMS.Skipped != 1 || p.SMS.ProviderRequests != 2 || p.Email.ProviderRequests != 4 {
			t.Fatalf("bad opt-out or retry %+v", p.Total)
		}
		assertSQL(t, f.db, `SELECT count(*)=3 AND bool_and(n=2 AND replays=1 AND losses=1)
            FROM (SELECT key_hash,count(*) n,count(*) FILTER (WHERE outcome='replay') replays,
                count(*) FILTER (WHERE outcome='disconnect') losses
                FROM mock_provider_attempts GROUP BY key_hash) AS attempts`)
		assertSQL(t, f.db, `SELECT count(*)=1 FROM mock_provider_keys WHERE payload_hash=sha256(convert_to(
                    '{"channel":"sms","destination":"new-phone","body":"Selam İpek, %30 indirim!"}','UTF8'))`)
	}
	if p.Total.Accepted != accepted || p.Total.Attempts != attempts || p.Total.ProviderRequests != attempts || p.Total.ProviderAccepted != accepted {
		t.Fatalf("bad evidence %+v", p.Total)
	}
	// Compare the exact frozen set and actual requests per key. Matching
	// aggregates alone could hide a missing recipient and a duplicate.
	assertSQL(t, f.db, `SELECT array_agg(user_id||':'||channel ORDER BY user_id,channel)=ARRAY['1:email','1:sms','2:sms','3:email'] FROM campaign_recipients`)
	var observed, unique, confirmed int
	err := f.db.QueryRow(t.Context(), `SELECT count(*),count(DISTINCT key_hash),count(DISTINCT message_id)
                FROM mock_provider_attempts JOIN mock_provider_keys USING(key_hash)`).Scan(&observed, &unique, &confirmed)
	if err != nil || observed != attempts || unique != accepted || confirmed != accepted {
		t.Fatalf("provider: %d/%d/%d %v", observed, unique, confirmed, err)
	}
	assertSQL(t, f.db, `SELECT NOT EXISTS (
                SELECT FROM campaign_recipients r JOIN delivery_jobs j ON r.id=j.recipient_id
                LEFT JOIN mock_provider_keys k ON k.key_hash=sha256(convert_to(j.provider_key::text,'UTF8'))
                WHERE (j.status='skipped_opted_out' AND (r.user_id<>1 OR r.channel<>'sms' OR k.key_hash IS NOT NULL))
                OR (j.status='accepted' AND k.accepted_at IS NULL))`)
}
