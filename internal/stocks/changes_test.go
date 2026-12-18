package stocks

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/queries"
)

func closeOn(date string, close float64) queries.DailyClosesSinceRow {
	day, _ := time.Parse(time.DateOnly, date)
	return queries.DailyClosesSinceRow{Date: pgtype.Date{Time: day, Valid: true}, Close: close}
}

func newYorkTime(value string) time.Time {
	parsed, _ := time.ParseInLocation("2006-01-02 15:04", value, newYork)
	return parsed
}

func TestLatestPrice(t *testing.T) {
	closes := []queries.DailyClosesSinceRow{closeOn("2026-12-04", 138.81), closeOn("2026-12-07", 130.87), closeOn("2026-12-08", 129.86)}
	type want struct {
		last, previousClose float64
		time                string // New York
		session             string // "" when there is no extended trade
	}
	testCases := []struct {
		name    string
		barTime string
		now     string // New York; the SIP bar is 15 minutes behind
		want    want
	}{
		{"regular hours: the bar against the day before", "2026-12-08 15:59", "2026-12-08 16:14", want{125, 130.87, "2026-12-08 15:59", ""}},
		{"after the close: the official close, the after-hours trade apart", "2026-12-08 18:30", "2026-12-08 18:45", want{129.86, 130.87, "2026-12-08 16:00", SessionAfterHours}},
		{"overnight keeps the day's close", "2026-12-08 19:59", "2026-12-09 01:00", want{129.86, 130.87, "2026-12-08 16:00", SessionAfterHours}},
		{"no after-hours trade: the official close alone", "2026-12-08 15:59", "2026-12-08 16:30", want{129.86, 130.87, "2026-12-08 16:00", ""}},
		{"pre-market keeps yesterday's close and change", "2026-12-09 04:00", "2026-12-09 04:15", want{129.86, 130.87, "2026-12-08 16:00", SessionPreMarket}},
		{"Monday pre-market shows Friday", "2026-12-07 07:00", "2026-12-07 07:15", want{138.81, 0, "2026-12-04 16:00", SessionPreMarket}},
		{"no stored close for the day yet: the bar", "2026-12-09 17:00", "2026-12-09 17:15", want{125, 129.86, "2026-12-09 17:00", ""}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			bar := provider.Bar{Time: newYorkTime(testCase.barTime), Close: 125}
			price := latestPrice(&minuteBar{found: true, bar: bar}, closes, newYorkTime(testCase.now))
			previous, session := 0.0, ""
			if price.PreviousClose != nil {
				previous = *price.PreviousClose
			}
			if price.Extended != nil {
				session = price.Extended.Session
				if price.Extended.Last != 125 || !price.Extended.Time.Equal(bar.Time) ||
					price.Extended.ChangePercent != round((125-price.Last)/price.Last*100, 2) {
					t.Errorf("extended = %+v", *price.Extended)
				}
			}
			got := want{price.Last, previous, price.Time.In(newYork).Format("2006-01-02 15:04"), session}
			if got != testCase.want {
				t.Fatalf("got %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestMonthsBack(t *testing.T) {
	for _, testCase := range []struct{ date, want string }{
		{"2026-12-09", "2026-11-09"},
		{"2026-03-31", "2026-02-28"},
		{"2028-03-31", "2028-02-29"},
	} {
		date, _ := time.Parse(time.DateOnly, testCase.date)
		if got := monthsBack(date, 1).Format(time.DateOnly); got != testCase.want {
			t.Errorf("monthsBack(%s, 1) = %s, want %s", testCase.date, got, testCase.want)
		}
	}
}

func TestRangeChanges(t *testing.T) {
	closes := []queries.DailyClosesSinceRow{
		closeOn("2025-12-08", 80),  // 1Y: on the date
		closeOn("2025-12-31", 90),  // YTD: last close of the previous year
		closeOn("2026-06-05", 100), // 6M: the date (06-09) has no bar, so the newest before it
		closeOn("2026-11-09", 120), // 1M
		closeOn("2026-12-08", 126),
	}
	previousClose := 126.0
	changes := rangeChanges(closes, 129.86, &previousClose, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	want := []struct {
		name            string
		amount, percent float64
	}{
		{"1D", 3.86, 3.06},
		{"1M", 9.86, 8.22},
		{"6M", 29.86, 29.86},
		{"1Y", 49.86, 62.33},
		{"YTD", 39.86, 44.29},
	}
	if len(changes) != len(want) {
		t.Fatalf("changes = %+v", changes)
	}
	for index, expected := range want {
		change := changes[index]
		if change.Range != expected.name || change.Amount == nil || *change.Amount != expected.amount || *change.Percent != expected.percent {
			t.Errorf("%s: got %+v (amount %v, percent %v), want %v / %v", expected.name, change, deref(change.Amount), deref(change.Percent), expected.amount, expected.percent)
		}
	}

	t.Run("recent listing has no long-range reference", func(t *testing.T) {
		recent := []queries.DailyClosesSinceRow{closeOn("2026-09-15", 50), closeOn("2026-12-08", 60)}
		changes := rangeChanges(recent, 61, nil, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
		for _, change := range changes {
			wantNull := change.Range != "1M"
			if (change.Amount == nil) != wantNull || (change.Percent == nil) != wantNull {
				t.Errorf("%s: amount %v percent %v, want null = %v", change.Range, deref(change.Amount), deref(change.Percent), wantNull)
			}
		}
	})
}

func deref(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func TestBeforeOvernight(t *testing.T) {
	for _, testCase := range []struct{ end, want string }{
		{"2026-12-17 15:30", "2026-12-17 15:30"}, // regular hours stay
		{"2026-12-17 19:45", "2026-12-17 19:45"}, // after-hours stays
		{"2026-12-17 22:13", "2026-12-17 19:59"}, // overnight before midnight
		{"2026-12-18 02:00", "2026-12-17 19:59"}, // overnight after midnight
		{"2026-12-18 04:00", "2026-12-18 04:00"}, // pre-market
	} {
		if got := beforeOvernight(newYorkTime(testCase.end)); !got.Equal(newYorkTime(testCase.want)) {
			t.Errorf("end %s: %v, want %s", testCase.end, got.In(newYork), testCase.want)
		}
	}
}
