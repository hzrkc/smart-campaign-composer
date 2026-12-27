package database

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smartcampaigncomposer/internal/approval"
	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
	"smartcampaigncomposer/internal/segment"
)

const key = "33824150-bae4-4eeb-82a1-2265f9b1eb01"
const city = `{"city":"Ankara"}`

type approvalFixture struct {
	db     *pgx.Conn
	pool   *pgxpool.Pool
	router http.Handler
}

func (f approvalFixture) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := f.db.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

func setupApproval(t *testing.T) approvalFixture {
	t.Helper()
	db, url := testDatabase(t)
	if err := migrateSchema(url); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store := AudienceStore{DB: pool}
	f := approvalFixture{db, pool, httpapi.NewRouter(health.Checker{}, store.Count, store.Recipients, nil, (CampaignStore{DB: pool}).Approve)}
	f.exec(t, `INSERT INTO users VALUES
        (1, 'Çağrı', 'Ankara', 'phone-1', 'one@example.test', true, true),
        (2, 'İpek', 'Ankara', 'phone-2', NULL, true, true),
        (3, 'Özgür', 'Ankara', NULL, 'three@example.test', true, true),
        (4, 'Out', 'Ankara', 'phone-4', 'four@example.test', false, false),
        (5, 'Outside', 'İzmir', 'phone-5', NULL, true, false)`)
	return f
}

func request(path, body, id string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if id != "" {
		req.Header.Set("Idempotency-Key", id)
	}
	return req
}

func (f approvalFixture) post(body, id string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, request("/api/campaigns/approve", body, id))
	return w
}

func (f approvalFixture) body(t *testing.T) string {
	t.Helper()
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, request("/api/segments/preview", city, ""))
	var preview segment.Preview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &preview) != nil || len(preview.Revision) != 64 {
		t.Fatalf("bad preview: %d", w.Code)
	}
	for _, private := range []string{"Çağrı", "phone-", "@example", "first_name", "secret"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatal("private data in preview")
		}
	}
	return `{"segment":` + city + `,"audience_revision":"` + preview.Revision + `",
        "sms":"Merhaba {{first_name}}","email_subject":"I\u0307yi günler {{first_name}}","email_body":"Selam\r\n{{first_name}}"}`
}

func (f approvalFixture) empty(t *testing.T) {
	assertSQL(t, f.db, `SELECT NOT EXISTS (SELECT FROM campaigns)
        AND NOT EXISTS (SELECT FROM campaign_recipients) AND NOT EXISTS (SELECT FROM delivery_jobs)`)
}

