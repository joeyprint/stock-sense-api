package stocks

import (
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/queries"
)

func TestBuildDayLines(t *testing.T) {
	open := newYorkTime("2026-11-27 09:30") // a half day: SPY trades to 12:55
	bars := map[string][]provider.Bar{
		"SPY":  {{Time: open, Close: 10}, {Time: open.Add(5 * time.Minute), Close: 11}, {Time: newYorkTime("2026-11-27 12:55"), Close: 12}},
		"THIN": {{Time: open.Add(10 * time.Minute), Close: 20}},
		"NEW":  {{Time: open.Add(5 * time.Minute), Close: 30}},
	}
	previous := map[string]float64{"SPY": 9, "THIN": 19}
	lines := buildDayLines(bars, []string{"SPY", "THIN", "NEW", "NONE"}, previous, open, newYorkTime("2026-11-27 17:00"))
	if spy := lines["SPY"]; len(spy) != 42 || spy[0] != 10 || spy[2] != 11 || spy[41] != 12 {
		t.Fatalf("SPY %v, want 42 points ending at 12", spy)
	}
	if thin := lines["THIN"]; len(thin) != 42 || thin[0] != 19 || thin[1] != 19 || thin[2] != 20 || thin[41] != 20 {
		t.Fatalf("THIN %v, want the previous close until its first trade", thin)
	}
	if fresh := lines["NEW"]; fresh[0] != 30 {
		t.Fatalf("NEW %v, want a listing without a previous close to start at its first trade", fresh)
	}
	if none := lines["NONE"]; none == nil || len(none) != 0 {
		t.Fatalf("NONE %v, want []", none)
	}

	// While open, only finished bars count: with data up to 09:39 the 09:35 bar is not done.
	growing := buildDayLines(bars, []string{"SPY"}, previous, open, newYorkTime("2026-11-27 09:39"))
	if !reflect.DeepEqual(growing["SPY"], []float64{10}) {
		t.Fatalf("growing %v, want [10]", growing["SPY"])
	}
}

func TestLineDay(t *testing.T) {
	closes := []queries.DailyClosesSinceRow{
		{Date: pgtype.Date{Time: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), Valid: true}},
		{Date: pgtype.Date{Time: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), Valid: true}},
	}
	monday, friday := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	for _, testCase := range []struct {
		latest string
		want   time.Time
	}{
		{"2026-12-14 08:00", friday}, // pre-market: the last full day
		{"2026-12-14 09:34", friday}, // the first 5-minute bar is not finished
		{"2026-12-14 09:35", monday}, // open
		{"2026-12-14 21:00", monday}, // overnight after the session
		{"2026-12-15 01:00", monday}, // overnight after midnight
		{"2026-12-13 21:00", friday}, // Sunday evening
	} {
		latest := &minuteBar{bar: provider.Bar{Time: newYorkTime(testCase.latest)}, found: true}
		if got := lineDay(latest, closes); !got.Equal(testCase.want) {
			t.Errorf("latest %s: day %v, want %v", testCase.latest, got, testCase.want)
		}
	}
	if got := lineDay(nil, closes); !got.Equal(monday) {
		t.Errorf("no minute bar: %v, want the newest stored day", got)
	}
}
