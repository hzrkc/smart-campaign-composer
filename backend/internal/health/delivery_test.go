package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIndependentDeliveryChecks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/live" {
			http.Redirect(w, r, "/live", 302)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	d := Delivery{Worker: func(context.Context) error { return nil }, Provider: ProviderProbe(server.URL + "/live")}
	if got := d.Check(t.Context()); !got.Worker || !got.Provider || got.Redis {
		t.Fatal(got)
	}
	d.Provider = ProviderProbe(server.URL + "/redirect")
	if d.Check(t.Context()).Provider {
		t.Fatal("redirect followed")
	}
	d.Provider = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if got := d.Check(ctx); !got.Worker || got.Provider {
		t.Fatal(got)
	}
}
