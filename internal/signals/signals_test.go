package signals

import (
	"math"
	"reflect"
	"testing"
	"time"

	"stock-sense-api/internal/indicator"
)

// good is a reading where every rule scores in favour.
var good = reading{close: 110, fastEMA: 100, slowEMA: 90, supertrendUp: true, macdAbove: true, barsSinceCross: 30, rsi: 62, adx: 30}

func TestRules(t *testing.T) {
	testCases := []struct {
		name   string
		change func(*reading)
		emas   emaPair
		want   []Reason
		score  int
	}{
		{name: "every rule good", change: func(*reading) {}, score: 100, want: []Reason{
			{CodePriceAboveEMA50, nil, 10}, {CodeEMA50AboveEMA200, nil, 25}, {CodeSupertrendUp, nil, 25},
			{CodeMACDAboveSignal, nil, 10}, {CodeRSIStrong, ptr(62), 10}, {CodeTrendStrong, ptr(30), 20}}},
		{name: "every rule bad", change: func(now *reading) {
			*now = reading{close: 80, fastEMA: 90, slowEMA: 100, barsSinceCross: -1, rsi: 40, adx: 31.26}
		}, score: -100, want: []Reason{
			{CodePriceBelowEMA50, nil, -10}, {CodeEMA50BelowEMA200, nil, -25}, {CodeSupertrendDown, nil, -25},
			{CodeMACDBelowSignal, nil, -10}, {CodeRSIWeak, ptr(40), -10}, {CodeTrendStrong, ptr(31.3), -20}}},
		{name: "monthly codes", emas: monthlyEMAs, change: func(*reading) {}, score: 100, want: []Reason{
			{CodePriceAboveEMA20, nil, 10}, {CodeEMA20AboveEMA50, nil, 25}, {CodeSupertrendUp, nil, 25},
			{CodeMACDAboveSignal, nil, 10}, {CodeRSIStrong, ptr(62), 10}, {CodeTrendStrong, ptr(30), 20}}},
		{name: "short history skips the slow EMA", change: func(now *reading) { now.slowEMA = math.NaN() }, score: 75, want: []Reason{
			{CodePriceAboveEMA50, nil, 10}, {CodeSupertrendUp, nil, 25},
			{CodeMACDAboveSignal, nil, 10}, {CodeRSIStrong, ptr(62), 10}, {CodeTrendStrong, ptr(30), 20}}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			now := good
			testCase.change(&now)
			emas := testCase.emas
			if emas.fast == "" {
				emas = dailyEMAs
			}
			rating := rate(now, emas)
			if rating.Score != testCase.score || !reflect.DeepEqual(rating.Reasons, testCase.want) {
				t.Errorf("got %d %+v, want %d %+v", rating.Score, rating.Reasons, testCase.score, testCase.want)
			}
		})
	}
}

// reasonAt returns the reason of one rule after changing good.
func reasonAt(t *testing.T, index int, change func(*reading)) Reason {
	t.Helper()
	now := good
	change(&now)
	return rate(now, dailyEMAs).Reasons[index]
}

func TestRuleEdges(t *testing.T) {
	const macdRule, rsiRule, adxRule = 3, 4, 5
	testCases := []struct {
		name   string
		rule   int
		change func(*reading)
		want   Reason
	}{
		{"cross on the latest bar", macdRule, func(now *reading) { now.barsSinceCross = 0 }, Reason{CodeMACDCrossUp, ptr(0), 10}},
		{"cross 10 bars ago", macdRule, func(now *reading) { now.barsSinceCross = 10 }, Reason{CodeMACDCrossUp, ptr(10), 10}},
		{"cross 11 bars ago", macdRule, func(now *reading) { now.barsSinceCross = 11 }, Reason{CodeMACDAboveSignal, nil, 10}},
		{"cross down", macdRule, func(now *reading) { now.macdAbove, now.barsSinceCross = false, 2 }, Reason{CodeMACDCrossDown, ptr(2), -10}},
		{"RSI above 70", rsiRule, func(now *reading) { now.rsi = 70.01 }, Reason{CodeRSIHot, ptr(70), 0}},
		{"RSI 70", rsiRule, func(now *reading) { now.rsi = 70 }, Reason{CodeRSIStrong, ptr(70), 10}},
		{"RSI 50", rsiRule, func(now *reading) { now.rsi = 50 }, Reason{CodeRSIStrong, ptr(50), 10}},
		{"RSI under 50", rsiRule, func(now *reading) { now.rsi = 49.9 }, Reason{CodeRSIWeak, ptr(49.9), -10}},
		{"RSI 30", rsiRule, func(now *reading) { now.rsi = 30 }, Reason{CodeRSIWeak, ptr(30), -10}},
		{"RSI under 30", rsiRule, func(now *reading) { now.rsi = 29.9 }, Reason{CodeRSIOversold, ptr(29.9), 0}},
		{"ADX 25", adxRule, func(now *reading) { now.adx = 25 }, Reason{CodeTrendStrong, ptr(25), 20}},
		{"ADX under 25", adxRule, func(now *reading) { now.adx = 24.9 }, Reason{CodeTrendWeak, ptr(24.9), 0}},
	}
	for _, testCase := range testCases {
		if got := reasonAt(t, testCase.rule, testCase.change); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("%s: got %+v, want %+v", testCase.name, got, testCase.want)
		}
	}
}

