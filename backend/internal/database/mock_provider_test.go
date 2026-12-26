package database

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smartcampaigncomposer/internal/httpapi"
	"smartcampaigncomposer/internal/mockprovider"
)

const providerSMS = `{"channel":"sms","destination":"phone-1","body":"Merhaba Çağrı"}`
const providerEmail = `{"channel":"email","destination":"one@example.test","subject":"İyi günler","body":"Merhaba Çağrı"}`

func providerDB(t *testing.T) (*pgx.Conn, *pgxpool.Pool) {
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
	return db, pool
}

func providerServer(t *testing.T, pool *pgxpool.Pool, scenario string) *httptest.Server {
	t.Helper()
	cfg, err := mockprovider.Configure(scenario, "0")
	if err != nil {
		t.Fatal(err)
	}
	store := MockProviderStore{DB: pool, Config: cfg}
	server := httptest.NewServer(httpapi.NewMockProvider(store.Record, cfg.Delay))
	t.Cleanup(server.Close)
	return server
}

type providerReply struct {
	code  int
	id    string
	retry string
	err   error
}

func sendMessage(ctx context.Context, s *httptest.Server, key, body string) providerReply {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL+"/messages", strings.NewReader(body))
	if err != nil {
		return providerReply{err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	resp, err := s.Client().Do(req)
	if err != nil {
		return providerReply{err: err}
	}
	defer resp.Body.Close()
	var result struct {
		ID string `json:"message_id"`
	}
	err = json.NewDecoder(resp.Body).Decode(&result)
	return providerReply{resp.StatusCode, result.ID, resp.Header.Get("Retry-After"), err}
}

func TestMockProviderFaults(t *testing.T) {
	for _, tc := range []struct {
		mode          string
		first, second int
	}{
		{"temporary", 500, 202}, {"permanent", 422, 422}, {"rate_seconds", 429, 202}, {"rate_date", 429, 202},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			db, pool := providerDB(t)
			server := providerServer(t, pool, tc.mode)
			before := time.Now().UTC().Truncate(time.Second)
			one := sendMessage(t.Context(), server, "email-1", providerEmail)
			if one.err != nil || one.code != tc.first || one.id != "" {
				t.Fatalf("first response %+v", one)
			}
			switch tc.mode {
			case "rate_seconds":
				if one.retry != "2" {
					t.Error("missing Retry-After seconds")
				}
			case "rate_date":
				when, err := http.ParseTime(one.retry)
				if err != nil || when.Before(before.Add(2*time.Second)) || when.After(time.Now().Add(2*time.Second)) {
					t.Errorf("bad HTTP-date %q", one.retry)
				}
			default:
				if one.retry != "" {
					t.Fatal("unexpected backoff header")
				}
			}
			assertSQL(t, db, "SELECT count(*)=1 AND count(accepted_at)=0 FROM mock_provider_keys")
			if got := sendMessage(t.Context(), server, "email-1", providerSMS); got.code != 409 || got.id != "" {
				t.Fatal("changed payload before acceptance")
			}
			two := sendMessage(t.Context(), server, "email-1", providerEmail)
			if two.err != nil || two.code != tc.second || (two.id != "") != (tc.second == 202) || two.retry != "" {
				t.Fatalf("retry %+v", two)
			}
			assertSQL(t, db, "SELECT count(*)=3 FROM mock_provider_attempts")
			if tc.second == 202 {
				assertSQL(t, db, "SELECT count(accepted_at)=1 FROM mock_provider_keys")
			} else {
				assertSQL(t, db, "SELECT count(accepted_at)=0 FROM mock_provider_keys")
			}
		})
	}
}

func TestMockProviderDisconnectAndRestart(t *testing.T) {
	db, pool := providerDB(t)
	first := providerServer(t, pool, "disconnect")
	lost := sendMessage(t.Context(), first, "sms-1", providerSMS)
	if !errors.Is(lost.err, io.EOF) || lost.code != 0 {
		t.Fatalf("expected a closed connection, got %+v", lost)
	}
	first.Close()
	var id, channel, outcome string
	var received, accepted time.Time
	err := db.QueryRow(t.Context(), `SELECT message_id::text, received_at, accepted_at, channel, outcome
        FROM mock_provider_attempts JOIN mock_provider_keys USING(key_hash)`).Scan(&id, &received, &accepted, &channel, &outcome)
	if err != nil || id == "" || received.IsZero() || accepted.IsZero() || channel != "sms" || outcome != "disconnect" {
		t.Fatalf("missing committed observation: %v", err)
	}
	next := providerServer(t, pool, "permanent")
	replay := sendMessage(t.Context(), next, "sms-1", `{"body":"Merhaba Çağrı", "destination":"phone-1","channel":"sms"}`)
	if replay.err != nil || replay.code != 200 || replay.id != id {
		t.Fatalf("replay %+v", replay)
	}
	for _, body := range []string{strings.Replace(providerSMS, "phone-1", "phone-2", 1), strings.Replace(providerSMS, "Çağrı", "İpek", 1)} {
		if got := sendMessage(t.Context(), next, "sms-1", body); got.code != 409 || got.id != "" {
			t.Fatal("reused key with changed message")
		}
	}
	assertSQL(t, db, "SELECT count(*)=1 AND count(accepted_at)=1 FROM mock_provider_keys")
	assertSQL(t, db, "SELECT count(*)=4 AND count(*) FILTER(WHERE outcome='replay')=1 FROM mock_provider_attempts")
}

func TestMockProviderConcurrentRequests(t *testing.T) {
	db, pool := providerDB(t)
	server := providerServer(t, pool, "success")
	const n = 16
	start := make(chan struct{})
	replies := make(chan providerReply, n)
	for range n {
		go func() {
			<-start
			replies <- sendMessage(t.Context(), server, "same", providerEmail)
		}()
	}
	close(start)
	var id string
	created := 0
	for range n {
		r := <-replies
		if r.code == 202 {
			created++
		}
		if id == "" {
			id = r.id
		}
		if r.err != nil || r.id == "" || r.id != id || (r.code != 202 && r.code != 200) {
			t.Errorf("unexpected response %+v", r)
		}
	}
	if created != 1 {
		t.Errorf("expected one acceptance, got %d", created)
	}
	assertSQL(t, db, "SELECT count(*)=1 AND count(accepted_at)=1 FROM mock_provider_keys")
	assertSQL(t, db, "SELECT count(*)=16 AND count(*) FILTER (WHERE outcome='replay')=15 FROM mock_provider_attempts")
	other := sendMessage(t.Context(), server, "another", providerEmail)
	if other.code != 202 || other.id == id || other.id == "" {
		t.Fatal("different key should create an independent acceptance")
	}
}

func TestMockProviderStorageFailure(t *testing.T) {
	db, pool := providerDB(t)
	server := providerServer(t, pool, "success")
	if _, err := db.Exec(t.Context(), "ALTER TABLE mock_provider_attempts ADD CONSTRAINT fail_attempt CHECK(false)"); err != nil {
		t.Fatal(err)
	}
	if r := sendMessage(t.Context(), server, "key", providerSMS); r.code != 503 || r.id != "" {
		t.Fatal("missing unavailable response")
	}
	assertSQL(t, db, "SELECT count(*)=0 FROM mock_provider_keys")
	if _, err := db.Exec(t.Context(), "ALTER TABLE mock_provider_attempts DROP CONSTRAINT fail_attempt"); err != nil {
		t.Fatal(err)
	}
	if r := sendMessage(t.Context(), server, "key", providerSMS); r.code != 202 || r.id == "" {
		t.Fatal("retry failed")
	}
}
