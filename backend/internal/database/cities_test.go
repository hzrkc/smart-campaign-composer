package database

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
)

func TestCityCatalog(t *testing.T) {
	db, url := testDatabase(t)
	ctx := t.Context()
	if err := Setup(ctx, url); err != nil {
		t.Fatal(err)
	}
	store := AudienceStore{DB: db}
	cities, err := store.Cities(ctx)
	slices.Sort(cities)
	if err != nil || !slices.Equal(cities, []string{"Ankara", "Antalya", "Bursa", "İstanbul", "İzmir"}) {
		t.Fatalf("unexpected city catalog: %v, %v", cities, err)
	}
	if _, err := (AudienceStore{}).Cities(ctx); err == nil {
		t.Error("missing database returned a catalog")
	}
}

func TestDraftRechecksCityCatalogAndPersonalization(t *testing.T) {
	db, url := testDatabase(t)
	ctx := t.Context()
	if err := Setup(ctx, url); err != nil {
		t.Fatal(err)
	}
	store := AudienceStore{DB: db}
	provider, err := generation.NewProvider("mock", "", "")
	if err != nil {
		t.Fatal(err)
	}
	service := &generation.Service{Provider: provider, Cities: store.Cities, Recipients: store.Recipients}
	router := httpapi.NewRouter(health.Checker{}, store.Count, store.Recipients, service, nil)
	check := func(want string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/drafts/generate", strings.NewReader(`{"brief":"Istanbul için hatırlatma gönder."}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != 200 || !strings.Contains(body, want) ||
			strings.Contains(body, "event: complete") != (want == "event: complete") {
			t.Fatalf("expected %s, got %s", want, body)
		}
	}
	check("event: complete")
	if _, err := db.Exec(ctx, "UPDATE users SET first_name=repeat('x',161) WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	check("invalid_content")
	if _, err := db.Exec(ctx, "UPDATE users SET sms_opt_in=false WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	check("event: complete")
	if _, err := db.Exec(ctx, "UPDATE users SET city='Istanbul' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	check("unsupported_or_ambiguous_city")
}
