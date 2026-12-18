package stocks

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/queries"
)

// ErrCandlesUnavailable: Alpaca failed and no earlier 1H/1D result for the symbol is cached.
var ErrCandlesUnavailable = errors.New("intraday candles unavailable")

// Ranges are the chart buttons, the same names as Change.Range.
var Ranges = []string{"1H", "1D", "1M", "6M", "1Y", "YTD"}

const minutesPerTradingDay = 1440 // intervalMinutes of a daily bar: one trading day

// Candles is one chart range; field names are the JSON contract.
type Candles struct {
	Symbol          string   `json:"symbol"`
	Range           string   `json:"range"`
	IntervalMinutes int      `json:"intervalMinutes"`
	Bars            []Candle `json:"bars"`
	Source          Source   `json:"source"`
}

// Candle time is UNIX seconds: the bar start, or 00:00 UTC of the trading date for daily bars.
type Candle struct {
	Time   int64   `json:"time"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume int64   `json:"volume"`
}

// Candles returns one range for an active symbol. err is ErrSymbolNotFound, ErrCandlesUnavailable
// or a database failure; provider failures that were covered by stored or cached data come back in providerErrs.
func (service *Service) Candles(ctx context.Context, symbol, rangeName string) (candles Candles, providerErrs []error, err error) {
	now := service.now()
	store := queries.New(service.db)
	if _, err := store.GetActiveSymbol(ctx, symbol); errors.Is(err, pgx.ErrNoRows) {
		return Candles{}, nil, ErrSymbolNotFound
	} else if err != nil {
		return Candles{}, nil, err
	}
	latest, latestErr := service.latestBar(ctx, symbol, now)
	if rangeName == "1H" || rangeName == "1D" {
		return service.intradayCandles(ctx, symbol, rangeName, latest, latestErr, now)
	}
	return service.dailyCandles(ctx, store, symbol, rangeName, latest, latestErr, now)
}

func (service *Service) intradayCandles(ctx context.Context, symbol, rangeName string, latest *minuteBar, latestErr error, now time.Time) (Candles, []error, error) {
	key := symbol + "|" + rangeName
	if cached, found := service.intraday.get(key, now); found {
		return cached, nil, nil
	}
	end := now.Add(-sipDelay)
	var bars []provider.Bar
	var fetchErr error
	intervalMinutes := 1
	switch {
	case rangeName == "1D":
		intervalMinutes = 5
		// 5 days back covers a weekend plus a holiday; latestSessionDay keeps the day to show.
		bars, fetchErr = service.minuteBars.IntradayBars(ctx, symbol, "5Min", end.AddDate(0, 0, -5), end)
		bars = latestSessionDay(bars)
	case latestErr != nil:
		fetchErr = latestErr
	case latest.found:
		bars, fetchErr = service.minuteBars.IntradayBars(ctx, symbol, "1Min", latest.bar.Time.Add(-59*time.Minute), end)
		bars = latestHour(bars)
	}
	if fetchErr != nil {
		stale, found := service.intraday.last(key)
		if !found {
			return Candles{}, []error{fetchErr}, ErrCandlesUnavailable
		}
		stale.Source.Delayed = true
		return stale, []error{fetchErr}, nil
	}
	candles := Candles{Symbol: symbol, Range: rangeName, IntervalMinutes: intervalMinutes, Bars: make([]Candle, 0, len(bars)),
		Source: Source{Provider: "alpaca", Delayed: latestErr != nil || tradingActive(latest, now)}}
	for _, bar := range bars {
		candles.Bars = append(candles.Bars, Candle{Time: bar.Time.Unix(), Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close, Volume: int64(bar.Volume)})
	}
	candles.Source.AsOfTime = newestTime(candles.Bars)
	service.intraday.put(key, candles, now)
	return candles, appendErr(nil, latestErr), nil
}

func (service *Service) dailyCandles(ctx context.Context, store *queries.Queries, symbol, rangeName string, latest *minuteBar, latestErr error, now time.Time) (Candles, []error, error) {
	refreshErr, err := service.refreshDailyBars(ctx, symbol, now)
	if err != nil {
		return Candles{}, nil, err
	}
	// 3 weeks of slack before the cutoff: the reference bar may sit before a weekend, a holiday or a stale session date.
	stored, err := store.DailyBarsSince(ctx, queries.DailyBarsSinceParams{
		Symbol: symbol,
		Since:  pgtype.Date{Time: rangeCutoff(rangeName, civilDate(now)).AddDate(0, 0, -21), Valid: true},
	})
	if err != nil {
		return Candles{}, nil, err
	}
	// Same session date as the details page: the latest minute bar's day (the stored day before it
	// while that bar is pre-market), else the newest stored day.
	sessionDate := civilDate(now)
	if latest != nil && latest.found {
		sessionDate = civilDate(latest.bar.Time)
		if latest.bar.Time.Before(regularOpening(latest.bar.Time)) {
			for _, bar := range stored {
				if bar.Date.Time.Before(civilDate(latest.bar.Time)) {
					sessionDate = bar.Date.Time
				}
			}
		}
	} else if len(stored) > 0 {
		sessionDate = stored[len(stored)-1].Date.Time
	}
	first := 0 // a listing younger than the range starts at its first bar
	cutoff := rangeCutoff(rangeName, sessionDate)
	for index, bar := range stored {
		if bar.Date.Time.Before(cutoff) {
			first = index
		}
	}
	alpacaErrs := appendErr(appendErr(nil, refreshErr), latestErr)
	candles := Candles{Symbol: symbol, Range: rangeName, IntervalMinutes: minutesPerTradingDay, Bars: make([]Candle, 0, len(stored)),
		Source: Source{Provider: "alpaca", Delayed: len(alpacaErrs) > 0 || tradingActive(latest, now)}}
	for _, bar := range stored[min(first, len(stored)):] {
		candles.Bars = append(candles.Bars, Candle{Time: bar.Date.Time.Unix(), Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close, Volume: bar.Volume})
	}
	candles.Source.AsOfTime = newestTime(candles.Bars)
	return candles, alpacaErrs, nil
}

func newestTime(bars []Candle) *time.Time {
	if len(bars) == 0 {
		return nil
	}
	newest := time.Unix(bars[len(bars)-1].Time, 0).UTC()
	return &newest
}

// latestHour keeps the bars of the 60 minutes ending at the newest bar (1H), in any session.
func latestHour(bars []provider.Bar) []provider.Bar {
	if len(bars) == 0 {
		return nil
	}
	cutoff := bars[len(bars)-1].Time.Add(-time.Hour)
	for index, bar := range bars {
		if bar.Time.After(cutoff) {
			return bars[index:]
		}
	}
	return nil
}

// latestSessionDay keeps the bars between 04:00 and 20:00 New York (pre-market, regular, after-hours)
// of the newest day whose regular session has started (1D), the day the header price belongs to: in
// pre-market the chart still shows the day before. Overnight bars are dropped, so after 20:00 and over
// weekends and holidays the chart shows the last full day. Without any regular bar (a listing not yet
// open) the newest day with bars. bars must be sorted oldest first.
func latestSessionDay(bars []provider.Bar) []provider.Bar {
	var shown, newest time.Time
	for _, bar := range bars {
		if local := bar.Time.In(newYork); local.Hour() >= 4 && local.Hour() < 20 {
			newest = civilDate(bar.Time)
			if !bar.Time.Before(regularOpening(bar.Time)) && local.Hour() < 16 {
				shown = newest
			}
		}
	}
	if shown.IsZero() {
		shown = newest
	}
	var day []provider.Bar
	for _, bar := range bars {
		if local := bar.Time.In(newYork); local.Hour() >= 4 && local.Hour() < 20 && civilDate(bar.Time).Equal(shown) {
			day = append(day, bar)
		}
	}
	return day
}
