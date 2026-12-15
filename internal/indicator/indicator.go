// Package indicator computes technical indicators from price bars with TradingView's default formulas.
// It is pure math: no database, no network, no clock.
package indicator

import (
	"math"
	"time"
)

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
	Session   bool                      // takes the intraday bars of one trading session, not daily bars
	Zone      func(last float64) string // names where the latest value sits; nil when the indicator has no zones
}

// ZoneOf is the zone of the latest value, or "" when the indicator has none or the value is missing.
func (indicator Indicator) ZoneOf(last float64) string {
	if indicator.Zone == nil || math.IsNaN(last) {
		return ""
	}
	return indicator.Zone(last)
}

// Find returns the entry of List with this id.
func Find(id string) (Indicator, bool) {
	for _, indicator := range List {
		if indicator.ID == id {
			return indicator, true
		}
	}
	return Indicator{}, false
}

// List holds every indicator. A new one needs a function, a row here and a reference test.
var List = []Indicator{
	{ID: "ema20", Placement: Overlay, Compute: emaOfClose(20)},
	{ID: "ema50", Placement: Overlay, Compute: emaOfClose(50)},
	{ID: "ema200", Placement: Overlay, Compute: emaOfClose(200)},
	{ID: "supertrend", Placement: Overlay, Compute: supertrend},
	{ID: "bb20", Placement: Overlay, Compute: bollinger},
	{ID: "vwap", Placement: Overlay, Compute: vwap, Session: true},
	{ID: "rsi14", Placement: Panel, Levels: []float64{30, 70}, Compute: rsi, Zone: rsiZone},
	{ID: "macd", Placement: Panel, Levels: []float64{0}, Compute: macd},
	{ID: "adx14", Placement: Panel, Levels: []float64{25}, Compute: adx, Zone: adxZone},
	{ID: "atr14", Placement: Panel, Compute: atr14},
	{ID: "volumeAvg20", Placement: Panel, Compute: averageVolume},
}

func rsiZone(last float64) string {
	switch {
	case last < 30:
		return "OVERSOLD"
	case last > 70:
		return "OVERBOUGHT"
	}
	return "NEUTRAL"
}

func adxZone(last float64) string {
	if last < 25 {
		return "WEAK"
	}
	return "STRONG"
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
