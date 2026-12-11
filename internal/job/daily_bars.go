package job

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/stocks"
	"stock-sense-api/internal/store/queries"
)

type DailyBarsResult struct {
	Symbols, Requests, BarsSaved, WithoutBars int
	// Unfilled are watchlist stocks with no stored bars that still got none; the next run asks again.
	Unfilled []string
}

// dailyBarBatchSize is how many symbols go in one Alpaca bars request.
var dailyBarBatchSize = 100

// UpdateDailyBars tops up daily bars for every symbol that already has some (viewed or in the watchlist):
// from each symbol's newest stored day, which is rewritten with final values, to 15 minutes ago (free SIP limit).
// Watchlist stocks with no bars yet (their backfill on add failed) get 2 years, in their own batches.
// It stops at the first provider error; batches saved before it stay saved, and a rerun is safe.
func UpdateDailyBars(ctx context.Context, db *pgxpool.Pool, source BarSource, now time.Time) (DailyBarsResult, error) {
	store := queries.New(db)
	stored, err := store.NewestDailyBarDates(ctx)
	if err != nil {
		return DailyBarsResult{}, err
	}
	missing, err := store.WatchlistSymbolsWithoutBars(ctx)
	if err != nil {
		return DailyBarsResult{}, err
	}
	backfillStart := pgtype.Date{Time: now.AddDate(-2, 0, 0).UTC().Truncate(24 * time.Hour), Valid: true}
	unfilled := make([]queries.NewestDailyBarDatesRow, len(missing))
	for index, symbol := range missing {
		unfilled[index] = queries.NewestDailyBarDatesRow{Symbol: symbol, Newest: backfillStart}
	}
	result := DailyBarsResult{Symbols: len(stored) + len(missing)}
	end := now.Add(-15 * time.Minute)
	for batch := range slices.Chunk(unfilled, dailyBarBatchSize) {
		empty, err := updateBatch(ctx, db, source, batch, end, &result)
		result.Unfilled = append(result.Unfilled, empty...)
		if err != nil {
			return result, err
		}
	}
	for batch := range slices.Chunk(stored, dailyBarBatchSize) {
		if _, err := updateBatch(ctx, db, source, batch, end, &result); err != nil {
			return result, err
		}
	}
	return result, nil
}

// updateBatch fetches one Alpaca request's worth of symbols and saves their bars; empty lists the symbols that got none.
func updateBatch(ctx context.Context, db *pgxpool.Pool, source BarSource, batch []queries.NewestDailyBarDatesRow, end time.Time, result *DailyBarsResult) (empty []string, err error) {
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
		return nil, err
	}
	for _, symbol := range symbols {
		bars := barsBySymbol[symbol]
		if len(bars) == 0 {
			result.WithoutBars++
			empty = append(empty, symbol)
			continue
		}
		if err := stocks.SaveDailyBars(ctx, db, symbol, bars); err != nil {
			return empty, err
		}
		result.BarsSaved += len(bars)
	}
	return empty, nil
}
