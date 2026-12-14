package stocks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/storetest"
)

type fakeDailyBars struct {
	bars        []provider.Bar
	err         error
	start, end  time.Time
	calls       int
	symbolsSent []string
}

func (fake *fakeDailyBars) DailyBars(_ context.Context, symbols []string, start, end time.Time) (map[string][]provider.Bar, error) {
	fake.calls++
	fake.symbolsSent, fake.start, fake.end = symbols, start, end
	if fake.err != nil {
		return nil, fake.err
	}
	return map[string][]provider.Bar{"NVDA": fake.bars}, nil
}

// dailyBar builds a bar stamped like Alpaca's: midnight New York time.
func dailyBar(date string, close, volume float64) provider.Bar {
	day, _ := time.ParseInLocation(time.DateOnly, date, newYork)
	return provider.Bar{Time: day.UTC(), Open: close - 1, High: close + 1, Low: close - 2, Close: close, Volume: volume}
}

type storedBar struct {
	close  float64
	volume int64
}

func storedDailyBars(t *testing.T, db *pgxpool.Pool) map[string]storedBar {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT date::text, close::float8, volume FROM daily_bars WHERE symbol = 'NVDA'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	bars := map[string]storedBar{}
	for rows.Next() {
		var date string
		var bar storedBar
		if err := rows.Scan(&date, &bar.close, &bar.volume); err != nil {
			t.Fatal(err)
		}
		bars[date] = bar
	}
	return bars
}

func TestRefreshDailyBars(t *testing.T) {
	ctx := context.Background()
	db := storetest.Pool(t)
	seedSymbols(t, db)
	now := time.Date(2026, 12, 8, 19, 0, 0, 0, time.UTC) // 14:00 New York, market open

	source := &fakeDailyBars{bars: []provider.Bar{dailyBar("2026-12-04", 138.81, 346613232), dailyBar("2026-12-07", 130.87, 330905669), dailyBar("2026-12-08", 130.10, 120000000)}}
	if providerErr, err := RefreshDailyBars(ctx, db, source, "NVDA", now); err != nil || providerErr != nil {
		t.Fatal(err, providerErr)
	}
	if !source.start.Equal(now.AddDate(-5, 0, 0)) || !source.end.Equal(now.Add(-15*time.Minute)) || source.symbolsSent[0] != "NVDA" {
		t.Fatalf("first call asked %v .. %v for %v, want 5 years back to 15 minutes ago", source.start, source.end, source.symbolsSent)
	}
	if got := storedDailyBars(t, db); len(got) != 3 || got["2026-12-04"] != (storedBar{138.81, 346613232}) {
		t.Fatalf("stored = %+v", got)
	}

	t.Run("later call starts at the newest stored day and updates today's bar", func(t *testing.T) {
		later := now.Add(5 * time.Hour)
		source.bars = []provider.Bar{dailyBar("2026-12-08", 129.86, 231834582)}
		if providerErr, err := RefreshDailyBars(ctx, db, source, "NVDA", later); err != nil || providerErr != nil {
			t.Fatal(err, providerErr)
		}
		wantStart := time.Date(2026, 12, 8, 0, 0, 0, 0, newYork)
		if !source.start.Equal(wantStart) {
			t.Fatalf("start = %v, want %v", source.start, wantStart)
		}
		got := storedDailyBars(t, db)
		if len(got) != 3 || got["2026-12-08"] != (storedBar{129.86, 231834582}) {
			t.Fatalf("stored = %+v, want 3 bars with 12-08 updated", got)
		}
	})

	t.Run("provider failure stores nothing", func(t *testing.T) {
		failing := &fakeDailyBars{err: errors.New("status 403"), bars: []provider.Bar{dailyBar("2026-12-09", 1, 1)}}
		providerErr, err := RefreshDailyBars(ctx, db, failing, "NVDA", now.Add(24*time.Hour))
		if err != nil || providerErr == nil {
			t.Fatalf("err = %v, providerErr = %v", err, providerErr)
		}
		if got := storedDailyBars(t, db); len(got) != 3 {
			t.Fatalf("stored %d bars, want 3", len(got))
		}
	})
}

// BINI's 2021 price after all its reverse splits (checked 14 Dec 2026).
func TestSaveDailyBarsHugeAdjustedPrice(t *testing.T) {
	db := storetest.Pool(t)
	seedSymbols(t, db)
	if _, err := SaveDailyBars(context.Background(), db, "NVDA", []provider.Bar{dailyBar("2021-12-14", 5.147e17, 0)}); err != nil {
		t.Fatal(err)
	}
	if got := storedDailyBars(t, db)["2021-12-14"]; got.close != 5.147e17 {
		t.Fatalf("close = %v, want 5.147e17", got.close)
	}
}
