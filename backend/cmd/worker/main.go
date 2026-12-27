package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"smartcampaigncomposer/internal/database"
	"smartcampaigncomposer/internal/delivery"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	url, addr := os.Getenv("DATABASE_URL"), os.Getenv("REDIS_ADDR")
	if url == "" || addr == "" {
		log.Fatal("DATABASE_URL and REDIS_ADDR are required")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		log.Fatal("invalid worker database configuration")
	}
	defer pool.Close()
	cache := redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1, DialerRetries: 1,
		ContextTimeoutEnabled: true, DialTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second})
	defer cache.Close()
	w := delivery.Worker{
		Queue: database.DeliveryStore{DB: pool},
		// Availability guard only. Shared pacing is a separate milestone.
		Ready: func(ctx context.Context) error {
			ping, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			return cache.Ping(ping).Err()
		},
		Send: delivery.NewSender("http://mock-provider:8080/messages"),
	}
	log.Print("Worker started for local mock delivery")
	w.Run(ctx, func(err error) {
		if errors.Is(err, delivery.ErrLeaseLost) {
			log.Print("Delivery lease lost")
			return
		}
		log.Print("Worker step failed, polling will resume")
	})
}
