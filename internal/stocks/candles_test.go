package stocks

import (
	"context"
	"errors"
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
		{"pre-market still shows the day before", join(tuesday, tuesdayNight, wednesdayPre), 192, newYorkTime("2026-12-08 04:00"), newYorkTime("2026-12-08 19:55")},
		{"the open starts the new day", join(tuesday, wednesdayPre, barsEvery(fiveMinutes, newYorkTime("2026-12-09 09:30"), newYorkTime("2026-12-09 09:40"))), 8, newYorkTime("2026-12-09 04:00"), newYorkTime("2026-12-09 09:35")},
		{"a listing not yet open shows its pre-market", wednesdayPre, 6, newYorkTime("2026-12-09 04:00"), newYorkTime("2026-12-09 04:25")},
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

func TestCandles(t *testing.T) {
	ctx := context.Background()
	now := detailsNow // 01:00 New York 9 Dec, overnight; newest minute bar 19:59 on 8 Dec
	providers := newFakeProviders()
	tuesday := barsEvery(5*time.Minute, newYorkTime("2026-12-08 04:00"), newYorkTime("2026-12-08 20:00"))
	night := barsEvery(5*time.Minute, newYorkTime("2026-12-08 21:00"), newYorkTime("2026-12-09 00:35"))
	providers.minuteBars.intraday = map[string][]provider.Bar{
		"5Min": append(tuesday, night...),
		"1Min": barsEvery(time.Minute, newYorkTime("2026-12-08 23:00"), newYorkTime("2026-12-09 00:31")),
	}
	service := providers.service(t, &now)

	t.Run("daily ranges start at the change reference", func(t *testing.T) {
		details, _, err := service.Details(ctx, "NVDA")
		if err != nil {
			t.Fatal(err)
		}
		for _, testCase := range []struct {
			rangeName  string
			wantBars   int
			wantFirst  string
			wantChange string
		}{
			{"1M", 3, "2026-11-06", "1M"},
			{"6M", 4, "2026-06-08", "6M"},
			{"1Y", 6, "2025-12-08", "1Y"},
			{"YTD", 5, "2025-12-31", "YTD"},
		} {
			candles, providerErrs, err := service.Candles(ctx, "NVDA", testCase.rangeName)
			if err != nil || len(providerErrs) != 0 {
				t.Fatalf("%s: err %v, provider errors %v", testCase.rangeName, err, providerErrs)
			}
			first := time.Unix(candles.Bars[0].Time, 0).UTC()
			if len(candles.Bars) != testCase.wantBars || first.Format(time.DateOnly) != testCase.wantFirst || !first.Equal(time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, time.UTC)) {
				t.Errorf("%s: %d bars from %v, want %d from %s at 00:00 UTC", testCase.rangeName, len(candles.Bars), first, testCase.wantBars, testCase.wantFirst)
			}
			for _, change := range details.Changes {
				if change.Range == testCase.wantChange && *change.Amount != round(details.Price.Last-candles.Bars[0].Close, 4) {
					t.Errorf("%s: first close %v is not the change reference (amount %v)", testCase.rangeName, candles.Bars[0].Close, *change.Amount)
				}
			}
			if candles.IntervalMinutes != 1440 || candles.Source.Delayed || candles.Source.AsOfTime.Format(time.DateOnly) != "2026-12-08" {
				t.Errorf("%s: interval %d, source %+v", testCase.rangeName, candles.IntervalMinutes, candles.Source)
			}
		}
	})

	t.Run("1D is the last session day without overnight bars", func(t *testing.T) {
		candles, _, err := service.Candles(ctx, "NVDA", "1D")
		if err != nil {
			t.Fatal(err)
		}
		first, last := time.Unix(candles.Bars[0].Time, 0), time.Unix(candles.Bars[len(candles.Bars)-1].Time, 0)
		if len(candles.Bars) != 192 || !first.Equal(newYorkTime("2026-12-08 04:00")) || !last.Equal(newYorkTime("2026-12-08 19:55")) || candles.IntervalMinutes != 5 {
			t.Fatalf("got %d bars %v to %v, interval %d", len(candles.Bars), first.In(newYork), last.In(newYork), candles.IntervalMinutes)
		}
		if want := now.Add(-15*time.Minute).AddDate(0, 0, -5); !providers.minuteBars.gotStart.Equal(want) {
			t.Fatalf("start sent %v, want %v", providers.minuteBars.gotStart, want)
		}
	})

	t.Run("1H ends at the newest bar", func(t *testing.T) {
		candles, _, err := service.Candles(ctx, "NVDA", "1H")
		if err != nil {
			t.Fatal(err)
		}
		first, last := time.Unix(candles.Bars[0].Time, 0), time.Unix(candles.Bars[len(candles.Bars)-1].Time, 0)
		if len(candles.Bars) != 60 || !first.Equal(newYorkTime("2026-12-08 23:31")) || !last.Equal(newYorkTime("2026-12-09 00:30")) || candles.IntervalMinutes != 1 {
			t.Fatalf("got %d bars %v to %v, interval %d", len(candles.Bars), first.In(newYork), last.In(newYork), candles.IntervalMinutes)
		}
	})

	t.Run("within 60 s nothing is fetched again", func(t *testing.T) {
		calls := providers.minuteBars.intradayCalls
		now = detailsNow.Add(59 * time.Second)
		if _, _, err := service.Candles(ctx, "NVDA", "1D"); err != nil || providers.minuteBars.intradayCalls != calls {
			t.Fatalf("err %v, intraday calls %d, want %d", err, providers.minuteBars.intradayCalls, calls)
		}
	})

	t.Run("Alpaca down serves the last result as delayed", func(t *testing.T) {
		providers.minuteBars.intradayErr = errors.New("alpaca: status 500")
		defer func() { providers.minuteBars.intradayErr = nil }()
		now = detailsNow.Add(61 * time.Second)
		candles, providerErrs, err := service.Candles(ctx, "NVDA", "1D")
		if err != nil || len(providerErrs) != 1 || len(candles.Bars) != 192 || !candles.Source.Delayed {
			t.Fatalf("err %v, provider errors %v, %d bars, source %+v", err, providerErrs, len(candles.Bars), candles.Source)
		}
		if _, _, err := service.Candles(ctx, "TQQQ", "1D"); !errors.Is(err, ErrCandlesUnavailable) {
			t.Fatalf("never fetched: err %v, want ErrCandlesUnavailable", err)
		}
	})

	t.Run("Alpaca down still serves stored daily bars", func(t *testing.T) {
		alpacaDown := errors.New("alpaca: status 500")
		providers.minuteBars.err, providers.dailyBars.err = alpacaDown, alpacaDown
		defer func() { providers.minuteBars.err, providers.dailyBars.err = nil, nil }()
		now = detailsNow.Add(3 * time.Minute)
		candles, providerErrs, err := service.Candles(ctx, "NVDA", "1M")
		if err != nil || len(providerErrs) != 2 || len(candles.Bars) != 3 || !candles.Source.Delayed {
			t.Fatalf("err %v, provider errors %v, %d bars, source %+v", err, providerErrs, len(candles.Bars), candles.Source)
		}
	})

	t.Run("unknown or inactive symbol", func(t *testing.T) {
		if _, _, err := service.Candles(ctx, "ZZZZ", "1M"); !errors.Is(err, ErrSymbolNotFound) {
			t.Fatalf("err %v, want ErrSymbolNotFound", err)
		}
	})
}

func TestCandlesNewListing(t *testing.T) {
	now := detailsNow
	providers := newFakeProviders()
	providers.dailyBars.bars = []provider.Bar{dailyBar("2026-12-07", 20, 1), dailyBar("2026-12-08", 21, 1)}
	candles, _, err := providers.service(t, &now).Candles(context.Background(), "NVDA", "1Y")
	if err != nil || len(candles.Bars) != 2 || candles.Bars[0].Close != 20 {
		t.Fatalf("err %v, bars %+v, want both bars from the first one", err, candles.Bars)
	}
}
