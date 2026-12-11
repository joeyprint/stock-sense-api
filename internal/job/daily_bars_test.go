package job

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/storetest"
)

// bar is a daily bar as Alpaca stamps it: midnight New York (05:00 UTC in winter).
func bar(date string, close, volume float64) provider.Bar {
	day, _ := time.Parse(time.DateOnly, date)
	return provider.Bar{Time: day.Add(5 * time.Hour), Open: close, High: close, Low: close, Close: close, Volume: volume}
}

func storedVolumes(t *testing.T, db *pgxpool.Pool) map[string]int64 {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT symbol || ' ' || date::text, volume FROM daily_bars`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	volumes := map[string]int64{}
	for rows.Next() {
		var key string
		var volume int64
		if err := rows.Scan(&key, &volume); err != nil {
			t.Fatal(err)
		}
		volumes[key] = volume
	}
	return volumes
}

func TestUpdateDailyBars(t *testing.T) {
	ctx := context.Background()
	db := storetest.Pool(t)
	if _, err := db.Exec(ctx, `INSERT INTO symbols (symbol, name, exchange) VALUES
		('AAPL', 'Apple', 'NASDAQ'), ('NVDA', 'NVIDIA', 'NASDAQ'), ('SPY', 'SPDR', 'ARCA'), ('TQQQ', 'ProShares', 'NASDAQ');
		INSERT INTO daily_bars (symbol, date, open, high, low, close, volume) VALUES
		('SPY', '2026-12-03', 1, 1, 1, 1, 1), ('SPY', '2026-12-04', 1, 1, 1, 1, 1),
		('AAPL', '2026-12-08', 1, 1, 1, 1, 1), ('NVDA', '2026-12-08', 1, 1, 1, 1, 100)`); err != nil {
		t.Fatal(err)
	}
	defer func(size int) { dailyBarBatchSize = size }(dailyBarBatchSize)
	dailyBarBatchSize = 2
	now := time.Date(2026, 12, 9, 22, 30, 0, 0, time.UTC) // Bangkok 05:30, after the close
	source := &fakeBarSource{barsBySymbol: map[string][]provider.Bar{
		"SPY":  {bar("2026-12-04", 2, 50), bar("2026-12-07", 2, 60), bar("2026-12-08", 2, 70), bar("2026-12-09", 2, 80)},
		"NVDA": {bar("2026-12-08", 130, 500), bar("2026-12-09", 128, 400)},
	}}

	result, err := UpdateDailyBars(ctx, db, source, now)
	if err != nil {
		t.Fatal(err)
	}
	// TQQQ has no stored bars, so it is never asked for; AAPL is asked but Alpaca returns nothing.
	if !slices.Equal(source.batches[0], []string{"SPY", "AAPL"}) || !slices.Equal(source.batches[1], []string{"NVDA"}) {
		t.Fatalf("batches %v, want [SPY AAPL] then [NVDA]", source.batches)
	}
	if !source.starts[0].Equal(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)) || !source.starts[1].Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) ||
		!source.ends[0].Equal(now.Add(-15*time.Minute)) {
		t.Fatalf("starts %v ends %v", source.starts, source.ends)
	}
	if !reflect.DeepEqual(result, DailyBarsResult{Symbols: 3, Requests: 2, BarsSaved: 6, WithoutBars: 1}) {
		t.Fatalf("result %+v", result)
	}
	volumes := storedVolumes(t, db)
	if volumes["NVDA 2026-12-08"] != 500 || volumes["NVDA 2026-12-09"] != 400 || volumes["SPY 2026-12-04"] != 50 || volumes["SPY 2026-12-09"] != 80 || len(volumes) != 8 {
		t.Fatalf("stored %v: want the newest day rewritten and new days added, 8 rows", volumes)
	}

	t.Run("second run adds nothing", func(t *testing.T) {
		if _, err := UpdateDailyBars(ctx, db, source, now); err != nil {
			t.Fatal(err)
		}
		if got := len(storedVolumes(t, db)); got != 8 {
			t.Fatalf("%d rows, want 8", got)
		}
	})

	t.Run("provider error stops the run", func(t *testing.T) {
		failing := &fakeBarSource{err: errors.New("alpaca bars: status 429")}
		result, err := UpdateDailyBars(ctx, db, failing, now)
		if err == nil || result.Requests != 1 || len(storedVolumes(t, db)) != 8 {
			t.Fatalf("err %v, result %+v", err, result)
		}
	})
}

func TestUpdateDailyBarsBackfillsWatchlist(t *testing.T) {
	ctx := context.Background()
	db := storetest.Pool(t)
	// AMD and NEWCO are in the watchlist with no bars (backfill on add failed); NVDA has bars.
	if _, err := db.Exec(ctx, `WITH listed AS (INSERT INTO symbols (symbol, name, exchange) VALUES
		('AMD', 'AMD', 'NASDAQ'), ('NEWCO', 'New Co', 'NYSE'), ('NVDA', 'NVIDIA', 'NASDAQ'))
		INSERT INTO watchlist_items (symbol, position) VALUES ('AMD', 0), ('NEWCO', 1), ('NVDA', 2)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO daily_bars (symbol, date, open, high, low, close, volume) VALUES ('NVDA', '2026-12-08', 1, 1, 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 22, 30, 0, 0, time.UTC)
	source := &fakeBarSource{barsBySymbol: map[string][]provider.Bar{
		"AMD":  {bar("2024-12-10", 140, 900), bar("2026-12-09", 150, 1000)},
		"NVDA": {bar("2026-12-09", 128, 400)},
	}}

	result, err := UpdateDailyBars(ctx, db, source, now)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(source.batches[0], []string{"AMD", "NEWCO"}) || !slices.Equal(source.batches[1], []string{"NVDA"}) {
		t.Fatalf("batches %v, want watchlist backfill [AMD NEWCO] then [NVDA]", source.batches)
	}
	if !source.starts[0].Equal(time.Date(2024, 12, 9, 0, 0, 0, 0, time.UTC)) || !source.starts[1].Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("starts %v, want 2 years back for the backfill and the newest day for NVDA", source.starts)
	}
	if !reflect.DeepEqual(result, DailyBarsResult{Symbols: 3, Requests: 2, BarsSaved: 3, WithoutBars: 1, Unfilled: []string{"NEWCO"}}) {
		t.Fatalf("result %+v", result)
	}
	volumes := storedVolumes(t, db)
	if volumes["AMD 2024-12-10"] != 900 || volumes["AMD 2026-12-09"] != 1000 {
		t.Fatalf("stored %v: AMD not backfilled", volumes)
	}
}