func TestConcurrentApprovals(t *testing.T) {
	f := setupApproval(t)
	body := f.body(t)
	const clients = 12
	results := make(chan *httptest.ResponseRecorder, clients)
	start := make(chan struct{})
	for range clients {
		go func() {
			<-start
			results <- f.post(body, key)
		}()
	}
	close(start)
	created := 0
	response := ""
	for range clients {
		w := <-results
		if w.Code == 201 {
			created++
		} else if w.Code != 200 {
			t.Errorf("unexpected status %d: %s", w.Code, w.Body)
		}
		if response == "" {
			response = w.Body.String()
		}
		if w.Body.String() != response {
			t.Error("replays differed")
		}
	}
	var receipt approval.Receipt
	if created != 1 || json.Unmarshal([]byte(response), &receipt) != nil || receipt.ID == "" ||
		receipt.ApprovedAt.IsZero() || receipt.Total != 4 || receipt.Reach != (segment.Reach{Matched: 4, SMS: 2, Email: 2}) ||
		strings.Contains(response, "phone-") || strings.Contains(response, "Çağrı") {
		t.Fatalf("expected one campaign, got %d creates, response %s", created, response)
	}
	assertSQL(t, f.db, "SELECT count(*)=1 FROM campaigns")
	assertSQL(t, f.db, "SELECT count(*)=4 FROM campaign_recipients")
	assertSQL(t, f.db, "SELECT count(*)=4 FROM delivery_jobs WHERE status='pending'")
	// Hand-derived expected payloads stay fixed after an opt-out, rename and a new match.
	f.exec(t, `UPDATE users SET first_name='Changed', phone='new', sms_opt_in=false WHERE id=1;
        UPDATE users SET city='Ankara' WHERE id=5`)
	assertSQL(t, f.db, `SELECT count(*)=1 FROM campaigns WHERE email_subject='İyi günler {{first_name}}'
        AND email_body=E'Selam\n{{first_name}}'`)
	rows, err := f.db.Query(t.Context(), `SELECT r.user_id,r.channel,r.destination,r.subject,r.body,j.available_at
        FROM campaign_recipients r JOIN delivery_jobs j ON j.recipient_id=r.id ORDER BY user_id,channel`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var n int
	for rows.Next() {
		var id int64
		var channel, destination, body string
		var subject *string
		var due time.Time
		if err := rows.Scan(&id, &channel, &destination, &subject, &body, &due); err != nil {
			t.Fatal(err)
		}
		n++
		switch {
		case id == 1 && channel == "sms" && destination == "phone-1" && subject == nil && body == "Merhaba Çağrı":
		case id == 2 && channel == "sms" && destination == "phone-2" && subject == nil && body == "Merhaba İpek":
		case id == 1 && channel == "email" && destination == "one@example.test" && subject != nil && *subject == "İyi günler Çağrı" && body == "Selam\nÇağrı":
		case id == 3 && channel == "email" && destination == "three@example.test" && subject != nil && *subject == "İyi günler Özgür" && body == "Selam\nÖzgür":
		default:
			t.Error("unexpected snapshot payload")
		}
	}
	if rows.Err() != nil || n != 4 {
		t.Fatalf("snapshot rows %d: %v", n, rows.Err())
	}
	if w := f.post(body, key); w.Code != 200 || w.Body.String() != response {
		t.Error("replay re-evaluated the current audience")
	}
	for _, changed := range []string{strings.Replace(body, "Merhaba", "Yeni", 1), f.body(t)} {
		if w := f.post(changed, key); w.Code != 409 || !strings.Contains(w.Body.String(), "idempotency_conflict") {
			t.Error("accepted key reuse with different input")
		}
	}
}

func TestApprovalDetectsDriftWithUnchangedCounts(t *testing.T) {
	for _, tc := range []struct{ name, sql string }{
		{"membership", "UPDATE users SET city=CASE id WHEN 2 THEN 'İzmir' ELSE 'Ankara' END WHERE id IN (2,5)"},
		{"name", "UPDATE users SET first_name='Yeni' WHERE id=1"},
		{"destination", "UPDATE users SET email='changed@example.test' WHERE id=3"},
		{"consent", "UPDATE users SET sms_opt_in=(id=4) WHERE id IN (2,4)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupApproval(t)
			before := f.body(t)
			f.exec(t, tc.sql)
			if w := f.post(before, key); w.Code != 409 || !strings.Contains(w.Body.String(), "audience_changed") {
				t.Fatalf("did not detect drift: %d %s", w.Code, w.Body)
			}
			f.empty(t)
			if w := f.post(f.body(t), "33824150-bae4-4eeb-82a1-2265f9b1eb02"); w.Code != 201 {
				t.Fatalf("refreshed approval: %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestApprovalRollsBack(t *testing.T) {
	f := setupApproval(t)
	body := f.body(t)
	f.exec(t, "ALTER TABLE delivery_jobs ADD CONSTRAINT simulate_failure CHECK (recipient_id < 0)")
	if w := f.post(body, key); w.Code != 503 || strings.Contains(w.Body.String(), "simulate_failure") {
		t.Fatal("expected sanitized failure")
	}
	f.empty(t)
	f.exec(t, "ALTER TABLE delivery_jobs DROP CONSTRAINT simulate_failure")
	if w := f.post(body, key); w.Code != 201 {
		t.Fatalf("expected clean retry: %d", w.Code)
	}
}

type lostResponse struct{ *httptest.ResponseRecorder }

func (lostResponse) Write([]byte) (int, error) { return 0, errors.New("connection lost") }

func TestApprovalLostResponse(t *testing.T) {
	f := setupApproval(t)
	body := f.body(t)
	w := lostResponse{httptest.NewRecorder()}
	f.router.ServeHTTP(w, request("/api/campaigns/approve", body, key))
	if w.Code != 201 || w.Body.Len() != 0 {
		t.Fatal("expected commit before response loss")
	}
	f.exec(t, "UPDATE users SET sms_opt_in=false,email_opt_in=false")
	retry := strings.Replace(strings.Replace(body, `I\u0307`, "İ", 1), `\r\n`, `\n`, 1)
	if w := f.post(retry, key); w.Code != 200 {
		t.Fatalf("retry status %d", w.Code)
	}
	assertSQL(t, f.db, "SELECT count(*)=1 FROM campaigns")
	assertSQL(t, f.db, "SELECT count(*)=4 FROM delivery_jobs")
}

func TestApprovalRejectsInvalidPlans(t *testing.T) {
	f := setupApproval(t)
	body := f.body(t)
	for _, tc := range []struct {
		input, id string
		status    int
	}{
		{body, "", 400}, {body, "bogus", 400}, {strings.Replace(body, "audience_revision", "age", 1), key, 400},
		{strings.Replace(body, "Ankara", "Ankara\",\"age\":25,\"fake\":\"x", 1), key, 400},
		{strings.Replace(body, `"sms":`, `"sms":"x","sms":`, 1), key, 400},
		{strings.Replace(body, "{{first_name}}", "{{coupon}}", 1), key, 422},
		{strings.Replace(body, "Merhaba", strings.Repeat("a", 161), 1), key, 422},
	} {
		if w := f.post(tc.input, tc.id); w.Code != tc.status {
			t.Errorf("status %d want %d", w.Code, tc.status)
		}
	}
	f.exec(t, "UPDATE users SET first_name=repeat('a',161) WHERE id=1")
	if w := f.post(f.body(t), key); w.Code != 422 || !strings.Contains(w.Body.String(), "invalid_content") {
		t.Error("accepted personalized overflow")
	}
	f.exec(t, "UPDATE users SET sms_opt_in=false,email_opt_in=false")
	if w := f.post(f.body(t), key); w.Code != 422 || !strings.Contains(w.Body.String(), "empty_audience") {
		t.Error("accepted empty plan")
	}
	f.empty(t)
}

func TestApprovalDirectCallGuards(t *testing.T) {
	r := approval.Request{Key: key, Revision: strings.Repeat("a", 64), Rule: segment.Rule{City: "Ankara"}, Templates: content.Templates{SMS: "x", Subject: "x", Body: "x"}}
	store := CampaignStore{}
	if _, err := store.Approve(context.Background(), r); err == nil {
		t.Fatal("nil store")
	}
	r.Rule.City = ""
	if _, err := store.Approve(t.Context(), r); !errors.Is(err, approval.ErrRequest) {
		t.Fatal("skipped domain validation")
	}
}
