// Package watchlist keeps the single user's list of stocks and their order.
package watchlist

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/stocks"
	"stock-sense-api/internal/store/queries"
)

// MaxItems caps the list; it equals the largest page, so one page can always hold every item.
const MaxItems = 50

var (
	ErrSymbolNotFound = errors.New("no active symbol")
	ErrFull           = errors.New("watchlist is full")
)

// Item is one listed stock. Active is false once sync-symbols marks the stock inactive,
// so the client can show it as delisted and offer to remove it.
type Item struct {
	Symbol   string         `json:"symbol"`
	Name     string         `json:"name"`
	Exchange string         `json:"exchange"`
	Type     string         `json:"type"`
	Active   bool           `json:"active"`
	Position int32          `json:"position"`
	AddedAt  time.Time      `json:"addedAt"`
	Quote    *stocks.Quote  `json:"quote"`  // null when inactive or without price data
	Signal   *signals.Brief `json:"signal"` // daily rating; null when inactive or under 60 finished days
}

// Page is one page of the list, quoted; Listing is the whole list, quoted (the reorder answer).
type Page struct {
	Items      []Item        `json:"items"`
	Page       int           `json:"page"`
	PageSize   int           `json:"pageSize"`
	Total      int           `json:"total"`
	TotalPages int           `json:"totalPages"`
	Source     stocks.Source `json:"source"`
}

type Listing struct {
	Items  []Item        `json:"items"`
	Source stocks.Source `json:"source"`
}

// QuoteSource prices active symbols; *stocks.Service in production, a fake in tests.
type QuoteSource interface {
	Quotes(ctx context.Context, symbols []string) (map[string]*stocks.Quote, stocks.Source, []error, error)
	Signals(ctx context.Context, symbols []string) (map[string]*signals.Signal, error)
}

// Database is the pool: queries plus transactions.
type Database interface {
	queries.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Service struct {
	db        Database
	dailyBars stocks.DailyBarSource
	quotes    QuoteSource
	now       func() time.Time
}

func NewService(db Database, dailyBars stocks.DailyBarSource, quotes QuoteSource) *Service {
	return &Service{db: db, dailyBars: dailyBars, quotes: quotes, now: time.Now}
}

// List returns page (from 1) of pageSize items with quotes for that page only.
// providerErr joins quote failures (the page is still answered); err is a database failure.
func (service *Service) List(ctx context.Context, page, pageSize int) (result Page, providerErr, err error) {
	items, err := service.items(ctx)
	if err != nil {
		return Page{}, nil, err
	}
	result = Page{Page: page, PageSize: pageSize, Total: len(items), TotalPages: (len(items) + pageSize - 1) / pageSize}
	start := min((page-1)*pageSize, len(items)) // the list holds at most 50, so paging in Go is fine
	result.Items = items[start:min(start+pageSize, len(items))]
	result.Source, providerErr, err = service.quote(ctx, result.Items)
	return result, providerErr, err
}

func (service *Service) items(ctx context.Context) ([]Item, error) {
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

// quote fills Quote and Signal on the active items. Signals read the bars Quotes just refreshed.
func (service *Service) quote(ctx context.Context, items []Item) (source stocks.Source, providerErr, err error) {
	var symbols []string
	for _, item := range items {
		if item.Active {
			symbols = append(symbols, item.Symbol)
		}
	}
	quotes, source, providerErrs, err := service.quotes.Quotes(ctx, symbols)
	if err != nil {
		return stocks.Source{}, nil, err
	}
	signalsBySymbol, err := service.quotes.Signals(ctx, symbols)
	if err != nil {
		return stocks.Source{}, nil, err
	}
	for index := range items {
		if items[index].Active {
			items[index].Quote = quotes[items[index].Symbol]
			items[index].Signal = signalsBySymbol[items[index].Symbol].Brief()
		}
	}
	return source, errors.Join(providerErrs...), nil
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
	if err != nil {
		return Item{}, false, nil, err
	}
	if created {
		if providerErr, err = service.backfill(ctx, symbol); err != nil {
			return Item{}, false, nil, err
		}
	}
	items := []Item{item}
	_, quoteErr, err := service.quote(ctx, items)
	return items[0], created, errors.Join(providerErr, quoteErr), err
}

// backfill stores the daily bar history of a stock that has none yet.
func (service *Service) backfill(ctx context.Context, symbol string) (providerErr, err error) {
	newest, err := queries.New(service.db).NewestDailyBarDate(ctx, symbol)
	if err != nil || newest.Valid {
		return nil, err
	}
	return stocks.RefreshDailyBars(ctx, service.db, service.dailyBars, symbol, service.now())
}

// MismatchError says how a reorder list differs from the stored watchlist.
type MismatchError struct {
	Missing, Extra, Repeated []string
}

func (mismatch *MismatchError) Error() string {
	var parts []string
	for _, part := range []struct {
		label   string
		symbols []string
	}{{"missing", mismatch.Missing}, {"extra", mismatch.Extra}, {"repeated", mismatch.Repeated}} {
		if len(part.symbols) > 0 {
			parts = append(parts, part.label+" "+strings.Join(part.symbols, ", "))
		}
	}
	return fmt.Sprintf("symbols must list every watchlist symbol once: %s", strings.Join(parts, "; "))
}

// Reorder sets each listed symbol's position to its index in symbols, which must hold every
// listed symbol exactly once; otherwise it returns *MismatchError and changes nothing.
// It answers the whole list, quoted.
func (service *Service) Reorder(ctx context.Context, symbols []string) (listing Listing, providerErr, err error) {
	err = pgx.BeginFunc(ctx, service.db, func(tx pgx.Tx) error {
		store := queries.New(tx)
		if err := store.LockWatchlist(ctx); err != nil {
			return err
		}
		stored, err := store.WatchlistSymbols(ctx)
		if err != nil {
			return err
		}
		if mismatch := compare(stored, symbols); mismatch != nil {
			return mismatch
		}
		return store.ReorderWatchlist(ctx, symbols)
	})
	if err != nil {
		return Listing{}, nil, err
	}
	if listing.Items, err = service.items(ctx); err != nil {
		return Listing{}, nil, err
	}
	listing.Source, providerErr, err = service.quote(ctx, listing.Items)
	return listing, providerErr, err
}

// compare returns nil when sent holds every stored symbol exactly once.
func compare(stored, sent []string) *MismatchError {
	mismatch := &MismatchError{}
	seen := map[string]bool{}
	for _, symbol := range sent {
		switch {
		case seen[symbol]:
			if !slices.Contains(mismatch.Repeated, symbol) {
				mismatch.Repeated = append(mismatch.Repeated, symbol)
			}
		case !slices.Contains(stored, symbol):
			mismatch.Extra = append(mismatch.Extra, symbol)
		}
		seen[symbol] = true
	}
	for _, symbol := range stored {
		if !seen[symbol] {
			mismatch.Missing = append(mismatch.Missing, symbol)
		}
	}
	slices.Sort(mismatch.Missing)
	if len(mismatch.Missing)+len(mismatch.Extra)+len(mismatch.Repeated) == 0 {
		return nil
	}
	return mismatch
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
