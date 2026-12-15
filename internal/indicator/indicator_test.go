package indicator

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// reference holds made-up bars and what TA-Lib and pandas-ta-classic compute for them (testdata/reference.py).
type reference struct {
	Bars     [][5]float64                     // open, high, low, close, volume
	Expected map[string]map[string][]*float64 // indicator id, line name, one value per bar; null = no value
}

func loadReference(t *testing.T) ([]Bar, map[string]map[string][]*float64) {
	t.Helper()
	content, err := os.ReadFile("testdata/reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var loaded reference
	if err := json.Unmarshal(content, &loaded); err != nil {
		t.Fatal(err)
	}
	bars := make([]Bar, len(loaded.Bars))
	for index, row := range loaded.Bars {
		bars[index] = Bar{Open: row[0], High: row[1], Low: row[2], Close: row[3], Volume: row[4]}
	}
	return bars, loaded.Expected
}

// TestListMatchesReference compares every indicator with the other libraries. The ones in startsDifferently
// begin their averages on another bar than those libraries do, so only the last 100 bars are compared.
func TestListMatchesReference(t *testing.T) {
	startsDifferently := map[string]bool{"macd": true, "adx14": true, "atr14": true, "supertrend": true}
	bars, expected := loadReference(t)
	for _, indicator := range List {
		t.Run(indicator.ID, func(t *testing.T) {
			firstCompared := 0
			if startsDifferently[indicator.ID] {
				firstCompared = len(bars) - 100
			}
			lines := indicator.Compute(bars)
			if len(lines) == 0 || len(lines) != len(expected[indicator.ID]) {
				t.Fatalf("%d lines, reference has %d", len(lines), len(expected[indicator.ID]))
			}
			for _, line := range lines {
				want := expected[indicator.ID][line.Name]
				if len(line.Values) != len(bars) || len(want) != len(bars) {
					t.Fatalf("line %q has %d values, reference %d, want %d", line.Name, len(line.Values), len(want), len(bars))
				}
				for index, got := range line.Values {
					if index >= firstCompared && !sameValue(got, want[index]) {
						t.Fatalf("line %q bar %d = %v, want %v", line.Name, index, got, deref(want[index]))
					}
				}
			}
		})
	}
}

func sameValue(got float64, want *float64) bool {
	if want == nil {
		return math.IsNaN(got)
	}
	return math.Abs(got-*want) <= 1e-5
}

func deref(value *float64) any {
	if value == nil {
		return "no value"
	}
	return *value
}

func TestAverages(t *testing.T) {
	none := math.NaN()
	testCases := []struct {
		name      string
		got, want []float64
	}{
		{"sma", sma([]float64{1, 2, 3, 7}, 3), []float64{none, none, 2, 4}},
		{"ema starts at the simple average, weight 1/2", ema([]float64{1, 2, 3, 6}, 3), []float64{none, none, 2, 4}},
		{"wilder starts at the simple average, weight 1/3", wilder([]float64{1, 2, 3, 8}, 3), []float64{none, none, 2, 4}},
		{"leading missing values are skipped", ema([]float64{none, none, 1, 3, 5}, 2), []float64{none, none, none, 2, 4}},
		{"shorter than the length", ema([]float64{1, 2}, 3), []float64{none, none}},
		{"only missing values", wilder([]float64{none, none}, 1), []float64{none, none}},
		{"no values", ema(nil, 3), []float64{}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if len(testCase.got) != len(testCase.want) {
				t.Fatalf("got %v, want %v", testCase.got, testCase.want)
			}
			for index, want := range testCase.want {
				got := testCase.got[index]
				if math.IsNaN(got) != math.IsNaN(want) || math.Abs(got-want) > 1e-12 {
					t.Fatalf("got %v, want %v", testCase.got, testCase.want)
				}
			}
		})
	}
}

// barsAt makes bars whose open, high, low and close are all the given price.
func barsAt(prices ...float64) []Bar {
	bars := make([]Bar, len(prices))
	for index, price := range prices {
		bars[index] = Bar{Open: price, High: price, Low: price, Close: price, Volume: 1000}
	}
	return bars
}

// steps is count prices starting at first, each step higher than the one before.
func steps(first, step float64, count int) []float64 {
	prices := make([]float64, count)
	for index := range prices {
		prices[index] = first + step*float64(index)
	}
	return prices
}

func lastValue(line Line) float64 { return line.Values[len(line.Values)-1] }

func TestRSIExtremes(t *testing.T) {
	testCases := []struct {
		name string
		step float64
		want float64
	}{
		{"only rising", 1, 100},
		{"only falling", -1, 0},
		{"never moves", 0, 50},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			line := rsi(barsAt(steps(100, testCase.step, 60)...))[0]
			if got := lastValue(line); got != testCase.want {
				t.Fatalf("rsi = %v, want %v", got, testCase.want)
			}
			if !math.IsNaN(line.Values[13]) || math.IsNaN(line.Values[14]) {
				t.Fatalf("values 13 and 14 = %v, %v, want the first value on the 15th bar", line.Values[13], line.Values[14])
			}
		})
	}
}

func TestMACDFirstValues(t *testing.T) {
	lines := macd(barsAt(steps(100, 1, 60)...))
	for index, firstValue := range []int{25, 33, 33} { // 26 closes, then 9 distances
		values := lines[index].Values
		if !math.IsNaN(values[firstValue-1]) || math.IsNaN(values[firstValue]) {
			t.Fatalf("%s: values %d and %d = %v, %v, want the first value at %d", lines[index].Name,
				firstValue-1, firstValue, values[firstValue-1], values[firstValue], firstValue)
		}
	}
}

