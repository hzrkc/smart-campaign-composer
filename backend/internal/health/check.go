package health

import (
	"context"
	"time"
)

const Timeout = time.Second

type Checker struct {
	Postgres func(context.Context) error
	Redis    func(context.Context) error
}

type Checks struct {
	Postgres bool `json:"postgres"`
	Redis    bool `json:"redis"`
}

// Check gives both dependencies the same deadline. A late ping must not
// block the response or prevent reporting the other dependency's result.
func (c Checker) Check(ctx context.Context) Checks {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	var checks Checks
	done := make(chan Checks, 2)
	go func() { done <- Checks{Postgres: c.Postgres(ctx) == nil} }()
	go func() { done <- Checks{Redis: c.Redis(ctx) == nil} }()
	for range 2 {
		select {
		case result := <-done:
			checks.Postgres = checks.Postgres || result.Postgres
			checks.Redis = checks.Redis || result.Redis
		case <-ctx.Done():
			return checks
		}
	}
	return checks
}
