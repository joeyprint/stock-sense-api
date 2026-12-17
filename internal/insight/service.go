package insight

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/sync/errgroup"
	"google.golang.org/genai"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/stocks"
	"stock-sense-api/internal/store/queries"
)

// Generator is the AI call (provider.Gemini); tests pass a fake.
type Generator interface {
	Generate(ctx context.Context, prompt string, schema *genai.Schema) (string, provider.Usage, error)
}

// NewsSource is the Finnhub news calls.
type NewsSource interface {
	CompanyNews(ctx context.Context, symbol string, from, to time.Time, limit int) ([]provider.News, error)
	GeneralNews(ctx context.Context, limit int) ([]provider.News, error)
}

// SignalSource is the chart signal of internal/stocks.
type SignalSource interface {
	DaySignal(ctx context.Context, symbol string) (day stocks.DaySignal, found bool, providerErr, err error)
	DaySignals(ctx context.Context, symbols []string) (map[string]stocks.DaySignal, error)
}

const (
	viewWriteTimeout = 20 * time.Second // the stock page waits this long for a first-view insight
	jobParallelCalls = 5
	newsDaysBack     = 2 // company news from two days before the trading day
)

var errNoAI = errors.New("GEMINI_API_KEY not set")

type Service struct {
	db      queries.DBTX
	ai      Generator // nil: nothing new is written, stored insights are still served
	news    NewsSource
	signals SignalSource
	now     func() time.Time
}

func NewService(db queries.DBTX, ai Generator, news NewsSource, signals SignalSource) *Service {
	return &Service{db: db, ai: ai, news: news, signals: signals, now: time.Now}
}

// Stock returns the insight of symbol's latest finished trading day, writing it now when missing.
// When writing fails it returns the newest older insight marked stale, or nil. nil also means the
// stock has no signal yet. problems are provider failures to log; err is ErrSymbolNotFound or the database.
func (service *Service) Stock(ctx context.Context, symbol string) (insight *Stock, problems []error, err error) {
	store := queries.New(service.db)
	row, err := store.GetActiveSymbol(ctx, symbol)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, stocks.ErrSymbolNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	day, found, providerErr, err := service.signals.DaySignal(ctx, symbol)
	if providerErr != nil {
		problems = append(problems, providerErr)
	}
	if err != nil || !found {
		return nil, problems, err
	}
	stored, err := service.newest(ctx, symbol, day.Signal.AsOfDate)
	if err != nil || (stored != nil && !stored.Stale) {
		return stored, problems, err
	}
	writeCtx, cancel := context.WithTimeout(ctx, viewWriteTimeout)
	defer cancel()
	written, err := service.write(writeCtx, symbol, row.Name, day)
	if err == nil {
		return written, problems, nil
	}
	if ctx.Err() != nil { // the client left; not an AI failure
		return nil, problems, ctx.Err()
	}
	return stored, append(problems, fmt.Errorf("insight %s: %w", symbol, err)), nil
}

// newest is the stock's newest insight on or before day (stale when older than day), or nil.
func (service *Service) newest(ctx context.Context, symbol, day string) (*Stock, error) {
	date, err := dateOf(day)
	if err != nil {
		return nil, err
	}
	row, err := queries.New(service.db).NewestInsight(ctx, queries.NewestInsightParams{Symbol: symbol, UpTo: date})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	insight := &Stock{Symbol: row.Symbol, AsOfDate: dateString(row.AsOfDate), CreatedAt: row.CreatedAt.Time.UTC(),
		Signal:        Signal{Score: int(row.Score), Label: signals.Label(row.Label), PreviousLabel: labelOrNil(row.PreviousLabel)},
		ChangePercent: row.ChangePercent, Importance: Importance(row.Importance), Summary: row.Summary}
	insight.Stale = insight.AsOfDate < day
	if err := json.Unmarshal(row.Points, &insight.Points); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.News, &insight.News); err != nil {
		return nil, err
	}
	return insight, nil
}

// write asks the AI for symbol's insight of day, stores it and returns it as stored.
func (service *Service) write(ctx context.Context, symbol, name string, day stocks.DaySignal) (*Stock, error) {
	if service.ai == nil {
		return nil, errNoAI
	}
	asOf, err := dateOf(day.Signal.AsOfDate)
	if err != nil {
		return nil, err
	}
	news, err := service.news.CompanyNews(ctx, symbol, asOf.Time.AddDate(0, 0, -newsDaysBack), service.now(), maxNewsSent)
	if err != nil {
		return nil, err
	}
	text, usage, err := service.ai.Generate(ctx, stockPrompt(symbol, name, day.Signal, day.ChangePercent, news), stockSchema)
	if err != nil {
		return nil, err
	}
	summary, points, importance, picked, err := checkStock(text, news, day.Signal.Daily.Label)
	if err != nil {
		return nil, err
	}
	pointsJSON, _ := json.Marshal(points) // plain strings and structs cannot fail to marshal
	newsJSON, _ := json.Marshal(picked)
	if _, err := queries.New(service.db).SaveInsight(ctx, queries.SaveInsightParams{
		Symbol: symbol, AsOfDate: asOf, Model: provider.GeminiModel, Score: int32(day.Signal.Daily.Score),
		Label: string(day.Signal.Daily.Label), ChangePercent: day.ChangePercent, Importance: string(importance),
		Summary: summary, Points: pointsJSON, News: newsJSON,
		InputTokens: int32(usage.InputTokens), OutputTokens: int32(usage.OutputTokens),
	}); err != nil {
		return nil, err
	}
	return service.newest(ctx, symbol, day.Signal.AsOfDate) // as stored: a parallel first view may have won
}

// JobResult counts what WriteWatchlist did; Failures holds one error per failed stock.
type JobResult struct {
	Written, Skipped, NoSignal int
	Failures                   []error
}

