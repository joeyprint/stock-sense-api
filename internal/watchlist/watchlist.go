// Package watchlist keeps the single user's list of stocks and their order.
package watchlist

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"stock-sense-api/internal/stocks"
	"stock-sense-api/internal/store/queries"
)

// MaxItems caps the list; B6 fetches every item's quote in one provider request.
const MaxItems = 50

var (
	ErrSymbolNotFound = errors.New("no active symbol")
	ErrFull           = errors.New("watchlist is full")
)

// Item is one listed stock. Active is false once sync-symbols marks the stock inactive,
// so the client can show it as delisted and offer to remove it.
type Item struct {
	Symbol   string    `json:"symbol"`
	Name     string    `json:"name"`
	Exchange string    `json:"exchange"`
	Type     string    `json:"type"`
	Active   bool      `json:"active"`
	Position int32     `json:"position"`
	AddedAt  time.Time `json:"addedAt"`
}

// Database is the pool: queries plus transactions.
type Database interface {
	queries.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Service struct {
	db        Database
	dailyBars stocks.DailyBarSource
	now       func() time.Time
}

func NewService(db Database, dailyBars stocks.DailyBarSource) *Service {
	return &Service{db: db, dailyBars: dailyBars, now: time.Now}
}

func (service *Service) List(ctx context.Context) ([]Item, error) {
	rows, err := queries.New(service.db).ListWatchlist(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, watchlistRow(row).toItem())
	}
	return items, nil
}

// Add puts symbol at the end of the list. created is false when it was already listed.
// A stock with no stored daily bars is backfilled after the add; a provider failure there
// is returned as providerErr and does not undo the add (update-daily-bars retries it).
func (service *Service) Add(ctx context.Context, symbol string) (item Item, created bool, providerErr, err error) {
	err = pgx.BeginFunc(ctx, service.db, func(tx pgx.Tx) error {
		store := queries.New(tx)
		if err := store.LockWatchlist(ctx); err != nil {
			return err
		}
		existing, err := store.GetWatchlistItem(ctx, symbol)
		if err == nil {
			item = watchlistRow(existing).toItem()
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := store.GetActiveSymbol(ctx, symbol); errors.Is(err, pgx.ErrNoRows) {
			return ErrSymbolNotFound
		} else if err != nil {
			return err
		}
		count, err := store.CountWatchlist(ctx)
		if err != nil {
			return err
		}
		if count >= MaxItems {
			return ErrFull
		}
		if err := store.AddWatchlistItem(ctx, symbol); err != nil {
			return err
		}
		added, err := store.GetWatchlistItem(ctx, symbol)
		item, created = watchlistRow(added).toItem(), true
		return err
	})
	if err != nil || !created {
		return item, created, nil, err
	}
	newest, err := queries.New(service.db).NewestDailyBarDate(ctx, symbol)
	if err != nil || newest.Valid {
		return item, created, nil, err
	}
	providerErr, err = stocks.RefreshDailyBars(ctx, service.db, service.dailyBars, symbol, service.now())
	return item, created, providerErr, err
}

// Remove deletes symbol from the list; a symbol not listed is not an error.
func (service *Service) Remove(ctx context.Context, symbol string) error {
	return queries.New(service.db).RemoveWatchlistItem(ctx, symbol)
}

// watchlistRow is the shape both list and get queries return.
type watchlistRow queries.GetWatchlistItemRow

func (row watchlistRow) toItem() Item {
	return Item{Symbol: row.Symbol, Name: row.Name, Exchange: row.Exchange, Type: row.Type, Active: row.Active,
		Position: row.Position, AddedAt: row.AddedAt.Time.UTC()}
}
