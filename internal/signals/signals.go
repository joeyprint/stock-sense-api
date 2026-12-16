// Package signals turns finished daily bars into a chart signal: a score from fixed indicator
// rules, a label, the reasons behind every point, and a stop-loss. Pure: no database, no clock.
package signals

import (
	"math"
	"time"

	"stock-sense-api/internal/indicator"
)

// Label is the word a score maps to; the frontend picks the Thai text.
type Label string

const (
	LabelAdd     Label = "ADD"     // score +40 or more
	LabelHold    Label = "HOLD"    // between
	LabelCaution Label = "CAUTION" // score −40 or less
)

// Code names the rule result behind a reason; the frontend turns it into Thai text.
type Code string

const (
	CodePriceAboveEMA50  Code = "PRICE_ABOVE_EMA50"
	CodePriceBelowEMA50  Code = "PRICE_BELOW_EMA50"
	CodeEMA50AboveEMA200 Code = "EMA50_ABOVE_EMA200"
	CodeEMA50BelowEMA200 Code = "EMA50_BELOW_EMA200"
	CodePriceAboveEMA20  Code = "PRICE_ABOVE_EMA20"
	CodePriceBelowEMA20  Code = "PRICE_BELOW_EMA20"
	CodeEMA20AboveEMA50  Code = "EMA20_ABOVE_EMA50"
	CodeEMA20BelowEMA50  Code = "EMA20_BELOW_EMA50"
	CodeSupertrendUp     Code = "SUPERTREND_UP"
	CodeSupertrendDown   Code = "SUPERTREND_DOWN"
	CodeMACDCrossUp      Code = "MACD_CROSS_UP"   // value: bars since the cross
	CodeMACDCrossDown    Code = "MACD_CROSS_DOWN" // value: bars since the cross
	CodeMACDAboveSignal  Code = "MACD_ABOVE_SIGNAL"
	CodeMACDBelowSignal  Code = "MACD_BELOW_SIGNAL"
	CodeRSIHot           Code = "RSI_HOT"      // value: RSI
	CodeRSIStrong        Code = "RSI_STRONG"   // value: RSI
	CodeRSIWeak          Code = "RSI_WEAK"     // value: RSI
	CodeRSIOversold      Code = "RSI_OVERSOLD" // value: RSI
	CodeTrendStrong      Code = "TREND_STRONG" // value: ADX
	CodeTrendWeak        Code = "TREND_WEAK"   // value: ADX
)

// Labels and Codes list every constant, for the openapi.yaml enum check.
var (
	Labels = []Label{LabelAdd, LabelHold, LabelCaution}
	Codes  = []Code{
		CodePriceAboveEMA50, CodePriceBelowEMA50, CodeEMA50AboveEMA200, CodeEMA50BelowEMA200,
		CodePriceAboveEMA20, CodePriceBelowEMA20, CodeEMA20AboveEMA50, CodeEMA20BelowEMA50,
		CodeSupertrendUp, CodeSupertrendDown,
		CodeMACDCrossUp, CodeMACDCrossDown, CodeMACDAboveSignal, CodeMACDBelowSignal,
		CodeRSIHot, CodeRSIStrong, CodeRSIWeak, CodeRSIOversold,
		CodeTrendStrong, CodeTrendWeak,
	}
)

type Signal struct {
	AsOfDate string  `json:"asOfDate"` // date of the latest finished bar
	Daily    Rating  `json:"daily"`
	Monthly  *Rating `json:"monthly"` // null under 50 weekly bars
	Risk     Risk    `json:"risk"`
}

type Rating struct {
	Score   int      `json:"score"`
	Label   Label    `json:"label"`
	Reasons []Reason `json:"reasons"`
}

type Reason struct {
	Code   Code     `json:"code"`
	Value  *float64 `json:"value"`
	Points int      `json:"points"`
}

type Risk struct {
	StopLoss float64 `json:"stopLoss"`
	ATR      float64 `json:"atr"`
}

// Brief is the daily rating the watchlist shows on each item.
type Brief struct {
	AsOfDate string `json:"asOfDate"`
	Score    int    `json:"score"`
	Label    Label  `json:"label"`
}

const (
	minDays  = 60
	minWeeks = 50
	crossAge = 10 // a MACD cross this many bars old or newer is reported as a cross
)

// emaPair is the fast and slow EMA one rating compares, with the codes that name them.
type emaPair struct {
	fast, slow                                   string
	priceAbove, priceBelow, fastAbove, fastBelow Code
}

var (
	dailyEMAs   = emaPair{"ema50", "ema200", CodePriceAboveEMA50, CodePriceBelowEMA50, CodeEMA50AboveEMA200, CodeEMA50BelowEMA200}
	monthlyEMAs = emaPair{"ema20", "ema50", CodePriceAboveEMA20, CodePriceBelowEMA20, CodeEMA20AboveEMA50, CodeEMA20BelowEMA50}
)

