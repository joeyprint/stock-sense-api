package queries_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"stock-sense-api/internal/store/queries"
	"stock-sense-api/internal/store/storetest"
)

func day(value string) pgtype.Date {
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return pgtype.Date{Time: parsed, Valid: true}
}

func saveInsight(t *testing.T, store *queries.Queries, symbol, asOfDate, label string) int64 {
	t.Helper()
	written, err := store.SaveInsight(context.Background(), queries.SaveInsightParams{
		Symbol: symbol, AsOfDate: day(asOfDate), Model: "test", Label: label, Importance: "LOW",
		Summary: label + " " + asOfDate, Points: []byte(`[]`), News: []byte(`[]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	return written
}

func TestInsights(t *testing.T) {
	db := storetest.Pool(t)
	ctx := context.Background()
	_, err := db.Exec(ctx, `
		INSERT INTO symbols (symbol, name, exchange, active) VALUES
		('NVDA', 'NVIDIA', 'NASDAQ', true), ('META', 'Meta', 'NASDAQ', true),
		('KO', 'Coca-Cola', 'NYSE', true), ('GONE', 'Gone', 'NYSE', false), ('LATE', 'Late', 'NYSE', true);
		INSERT INTO watchlist_items (symbol, position) VALUES ('META', 0), ('NVDA', 1), ('GONE', 2), ('LATE', 3);
		INSERT INTO daily_bars (symbol, date, open, high, low, close, volume) VALUES
		('NVDA', '2026-12-14', 1, 1, 1, 1, 1), ('NVDA', '2026-12-15', 1, 1, 1, 1, 1),
		('KO', '2026-12-16', 1, 1, 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	store := queries.New(db)
	saveInsight(t, store, "NVDA", "2026-12-11", "ADD")
	saveInsight(t, store, "NVDA", "2026-12-12", "HOLD")
	saveInsight(t, store, "NVDA", "2026-12-15", "CAUTION")
	saveInsight(t, store, "META", "2026-12-15", "ADD")
	saveInsight(t, store, "GONE", "2026-12-15", "HOLD")

	t.Run("one row per stock and day", func(t *testing.T) {
		if written := saveInsight(t, store, "NVDA", "2026-12-15", "ADD"); written != 0 {
			t.Errorf("second save wrote %d rows", written)
		}
		row, err := store.NewestInsight(ctx, queries.NewestInsightParams{Symbol: "NVDA", UpTo: day("2026-12-15")})
		if err != nil {
			t.Fatal(err)
		}
		if row.Label != "CAUTION" {
			t.Errorf("first row should win, got %s", row.Label)
		}
	})

	t.Run("newest on or before a day, with previous label", func(t *testing.T) {
		for _, testCase := range []struct{ upTo, asOfDate, label, previous string }{
			{"2026-12-16", "2026-12-15", "CAUTION", "HOLD"},
			{"2026-12-14", "2026-12-12", "HOLD", "ADD"},
			{"2026-12-11", "2026-12-11", "ADD", ""},
		} {
			row, err := store.NewestInsight(ctx, queries.NewestInsightParams{Symbol: "NVDA", UpTo: day(testCase.upTo)})
			if err != nil {
				t.Fatal(err)
			}
			if got := row.AsOfDate.Time.Format(time.DateOnly); got != testCase.asOfDate || row.Label != testCase.label || row.PreviousLabel != testCase.previous {
				t.Errorf("up to %s: got %s %s prev %q", testCase.upTo, got, row.Label, row.PreviousLabel)
			}
		}
	})

	t.Run("watchlist: newest per active stock in order", func(t *testing.T) {
		rows, err := store.WatchlistInsights(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 || rows[0].Symbol != "META" || rows[1].Symbol != "NVDA" {
			t.Fatalf("got %+v", rows)
		}
		if rows[0].PreviousLabel != "" || rows[1].Label != "CAUTION" || rows[1].PreviousLabel != "HOLD" || rows[1].Name != "NVIDIA" {
			t.Errorf("got %+v", rows)
		}
	})

	t.Run("market: one row per day, newest", func(t *testing.T) {
		for _, asOfDate := range []string{"2026-12-12", "2026-12-15", "2026-12-15"} {
			if _, err := store.SaveMarketInsight(ctx, queries.SaveMarketInsightParams{AsOfDate: day(asOfDate), Model: "test", Items: []byte(`[]`)}); err != nil {
				t.Fatal(err)
			}
		}
		row, err := store.NewestMarketInsight(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got := row.AsOfDate.Time.Format(time.DateOnly); got != "2026-12-15" {
			t.Errorf("got %s", got)
		}
	})

	t.Run("newest watchlist bar before a day", func(t *testing.T) {
		newest, err := store.NewestWatchlistBarDate(ctx, day("2026-12-15"))
		if err != nil {
			t.Fatal(err)
		}
		// KO's bar on the 16th is not in the watchlist; NVDA's 15th is not before the 15th.
		if got := newest.Time.Format(time.DateOnly); got != "2026-12-14" {
			t.Errorf("got %s", got)
		}
	})
}