func TestTrendWhenPriceNeverMoves(t *testing.T) {
	bars := barsAt(steps(100, 0, 60)...)
	if got := lastValue(adx(bars)[0]); got != 0 {
		t.Fatalf("adx = %v, want 0", got)
	}
	if got := lastValue(atr14(bars)[0]); got != 0 {
		t.Fatalf("atr = %v, want 0", got)
	}
}

func TestATRCountsGaps(t *testing.T) {
	// Every day is 1 point tall and closes 10 above the day before, so the full move is 10.
	bars := barsAt(steps(100, 10, 60)...)
	for index := range bars {
		bars[index].Low--
	}
	if got := lastValue(atr14(bars)[0]); math.Abs(got-10) > 0.2 {
		t.Fatalf("atr = %v, want about 10 (1 would mean gaps are ignored)", got)
	}
}

func TestSupertrendTurns(t *testing.T) {
	prices := append(steps(100, 1, 40), steps(138, -4, 20)...) // rises to 139, then falls 4 a day
	lines := supertrend(barsAt(prices...))
	up, down := lines[0].Values, lines[1].Values
	turns := 0
	for index := range prices {
		hasUp, hasDown := !math.IsNaN(up[index]), !math.IsNaN(down[index])
		if hasUp && hasDown || (hasUp || hasDown) != (index >= 9) {
			t.Fatalf("bar %d: up %v, down %v, want exactly one from the 10th bar on", index, up[index], down[index])
		}
		if index > 10 && hasUp != !math.IsNaN(up[index-1]) {
			turns++
		}
		if hasUp && up[index] > prices[index] || hasDown && down[index] < prices[index] {
			t.Fatalf("bar %d: the line is on the wrong side of the price %v", index, prices[index])
		}
	}
	if math.IsNaN(up[39]) || math.IsNaN(down[59]) || turns != 2 {
		t.Fatalf("up at the top %v, down at the end %v, %d turns, want up, down and 2 turns", up[39], down[59], turns)
	}
}

func TestBollingerWhenPriceNeverMoves(t *testing.T) {
	for _, line := range bollinger(barsAt(steps(100, 0, 30)...)) {
		if got := lastValue(line); got != 100 {
			t.Fatalf("%s = %v, want the price itself, 100", line.Name, got)
		}
	}
}

func TestVWAP(t *testing.T) {
	bars := barsAt(10, 10, 20, 30)
	for index, volume := range []float64{0, 300, 100, 0} {
		bars[index].Volume = volume
	}
	values := vwap(bars)[0].Values
	// No volume yet, then 300 at 10, then (300*10 + 100*20) / 400; a bar without volume changes nothing.
	if !math.IsNaN(values[0]) || values[1] != 10 || values[2] != 12.5 || values[3] != 12.5 {
		t.Fatalf("vwap = %v, want [no value, 10, 12.5, 12.5]", values)
	}
}

// TestListIsSafe checks what every caller relies on, for any indicator added later too.
func TestListIsSafe(t *testing.T) {
	referenceBars, _ := loadReference(t)
	inputs := map[string][]Bar{
		"no bars": nil, "1 bar": referenceBars[:1], "60 bars": referenceBars[:60], "500 bars": referenceBars,
		"price never moves": barsAt(steps(100, 0, 300)...), "price and volume are 0": make([]Bar, 300),
	}
	ids := map[string]bool{}
	for _, indicator := range List {
		if ids[indicator.ID] {
			t.Errorf("id %q is in List twice", indicator.ID)
		}
		ids[indicator.ID] = true
		for inputName, bars := range inputs {
			for _, line := range indicator.Compute(bars) {
				if len(line.Values) != len(bars) {
					t.Errorf("%s, %s: line %q has %d values for %d bars", indicator.ID, inputName, line.Name, len(line.Values), len(bars))
				}
				for index, value := range line.Values {
					if math.IsInf(value, 0) {
						t.Errorf("%s, %s: line %q bar %d is infinite", indicator.ID, inputName, line.Name, index)
					}
				}
			}
		}
	}
}

func TestZones(t *testing.T) {
	rsi14, _ := Find("rsi14")
	adx14, _ := Find("adx14")
	ema20, _ := Find("ema20")
	testCases := []struct {
		indicator Indicator
		last      float64
		want      string
	}{
		{rsi14, 29.9, "OVERSOLD"}, {rsi14, 30, "NEUTRAL"}, {rsi14, 70, "NEUTRAL"}, {rsi14, 70.1, "OVERBOUGHT"},
		{adx14, 24.9, "WEAK"}, {adx14, 25, "STRONG"},
		{rsi14, math.NaN(), ""}, {ema20, 50, ""},
	}
	for _, testCase := range testCases {
		if got := testCase.indicator.ZoneOf(testCase.last); got != testCase.want {
			t.Errorf("%s at %v: zone %q, want %q", testCase.indicator.ID, testCase.last, got, testCase.want)
		}
	}
	for _, indicator := range List {
		if indicator.Session != (indicator.ID == "vwap") {
			t.Errorf("%s: Session %v, want it only on vwap", indicator.ID, indicator.Session)
		}
	}
	if _, found := Find("nope"); found {
		t.Error("Find found an unknown id")
	}
}
