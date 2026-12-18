package stocks

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"stock-sense-api/internal/indicator"
	"stock-sense-api/internal/provider"
)

// weekdayBars is one made-up bar per weekday from first to last, the close rising 0.1 a day.
func weekdayBars(first, last string) []provider.Bar {
	var bars []provider.Bar
	day, _ := time.Parse(time.DateOnly, first)
	end, _ := time.Parse(time.DateOnly, last)
	for ; !day.After(end); day = day.AddDate(0, 0, 1) {
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			bars = append(bars, dailyBar(day.Format(time.DateOnly), 100+0.1*float64(len(bars)), 1000))
		}
	}
	return bars
}

func TestIndicatorsDaily(t *testing.T) {
	ctx := context.Background()
	now := detailsNow
	providers := newFakeProviders()
	providers.dailyBars.bars = weekdayBars("2021-12-09", "2026-12-08") // 5 years, about 1,300 bars
	service := providers.service(t, &now)
	ids := []string{"ema200", "rsi14", "supertrend"}

	for _, rangeName := range []string{"1M", "6M", "1Y", "YTD"} {
		candles, _, err := service.Candles(ctx, "NVDA", rangeName)
		if err != nil {
			t.Fatal(err)
		}
		got, providerErrs, err := service.Indicators(ctx, "NVDA", rangeName, ids)
		if err != nil || len(providerErrs) != 0 {
			t.Fatalf("%s: err %v, provider errors %v", rangeName, err, providerErrs)
		}
		if got.IntervalMinutes != 1440 || got.Source.Delayed != candles.Source.Delayed || !got.Source.AsOfTime.Equal(*candles.Source.AsOfTime) || len(got.Indicators) != 3 {
			t.Fatalf("%s: interval %d, source %+v (candles %+v), %d indicators", rangeName, got.IntervalMinutes, got.Source, candles.Source, len(got.Indicators))
		}
		for index, series := range got.Indicators {
			if series.ID != ids[index] {
				t.Errorf("%s: indicator %d is %s, want %s (order as asked)", rangeName, index, series.ID, ids[index])
			}
			for _, line := range series.Lines {
				if len(line.Points) != len(candles.Bars) {
					t.Fatalf("%s %s/%s: %d points for %d candles", rangeName, series.ID, line.Name, len(line.Points), len(candles.Bars))
				}
				for pointIndex, point := range line.Points {
					if point.Time != candles.Bars[pointIndex].Time {
						t.Fatalf("%s %s/%s: point %d at %d, candle at %d", rangeName, series.ID, line.Name, pointIndex, point.Time, candles.Bars[pointIndex].Time)
					}
					if series.ID == "ema200" && point.Value == nil {
						t.Fatalf("%s: ema200 point %d is null with 5 years stored", rangeName, pointIndex)
					}
				}
			}
		}
	}

	t.Run("values are those of the whole history", func(t *testing.T) {
		got, _, _ := service.Indicators(ctx, "NVDA", "1M", []string{"ema20"})
		bars := make([]indicator.Bar, len(providers.dailyBars.bars))
		for index, bar := range providers.dailyBars.bars {
			bars[index] = indicator.Bar{Time: bar.Time, Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close, Volume: bar.Volume}
		}
		ema20, _ := indicator.Find("ema20")
		want := ema20.Compute(bars)[0].Values
		points := got.Indicators[0].Lines[0].Points
		if last := *points[len(points)-1].Value; last != want[len(want)-1] {
			t.Fatalf("last ema20 %v, want %v", last, want[len(want)-1])
		}
	})

	t.Run("JSON: levels, zone and line names", func(t *testing.T) {
		got, _, _ := service.Indicators(ctx, "NVDA", "1M", []string{"ema20", "rsi14"})
		encoded, _ := json.Marshal(got.Indicators)
		var decoded []struct {
			Levels []float64 `json:"levels"`
			Zone   *string   `json:"zone"`
			Lines  []struct {
				Name string `json:"name"`
			} `json:"lines"`
		}
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		ema20, rsi14 := decoded[0], decoded[1]
		if ema20.Levels == nil || len(ema20.Levels) != 0 || ema20.Zone != nil || ema20.Lines[0].Name != "ema" {
			t.Errorf("ema20: %s", encoded)
		}
		// Only rising closes: RSI 100.
		if len(rsi14.Levels) != 2 || rsi14.Zone == nil || *rsi14.Zone != "OVERBOUGHT" || rsi14.Lines[0].Name != "rsi" {
			t.Errorf("rsi14: %s", encoded)
		}
	})
}

