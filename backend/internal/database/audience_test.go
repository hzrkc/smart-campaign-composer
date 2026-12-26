package database

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"smartcampaigncomposer/internal/segment"
)

const sampleRule = `{"city":"İstanbul","events":[
 {"type":"add_to_cart","operator":"exists","days":30},
 {"type":"purchase","operator":"not_exists","days":30}
]}`

func TestSeedAudience(t *testing.T) {
	db, url := testDatabase(t)
	ctx := t.Context()
	if err := Setup(ctx, url); err != nil {
		t.Fatal(err)
	}
	var anchor time.Time
	if err := db.QueryRow(ctx, "SELECT seeded_at FROM seed_runs WHERE name='demo-v1'").Scan(&anchor); err != nil {
		t.Fatal(err)
	}
	rule, err := segment.Parse([]byte(sampleRule))
	if err != nil {
		t.Fatal(err)
	}
	store := AudienceStore{DB: db}
	got, err := store.Count(ctx, rule, anchor)
	// Independent consent breakdown: 8 neither, 25 email only, 20 SMS only, 51 both.
	if err != nil || got.Reach != (segment.Reach{Matched: 104, SMS: 71, Email: 76}) {
		t.Fatalf("reach: %+v, %v", got, err)
	}

	for _, tc := range []struct {
		name, raw string
		at        time.Time
		want      []int64
	}{
		{"original brief", sampleRule, anchor, []int64{1, 2, 3, 4, 8, 9, 12}},
		{"sub-microsecond offset", sampleRule, anchor.Add(999 * time.Nanosecond), []int64{1, 2, 3, 4, 8, 9, 12}},
		{"just outside lower bound", sampleRule, anchor.Add(time.Microsecond), []int64{1, 2, 3, 4, 9, 12}},
		{"at event time", `{"events":[{"type":"view_product","operator":"exists","days":1}]}`, anchor.Add(-11 * segment.Day), []int64{1}},
		{"future event", `{"events":[{"type":"view_product","operator":"exists","days":1}]}`, anchor.Add(-11*segment.Day - time.Microsecond), nil},
		{"no events is a valid negative match", `{"events":[{"type":"purchase","operator":"not_exists","days":30}]}`, anchor, []int64{1, 2, 3, 4, 7, 8, 9, 10, 11, 12}},
		{"purchase between 7 and 30 days", `{"events":[{"type":"purchase","operator":"not_exists","days":7},{"type":"purchase","operator":"exists","days":30}]}`, anchor, []int64{6}},
		{"city alone", `{"city":"Ankara"}`, anchor, []int64{10}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := segment.Parse([]byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			sql, args, err := matchingUsers(parsed, tc.at)
			if err != nil {
				t.Fatal(err)
			}
			// Compare exact identities for the twelve hand-authored examples.
			rows, err := db.Query(ctx, "SELECT id FROM ("+sql+") AS matched WHERE id<=12 ORDER BY id", args...)
			if err != nil {
				t.Fatal(err)
			}
			ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
			if err != nil || !slices.Equal(ids, tc.want) {
				t.Fatalf("got %v, want %v, err %v", ids, tc.want, err)
			}
		})
	}

	// User 12 has SMS consent but no phone. Dropping email contact must
	// reduce only email reach, leaving the match and SMS counts unchanged.
	if _, err := db.Exec(ctx, "UPDATE users SET email='   ' WHERE id=12"); err != nil {
		t.Fatal(err)
	}
	got, err = store.Count(ctx, rule, anchor)
	if err != nil || got.Reach != (segment.Reach{Matched: 104, SMS: 71, Email: 75}) {
		t.Fatalf("missing address: %+v, %v", got, err)
	}
	got, err = store.Count(ctx, segment.Rule{City: "O'Connor"}, anchor)
	if err != nil || got.Reach != (segment.Reach{}) {
		t.Fatalf("unknown city: %+v, %v", got, err)
	}
}

func TestMissingDestinationsScanAsFalse(t *testing.T) {
	db, url := testDatabase(t)
	ctx := t.Context()
	if err := Setup(ctx, url); err != nil {
		t.Fatal(err)
	}
	// Both users opted into both channels. User 12 already lacks a phone.
	if _, err := db.Exec(ctx, "UPDATE users SET email = NULL WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	query, args, err := matchingUsers(segment.Rule{City: "İstanbul"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var sms1, email1, sms12, email12 bool
	err = db.QueryRow(ctx, "SELECT sms, email FROM ("+query+") AS matched WHERE id = 1", args...).Scan(&sms1, &email1)
	if err != nil || !sms1 || email1 {
		t.Errorf("missing email: sms=%t email=%t err=%v", sms1, email1, err)
	}
	err = db.QueryRow(ctx, "SELECT sms, email FROM ("+query+") AS matched WHERE id = 12", args...).Scan(&sms12, &email12)
	if err != nil || sms12 || !email12 {
		t.Errorf("missing phone: sms=%t email=%t err=%v", sms12, email12, err)
	}
}

func TestQueryNormalizesWindowBeforeBinding(t *testing.T) {
	at := time.Date(2026, 4, 1, 3, 0, 0, 123456999, time.FixedZone("UTC+3", 3*60*60))
	start := time.Date(2025, 4, 1, 0, 0, 0, 123456000, time.UTC)
	end := time.Date(2026, 4, 1, 0, 0, 0, 123456000, time.UTC)
	rule := segment.Rule{Events: []segment.Condition{{Type: "purchase", Operator: segment.Exists, Days: 365}}}
	_, args, err := matchingUsers(rule, at)
	if err != nil || len(args) != 3 || args[0] != end || args[2] != start {
		t.Fatalf("expected UTC microsecond bounds for a 365-day window, got %v, %v", args, err)
	}
}

func TestOnlyBoundValuesAndValidatedRules(t *testing.T) {
	at := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	rule, err := segment.Parse([]byte(sampleRule))
	if err != nil {
		t.Fatal(err)
	}
	sql, args, err := matchingUsers(rule, at)
	if err != nil || strings.Contains(sql, "İstanbul") || strings.Contains(sql, "add_to_cart") || strings.Contains(sql, "purchase") || len(args) != 6 {
		t.Fatalf("unexpected query: %s %v %v", sql, args, err)
	}
	if _, _, err := matchingUsers(rule, time.Time{}); err == nil {
		t.Fatal("accepted zero reference time")
	}
	rule.Events[0].Operator = "unsupported"
	if _, _, err := matchingUsers(rule, at); err == nil {
		t.Fatal("accepted unvalidated Go rule")
	}
}
