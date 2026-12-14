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
	Symbols, Batches, BarsChanged, WithoutBars int
	// Unfilled are watchlist stocks with no stored bars that still got none; the next run asks again.
	Unfilled []string
}

// dailyBarBatchSize is how many symbols go in one Alpaca bars request.
var dailyBarBatchSize = 100

// UpdateDailyBars fetches the full daily history, up to 15 minutes ago (free SIP limit), of every symbol that
// has stored bars (viewed or in the watchlist) and of watchlist stocks whose backfill on add failed.
// Fetching everything each time is what corrects older bars after a split; only changed days are written.
// It stops at the first provider error; batches saved before it stay saved, and a rerun is safe.
func UpdateDailyBars(ctx context.Context, db *pgxpool.Pool, source BarSource, now time.Time) (DailyBarsResult, error) {
	store := queries.New(db)
	stored, err := store.SymbolsWithDailyBars(ctx)
	if err != nil {
		return DailyBarsResult{}, err
	}
	missing, err := store.WatchlistSymbolsWithoutBars(ctx)
	if err != nil {
		return DailyBarsResult{}, err
	}
	symbols := slices.Concat(missing, stored)
	result := DailyBarsResult{Symbols: len(symbols)}
	for batch := range slices.Chunk(symbols, dailyBarBatchSize) {
		barsBySymbol, err := source.DailyBars(ctx, batch, stocks.HistoryStart(now), now.Add(-15*time.Minute))
		result.Batches++
		if err != nil {
			return result, err
		}
		for _, symbol := range batch {
			bars := barsBySymbol[symbol]
			if len(bars) == 0 {
				result.WithoutBars++
				if slices.Contains(missing, symbol) {
					result.Unfilled = append(result.Unfilled, symbol)
				}
				continue
			}
			changed, err := stocks.SaveDailyBars(ctx, db, symbol, bars)
			if err != nil {
				return result, err
			}
			result.BarsChanged += int(changed)
		}
	}
	return result, nil
}
