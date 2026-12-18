package stocks

import (
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"stock-sense-api/internal/indicator"
	"stock-sense-api/internal/store/queries"
)

// Indicators is one chart range of indicators; field names are the JSON contract.
type Indicators struct {
	Symbol          string            `json:"symbol"`
	Range           string            `json:"range"`
	IntervalMinutes int               `json:"intervalMinutes"`
	Indicators      []IndicatorSeries `json:"indicators"`
	Source          Source            `json:"source"`
}

type IndicatorSeries struct {
	ID        string       `json:"id"`
	Placement string       `json:"placement"`
	Levels    []float64    `json:"levels"`
	Zone      *string      `json:"zone"`
	Lines     []SeriesLine `json:"lines"`
}

type SeriesLine struct {
	Name   string  `json:"name"`
	Points []Point `json:"points"`
}

// Point time is a candle time of the same range; Value is null while the history is too short.
type Point struct {
	Time  int64    `json:"time"`
	Value *float64 `json:"value"`
}

// Indicators computes the given indicators at the times of the range's candles. The caller has checked
// that every id exists and suits the range: 1H and 1D take only Session indicators, 1M–YTD only the others.
// Errors are those of Candles.
func (service *Service) Indicators(ctx context.Context, symbol, rangeName string, ids []string) (Indicators, []error, error) {
	candles, providerErrs, err := service.Candles(ctx, symbol, rangeName)
	if err != nil {
		return Indicators{}, providerErrs, err
	}
	history, historyErr, err := service.indicatorHistory(ctx, symbol, rangeName, candles.Bars)
	providerErrs = appendErr(providerErrs, historyErr)
	if err != nil {
		return Indicators{}, providerErrs, err
	}
	if historyErr != nil {
		candles.Source.Delayed = true
	}
	position := make(map[int64]int, len(history))
	for index, bar := range history {
		position[bar.Time.Unix()] = index
	}
	result := Indicators{Symbol: candles.Symbol, Range: rangeName, IntervalMinutes: candles.IntervalMinutes,
		Indicators: make([]IndicatorSeries, 0, len(ids)), Source: candles.Source}
	for _, id := range ids {
		entry, _ := indicator.Find(id)
		series := IndicatorSeries{ID: id, Placement: entry.Placement, Levels: append([]float64{}, entry.Levels...)}
		for _, line := range entry.Compute(history) {
			points := make([]Point, len(candles.Bars))
			for index, candle := range candles.Bars {
				points[index].Time = candle.Time
				// A candle missing from the history (the job rewrote bars between the two reads) stays null.
				if at, found := position[candle.Time]; found && !math.IsNaN(line.Values[at]) {
					value := line.Values[at]
					points[index].Value = &value
				}
			}
			series.Lines = append(series.Lines, SeriesLine{Name: line.Name, Points: points})
		}
		if len(candles.Bars) > 0 && len(series.Lines) > 0 { // zones use the first line: the only one of RSI and ADX
			if last := series.Lines[0].Points[len(candles.Bars)-1].Value; last != nil {
				if zone := entry.ZoneOf(*last); zone != "" {
					series.Zone = &zone
				}
			}
		}
		result.Indicators = append(result.Indicators, series)
	}
	return result, providerErrs, nil
}

// indicatorHistory is what the math runs on: the 1D candles themselves (VWAP restarts every session),
// the session's 1-minute bars for 1H, or every stored daily bar, so a short range still gets long averages.
// providerErr is an Alpaca failure covered by an earlier copy; err is ErrCandlesUnavailable or a database failure.
func (service *Service) indicatorHistory(ctx context.Context, symbol, rangeName string, candles []Candle) (history []indicator.Bar, providerErr, err error) {
	switch rangeName {
	case "1D":
		return candleBars(candles), nil, nil
	case "1H":
		return service.sessionHistory(ctx, symbol, candles)
	}
	stored, err := queries.New(service.db).DailyBarsSince(ctx, queries.DailyBarsSinceParams{Symbol: symbol, Since: pgtype.Date{Valid: true}})
	if err != nil {
		return nil, nil, err
	}
	history = make([]indicator.Bar, len(stored))
	for index, bar := range stored {
		history[index] = indicator.Bar{Time: bar.Date.Time, Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close, Volume: float64(bar.Volume)}
	}
	return history, nil, nil
}

// sessionHistory is the 1H history: the 1-minute bars from 04:00 New York to the newest 1H candle
// between 04:00 and 20:00, so VWAP continues the 1D line. Candles outside that session stay null.
func (service *Service) sessionHistory(ctx context.Context, symbol string, candles []Candle) (history []indicator.Bar, providerErr, err error) {
	newest := time.Time{}
	for _, candle := range candles {
		if local := time.Unix(candle.Time, 0).In(newYork); local.Hour() >= 4 && local.Hour() < 20 {
			newest = local
		}
	}
	if newest.IsZero() {
		return nil, nil, nil
	}
	key := symbol + "|1H session"
	now := service.now()
	// The 1H candles have their own cache: a copy that stops before the newest candle is too old.
	if cached, found := service.intraday.get(key, now); found && len(cached.Bars) > 0 && cached.Bars[len(cached.Bars)-1].Time >= newest.Unix() {
		return candleBars(cached.Bars), nil, nil
	}
	start := time.Date(newest.Year(), newest.Month(), newest.Day(), 4, 0, 0, 0, newYork)
	bars, fetchErr := service.minuteBars.IntradayBars(ctx, symbol, "1Min", start, newest)
	if fetchErr != nil {
		stale, found := service.intraday.last(key)
		if !found {
			return nil, fetchErr, ErrCandlesUnavailable
		}
		return candleBars(stale.Bars), fetchErr, nil
	}
	session := Candles{Bars: make([]Candle, 0, len(bars))}
	for _, bar := range bars {
		session.Bars = append(session.Bars, Candle{Time: bar.Time.Unix(), Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close, Volume: int64(bar.Volume)})
	}
	service.intraday.put(key, session, now)
	return candleBars(session.Bars), nil, nil
}

func candleBars(candles []Candle) []indicator.Bar {
	history := make([]indicator.Bar, len(candles))
	for index, candle := range candles {
		history[index] = indicator.Bar{Time: time.Unix(candle.Time, 0), Open: candle.Open, High: candle.High,
			Low: candle.Low, Close: candle.Close, Volume: float64(candle.Volume)}
	}
	return history
}
