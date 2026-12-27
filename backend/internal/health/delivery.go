package health

import (
	"context"
	"errors"
	"net/http"
)

type Probe func(context.Context) error

type Delivery struct {
	Worker   Probe
	Provider Probe
	Redis    Probe
}

type Services struct {
	Worker   bool `json:"worker"`
	Provider bool `json:"provider"`
	Redis    bool `json:"redis"`
}

// Keep delivery diagnostics separate from API readiness. In particular a
// stalled provider cannot hide the last successful worker heartbeat.
func (d Delivery) Check(ctx context.Context) Services {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	probes := []Probe{d.Worker, d.Provider, d.Redis}
	type result struct {
		index int
		ok    bool
	}
	done := make(chan result, len(probes))
	for i, p := range probes {
		go func() { done <- result{i, p != nil && p(ctx) == nil} }()
	}
	var status Services
	targets := []*bool{&status.Worker, &status.Provider, &status.Redis}
	for range probes {
		select {
		case r := <-done:
			*targets[r.index] = r.ok
		case <-ctx.Done():
			return status
		}
	}
	return status
}

func ProviderProbe(url string) Probe {
	client := &http.Client{Timeout: Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusNoContent {
			return errors.New("provider unavailable")
		}
		return nil
	}
}
