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

// TestListMatchesReference compares every indicator with the other libraries, bar by bar.
func TestListMatchesReference(t *testing.T) {
	bars, expected := loadReference(t)
	for _, indicator := range List {
		t.Run(indicator.ID, func(t *testing.T) {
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
					if !sameValue(got, want[index]) {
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
