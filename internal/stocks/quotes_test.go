package stocks

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"stock-sense-api/internal/provider"
)

func TestQuotes(t *testing.T) {
	ctx := context.Background()
	now := detailsNow
	providers := newFakeProviders()
	providers.minuteBars.noBarFor = map[string]bool{"ACME": true} // ACME: no minute bar, no daily bars
	// The latest bar is overnight on 9 Dec, so the day line is 8 Dec: 09:30, no trade at 09:35, 09:40, the last at 15:55.
	providers.minuteBars.fiveMinute = map[string][]provider.Bar{"NVDA": {
		{Time: newYorkTime("2026-12-08 09:00"), Close: 1}, {Time: newYorkTime("2026-12-08 09:30"), Close: 131},
		{Time: newYorkTime("2026-12-08 09:40"), Close: 132}, {Time: newYorkTime("2026-12-08 15:55"), Close: 129.86},
		{Time: newYorkTime("2026-12-08 16:00"), Close: 2},
	}}
	service := providers.service(t, &now)

	quotes, source, providerErrs, err := service.Quotes(ctx, []string{"NVDA", "ACME"})
	if err != nil || len(providerErrs) > 0 {
		t.Fatal(err, providerErrs)
	}
	if !providers.minuteBars.gotEnd.Equal(newYorkTime("2026-12-08 19:59")) {
		t.Fatalf("latest bar asked up to %v, want 19:59 New York: overnight trades are not shown", providers.minuteBars.gotEnd.In(newYork))
	}
	nvda := quotes["NVDA"]
	// The bar is after-hours: the header is the 8 Dec close, the 19:59 trade sits in extended.
	if nvda == nil || nvda.Last != 129.86 || *nvda.PreviousClose != 130.87 || *nvda.ChangePercent != -0.77 ||
		!nvda.Time.Equal(newYorkTime("2026-12-08 16:00")) || nvda.Extended == nil || nvda.Extended.Last != 128.26 {
		t.Fatalf("NVDA quote %+v", nvda)
	}
	// 1M reference is the 6 Nov close, the same one the details 1M change measures from.
	if want := []float64{120, 130.87, 129.86}; !reflect.DeepEqual(nvda.Sparkline, want) {
		t.Fatalf("sparkline %v, want %v", nvda.Sparkline, want)
	}
	if day := nvda.SparklineDay; len(day) != 78 || day[0] != 131 || day[1] != 131 || day[2] != 132 || day[3] != 132 || day[77] != 129.86 {
		t.Fatalf("sparklineDay %v", day)
	}
	if _, found := quotes["ACME"]; found {
		t.Fatalf("ACME has no data, want no quote")
	}
	if source.Provider != "alpaca" || source.Delayed || !source.AsOfTime.Equal(nvda.Extended.Time) { // the newest trade shown
		t.Fatalf("source %+v", source)
	}

	t.Run("same numbers as details", func(t *testing.T) {
		details, _, err := service.Details(ctx, "NVDA")
		if err != nil {
			t.Fatal(err)
		}
		if details.Price.Last != nvda.Last || *details.Changes[0].Percent != *nvda.ChangePercent || *details.Price.PreviousClose != *nvda.PreviousClose {
			t.Fatalf("details %+v %+v, quote %+v", details.Price, details.Changes[0], nvda)
		}
	})

	t.Run("no provider calls within 60 seconds", func(t *testing.T) {
		dailyCalls, minuteCalls := providers.dailyBars.calls, providers.minuteBars.calls
		now = detailsNow.Add(59 * time.Second)
		if _, _, _, err := service.Quotes(ctx, []string{"NVDA", "ACME"}); err != nil {
			t.Fatal(err)
		}
		if providers.dailyBars.calls != dailyCalls || providers.minuteBars.calls != minuteCalls {
			t.Fatalf("calls daily %d→%d, minute %d→%d", dailyCalls, providers.dailyBars.calls, minuteCalls, providers.minuteBars.calls)
		}
	})

	t.Run("stored symbols share one daily request", func(t *testing.T) {
		now = detailsNow.Add(2 * time.Minute)
		providers.dailyBars.symbolsSent = nil
		if _, _, _, err := service.Quotes(ctx, []string{"NVDA"}); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(providers.dailyBars.symbolsSent, []string{"NVDA"}) || !providers.dailyBars.start.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, newYork)) {
			t.Fatalf("sent %v from %v, want [NVDA] from the newest stored day", providers.dailyBars.symbolsSent, providers.dailyBars.start)
		}
		if providers.minuteBars.fiveMinuteCalls != 1 {
			t.Fatalf("five-minute calls %d, want 1: a finished day is kept", providers.minuteBars.fiveMinuteCalls)
		}
	})

	t.Run("trading marks the source delayed", func(t *testing.T) {
		now = detailsNow.Add(4 * time.Minute)
		providers.minuteBars.bar.Time = now.Add(-15 * time.Minute)
		_, source, _, err := service.Quotes(ctx, []string{"NVDA"})
		if err != nil || !source.Delayed {
			t.Fatalf("source %+v, err %v", source, err)
		}
	})

	t.Run("Alpaca down uses the last minute bar", func(t *testing.T) {
		now = detailsNow.Add(6 * time.Minute)
		providers.minuteBars.err = errors.New("alpaca 500")
		providers.dailyBars.err = errors.New("alpaca 500")
		quotes, source, providerErrs, err := service.Quotes(ctx, []string{"NVDA"})
		if err != nil || len(providerErrs) == 0 || !source.Delayed {
			t.Fatalf("err %v, providerErrs %v, source %+v", err, providerErrs, source)
		}
		if quotes["NVDA"] == nil || quotes["NVDA"].Extended == nil || quotes["NVDA"].Extended.Last != 128.26 {
			t.Fatalf("NVDA quote %+v, want the cached bar", quotes["NVDA"])
		}
	})
}
