package job

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/storetest"
)

type fakeBarSource struct {
	barsBySymbol map[string][]provider.Bar
	err          error
	batches      [][]string
	starts, ends []time.Time
}

func (fake *fakeBarSource) DailyBars(_ context.Context, symbols []string, start, end time.Time) (map[string][]provider.Bar, error) {
	fake.batches = append(fake.batches, symbols)
	fake.starts, fake.ends = append(fake.starts, start), append(fake.ends, end)
	return fake.barsBySymbol, fake.err
}

// dailyBars makes one bar per day ending on Dec 5, oldest first, with close × volume = dollarVolumes[i].
func dailyBars(dollarVolumes ...float64) []provider.Bar {
	bars := make([]provider.Bar, len(dollarVolumes))
	lastDay := time.Date(2026, 12, 5, 5, 0, 0, 0, time.UTC)
	for index, dollarVolume := range dollarVolumes {
		bars[index] = provider.Bar{Time: lastDay.AddDate(0, 0, index-len(dollarVolumes)+1), Close: 1, Volume: dollarVolume}
	}
	return bars
}

func storedDollarVolumes(t *testing.T, db *pgxpool.Pool) map[string]*float64 {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT symbol, avg_dollar_volume::float8 FROM symbols`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	bySymbol := map[string]*float64{}
	for rows.Next() {
		var symbol string
		var value *float64
		if err := rows.Scan(&symbol, &value); err != nil {
			t.Fatal(err)
		}
		bySymbol[symbol] = value
	}
	return bySymbol
}

func TestAverageDollarVolumeUsesLatest20Bars(t *testing.T) {
	// 5 old bars worth 1,000 each, then 20 recent bars worth 10 each: only the recent ones count.
	values := make([]float64, 0, 25)
	for range 5 {
		values = append(values, 1000)
	}
	for range 20 {
		values = append(values, 10)
	}
	bars := dailyBars(values...)
	bars[0], bars[24] = bars[24], bars[0] // out of order on purpose
	if average := averageDollarVolume(bars); average != 10 {
		t.Fatalf("average = %v, want 10", average)
	}
	if average := averageDollarVolume(dailyBars(4, 8)); average != 6 {
		t.Fatalf("young symbol average = %v, want 6", average)
	}
}

func TestUpdateDollarVolume(t *testing.T) {
	db := storetest.Pool(t)
	microsoft := provider.Asset{Symbol: "MSFT", Name: "Microsoft", Exchange: "NASDAQ", Tradable: true}
	syncWith(t, db, apple, spyETF, microsoft)
	if _, err := db.Exec(context.Background(), `UPDATE symbols SET avg_dollar_volume = 5 WHERE symbol = 'MSFT'`); err != nil {
		t.Fatal(err)
	}

	barBatchSize = 2
	t.Cleanup(func() { barBatchSize = 1000 })
	source := &fakeBarSource{barsBySymbol: map[string][]provider.Bar{
		"AAPL": dailyBars(100, 300),
		"SPY":  dailyBars(50),
	}}
	result, err := UpdateDollarVolume(context.Background(), db, source, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if result != (DollarVolumeResult{Symbols: 3, Updated: 2, WithoutBars: 1}) || len(source.batches) != 2 {
		t.Fatalf("result = %+v, batches = %v", result, source.batches)
	}
	stored := storedDollarVolumes(t, db)
	if *stored["AAPL"] != 200 || *stored["SPY"] != 50 || *stored["MSFT"] != 5 {
		t.Fatalf("stored = AAPL %v, SPY %v, MSFT %v (MSFT had no bars and keeps 5)", *stored["AAPL"], *stored["SPY"], *stored["MSFT"])
	}

	// A provider error on any batch leaves every value as it was.
	failing := &fakeBarSource{err: errors.New("alpaca bars: status 500")}
	if _, err := UpdateDollarVolume(context.Background(), db, failing, time.Now()); err == nil {
		t.Fatal("want an error")
	}
	if after := storedDollarVolumes(t, db); *after["AAPL"] != 200 || *after["SPY"] != 50 || *after["MSFT"] != 5 {
		t.Fatalf("values changed after a provider error: %v", after)
	}
}
