package stocks

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestSignals(t *testing.T) {
	ctx := context.Background()
	now := detailsNow // 01:00 New York on 9 Dec: the 9 Dec bar is still forming
	providers := newFakeProviders()
	providers.dailyBars.bars = weekdayBars("2021-12-09", "2026-12-09")
	service := providers.service(t, &now)

	details, _, err := service.Details(ctx, "NVDA") // also stores the bars
	if err != nil {
		t.Fatal(err)
	}
	if details.Signal == nil || details.Signal.AsOfDate != "2026-12-08" || details.Signal.Monthly == nil {
		t.Fatalf("details signal = %+v, want daily and monthly as of 2026-12-08", details.Signal)
	}

	for _, testCase := range []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, 12, 9, 21, 14, 0, 0, time.UTC), "2026-12-08"}, // 16:14 New York
		{time.Date(2026, 12, 9, 21, 15, 0, 0, time.UTC), "2026-12-09"}, // 16:15: close plus the SIP delay
	} {
		now = testCase.now
		bySymbol, err := service.Signals(ctx, []string{"NVDA", "ZZZZ"})
		if err != nil || len(bySymbol) != 1 || bySymbol["NVDA"].AsOfDate != testCase.want {
			t.Fatalf("at %s: got %+v err %v, want only NVDA as of %s", now, bySymbol, err, testCase.want)
		}
	}
	now = detailsNow
	again, _ := service.Signals(ctx, []string{"NVDA"})
	if !reflect.DeepEqual(again["NVDA"], details.Signal) {
		t.Error("Signals and Details disagree")
	}
}

func TestSignalsYoungListing(t *testing.T) {
	now := detailsNow
	providers := newFakeProviders()
	providers.dailyBars.bars = weekdayBars("2026-10-27", "2026-12-08") // 31 bars
	details, _, err := providers.service(t, &now).Details(context.Background(), "NVDA")
	if err != nil || details.Signal != nil {
		t.Fatalf("signal = %+v err %v, want null under 60 days", details.Signal, err)
	}
}

func TestDaySignal(t *testing.T) {
	ctx := context.Background()
	now := detailsNow // the 9 Dec bar is still forming, so the day is 8 Dec
	providers := newFakeProviders()
	providers.dailyBars.bars = weekdayBars("2021-12-09", "2026-12-09")
	last := len(providers.dailyBars.bars) - 2 // index of 8 Dec
	providers.dailyBars.bars[last].Close = providers.dailyBars.bars[last-1].Close * 1.03456
	service := providers.service(t, &now)

	day, found, providerErr, err := service.DaySignal(ctx, "NVDA") // refreshes: nothing stored before
	if err != nil || providerErr != nil || !found {
		t.Fatalf("found %v, errs %v %v", found, providerErr, err)
	}
	if day.Signal.AsOfDate != "2026-12-08" || day.ChangePercent != 3.46 {
		t.Errorf("day = %s %v, want 2026-12-08 and 3.46", day.Signal.AsOfDate, day.ChangePercent)
	}
	if _, found, _, _ := service.DaySignal(ctx, "ZZZZ"); found {
		t.Error("a stock without bars has no signal")
	}
}
