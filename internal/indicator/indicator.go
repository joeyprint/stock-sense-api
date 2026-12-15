// Package indicator computes technical indicators from price bars with TradingView's default formulas.
// It is pure math: no database, no network, no clock.
package indicator

import "time"

// Bar is one price bar; bars are always passed oldest first.
type Bar struct {
	Time                           time.Time
	Open, High, Low, Close, Volume float64
}

// Line has one value per bar, in the same order. NaN means not enough history yet.
type Line struct {
	Name   string
	Values []float64
}

// Where the chart draws an indicator.
const (
	Overlay = "overlay" // on top of the price
	Panel   = "panel"   // in its own panel below
)

// Indicator describes one entry of List.
type Indicator struct {
	ID        string
	Placement string
	Levels    []float64 // fixed horizontal lines of a panel, such as 30 and 70 for RSI
	Compute   func(bars []Bar) []Line
}

// List holds every indicator. A new one needs a function, a row here and a reference test.
var List = []Indicator{
	{ID: "ema20", Placement: Overlay, Compute: emaOfClose(20)},
	{ID: "ema50", Placement: Overlay, Compute: emaOfClose(50)},
	{ID: "ema200", Placement: Overlay, Compute: emaOfClose(200)},
	{ID: "supertrend", Placement: Overlay, Compute: supertrend},
	{ID: "bb20", Placement: Overlay, Compute: bollinger},
	{ID: "vwap", Placement: Overlay, Compute: vwap},
	{ID: "rsi14", Placement: Panel, Levels: []float64{30, 70}, Compute: rsi},
	{ID: "macd", Placement: Panel, Levels: []float64{0}, Compute: macd},
	{ID: "adx14", Placement: Panel, Levels: []float64{25}, Compute: adx},
	{ID: "atr14", Placement: Panel, Compute: atr14},
	{ID: "volumeAvg20", Placement: Panel, Compute: averageVolume},
}

func emaOfClose(length int) func(bars []Bar) []Line {
	return func(bars []Bar) []Line {
		return []Line{{Name: "ema", Values: ema(closes(bars), length)}}
	}
}

func closes(bars []Bar) []float64 {
	values := make([]float64, len(bars))
	for index, bar := range bars {
		values[index] = bar.Close
	}
	return values
}
