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
// that every id exists and suits the range: 1D takes only Session indicators, 1M–YTD only the others.
// Errors are those of Candles.
func (service *Service) Indicators(ctx context.Context, symbol, rangeName string, ids []string) (Indicators, []error, error) {
	candles, providerErrs, err := service.Candles(ctx, symbol, rangeName)
	if err != nil {
		return Indicators{}, providerErrs, err
	}
	history, err := service.indicatorHistory(ctx, symbol, rangeName, candles.Bars)
	if err != nil {
		return Indicators{}, providerErrs, err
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
// or every stored daily bar, so a short range still gets long averages.
func (service *Service) indicatorHistory(ctx context.Context, symbol, rangeName string, candles []Candle) ([]indicator.Bar, error) {
	if rangeName == "1D" {
		history := make([]indicator.Bar, len(candles))
		for index, candle := range candles {
			history[index] = indicator.Bar{Time: time.Unix(candle.Time, 0), Open: candle.Open, High: candle.High,
				Low: candle.Low, Close: candle.Close, Volume: float64(candle.Volume)}
		}
		return history, nil
	}
	stored, err := queries.New(service.db).DailyBarsSince(ctx, queries.DailyBarsSinceParams{Symbol: symbol, Since: pgtype.Date{Valid: true}})
	if err != nil {
		return nil, err
	}
	history := make([]indicator.Bar, len(stored))
	for index, bar := range stored {
		history[index] = indicator.Bar{Time: bar.Date.Time, Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close, Volume: float64(bar.Volume)}
	}
	return history, nil
}
