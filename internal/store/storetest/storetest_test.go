package storetest

import (
	"context"
	"testing"
)

func TestTestPoolIsolated(t *testing.T) {
	pool := Pool(t)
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