// WriteWatchlist writes the missing insights of active watchlist stocks, at most 5 AI calls at once.
// A failed stock is reported in Failures, never as err; err is the database or the signal query.
func (service *Service) WriteWatchlist(ctx context.Context) (result JobResult, err error) {
	rows, err := queries.New(service.db).ListWatchlist(ctx)
	if err != nil {
		return result, err
	}
	names := map[string]string{}
	var symbols []string
	for _, row := range rows {
		if row.Active {
			names[row.Symbol] = row.Name
			symbols = append(symbols, row.Symbol)
		}
	}
	days, err := service.signals.DaySignals(ctx, symbols)
	if err != nil {
		return result, err
	}
	var mutex sync.Mutex
	count := func(written bool, failure error) {
		mutex.Lock()
		defer mutex.Unlock()
		switch {
		case failure != nil:
			result.Failures = append(result.Failures, failure)
		case written:
			result.Written++
		default:
			result.Skipped++
		}
	}
	var group errgroup.Group
	group.SetLimit(jobParallelCalls)
	for _, symbol := range symbols {
		day, found := days[symbol]
		if !found {
			result.NoSignal++
			continue
		}
		group.Go(func() error {
			stored, err := service.newest(ctx, symbol, day.Signal.AsOfDate)
			if err == nil && stored != nil && !stored.Stale {
				count(false, nil)
				return nil
			}
			if err == nil {
				_, err = service.write(ctx, symbol, names[symbol], day)
			}
			if err != nil {
				count(false, fmt.Errorf("insight %s: %w", symbol, err))
			} else {
				count(true, nil)
			}
			return nil
		})
	}
	_ = group.Wait() // the goroutines never return an error
	return result, nil
}

// WriteMarket writes the market insight of the latest trading day unless it exists.
// shortcut: the day comes from watchlist bars, so an empty watchlist writes none; fine for one user.
func (service *Service) WriteMarket(ctx context.Context) (written bool, err error) {
	day, err := service.latestDay(ctx)
	if err != nil || !day.Valid {
		return false, err
	}
	store := queries.New(service.db)
	if newest, err := store.NewestMarketInsight(ctx); err == nil && newest.AsOfDate.Time.Equal(day.Time) {
		return false, nil
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if service.ai == nil {
		return false, errNoAI
	}
	news, err := service.news.GeneralNews(ctx, maxMarketNewsSent)
	if err != nil {
		return false, err
	}
	text, usage, err := service.ai.Generate(ctx, marketPrompt(news), marketSchema)
	if err != nil {
		return false, err
	}
	items, err := checkMarket(text, news)
	if err != nil {
		return false, err
	}
	itemsJSON, _ := json.Marshal(items)
	saved, err := store.SaveMarketInsight(ctx, queries.SaveMarketInsightParams{AsOfDate: day, Model: provider.GeminiModel,
		Items: itemsJSON, InputTokens: int32(usage.InputTokens), OutputTokens: int32(usage.OutputTokens)})
	return saved == 1, err
}

// Market returns the newest market insight, or nil when none was ever written.
func (service *Service) Market(ctx context.Context) (*Market, error) {
	row, err := queries.New(service.db).NewestMarketInsight(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	day, err := service.latestDay(ctx)
	if err != nil {
		return nil, err
	}
	market := &Market{AsOfDate: dateString(row.AsOfDate), CreatedAt: row.CreatedAt.Time.UTC(),
		Stale: day.Valid && row.AsOfDate.Time.Before(day.Time)}
	return market, json.Unmarshal(row.Items, &market.Items)
}

// Ranked returns one page of the watchlist's newest insights, ranked (see rank).
func (service *Service) Ranked(ctx context.Context, page, pageSize int) (Page, error) {
	rows, err := queries.New(service.db).WatchlistInsights(ctx)
	if err != nil {
		return Page{}, err
	}
	day, err := service.latestDay(ctx)
	if err != nil {
		return Page{}, err
	}
	items := make([]Ranked, 0, len(rows))
	for position, row := range rows {
		items = append(items, Ranked{Symbol: row.Symbol, Name: row.Name, AsOfDate: dateString(row.AsOfDate),
			CreatedAt: row.CreatedAt.Time.UTC(), Stale: day.Valid && row.AsOfDate.Time.Before(day.Time),
			Signal:        Signal{Score: int(row.Score), Label: signals.Label(row.Label), PreviousLabel: labelOrNil(row.PreviousLabel)},
			ChangePercent: row.ChangePercent, Importance: Importance(row.Importance), Summary: row.Summary, position: position})
	}
	rank(items)
	result := Page{Page: page, PageSize: pageSize, Total: len(items), TotalPages: (len(items) + pageSize - 1) / pageSize}
	start := min((page-1)*pageSize, len(items)) // at most 50 watchlist stocks, so paging in Go is fine
	result.Items = items[start:min(start+pageSize, len(items))]
	return result, nil
}

// latestDay is the newest finished trading day among watchlist stocks; invalid when none.
func (service *Service) latestDay(ctx context.Context) (pgtype.Date, error) {
	before := stocks.FirstUnfinishedDate(service.now())
	return queries.New(service.db).NewestWatchlistBarDate(ctx, pgtype.Date{Time: before, Valid: true})
}

func dateOf(day string) (pgtype.Date, error) {
	parsed, err := time.Parse(time.DateOnly, day)
	return pgtype.Date{Time: parsed, Valid: err == nil}, err
}

func dateString(date pgtype.Date) string { return date.Time.Format(time.DateOnly) }

func labelOrNil(label string) *signals.Label {
	if label == "" {
		return nil
	}
	value := signals.Label(label)
	return &value
}
