package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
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
	queue := database.DeliveryStore{DB: pool}
	pacer := delivery.Pacer{Redis: cache}
	var nextBeat time.Time
	w := delivery.Worker{
		Queue: queue,
		Observe: func(channel string, r delivery.Result) {
			level := slog.LevelInfo
			if r.Outcome != "accepted" {
				level = slog.LevelWarn
			}
			slog.Log(ctx, level, "Delivery attempt recorded", "channel", channel, "outcome", r.Outcome, "http_status", r.Status)
		},
		Acquire: pacer.Acquire,
		Available: func(ctx context.Context) (delivery.Channels, error) {
			ping, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			if time.Now().After(nextBeat) {
				if err := queue.Beat(ping); err != nil {
					return delivery.Channels{}, err
				}
				nextBeat = time.Now().Add(3 * time.Second)
			}
			return pacer.Available(ping)
		},
		Send: delivery.NewSender("http://mock-provider:8080/messages"),
	}
	log.Print("Worker started for local mock delivery")
	w.Run(ctx, reportFailure)
}

func reportFailure(err error) {
	reason := "dependency_failure"
	switch {
	case errors.Is(err, delivery.ErrLeaseLost):
		reason = "lease_lost"
	case errors.Is(err, context.DeadlineExceeded):
		reason = "timeout"
	}
	slog.Error("Worker step failed", "reason", reason)
}