// Compute rates finished daily bars, oldest first, each Time the trading date at midnight UTC.
// It returns nil under 60 bars.
func Compute(days []indicator.Bar) *Signal {
	if len(days) < minDays {
		return nil
	}
	latest := days[len(days)-1]
	atr := last(days, "atr14", "atr")
	signal := &Signal{
		AsOfDate: latest.Time.Format(time.DateOnly),
		Daily:    rate(readings(days, dailyEMAs), dailyEMAs),
		Risk:     Risk{StopLoss: round(latest.Close-2*atr, 2), ATR: round(atr, 2)},
	}
	if weeks := indicator.Weekly(days); len(weeks) >= minWeeks {
		monthly := rate(readings(weeks, monthlyEMAs), monthlyEMAs)
		signal.Monthly = &monthly
	}
	return signal
}

// Brief is the watchlist's view of signal; nil stays nil.
func (signal *Signal) Brief() *Brief {
	if signal == nil {
		return nil
	}
	return &Brief{AsOfDate: signal.AsOfDate, Score: signal.Daily.Score, Label: signal.Daily.Label}
}

// reading holds the latest indicator values the rules look at. slowEMA is NaN while history is short.
type reading struct {
	close, fastEMA, slowEMA float64
	supertrendUp            bool
	macdAbove               bool
	barsSinceCross          int // -1 when the cross is not in the history
	rsi, adx                float64
}

func readings(bars []indicator.Bar, emas emaPair) reading {
	macdLines := lines(bars, "macd")
	macd, signal := macdLines["macd"], macdLines["signal"]
	newest := len(macd) - 1
	above := macd[newest] > signal[newest]
	since := -1
	for index := newest - 1; index >= 0 && !math.IsNaN(macd[index]) && !math.IsNaN(signal[index]); index-- {
		if (macd[index] > signal[index]) != above {
			since = newest - 1 - index
			break
		}
	}
	return reading{
		close:          bars[len(bars)-1].Close,
		fastEMA:        last(bars, emas.fast, "ema"),
		slowEMA:        last(bars, emas.slow, "ema"),
		supertrendUp:   !math.IsNaN(last(bars, "supertrend", "up")),
		macdAbove:      above,
		barsSinceCross: since,
		rsi:            last(bars, "rsi14", "rsi"),
		adx:            last(bars, "adx14", "adx"),
	}
}

// rate applies the rule table approved on 16 Dec 2026 (docs/PLAN-PHASE2.md, B12.1).
func rate(now reading, emas emaPair) Rating {
	var rating Rating
	add := func(code Code, value *float64, points int) {
		rating.Reasons = append(rating.Reasons, Reason{Code: code, Value: value, Points: points})
		rating.Score += points
	}

	if now.close > now.fastEMA {
		add(emas.priceAbove, nil, 10)
	} else {
		add(emas.priceBelow, nil, -10)
	}

	switch {
	case math.IsNaN(now.slowEMA): // under 200 daily bars: rule skipped
	case now.fastEMA > now.slowEMA:
		add(emas.fastAbove, nil, 25)
	default:
		add(emas.fastBelow, nil, -25)
	}

	trend := -1
	if now.supertrendUp {
		trend = 1
		add(CodeSupertrendUp, nil, 25)
	} else {
		add(CodeSupertrendDown, nil, -25)
	}

	recent := now.barsSinceCross >= 0 && now.barsSinceCross <= crossAge
	since := ptr(float64(now.barsSinceCross))
	switch {
	case now.macdAbove && recent:
		add(CodeMACDCrossUp, since, 10)
	case now.macdAbove:
		add(CodeMACDAboveSignal, nil, 10)
	case recent:
		add(CodeMACDCrossDown, since, -10)
	default:
		add(CodeMACDBelowSignal, nil, -10)
	}

	rsi := ptr(round(now.rsi, 1))
	switch {
	case now.rsi > 70:
		add(CodeRSIHot, rsi, 0)
	case now.rsi >= 50:
		add(CodeRSIStrong, rsi, 10)
	case now.rsi >= 30:
		add(CodeRSIWeak, rsi, -10)
	default:
		add(CodeRSIOversold, rsi, 0)
	}

	if adx := ptr(round(now.adx, 1)); now.adx >= 25 {
		add(CodeTrendStrong, adx, 20*trend)
	} else {
		add(CodeTrendWeak, adx, 0)
	}

	rating.Label = label(rating.Score)
	return rating
}

func label(score int) Label {
	switch {
	case score >= 40:
		return LabelAdd
	case score <= -40:
		return LabelCaution
	}
	return LabelHold
}

func lines(bars []indicator.Bar, id string) map[string][]float64 {
	found, _ := indicator.Find(id)
	byName := map[string][]float64{}
	for _, line := range found.Compute(bars) {
		byName[line.Name] = line.Values
	}
	return byName
}

func last(bars []indicator.Bar, id, name string) float64 {
	values := lines(bars, id)[name]
	return values[len(values)-1]
}

func round(value float64, places int) float64 {
	scale := math.Pow(10, float64(places))
	return math.Round(value*scale) / scale
}

func ptr(value float64) *float64 { return &value }
