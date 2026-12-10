package job

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/stocks"
	"stock-sense-api/internal/store/queries"
)

type DailyBarsResult struct {
	Symbols, Requests, BarsSaved, WithoutBars int
}

// dailyBarBatchSize is how many symbols go in one Alpaca bars request.
var dailyBarBatchSize = 100

// UpdateDailyBars tops up daily bars for every symbol that already has some (viewed, later also the watchlist):
// from each symbol's newest stored day, which is rewritten with final values, to 15 minutes ago (free SIP limit).
// It stops at the first provider error; batches saved before it stay saved, and a rerun is safe.
func UpdateDailyBars(ctx context.Context, db *pgxpool.Pool, source BarSource, now time.Time) (DailyBarsResult, error) {
	stored, err := queries.New(db).NewestDailyBarDates(ctx)
	if err != nil {
		return DailyBarsResult{}, err
	}
	result := DailyBarsResult{Symbols: len(stored)}
	end := now.Add(-15 * time.Minute)
	for batch := range slices.Chunk(stored, dailyBarBatchSize) {
		// Rows come oldest newest-date first, so batch[0] sets the start; the others just re-save a few final bars.
		// The date at 00:00 UTC is before Alpaca's New York-midnight stamp, so that day's bar is included.
		start := batch[0].Newest.Time
		symbols := make([]string, len(batch))
		for index, row := range batch {
			symbols[index] = row.Symbol
		}
		barsBySymbol, err := source.DailyBars(ctx, symbols, start, end)
		result.Requests++
		if err != nil {
			return result, err
		}
		for _, symbol := range symbols {
			bars := barsBySymbol[symbol]
			if len(bars) == 0 {
				result.WithoutBars++
				continue
			}
			if err := stocks.SaveDailyBars(ctx, db, symbol, bars); err != nil {
				return result, err
			}
			result.BarsSaved += len(bars)
		}
	}
	return result, nil
}
