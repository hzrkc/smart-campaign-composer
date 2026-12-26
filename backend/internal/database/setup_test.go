package database

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Use a fresh schema per test, even if the test container is reused.
func testDatabase(t *testing.T) (*pgx.Conn, string) {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("PostgreSQL integration tests require TEST_DATABASE_URL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != "/composer_test" {
		t.Fatal("expected a dedicated composer_test database")
	}
	schema := "test_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	conn, err := pgx.Connect(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := conn.Exec(t.Context(), "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	return conn, u.String()
}

func assertSQL(t *testing.T, conn *pgx.Conn, query string) {
	t.Helper()
	var ok bool
	if err := conn.QueryRow(t.Context(), query).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Errorf("expected true: %s", query)
	}
}

func TestSetupPreservesDataAndConsent(t *testing.T) {
	db, url := testDatabase(t)
	ctx := t.Context()
	if err := Setup(ctx, url); err != nil {
		t.Fatal(err)
	}
	assertSQL(t, db, "SELECT count(*) = 3000 FROM users")
	assertSQL(t, db, "SELECT count(*) = 4996 FROM user_events")
	assertSQL(t, db, `SELECT first_name = 'Çağrı' AND city = 'İstanbul' AND sms_opt_in AND email_opt_in
		FROM users WHERE id = 1`)
	assertSQL(t, db, `SELECT array_agg(id ORDER BY id) = ARRAY[1,2]::bigint[]
		FROM users WHERE id <= 4 AND sms_opt_in`)
	assertSQL(t, db, `SELECT array_agg(id ORDER BY id) = ARRAY[1,3]::bigint[]
		FROM users WHERE id <= 4 AND email_opt_in`)
	assertSQL(t, db, "SELECT NOT EXISTS (SELECT FROM user_events WHERE user_id = 11)")
	assertSQL(t, db, "SELECT phone IS NULL AND sms_opt_in FROM users WHERE id = 12")
	assertSQL(t, db, `SELECT occurred_at = seeded_at - interval '720 hours'
		FROM user_events CROSS JOIN seed_runs WHERE user_id = 8 AND event_type = 'add_to_cart'`)
	assertSQL(t, db, `SELECT array_agg(event_type ORDER BY occurred_at) = ARRAY['purchase', 'add_to_cart']
		FROM user_events WHERE user_id = 6`)

	if _, err := db.Exec(ctx, `UPDATE users SET sms_opt_in = false WHERE id = 1;
		CREATE TEMP TABLE previous_events AS TABLE user_events`); err != nil {
		t.Fatal(err)
	}
	if err := Setup(ctx, url); err != nil {
		t.Fatal(err)
	}
	assertSQL(t, db, "SELECT NOT sms_opt_in AND email_opt_in FROM users WHERE id = 1")
	assertSQL(t, db, "SELECT count(*) = 3000 FROM users")
	assertSQL(t, db, "SELECT count(*) = 1 FROM seed_runs")
	assertSQL(t, db, `SELECT NOT EXISTS (
		(TABLE user_events EXCEPT TABLE previous_events)
		UNION ALL
		(TABLE previous_events EXCEPT TABLE user_events)
	)`)
}

func TestFailedSeedRollsBackMarkerAndCanRetry(t *testing.T) {
	db, url := testDatabase(t)
	ctx := t.Context()
	if err := migrateSchema(url); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO users(id, first_name, city) VALUES (3000, 'Existing', 'Ankara')`); err != nil {
		t.Fatal(err)
	}
	var conflict *pgconn.PgError
	if err := Setup(ctx, url); !errors.As(err, &conflict) || conflict.Code != "23505" {
		t.Fatalf("expected a unique constraint failure, got %v", err)
	}
	assertSQL(t, db, "SELECT count(*) = 0 FROM seed_runs")
	assertSQL(t, db, "SELECT count(*) = 1 AND min(first_name) = 'Existing' FROM users")
	if _, err := db.Exec(ctx, "DELETE FROM users WHERE id = 3000"); err != nil {
		t.Fatal(err)
	}
	if err := Setup(ctx, url); err != nil {
		t.Fatal(err)
	}
	assertSQL(t, db, "SELECT count(*) = 3000 FROM users")
}

func TestEventConstraints(t *testing.T) {
	db, url := testDatabase(t)
	if err := Setup(t.Context(), url); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		userID int
		event  string
		code   string
	}{
		{1, "unsupported", "23514"},  // Check violation.
		{99999, "purchase", "23503"}, // Foreign key violation.
	} {
		_, err := db.Exec(t.Context(),
			"INSERT INTO user_events (user_id, event_type, occurred_at) VALUES ($1, $2, now())",
			tc.userID, tc.event)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != tc.code {
			t.Errorf("event %q for %d: expected %s, got %v", tc.event, tc.userID, tc.code, err)
		}
	}
}

func TestConcurrentSetup(t *testing.T) {
	db, url := testDatabase(t)
	ctx := t.Context()
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- Setup(ctx, url) }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	assertSQL(t, db, "SELECT count(*) = 1 FROM seed_runs")
	assertSQL(t, db, "SELECT count(*) = 3000 FROM users")
	assertSQL(t, db, "SELECT count(*) = 4996 FROM user_events")
}
