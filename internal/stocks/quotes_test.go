package stocks

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestQuotes(t *testing.T) {
	ctx := context.Background()
	now := detailsNow
	providers := newFakeProviders()
	providers.minuteBars.noBarFor = map[string]bool{"ACME": true} // ACME: no minute bar, no daily bars
	service := providers.service(t, &now)

	quotes, source, providerErrs, err := service.Quotes(ctx, []string{"NVDA", "ACME"})
	if err != nil || len(providerErrs) > 0 {
		t.Fatal(err, providerErrs)
	}
	nvda := quotes["NVDA"]
	if nvda == nil || nvda.Last != 128.26 || *nvda.PreviousClose != 129.86 || *nvda.ChangePercent != -1.23 ||
		!nvda.Time.Equal(time.Date(2026, 12, 9, 5, 30, 0, 0, time.UTC)) {
		t.Fatalf("NVDA quote %+v", nvda)
	}
	// 1M reference is the 9 Nov close, the same one the details 1M change measures from.
	if want := []float64{120, 130.87, 129.86}; !reflect.DeepEqual(nvda.Sparkline, want) {
		t.Fatalf("sparkline %v, want %v", nvda.Sparkline, want)
	}
	if _, found := quotes["ACME"]; found {
		t.Fatalf("ACME has no data, want no quote")
	}
	if source.Provider != "alpaca" || source.Delayed || !source.AsOfTime.Equal(nvda.Time) {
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
		if quotes["NVDA"] == nil || quotes["NVDA"].Last != 128.26 {
			t.Fatalf("NVDA quote %+v, want the cached bar", quotes["NVDA"])
		}
	})
}
