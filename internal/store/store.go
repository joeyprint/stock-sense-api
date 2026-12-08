// Package store owns the PostgreSQL connection and migrations.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	Pool *pgxpool.Pool
}

func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return &Store{Pool: pool}, nil
}

func (store *Store) Close() { store.Pool.Close() }

func (store *Store) Ping(ctx context.Context) error { return store.Pool.Ping(ctx) }

// Migrate runs goose with the embedded SQL files. cmd is "up", "down" or "status".
func Migrate(ctx context.Context, url, cmd string) error {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return err
	}
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer func(sqlDB *sql.DB) { _ = sqlDB.Close() }(sqlDB)
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.RunContext(ctx, cmd, sqlDB, "migrations")
}
