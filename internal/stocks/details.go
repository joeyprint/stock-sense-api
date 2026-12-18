package stocks

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/store/queries"
)

// ErrSymbolNotFound: the symbol is not stored or no longer active.
var ErrSymbolNotFound = errors.New("symbol not found")

const providerCacheAge = 60 * time.Second

// Details is everything the stock details page shows; field names are the JSON contract.
type Details struct {
	Symbol      string          `json:"symbol"`
	Name        string          `json:"name"`
	Exchange    string          `json:"exchange"`
	Type        string          `json:"type"`
	InWatchlist bool            `json:"inWatchlist"`
	Profile     *Profile        `json:"profile"`
	Price       *Price          `json:"price"`
	Changes     []Change        `json:"changes"`
	Market      *Market         `json:"market"`
	Signal      *signals.Signal `json:"signal"` // null under 60 finished days
	Source      Source          `json:"source"`
}

type Profile struct {
	Industry  *string   `json:"industry"`
	LogoURL   *string   `json:"logoUrl"`
	Website   *string   `json:"website"`
	MarketCap *int64    `json:"marketCap"` // whole US dollars
	IPODate   *string   `json:"ipoDate"`
	AsOfTime  time.Time `json:"asOfTime"`
}

type Price struct {
	Last          float64   `json:"last"`
	Time          time.Time `json:"time"`
	PreviousClose *float64  `json:"previousClose"`
	Extended      *Extended `json:"extended"`
}

// Extended sessions: the newest trade before the open or after the close, shown apart from the header.
const (
	SessionPreMarket  = "PRE_MARKET"
	SessionAfterHours = "AFTER_HOURS"
)

// Extended is the newest pre-market or after-hours trade, compared to the official close the header shows.
type Extended struct {
	Session       string    `json:"session"`
	Last          float64   `json:"last"`
	Time          time.Time `json:"time"`
	Change        float64   `json:"change"`
	ChangePercent float64   `json:"changePercent"`
}

type Market struct {
	IsOpen    bool      `json:"isOpen"`
	NextOpen  time.Time `json:"nextOpen"`
	NextClose time.Time `json:"nextClose"`
}

// Source describes the price: Alpaca SIP, late while the market is open or when stored data is served.
type Source struct {
	Provider string     `json:"provider"`
	AsOfTime *time.Time `json:"asOfTime"`
	Delayed  bool       `json:"delayed"`
}

// MinuteBarSource and ClockSource are the Alpaca calls Details needs; tests pass fakes.
type MinuteBarSource interface {
	LatestMinuteBar(ctx context.Context, symbol string, end time.Time) (provider.Bar, bool, error)
	IntradayBars(ctx context.Context, symbol, timeframe string, start, end time.Time) ([]provider.Bar, error)
	FiveMinuteBars(ctx context.Context, symbols []string, start, end time.Time) (map[string][]provider.Bar, error)
}

type ClockSource interface {
	Clock(ctx context.Context) (provider.MarketClock, error)
}

type minuteBar struct {
	bar   provider.Bar
	found bool
}

// Service builds Details. Provider answers are reused for 60 seconds per process.
type Service struct {
	db         queries.DBTX
	profiles   ProfileSource
	dailyBars  DailyBarSource
	minuteBars MinuteBarSource
	clock      ClockSource
	now        func() time.Time

	latestBars    expiringCache[minuteBar]
	clocks        expiringCache[provider.MarketClock]
	barsRefreshed expiringCache[struct{}]
	intraday      expiringCache[Candles]
	dayLines      expiringCache[dayLine]
}

func NewService(db queries.DBTX, profiles ProfileSource, dailyBars DailyBarSource, minuteBars MinuteBarSource, clock ClockSource) *Service {
	return &Service{db: db, profiles: profiles, dailyBars: dailyBars, minuteBars: minuteBars, clock: clock, now: time.Now}
}

