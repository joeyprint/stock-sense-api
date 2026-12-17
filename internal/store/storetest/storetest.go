// Package storetest gives database tests a freshly migrated, throwaway schema.
package storetest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"stock-sense-api/internal/store"
)

// Pool migrates a fresh schema and drops it after the test, so tests never
// touch the dev tables. Skips under -short (make test) or when DATABASE_URL is unset.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("database test: run make test-all")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	schema := fmt.Sprintf("test_%d", time.Now().UnixNano())
	// pg_trgm lives in public so every test schema resolves its operator classes. go test runs packages
	// in parallel, and two CREATE EXTENSION IF NOT EXISTS on a fresh database can still collide, so a
	// transaction-scoped advisory lock lets one package create it at a time.
	for _, statement := range []string{
		"BEGIN", "SELECT pg_advisory_xact_lock(4213)", "CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public", "COMMIT",
		"CREATE SCHEMA " + schema,
	} {
		if _, err := admin.Exec(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close(ctx)
	})

	testURL, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	query := testURL.Query()
	query.Set("search_path", schema+",public")
	testURL.RawQuery = query.Encode()

	// Goose finds its version table through search_path; unqualified it would see
	// public.goose_db_version, skip every migration and leave tests on the dev tables.
	goose.SetTableName(schema + ".goose_db_version")
	t.Cleanup(func() { goose.SetTableName("goose_db_version") })
	if err := store.Migrate(ctx, testURL.String(), "up"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, testURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
