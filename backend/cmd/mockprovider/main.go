package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smartcampaigncomposer/internal/database"
	"smartcampaigncomposer/internal/httpapi"
	"smartcampaigncomposer/internal/mockprovider"
)

func main() {
	config, err := mockprovider.Configure(os.Getenv("MOCK_PROVIDER_SCENARIO"), os.Getenv("MOCK_PROVIDER_DELAY_MS"))
	if err != nil {
		log.Fatal(err)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		log.Fatal("invalid database configuration")
	}
	defer pool.Close()
	store := database.MockProviderStore{DB: pool, Config: config}
	server := &http.Server{
		Addr:              ":8080",
		Handler:           httpapi.NewMockProvider(store.Record, config.Delay),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      45 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("Mock provider listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
