package job

import (
	"context"
	"errors"
	"reflect"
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
	// SPY's stored history starts later than Alpaca's, as after the move from 2 to 5 years.
	if _, err := db.Exec(ctx, `INSERT INTO symbols (symbol, name, exchange) VALUES
		('AAPL', 'Apple', 'NASDAQ'), ('NVDA', 'NVIDIA', 'NASDAQ'), ('SPY', 'SPDR', 'ARCA'), ('TQQQ', 'ProShares', 'NASDAQ');
		INSERT INTO daily_bars (symbol, date, open, high, low, close, volume) VALUES
		('AAPL', '2026-12-08', 1, 1, 1, 1, 1), ('NVDA', '2026-12-08', 1, 1, 1, 1, 100),
		('SPY', '2026-12-07', 2, 2, 2, 2, 60), ('SPY', '2026-12-08', 2, 2, 2, 2, 70)`); err != nil {
		t.Fatal(err)
	}
	defer func(size int) { dailyBarBatchSize = size }(dailyBarBatchSize)
	dailyBarBatchSize = 2
	now := time.Date(2026, 12, 9, 22, 30, 0, 0, time.UTC) // Bangkok 05:30, after the close
	source := &fakeBarSource{barsBySymbol: map[string][]provider.Bar{
		"NVDA": {bar("2026-12-08", 130, 500), bar("2026-12-09", 128, 400)},
		"SPY":  {bar("2021-12-10", 2, 50), bar("2026-12-07", 2, 60), bar("2026-12-08", 2, 70), bar("2026-12-09", 2, 80)},
	}}

	result, err := UpdateDailyBars(ctx, db, source, now)
	if err != nil {
		t.Fatal(err)
	}
	// TQQQ has no stored bars, so it is never asked for; AAPL is asked but Alpaca returns nothing.
	if !reflect.DeepEqual(source.batches, [][]string{{"AAPL", "NVDA"}, {"SPY"}}) {
		t.Fatalf("batches %v, want [AAPL NVDA] then [SPY]", source.batches)
	}
	for index := range source.starts {
		if !source.starts[index].Equal(now.AddDate(-5, 0, 0)) || !source.ends[index].Equal(now.Add(-15*time.Minute)) {
			t.Fatalf("batch %d asked %v .. %v, want 5 years back to 15 minutes ago", index, source.starts[index], source.ends[index])
		}
	}
	// Changed: both NVDA days, SPY's oldest and newest; SPY's two stored days are the same.
	if !reflect.DeepEqual(result, DailyBarsResult{Symbols: 3, Batches: 2, BarsChanged: 4, WithoutBars: 1}) {
		t.Fatalf("result %+v", result)
	}
	volumes := storedVolumes(t, db)
	if volumes["NVDA 2026-12-08"] != 500 || volumes["NVDA 2026-12-09"] != 400 || volumes["SPY 2021-12-10"] != 50 || volumes["SPY 2026-12-09"] != 80 || len(volumes) != 7 {
		t.Fatalf("stored %v: want the stored day rewritten, older and newer days added, 7 rows", volumes)
	}

	t.Run("second run changes nothing", func(t *testing.T) {
		result, err := UpdateDailyBars(ctx, db, source, now)
		if err != nil {
			t.Fatal(err)
		}
		if result.BarsChanged != 0 || len(storedVolumes(t, db)) != 7 {
			t.Fatalf("result %+v, %d rows, want 0 changed and 7 rows", result, len(storedVolumes(t, db)))
		}
	})

	t.Run("a split restates the older days", func(t *testing.T) {
		split := &fakeBarSource{barsBySymbol: map[string][]provider.Bar{
			"NVDA": {bar("2026-12-08", 13, 5000), bar("2026-12-09", 12.8, 4000), bar("2026-12-10", 12.9, 4100)}, // 10 for 1
		}}
		result, err := UpdateDailyBars(ctx, db, split, now.AddDate(0, 0, 1))
		if err != nil {
			t.Fatal(err)
		}
		var close float64
		if err := db.QueryRow(ctx, `SELECT close::float8 FROM daily_bars WHERE symbol = 'NVDA' AND date = '2026-12-08'`).Scan(&close); err != nil {
			t.Fatal(err)
		}
		if close != 13 || storedVolumes(t, db)["NVDA 2026-12-08"] != 5000 || result.BarsChanged != 3 {
			t.Fatalf("close %v, result %+v, want 13 and 3 changed", close, result)
		}
	})

	t.Run("provider error stops the run", func(t *testing.T) {
		failing := &fakeBarSource{err: errors.New("alpaca bars: status 429")}
		result, err := UpdateDailyBars(ctx, db, failing, now)
		if err == nil || result.Batches != 1 || len(storedVolumes(t, db)) != 8 {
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
	if !reflect.DeepEqual(source.batches, [][]string{{"AMD", "NEWCO", "NVDA"}}) {
		t.Fatalf("batches %v, want the unfilled watchlist stocks together with NVDA", source.batches)
	}
	if !reflect.DeepEqual(result, DailyBarsResult{Symbols: 3, Batches: 1, BarsChanged: 3, WithoutBars: 1, Unfilled: []string{"NEWCO"}}) {
		t.Fatalf("result %+v", result)
	}
	volumes := storedVolumes(t, db)
	if volumes["AMD 2024-12-10"] != 900 || volumes["AMD 2026-12-09"] != 1000 {
		t.Fatalf("stored %v: AMD not backfilled", volumes)
	}
}
