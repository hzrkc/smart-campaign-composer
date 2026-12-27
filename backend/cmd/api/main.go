package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"smartcampaigncomposer/internal/database"
	"smartcampaigncomposer/internal/generation"
	"smartcampaigncomposer/internal/health"
	"smartcampaigncomposer/internal/httpapi"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	handler, closeClients, err := newHandler(os.Getenv("DATABASE_URL"), os.Getenv("REDIS_ADDR"))
	if err != nil {
		return err
	}
	defer closeClients()

	server := &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      75 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("API listening on %s", server.Addr)
	return server.ListenAndServe()
}

func newHandler(databaseURL, redisAddr string) (http.Handler, func(), error) {
	if databaseURL == "" || redisAddr == "" {
		return nil, nil, errors.New("DATABASE_URL and REDIS_ADDR are required")
	}
	provider, err := generation.NewProvider(os.Getenv("LLM_PROVIDER"), os.Getenv("ANTHROPIC_API_KEY"), os.Getenv("ANTHROPIC_MODEL"))
	if err != nil {
		return nil, nil, err
	}
	db, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		return nil, nil, err
	}
	cache := redis.NewClient(&redis.Options{
		Addr:                  redisAddr,
		ContextTimeoutEnabled: true,
		DialTimeout:           health.Timeout,
		ReadTimeout:           health.Timeout,
		WriteTimeout:          health.Timeout,
		DialerRetries:         1,
		MaxRetries:            -1,
	})
	checker := health.Checker{
		Postgres: db.Ping,
		Redis: func(ctx context.Context) error {
			return cache.Ping(ctx).Err()
		},
	}
	audience := database.AudienceStore{DB: db}
	generator := &generation.Service{
		Provider:   generation.WithMockDelay(provider, 350*time.Millisecond),
		Cities:     audience.Cities,
		Recipients: audience.Recipients,
	}
	campaigns := database.CampaignStore{DB: db}
	router := httpapi.NewRouter(checker, audience.Count, audience.Recipients, generator, campaigns.Approve)
	store := database.DeliveryStore{DB: db}
	httpapi.Dashboard{Progress: store.Progress, Metrics: store.Metrics, Services: health.Delivery{
		Worker: store.CheckWorker, Redis: checker.Redis, Provider: health.ProviderProbe("http://mock-provider:8080/live"),
	}}.Register(router)
	return router, func() {
		db.Close()
		_ = cache.Close()
	}, nil
}
