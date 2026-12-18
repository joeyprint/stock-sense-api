package stocks

import (
	"cmp"
	"context"
	"sync"
	"time"

	"stock-sense-api/internal/store/queries"
)

// Quote is one watchlist row's price; it matches the details page's price and 1D change.
type Quote struct {
	Last          float64   `json:"last"`
	Time          time.Time `json:"time"`
	PreviousClose *float64  `json:"previousClose"`
	ChangePercent *float64  `json:"changePercent"`
	Extended      *Extended `json:"extended"`
	Sparkline     []float64 `json:"sparkline"`    // daily closes from the 1M reference day, oldest first
	SparklineDay  []float64 `json:"sparklineDay"` // regular-session 5-minute closes of the line day, point i at 09:30 + 5i minutes
}

// Quotes prices many active symbols at once: stored daily bars are topped up in one Alpaca request
// (at most once a minute per symbol) and the newest minute bars are fetched in parallel through the
// details cache. A symbol with no price data is missing from quotes. Provider failures never fail
// the call: they mark source.Delayed and come back in providerErrs; err is a database failure.
func (service *Service) Quotes(ctx context.Context, symbols []string) (quotes map[string]*Quote, source Source, providerErrs []error, err error) {
	now := service.now()
	source = Source{Provider: "alpaca"}
	latest := make([]*minuteBar, len(symbols))
	var waitGroup sync.WaitGroup
	var errsMutex sync.Mutex
	var refreshErr error // the daily top-up runs alongside the minute bars: one Alpaca round trip, not two
	waitGroup.Go(func() {
		var providerErr error
		providerErr, refreshErr = service.refreshDailyBarsOf(ctx, symbols, now)
		if providerErr != nil {
			errsMutex.Lock()
			providerErrs = append(providerErrs, providerErr)
			errsMutex.Unlock()
		}
	})
	for index, symbol := range symbols {
		waitGroup.Go(func() {
			bar, barErr := service.latestBar(ctx, symbol, now)
			if barErr != nil {
				if cached, found := service.latestBars.last(symbol); found {
					bar = &cached // stale beats nothing while Alpaca is down
				}
				errsMutex.Lock()
				providerErrs = append(providerErrs, barErr)
				errsMutex.Unlock()
			}
			latest[index] = bar
		})
	}
	waitGroup.Wait()
	if refreshErr != nil {
		return nil, Source{}, nil, refreshErr
	}

	store := queries.New(service.db)
	quotes = make(map[string]*Quote, len(symbols))
	days := map[string]time.Time{}
	previousCloses := map[string]float64{}
	for index, symbol := range symbols {
		closes, err := store.DailyClosesSince(ctx, queries.DailyClosesSinceParams{Symbol: symbol, Since: closesSince(now)})
		if err != nil {
			return nil, Source{}, nil, err
		}
		price := latestPrice(latest[index], closes, now)
		if price == nil {
			continue
		}
		sessionDate := civilDate(price.Time)
		quotes[symbol] = &Quote{
			Last:          price.Last,
			Time:          price.Time,
			PreviousClose: price.PreviousClose,
			Extended:      price.Extended,
			ChangePercent: rangeChanges(nil, price.Last, price.PreviousClose, sessionDate)[0].Percent, // 1D
			Sparkline:     sparkline(closes, sessionDate),
			SparklineDay:  []float64{},
		}
		if day := lineDay(latest[index], closes); !day.IsZero() {
			days[symbol] = day
			previousCloses[symbol], _ = closeBefore(closes, day)
		}
		if newest := price.newestTime(); source.AsOfTime == nil || newest.After(*source.AsOfTime) {
			source.AsOfTime = newest
		}
		source.Delayed = source.Delayed || tradingActive(latest[index], now)
	}
	lines, lineErr := service.dayLinesOf(ctx, days, previousCloses, now)
	providerErrs = appendErr(providerErrs, lineErr)
	for symbol, points := range lines {
		quotes[symbol].SparklineDay = points
	}
	source.Delayed = source.Delayed || len(providerErrs) > 0
	return quotes, source, providerErrs, nil
}

// sparkline is the closes from the 1M reference close (the one the 1M change measures from) onward.
func sparkline(closes []queries.DailyClosesSinceRow, sessionDate time.Time) []float64 {
	cutoff := rangeCutoff("1M", sessionDate)
	start := 0
	for index := len(closes) - 1; index >= 0; index-- {
		if closes[index].Date.Time.Before(cutoff) {
			start = index
			break
		}
	}
	points := make([]float64, 0, len(closes)-start)
	for _, row := range closes[start:] {
		points = append(points, row.Close)
	}
	return points
}

// refreshDailyBarsOf tops up the stored daily bars of symbols not refreshed in the last minute:
// one Alpaca request from the oldest newest-stored date. A symbol with no bars yet gets its own
// full-history backfill, like the details page.
func (service *Service) refreshDailyBarsOf(ctx context.Context, symbols []string, now time.Time) (providerErr, err error) {
	store := queries.New(service.db)
	var stale []string
	var start time.Time
	for _, symbol := range symbols {
		if _, refreshed := service.barsRefreshed.get(symbol, now); refreshed {
			continue
		}
		newest, err := store.NewestDailyBarDate(ctx, symbol)
		if err != nil {
			return nil, err
		}
		if !newest.Valid {
			backfillErr, err := service.refreshDailyBars(ctx, symbol, now)
			if err != nil {
				return nil, err
			}
			providerErr = cmp.Or(providerErr, backfillErr)
			continue
		}
		newestStart := time.Date(newest.Time.Year(), newest.Time.Month(), newest.Time.Day(), 0, 0, 0, 0, newYork)
		if start.IsZero() || newestStart.Before(start) {
			start = newestStart
		}
		stale = append(stale, symbol)
	}
	if len(stale) == 0 {
		return providerErr, nil
	}
	barsBySymbol, fetchErr := service.dailyBars.DailyBars(ctx, stale, start, now.Add(-sipDelay))
	if fetchErr != nil {
		return cmp.Or(providerErr, fetchErr), nil
	}
	for _, symbol := range stale {
		if _, err := SaveDailyBars(ctx, service.db, symbol, barsBySymbol[symbol]); err != nil {
			return nil, err
		}
		service.barsRefreshed.put(symbol, struct{}{}, now)
	}
	return providerErr, nil
}
