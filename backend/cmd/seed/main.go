package main

import (
	"context"
	"log"
	"os"
	"time"

	"smartcampaigncomposer/internal/database"
)

func main() {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := database.Setup(ctx, url); err != nil {
		log.Fatal(err)
	}
	log.Print("Database schema and demo data are ready")
}