// Details returns the page for an active symbol. A provider failure never fails the call:
// stored data is used and the failures come back in providerErrs for logging.
// err is ErrSymbolNotFound or a database failure.
func (service *Service) Details(ctx context.Context, symbol string) (details Details, providerErrs []error, err error) {
	now := service.now()
	store := queries.New(service.db)
	row, err := store.GetActiveSymbol(ctx, symbol)
	if errors.Is(err, pgx.ErrNoRows) {
		return Details{}, nil, ErrSymbolNotFound
	}
	if err != nil {
		return Details{}, nil, err
	}

	profile, finnhubErr, err := LoadProfile(ctx, service.db, service.profiles, symbol, row.Name, now)
	if err != nil {
		return Details{}, nil, err
	}
	alpacaErr, err := service.refreshDailyBars(ctx, symbol, now)
	if err != nil {
		return Details{}, nil, err
	}
	alpacaErrs := appendErr(nil, alpacaErr)
	latest, alpacaErr := service.latestBar(ctx, symbol, now)
	alpacaErrs = appendErr(alpacaErrs, alpacaErr)
	clock, alpacaErr := service.marketClock(ctx, now)
	alpacaErrs = appendErr(alpacaErrs, alpacaErr)

	// Read again: loading the profile may have just set the stock/etf type.
	if row, err = store.GetActiveSymbol(ctx, symbol); err != nil {
		return Details{}, nil, err
	}
	closes, err := store.DailyClosesSince(ctx, queries.DailyClosesSinceParams{
		Symbol: symbol,
		Since:  closesSince(now),
	})
	if err != nil {
		return Details{}, nil, err
	}

	details = Details{Symbol: row.Symbol, Name: row.Name, Exchange: row.Exchange, Type: row.Type, InWatchlist: row.InWatchlist,
		Source: Source{Provider: "alpaca", Delayed: len(alpacaErrs) > 0}}
	if profile != nil && profile.ProfileFound {
		details.Name = profile.Name.String
		details.Profile = profileFrom(profile)
	}
	if clock != nil {
		details.Market = &Market{IsOpen: clock.IsOpen, NextOpen: clock.NextOpen.UTC(), NextClose: clock.NextClose.UTC()}
	}
	details.Source.Delayed = details.Source.Delayed || tradingActive(latest, now)

	signalsBySymbol, err := service.Signals(ctx, []string{symbol})
	if err != nil {
		return Details{}, nil, err
	}
	details.Signal = signalsBySymbol[symbol]

	details.Price = latestPrice(latest, closes, now)
	if details.Price == nil {
		details.Changes = rangeChanges(nil, 0, nil, civilDate(now))
	} else {
		details.Changes = rangeChanges(closes, details.Price.Last, details.Price.PreviousClose, civilDate(details.Price.Time))
		details.Source.AsOfTime = details.Price.newestTime()
	}
	return details, appendErr(alpacaErrs, finnhubErr), nil
}

// latestPrice is the header price, like the Dime app: during the regular session (09:30–16:00 New
// York) the newest SIP minute bar; from the close until the next open the official close of the
// newest session, with the newest pre-market or after-hours trade in Extended. Without a bar (Alpaca
// down or no trade in 7 days) the newest stored close. PreviousClose is the close before the header's
// day, so the 1D change covers that one session. Nil when there is no price data at all.
func latestPrice(latest *minuteBar, closes []queries.DailyClosesSinceRow, now time.Time) *Price {
	if latest == nil || !latest.found {
		if len(closes) == 0 {
			return nil
		}
		return closePrice(closes, len(closes)-1)
	}
	bar := latest.bar
	day := civilDate(bar.Time)
	opening := regularOpening(bar.Time)
	// shortcut: a half day (close at 13:00) reads as open until 16:00, so its after-hours trades lead the header until then; use the Alpaca calendar if that matters.
	closing := opening.Add(regularMinutes * time.Minute)
	switch {
	case bar.Time.Before(opening):
		if index := closeIndexBefore(closes, day); index >= 0 {
			return closePrice(closes, index).withExtended(SessionPreMarket, bar)
		}
	case !now.Add(-sipDelay).Before(closing): // the session is over, also for SIP data 15 minutes late
		if index := closeIndexBefore(closes, day.AddDate(0, 0, 1)); index >= 0 && closes[index].Date.Time.Equal(day) {
			price := closePrice(closes, index)
			if !bar.Time.Before(closing) {
				price = price.withExtended(SessionAfterHours, bar)
			}
			return price
		}
	}
	// The regular session, or no stored close to anchor the header: the bar is the price.
	price := &Price{Last: bar.Close, Time: bar.Time.UTC()}
	if previous, found := closeBefore(closes, day); found {
		price.PreviousClose = &previous
	}
	return price
}

// closePrice is the official close at index as a header price, at 16:00 New York of its day.
func closePrice(closes []queries.DailyClosesSinceRow, index int) *Price {
	date := closes[index].Date.Time
	price := &Price{Last: closes[index].Close, Time: time.Date(date.Year(), date.Month(), date.Day(), 16, 0, 0, 0, newYork).UTC()}
	if index > 0 {
		previous := closes[index-1].Close
		price.PreviousClose = &previous
	}
	return price
}

