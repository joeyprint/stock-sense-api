package job

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/queries"
)

// BarSource is what UpdateDollarVolume needs from the Alpaca data API; tests pass a fake.
type BarSource interface {
	DailyBars(ctx context.Context, symbols []string, start, end time.Time) (map[string][]provider.Bar, error)
}

type DollarVolumeResult struct {
	Symbols, Updated, WithoutBars int
}

const dollarVolumeDays = 20

// barBatchSize is how many symbols go in one bars request (Alpaca accepted 1,000 in a test).
var barBatchSize = 1000

// averageDollarVolume is the mean of close × volume over the latest dollarVolumeDays bars.
func averageDollarVolume(bars []provider.Bar) float64 {
	bars = slices.Clone(bars)
	slices.SortFunc(bars, func(first, second provider.Bar) int { return first.Time.Compare(second.Time) })
	if len(bars) > dollarVolumeDays {
		bars = bars[len(bars)-dollarVolumeDays:]
	}
	total := 0.0
	for _, bar := range bars {
		total += bar.Close * bar.Volume
	}
	return total / float64(len(bars))
}

// UpdateDollarVolume sets each active symbol's 20-trading-day average dollar volume.
// It fetches every batch before writing, so a provider error changes nothing, and
// symbols without bars keep their previous value.
func UpdateDollarVolume(ctx context.Context, db *pgxpool.Pool, source BarSource, now time.Time) (DollarVolumeResult, error) {
	symbols, err := queries.New(db).ListActiveSymbols(ctx)
	if err != nil {
		return DollarVolumeResult{}, err
	}
	result := DollarVolumeResult{Symbols: len(symbols)}

	// 35 calendar days covers 20 trading days through holidays; ending yesterday keeps
	// clear of the free plan's 15-minute SIP limit.
	start, end := now.AddDate(0, 0, -35), now.AddDate(0, 0, -1)
	incoming := queries.SetDollarVolumesParams{}
	for batch := range slices.Chunk(symbols, barBatchSize) {
		barsBySymbol, err := source.DailyBars(ctx, batch, start, end)
		if err != nil {
			return result, err
		}
		for _, symbol := range batch {
			bars := barsBySymbol[symbol]
			if len(bars) == 0 {
				result.WithoutBars++
				continue
			}
			incoming.Symbols = append(incoming.Symbols, symbol)
			incoming.AvgDollarVolumes = append(incoming.AvgDollarVolumes, averageDollarVolume(bars))
		}
	}

	updated, err := queries.New(db).SetDollarVolumes(ctx, incoming)
	if err != nil {
		return result, fmt.Errorf("set dollar volumes: %w", err)
	}
	result.Updated = int(updated)
	return result, nil
}