func TestLabel(t *testing.T) {
	for score, want := range map[int]Label{40: LabelAdd, 39: LabelHold, -39: LabelHold, -40: LabelCaution} {
		if got := label(score); got != want {
			t.Errorf("label(%d) = %s, want %s", score, got, want)
		}
	}
}

// zigzag makes weekday bars that drift up with a 10-day wave, so every indicator has values.
func zigzag(count int) []indicator.Bar {
	bars := make([]indicator.Bar, 0, count)
	day := time.Date(2021, 1, 4, 0, 0, 0, 0, time.UTC)
	for len(bars) < count {
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			index := float64(len(bars))
			price := 100 + index*0.2 + 8*math.Sin(index/10*2*math.Pi)
			bars = append(bars, indicator.Bar{Time: day, Open: price - 1, High: price + 2, Low: price - 2, Close: price, Volume: 1000})
		}
		day = day.AddDate(0, 0, 1)
	}
	return bars
}

func TestCompute(t *testing.T) {
	if got := Compute(zigzag(59)); got != nil {
		t.Errorf("59 days: got %+v, want nil", got)
	}

	young := Compute(zigzag(120))
	if young == nil || young.Monthly != nil {
		t.Fatalf("120 days: got %+v, want a daily rating and no monthly", young)
	}
	for _, reason := range young.Daily.Reasons {
		if reason.Code == CodeEMA50AboveEMA200 || reason.Code == CodeEMA50BelowEMA200 {
			t.Errorf("120 days has an EMA 200 reason: %+v", reason)
		}
	}

	days := zigzag(1260)
	signal := Compute(days)
	if signal == nil || signal.Monthly == nil {
		t.Fatalf("5 years: got %+v, want daily and monthly", signal)
	}
	if signal.AsOfDate != days[len(days)-1].Time.Format(time.DateOnly) {
		t.Errorf("asOfDate = %s", signal.AsOfDate)
	}
	for name, rating := range map[string]Rating{"daily": signal.Daily, "monthly": *signal.Monthly} {
		sum := 0
		for _, reason := range rating.Reasons {
			sum += reason.Points
		}
		if sum != rating.Score || len(rating.Reasons) != 6 || rating.Score < -100 || rating.Score > 100 {
			t.Errorf("%s: score %d, points add to %d, %d reasons", name, rating.Score, sum, len(rating.Reasons))
		}
	}
	atr := last(days, "atr14", "atr")
	if want := (Risk{StopLoss: round(days[len(days)-1].Close-2*atr, 2), ATR: round(atr, 2)}); signal.Risk != want {
		t.Errorf("risk = %+v, want %+v", signal.Risk, want)
	}
	if again := Compute(days); !reflect.DeepEqual(again, signal) {
		t.Error("same bars gave a different signal")
	}
	if brief := signal.Brief(); *brief != (Brief{signal.AsOfDate, signal.Daily.Score, signal.Daily.Label}) {
		t.Errorf("brief = %+v", brief)
	}
	if (*Signal)(nil).Brief() != nil {
		t.Error("nil signal gave a brief")
	}
}

func TestBarsSinceCross(t *testing.T) {
	days := zigzag(400)
	now := readings(days, dailyEMAs)
	macdLines := lines(days, "macd")
	macd, signal := macdLines["macd"], macdLines["signal"]
	newest := len(macd) - 1
	cross := newest - now.barsSinceCross // first bar on the current side
	if now.barsSinceCross < 0 || (macd[cross] > signal[cross]) != now.macdAbove || (macd[cross-1] > signal[cross-1]) == now.macdAbove {
		t.Errorf("barsSinceCross %d does not point at the cross", now.barsSinceCross)
	}
}
