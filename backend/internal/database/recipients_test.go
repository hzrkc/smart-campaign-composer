package database

import (
	"testing"
	"time"

	"smartcampaigncomposer/internal/content"
	"smartcampaigncomposer/internal/segment"
)

func TestRecipientsMatchReach(t *testing.T) {
	db, url := testDatabase(t)
	ctx := t.Context()
	if err := Setup(ctx, url); err != nil {
		t.Fatal(err)
	}
	// Only the first four hand-authored consent combinations and the missing phone case.
	if _, err := db.Exec(ctx, `UPDATE users SET city='Fixture' WHERE id IN (1,2,3,4,12)`); err != nil {
		t.Fatal(err)
	}
	store := AudienceStore{DB: db}
	rule := segment.Rule{City: "Fixture"}
	at := time.Now()
	check := func(want ...content.Recipient) {
		t.Helper()
		rows, err := store.Recipients(ctx, rule, at)
		if err != nil || len(rows) != len(want) {
			t.Fatalf("recipient rows: %+v, %v", rows, err)
		}
		expected := make(map[content.Recipient]bool)
		for _, r := range want {
			expected[r] = true
		}
		for _, r := range rows {
			if !expected[r] {
				t.Fatalf("unexpected or repeated row: %+v", r)
			}
			delete(expected, r)
		}
		reach, err := store.Count(ctx, rule, at)
		report := content.Validate(content.Templates{SMS: "A", Subject: "B", Body: "C"}, rows)
		if err != nil || reach.SMS != report.SMS.Reachable || reach.Email != report.Email.Reachable {
			t.Fatalf("inconsistent reach: %+v, %+v, %v", reach, report, err)
		}
	}
	both := content.Recipient{FirstName: "Çağrı", SMS: true, Email: true}
	sms := content.Recipient{FirstName: "İpek", SMS: true}
	email := content.Recipient{FirstName: "Özgür", Email: true}
	noPhone := content.Recipient{FirstName: "Abdülkadir", Email: true}
	check(both, sms, email, noPhone)
	if _, err := db.Exec(ctx, "UPDATE users SET email=NULL WHERE id=1; UPDATE users SET phone=' ' WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	both.Email = false
	check(both, email, noPhone)
	rule.City = "Unknown"
	check()
	if _, err := store.Recipients(ctx, segment.Rule{}, at); err == nil {
		t.Error("accepted empty rule")
	}
	if _, err := store.Recipients(ctx, rule, time.Time{}); err == nil {
		t.Error("accepted missing reference time")
	}
	if _, err := (AudienceStore{}).Recipients(ctx, rule, at); err == nil {
		t.Error("missing database returned empty audience")
	}
	if _, err := (AudienceStore{}).Count(ctx, rule, at); err == nil {
		t.Error("missing database returned zero reach")
	}
}