func TestIndicatorsYoungListing(t *testing.T) {
	now := detailsNow
	providers := newFakeProviders()
	providers.dailyBars.bars = weekdayBars("2026-10-27", "2026-12-08") // 31 bars
	got, _, err := providers.service(t, &now).Indicators(context.Background(), "NVDA", "YTD", []string{"ema50", "rsi14"})
	if err != nil {
		t.Fatal(err)
	}
	ema50, rsi14 := got.Indicators[0], got.Indicators[1]
	if len(ema50.Lines[0].Points) != 31 {
		t.Fatalf("%d points, want one per candle", len(ema50.Lines[0].Points))
	}
	for _, point := range ema50.Lines[0].Points {
		if point.Value != nil {
			t.Fatalf("ema50 at %d = %v with 31 bars, want null", point.Time, *point.Value)
		}
	}
	if rsi14.Lines[0].Points[30].Value == nil || rsi14.Lines[0].Points[13].Value != nil {
		t.Fatal("rsi14 should start on the 15th bar")
	}
}

func TestIndicatorsOneDay(t *testing.T) {
	ctx := context.Background()
	now := detailsNow
	providers := newFakeProviders()
	session := barsEvery(5*time.Minute, newYorkTime("2026-12-08 04:00"), newYorkTime("2026-12-08 20:00"))
	for index := range session {
		price := 100 + float64(index%10) // the typical price of each bar is its close
		session[index].Open, session[index].High, session[index].Low, session[index].Close, session[index].Volume = price, price, price, price, 100
	}
	providers.minuteBars.intraday = map[string][]provider.Bar{"5Min": session}
	service := providers.service(t, &now)

	got, _, err := service.Indicators(ctx, "NVDA", "1D", []string{"vwap"})
	if err != nil {
		t.Fatal(err)
	}
	points := got.Indicators[0].Lines[0].Points
	if got.IntervalMinutes != 5 || len(points) != 192 || points[0].Time != newYorkTime("2026-12-08 04:00").Unix() {
		t.Fatalf("interval %d, %d points, first at %d", got.IntervalMinutes, len(points), points[0].Time)
	}
	// Equal volume everywhere: VWAP is the average close so far. Bars 0-9 close at 100-109.
	if *points[0].Value != 100 || *points[9].Value != 104.5 {
		t.Fatalf("vwap %v, %v, want 100 and 104.5", *points[0].Value, *points[9].Value)
	}

	providers.minuteBars.intradayErr = errors.New("alpaca: status 500")
	now = detailsNow.Add(61 * time.Second)
	stale, providerErrs, err := service.Indicators(ctx, "NVDA", "1D", []string{"vwap"})
	if err != nil || len(providerErrs) != 1 || !stale.Source.Delayed || len(stale.Indicators[0].Lines[0].Points) != 192 {
		t.Fatalf("Alpaca down: err %v, provider errors %v, source %+v", err, providerErrs, stale.Source)
	}
	if _, _, err := service.Indicators(ctx, "TQQQ", "1D", []string{"vwap"}); !errors.Is(err, ErrCandlesUnavailable) {
		t.Fatalf("never fetched: err %v, want ErrCandlesUnavailable", err)
	}
	if _, _, err := service.Indicators(ctx, "ZZZZ", "1M", []string{"ema20"}); !errors.Is(err, ErrSymbolNotFound) {
		t.Fatalf("unknown symbol: err %v, want ErrSymbolNotFound", err)
	}
}

func TestIndicatorsOneHour(t *testing.T) {
	ctx := context.Background()
	now := detailsNow
	providers := newFakeProviders()
	minutes := barsEvery(time.Minute, newYorkTime("2026-12-08 04:00"), newYorkTime("2026-12-08 20:30")) // 04:00 to 20:29
	for index := range minutes {
		price := 100 + float64(index%10) // averages 104.5 over whole tens
		if index >= 930 {                // the 1H window starts at 19:30
			price = 200
		}
		minutes[index].Open, minutes[index].High, minutes[index].Low, minutes[index].Close, minutes[index].Volume = price, price, price, price, 100
	}
	providers.minuteBars.intraday = map[string][]provider.Bar{"1Min": minutes}
	providers.minuteBars.bar, providers.minuteBars.found = minutes[len(minutes)-1], true
	service := providers.service(t, &now)

	got, _, err := service.Indicators(ctx, "NVDA", "1H", []string{"vwap"})
	if err != nil {
		t.Fatal(err)
	}
	points := got.Indicators[0].Lines[0].Points
	if got.IntervalMinutes != 1 || len(points) != 60 || points[0].Time != newYorkTime("2026-12-08 19:30").Unix() {
		t.Fatalf("interval %d, %d points, first at %d", got.IntervalMinutes, len(points), points[0].Time)
	}
	if !providers.minuteBars.gotStart.Equal(newYorkTime("2026-12-08 04:00")) {
		t.Fatalf("session fetched from %v, want 04:00 New York", providers.minuteBars.gotStart)
	}
	// Equal volume: VWAP is the average close since 04:00 (930 bars at 104.5 on average, 30 at 200), not 200 from the left edge.
	if last := points[29]; last.Value == nil || *last.Value != (930*104.5+30*200)/960 {
		t.Fatalf("vwap at 19:59 %v, want %v", last.Value, (930*104.5+30*200)/960)
	}
	if points[30].Value != nil || points[59].Value != nil {
		t.Fatal("candles from 20:00 should be null")
	}
}
