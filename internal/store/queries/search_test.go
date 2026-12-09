package queries_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/store/queries"
	"stock-sense-api/internal/store/storetest"
)

// seedSymbols inserts test symbols: symbol, name, avg dollar volume (nil = none), active.
func seedSymbols(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	_, err := db.Exec(context.Background(), `
		INSERT INTO symbols (symbol, name, exchange, active, avg_dollar_volume) VALUES
		('APP',   'Applovin Corporation Class A Common Stock', 'NASDAQ', true,  100),
		('APPF',  'AppFolio, Inc. Class A Common Stock',       'NASDAQ', true,  50),
		('APPX',  'Tradr 2X Long APP Daily ETF',               'BATS',   true,  500),
		('APPN',  'Appian Corporation Class A Common Stock',   'NASDAQ', true,  NULL),
		('AAPL',  'Apple Inc. Common Stock',                   'NASDAQ', true,  9999),
		('APPZ',  'Gone Corp',                                 'NYSE',   false, 99999),
		('NVDA',  'NVIDIA Corporation Common Stock',           'NASDAQ', true,  60000),
		('GLD',   '1% Gold Trust',                             'ARCA',   true,  10),
		('KILO',  '1000 Kilo Mining',                          'NYSE',   true,  10),
		('ABC_D', 'Underscore Test',                           'NYSE',   true,  1),
		('ABCXD', 'Wildcard Bait',                             'NYSE',   true,  1)`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(context.Background(), `INSERT INTO watchlist_items (symbol) VALUES ('APPF')`); err != nil {
		t.Fatal(err)
	}
}

func search(t *testing.T, db *pgxpool.Pool, query string, pageSize, rowOffset int32) []queries.SearchSymbolsRow {
	t.Helper()
	rows, err := queries.New(db).SearchSymbols(context.Background(), queries.SearchSymbolsParams{Query: query, PageSize: pageSize, RowOffset: int64(rowOffset)})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func symbolsOf(rows []queries.SearchSymbolsRow) []string {
	symbols := make([]string, len(rows))
	for index, row := range rows {
		symbols[index] = row.Symbol
	}
	return symbols
}

func TestSearchSymbols(t *testing.T) {
	db := storetest.Pool(t)
	seedSymbols(t, db)

	testCases := []struct {
		name  string
		query string
		want  []string
	}{
		// Exact ticker, then ticker prefix by dollar volume (no value last), then name prefix.
		// APPZ is inactive and never shows.
		{"tiers then dollar volume", "app", []string{"APP", "APPX", "APPF", "APPN", "AAPL"}},
		{"case does not matter", "ApP", []string{"APP", "APPX", "APPF", "APPN", "AAPL"}},
		{"typo in company name", "nvidea", []string{"NVDA"}},
		// 2 characters: no similar-name matching, so only LIKE is tested. As a wildcard
		// "1%" would also match "1000 Kilo Mining".
		{"percent is literal", "1%", []string{"GLD"}},
		{"underscore is literal", "abc_", []string{"ABC_D"}},
		{"nothing matches", "zzzz", []string{}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := symbolsOf(search(t, db, testCase.query, 10, 0)); !slices.Equal(got, testCase.want) {
				t.Fatalf("search %q = %v, want %v", testCase.query, got, testCase.want)
			}
		})
	}
}

func TestSearchSymbolsPagingAndWatchlist(t *testing.T) {
	db := storetest.Pool(t)
	seedSymbols(t, db)

	secondPage := search(t, db, "app", 2, 2)
	if got := symbolsOf(secondPage); !slices.Equal(got, []string{"APPF", "APPN"}) {
		t.Fatalf("page 2 of size 2 = %v", got)
	}
	if secondPage[0].Total != 5 || !secondPage[0].InWatchlist || secondPage[1].InWatchlist {
		t.Fatalf("total / inWatchlist wrong: %+v", secondPage)
	}
	if pastEnd := search(t, db, "app", 10, 10); len(pastEnd) != 0 {
		t.Fatalf("past the end = %v", symbolsOf(pastEnd))
	}
	count, err := queries.New(db).CountSymbolMatches(context.Background(), "app")
	if err != nil || count != 5 {
		t.Fatalf("count = %d, %v; want 5", count, err)
	}
}
