package stocks

import (
	"testing"
	"time"

	"stock-sense-api/internal/provider"
)

// barsEvery returns bars every step from from (inclusive) to to (exclusive), New York wall times.
func barsEvery(step time.Duration, from, to time.Time) []provider.Bar {
	var bars []provider.Bar
	for barTime := from; barTime.Before(to); barTime = barTime.Add(step) {
		bars = append(bars, provider.Bar{Time: barTime.UTC()})
	}
	return bars
}

func TestLatestHour(t *testing.T) {
	// After-hours: 1-minute bars from 16:30 to 17:44 (75 bars).
	bars := barsEvery(time.Minute, newYorkTime("2026-12-09 16:30"), newYorkTime("2026-12-09 17:45"))
	hour := latestHour(bars)
	if len(hour) != 60 || !hour[0].Time.Equal(newYorkTime("2026-12-09 16:45").UTC()) || !hour[59].Time.Equal(newYorkTime("2026-12-09 17:44").UTC()) {
		t.Fatalf("got %d bars from %v to %v, want 60 from 16:45 to 17:44", len(hour), hour[0].Time.In(newYork), hour[len(hour)-1].Time.In(newYork))
	}

	// A thin symbol with gaps keeps only what traded in that hour.
	sparse := []provider.Bar{{Time: newYorkTime("2026-12-09 15:00").UTC()}, {Time: newYorkTime("2026-12-09 16:10").UTC()}, {Time: newYorkTime("2026-12-09 16:50").UTC()}}
	if got := latestHour(sparse); len(got) != 2 {
		t.Fatalf("sparse: got %d bars, want 2", len(got))
	}
	if got := latestHour(nil); got != nil {
		t.Fatalf("no bars: got %v, want nil", got)
	}
}

func TestLatestSessionDay(t *testing.T) {
	fiveMinutes := 5 * time.Minute
	tuesday := barsEvery(fiveMinutes, newYorkTime("2026-12-08 04:00"), newYorkTime("2026-12-08 20:00"))
	tuesdayNight := barsEvery(fiveMinutes, newYorkTime("2026-12-08 21:00"), newYorkTime("2026-12-09 04:00"))
	wednesdayPre := barsEvery(fiveMinutes, newYorkTime("2026-12-09 04:00"), newYorkTime("2026-12-09 04:30"))
	friday := barsEvery(fiveMinutes, newYorkTime("2026-12-11 04:00"), newYorkTime("2026-12-11 20:00"))
	sundayNight := barsEvery(fiveMinutes, newYorkTime("2026-12-13 20:00"), newYorkTime("2026-12-13 23:00"))
	regularOnly := barsEvery(fiveMinutes, newYorkTime("2026-12-10 09:30"), newYorkTime("2026-12-10 16:00"))

	join := func(parts ...[]provider.Bar) []provider.Bar {
		var all []provider.Bar
		for _, part := range parts {
			all = append(all, part...)
		}
		return all
	}
	for _, testCase := range []struct {
		name       string
		bars       []provider.Bar
		wantCount  int
		wantFirst  time.Time
		wantLatest time.Time
	}{
		{"after-hours, same day", barsEvery(fiveMinutes, newYorkTime("2026-12-08 04:00"), newYorkTime("2026-12-08 17:45")), 165, newYorkTime("2026-12-08 04:00"), newYorkTime("2026-12-08 17:40")},
		{"overnight drops the night bars", join(tuesday, tuesdayNight), 192, newYorkTime("2026-12-08 04:00"), newYorkTime("2026-12-08 19:55")},
		{"pre-market starts a new day", join(tuesday, tuesdayNight, wednesdayPre), 6, newYorkTime("2026-12-09 04:00"), newYorkTime("2026-12-09 04:25")},
		{"weekend and Sunday overnight show Friday", join(friday, sundayNight), 192, newYorkTime("2026-12-11 04:00"), newYorkTime("2026-12-11 19:55")},
		{"no pre-market or after-hours trades", regularOnly, 78, newYorkTime("2026-12-10 09:30"), newYorkTime("2026-12-10 15:55")},
	} {
		day := latestSessionDay(testCase.bars)
		if len(day) != testCase.wantCount || !day[0].Time.Equal(testCase.wantFirst.UTC()) || !day[len(day)-1].Time.Equal(testCase.wantLatest.UTC()) {
			t.Errorf("%s: got %d bars %v to %v, want %d from %v to %v", testCase.name, len(day), day[0].Time.In(newYork), day[len(day)-1].Time.In(newYork),
				testCase.wantCount, testCase.wantFirst, testCase.wantLatest)
		}
	}
	if got := latestSessionDay(sundayNight); got != nil {
		t.Fatalf("only overnight bars: got %d, want none", len(got))
	}
}
