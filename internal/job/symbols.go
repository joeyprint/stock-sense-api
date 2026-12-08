package job

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/queries"
)

// AssetSource is what SyncSymbols needs from Alpaca; tests pass a fake.
type AssetSource interface {
	Assets(ctx context.Context) ([]provider.Asset, error)
}

type SyncResult struct {
	Upserted, SkippedOTC, Deactivated int
}

// usableAssets drops OTC assets: the SIP feed we use has no prices for them.
func usableAssets(assets []provider.Asset) (kept []provider.Asset, otcCount int) {
	for _, asset := range assets {
		if asset.Exchange == "OTC" {
			otcCount++
			continue
		}
		kept = append(kept, asset)
	}
	return kept, otcCount
}

// SyncSymbols upserts every usable Alpaca asset and marks stored symbols that are
// gone as inactive, in one transaction. It never deletes rows and never touches type.
func SyncSymbols(ctx context.Context, db *pgxpool.Pool, source AssetSource) (SyncResult, error) {
	assets, err := source.Assets(ctx)
	if err != nil {
		return SyncResult{}, err
	}
	kept, otcCount := usableAssets(assets)
	result := SyncResult{SkippedOTC: otcCount}

	tx, err := db.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	symbolQueries := queries.New(tx)
	activeCount, err := symbolQueries.CountActiveSymbols(ctx)
	if err != nil {
		return result, err
	}
	// A short list means a provider glitch; applying it would deactivate most of the market.
	if len(kept) == 0 || int64(len(kept))*2 < activeCount {
		return result, fmt.Errorf("refusing sync: %d usable assets but %d symbols active", len(kept), activeCount)
	}

	incoming := queries.UpsertSymbolsParams{
		Symbols:      make([]string, len(kept)),
		Names:        make([]string, len(kept)),
		Exchanges:    make([]string, len(kept)),
		Tradable:     make([]bool, len(kept)),
		Fractionable: make([]bool, len(kept)),
	}
	for index, asset := range kept {
		incoming.Symbols[index] = asset.Symbol
		incoming.Names[index] = asset.Name
		incoming.Exchanges[index] = asset.Exchange
		incoming.Tradable[index] = asset.Tradable
		incoming.Fractionable[index] = asset.Fractionable
	}

	upserted, err := symbolQueries.UpsertSymbols(ctx, incoming)
	if err != nil {
		return result, fmt.Errorf("upsert symbols: %w", err)
	}
	result.Upserted = int(upserted)

	deactivated, err := symbolQueries.DeactivateMissingSymbols(ctx, incoming.Symbols)
	if err != nil {
		return result, fmt.Errorf("deactivate symbols: %w", err)
	}
	result.Deactivated = int(deactivated)

	return result, tx.Commit(ctx)
}
