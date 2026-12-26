package database

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed seed.sql
var seedSQL string

// Setup applies schema changes on every run, but loads demo data only once.
func Setup(ctx context.Context, url string) error {
	if err := migrateSchema(url); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}

	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		// The unique key serializes concurrent first runs. A failure rolls
		// back the marker with the data, so a later run can try again.
		result, err := tx.Exec(ctx, "INSERT INTO seed_runs (name) VALUES ('demo-v1') ON CONFLICT DO NOTHING")
		if err != nil || result.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, seedSQL)
		return err
	})
}

func migrateSchema(url string) error {
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		return err
	}
	// golang-migrate selects its pgx v5 driver by URL scheme.
	scheme, address, ok := strings.Cut(url, "://")
	if !ok || (scheme != "postgres" && scheme != "postgresql") {
		return errors.New("expected a PostgreSQL connection URL")
	}
	driverURL := "pgx5://" + address
	m, err := migrate.NewWithSourceInstance("iofs", source, driverURL)
	if err != nil {
		return err
	}
	defer m.Close()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}