func (price *Price) withExtended(session string, bar provider.Bar) *Price {
	if price.Last != 0 {
		price.Extended = &Extended{Session: session, Last: bar.Close, Time: bar.Time.UTC(),
			Change: round(bar.Close-price.Last, 4), ChangePercent: round((bar.Close-price.Last)/price.Last*100, 2)}
	}
	return price
}

// newestTime is when the shown data was last traded: the extended trade when there is one.
func (price *Price) newestTime() *time.Time {
	if price.Extended != nil {
		return &price.Extended.Time
	}
	return &price.Time
}

// closesSince is the window Details and Quotes read: enough for 1Y plus two weeks of holidays.
func closesSince(now time.Time) pgtype.Date {
	return pgtype.Date{Time: civilDate(now).AddDate(-1, 0, -14), Valid: true}
}

// activeTradingWindow: while anything trades (any session) the newest SIP bar is about 15 minutes old;
// older means nothing has traded since, so the shown price still matches the market.
const activeTradingWindow = 20 * time.Minute

func tradingActive(latest *minuteBar, now time.Time) bool {
	return latest != nil && latest.found && now.Sub(latest.bar.Time) <= activeTradingWindow
}

// refreshDailyBars tops up stored daily bars at most once a minute per symbol (details and candles share it).
func (service *Service) refreshDailyBars(ctx context.Context, symbol string, now time.Time) (providerErr, err error) {
	if _, refreshed := service.barsRefreshed.get(symbol, now); refreshed {
		return nil, nil
	}
	providerErr, err = RefreshDailyBars(ctx, service.db, service.dailyBars, symbol, now)
	if err == nil && providerErr == nil {
		service.barsRefreshed.put(symbol, struct{}{}, now)
	}
	return providerErr, err
}

func (service *Service) latestBar(ctx context.Context, symbol string, now time.Time) (*minuteBar, error) {
	if cached, found := service.latestBars.get(symbol, now); found {
		return &cached, nil
	}
	bar, found, err := service.minuteBars.LatestMinuteBar(ctx, symbol, beforeOvernight(now.Add(-sipDelay)))
	if err != nil {
		return nil, err
	}
	latest := minuteBar{bar: bar, found: found}
	service.latestBars.put(symbol, latest, now)
	return &latest, nil
}

func (service *Service) marketClock(ctx context.Context, now time.Time) (*provider.MarketClock, error) {
	if cached, found := service.clocks.get("", now); found {
		return &cached, nil
	}
	clock, err := service.clock.Clock(ctx)
	if err != nil {
		return nil, err
	}
	service.clocks.put("", clock, now)
	return &clock, nil
}

func profileFrom(stored *queries.CompanyProfile) *Profile {
	profile := &Profile{AsOfTime: stored.FetchedAt.Time.UTC()}
	if stored.Industry.Valid {
		profile.Industry = &stored.Industry.String
	}
	if stored.LogoUrl.Valid {
		profile.LogoURL = &stored.LogoUrl.String
	}
	if stored.Website.Valid {
		profile.Website = &stored.Website.String
	}
	if stored.MarketCap.Valid {
		profile.MarketCap = &stored.MarketCap.Int64
	}
	if stored.IpoDate.Valid {
		ipoDate := stored.IpoDate.Time.Format(time.DateOnly)
		profile.IPODate = &ipoDate
	}
	return profile
}

func appendErr(errs []error, err error) []error {
	if err != nil {
		return append(errs, err)
	}
	return errs
}

// expiringCache keeps values for providerCacheAge. Failures are never stored, so they retry.
// shortcut: expired entries are never removed; fine for one user viewing a few hundred symbols, add eviction if that changes.
type expiringCache[V any] struct {
	mu      sync.Mutex
	entries map[string]cacheEntry[V]
}

type cacheEntry[V any] struct {
	value    V
	storedAt time.Time
}

func (cache *expiringCache[V]) get(key string, now time.Time) (V, bool) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	entry, found := cache.entries[key]
	if !found || now.Sub(entry.storedAt) >= providerCacheAge {
		var zero V
		return zero, false
	}
	return entry.value, true
}

// last returns the newest value stored under key whatever its age (the fallback when a provider fails).
func (cache *expiringCache[V]) last(key string) (V, bool) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	entry, found := cache.entries[key]
	return entry.value, found
}

func (cache *expiringCache[V]) put(key string, value V, now time.Time) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.entries == nil {
		cache.entries = map[string]cacheEntry[V]{}
	}
	cache.entries[key] = cacheEntry[V]{value: value, storedAt: now}
}
