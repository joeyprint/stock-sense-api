package indicator

import (
	"reflect"
	"testing"
	"time"
)

func dayBar(date string, open, high, low, closePrice, volume float64) Bar {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		panic(err)
	}
	return Bar{Time: day, Open: open, High: high, Low: low, Close: closePrice, Volume: volume}
}

func TestWeekly(t *testing.T) {
	testCases := []struct {
		name       string
		days, want []Bar
	}{
		{"no bars", nil, nil},
		{"Monday holiday: the week opens on Tuesday",
			[]Bar{dayBar("2026-09-04", 9, 9, 9, 9, 1), dayBar("2026-09-08", 10, 15, 9, 12, 100), dayBar("2026-09-09", 12, 14, 7, 13, 50), dayBar("2026-09-11", 13, 13, 11, 11, 25)},
			[]Bar{dayBar("2026-09-04", 9, 9, 9, 9, 1), dayBar("2026-09-08", 10, 15, 7, 11, 175)}},
		{"one week across the new year",
			[]Bar{dayBar("2025-12-31", 10, 11, 9, 10, 5), dayBar("2026-01-02", 10, 12, 10, 12, 5), dayBar("2026-01-05", 13, 13, 13, 13, 5)},
			[]Bar{dayBar("2025-12-31", 10, 12, 9, 12, 10), dayBar("2026-01-05", 13, 13, 13, 13, 5)}},
		{"same week number, another year",
			[]Bar{dayBar("2025-01-08", 1, 1, 1, 1, 1), dayBar("2026-01-07", 2, 2, 2, 2, 2)},
			[]Bar{dayBar("2025-01-08", 1, 1, 1, 1, 1), dayBar("2026-01-07", 2, 2, 2, 2, 2)}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := Weekly(testCase.days); !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %+v\nwant %+v", got, testCase.want)
			}
		})
	}
}
