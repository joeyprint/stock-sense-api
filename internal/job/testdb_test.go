package job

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

// testPool migrates a fresh schema and drops it after the test, so tests never
// touch the dev tables. Skips under -short (make test) or when DATABASE_URL is unset.
func testPool(t *testing.T) *pgxpool.Pool {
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
	// pg_trgm lives in public so every test schema resolves its operator classes.
	for _, statement := range []string{"CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public", "CREATE SCHEMA " + schema} {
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

func TestTestPoolIsolated(t *testing.T) {
	pool := testPool(t)
	var currentSchema, tableSchema string
	err := pool.QueryRow(context.Background(), `SELECT current_schema(), pg_namespace.nspname
		FROM pg_class JOIN pg_namespace ON pg_namespace.oid = pg_class.relnamespace
		WHERE pg_class.oid = 'symbols'::regclass`).Scan(&currentSchema, &tableSchema)
	if err != nil {
		t.Fatal(err)
	}
	if currentSchema == "public" || tableSchema != currentSchema {
		t.Fatalf("symbols resolves to schema %q, test schema is %q", tableSchema, currentSchema)
	}
}
