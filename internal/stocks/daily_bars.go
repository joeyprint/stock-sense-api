package stocks

import (
	"context"
	"time"
	_ "time/tzdata" // New York time must work on hosts without a zoneinfo database

	"github.com/jackc/pgx/v5/pgtype"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/queries"
)

// sipDelay: the free Alpaca plan only serves SIP data at least this old.
const sipDelay = 15 * time.Minute

// historyYears of daily bars are kept per symbol. With 2, EMA 200 is still 2% off where the 1Y chart starts.
const historyYears = 5

// HistoryStart is where a symbol's daily bars begin.
func HistoryStart(now time.Time) time.Time {
	return now.AddDate(-historyYears, 0, 0)
}

var newYork = mustLoadLocation("America/New_York")

func mustLoadLocation(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

// DailyBarSource is the Alpaca call RefreshDailyBars needs; tests pass a fake.
type DailyBarSource interface {
	DailyBars(ctx context.Context, symbols []string, start, end time.Time) (map[string][]provider.Bar, error)
}

// RefreshDailyBars stores SIP daily bars for symbol: from HistoryStart when none are stored, otherwise
// from the newest stored date onward, so a bar still forming today is updated to its final
// values on a later call. A provider failure is returned as providerErr and stores nothing;
// err is a database failure.
func RefreshDailyBars(ctx context.Context, db queries.DBTX, source DailyBarSource, symbol string, now time.Time) (providerErr, err error) {
	store := queries.New(db)
	newest, err := store.NewestDailyBarDate(ctx, symbol)
	if err != nil {
		return nil, err
	}
	start := HistoryStart(now)
	if newest.Valid {
		start = time.Date(newest.Time.Year(), newest.Time.Month(), newest.Time.Day(), 0, 0, 0, 0, newYork)
	}
	barsBySymbol, providerErr := source.DailyBars(ctx, []string{symbol}, start, now.Add(-sipDelay))
	if providerErr != nil {
		return providerErr, nil
	}
	_, err = SaveDailyBars(ctx, db, symbol, barsBySymbol[symbol])
	return nil, err
}

// SaveDailyBars upserts Alpaca daily bars for symbol; a stored day is overwritten with the newer values.
// changed counts the days added or rewritten; days with the same values are not written.
func SaveDailyBars(ctx context.Context, db queries.DBTX, symbol string, bars []provider.Bar) (changed int64, err error) {
	if len(bars) == 0 {
		return 0, nil
	}
	params := queries.SaveDailyBarsParams{Symbol: symbol}
	for _, bar := range bars {
		params.Dates = append(params.Dates, tradingDate(bar.Time))
		params.Opens = append(params.Opens, bar.Open)
		params.Highs = append(params.Highs, bar.High)
		params.Lows = append(params.Lows, bar.Low)
		params.Closes = append(params.Closes, bar.Close)
		params.Volumes = append(params.Volumes, int64(bar.Volume))
	}
	return queries.New(db).SaveDailyBars(ctx, params)
}

// tradingDate: Alpaca stamps a daily bar at midnight New York time (05:00Z in winter).
func tradingDate(barTime time.Time) pgtype.Date {
	year, month, day := barTime.In(newYork).Date()
	return pgtype.Date{Time: time.Date(year, month, day, 0, 0, 0, 0, time.UTC), Valid: true}
}
