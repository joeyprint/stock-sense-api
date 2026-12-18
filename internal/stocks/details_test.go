package stocks

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/storetest"
)

type fakeMinuteBars struct {
	mu       sync.Mutex // Quotes calls LatestMinuteBar in parallel
	bar      provider.Bar
	found    bool
	err      error
	calls    int
	noBarFor map[string]bool // symbols answered "not found"
	gotEnd   time.Time

	intraday      map[string][]provider.Bar // by timeframe
	intradayErr   error
	intradayCalls int
	gotStart      time.Time

	fiveMinute      map[string][]provider.Bar // by symbol
	fiveMinuteCalls int
}

func (fake *fakeMinuteBars) FiveMinuteBars(_ context.Context, symbols []string, start, end time.Time) (map[string][]provider.Bar, error) {
	fake.fiveMinuteCalls++
	barsBySymbol := map[string][]provider.Bar{}
	for _, symbol := range symbols {
		for _, bar := range fake.fiveMinute[symbol] {
			if !bar.Time.Before(start) && !bar.Time.After(end) {
				barsBySymbol[symbol] = append(barsBySymbol[symbol], bar)
			}
		}
	}
	return barsBySymbol, nil
}

func (fake *fakeMinuteBars) IntradayBars(_ context.Context, _ string, timeframe string, start, end time.Time) ([]provider.Bar, error) {
	fake.intradayCalls++
	fake.gotStart = start
	if fake.intradayErr != nil {
		return nil, fake.intradayErr
	}
	var bars []provider.Bar
	for _, bar := range fake.intraday[timeframe] {
		if !bar.Time.Before(start) && !bar.Time.After(end) {
			bars = append(bars, bar)
		}
	}
	return bars, nil
}

func (fake *fakeMinuteBars) LatestMinuteBar(_ context.Context, symbol string, end time.Time) (provider.Bar, bool, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	fake.calls++
	fake.gotEnd = end
	if fake.noBarFor[symbol] {
		return provider.Bar{}, false, fake.err
	}
	return fake.bar, fake.found, fake.err
}

type fakeClock struct {
	clock provider.MarketClock
	err   error
	calls int
}

func (fake *fakeClock) Clock(context.Context) (provider.MarketClock, error) {
	fake.calls++
	return fake.clock, fake.err
}

type fakeProviders struct {
	finnhub    *fakeFinnhub
	dailyBars  *fakeDailyBars
	minuteBars *fakeMinuteBars
	clock      *fakeClock
}

// 9 Dec 2026 06:00 UTC = 01:00 New York, market closed; newest minute bar is overnight.
var detailsNow = time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)

func newFakeProviders() fakeProviders {
	return fakeProviders{
		finnhub: &fakeFinnhub{profiles: map[string]provider.CompanyProfile{"NVDA": nvidiaProfile}},
		dailyBars: &fakeDailyBars{bars: []provider.Bar{
			dailyBar("2025-12-08", 80, 1), dailyBar("2025-12-31", 90, 1), dailyBar("2026-06-08", 100, 1),
			dailyBar("2026-11-06", 120, 1), dailyBar("2026-12-07", 130.87, 1), dailyBar("2026-12-08", 129.86, 1),
		}},
		minuteBars: &fakeMinuteBars{found: true, bar: provider.Bar{Time: time.Date(2026, 12, 9, 0, 59, 0, 0, time.UTC), Close: 128.26}}, // 19:59 after-hours,
		clock: &fakeClock{clock: provider.MarketClock{IsOpen: false,
			NextOpen: time.Date(2026, 12, 9, 9, 30, 0, 0, newYork), NextClose: time.Date(2026, 12, 9, 16, 0, 0, 0, newYork)}},
	}
}

func (providers fakeProviders) service(t *testing.T, now *time.Time) *Service {
	db := storetest.Pool(t)
	seedSymbols(t, db)
	service := NewService(db, providers.finnhub, providers.dailyBars, providers.minuteBars, providers.clock)
	service.now = func() time.Time { return *now }
	return service
}

func TestDetails(t *testing.T) {
	ctx := context.Background()
	now := detailsNow
	providers := newFakeProviders()
	service := providers.service(t, &now)

	details, providerErrs, err := service.Details(ctx, "NVDA")
	if err != nil || len(providerErrs) > 0 {
		t.Fatal(err, providerErrs)
	}
	got, _ := json.Marshal(details)
	want := `{"symbol":"NVDA","name":"NVIDIA Corporation","exchange":"NASDAQ","type":"stock","inWatchlist":false,` +
		`"profile":{"industry":"Semiconductors","logoUrl":"https://logo/nvda.png","website":"https://www.nvidia.com","marketCap":3129625883200,"ipoDate":"1999-01-22","asOfTime":"2026-12-09T06:00:00Z"},` +
		`"price":{"last":129.86,"time":"2026-12-08T21:00:00Z","previousClose":130.87,"extended":{"session":"AFTER_HOURS","last":128.26,"time":"2026-12-09T00:59:00Z","change":-1.6,"changePercent":-1.23}},` +
		`"changes":[{"range":"1D","amount":-1.01,"percent":-0.77},{"range":"1M","amount":9.86,"percent":8.22},{"range":"6M","amount":29.86,"percent":29.86},{"range":"1Y","amount":49.86,"percent":62.33},{"range":"YTD","amount":39.86,"percent":44.29}],` +
		`"market":{"isOpen":false,"nextOpen":"2026-12-09T14:30:00Z","nextClose":"2026-12-09T21:00:00Z"},"signal":null,` +
		`"source":{"provider":"alpaca","asOfTime":"2026-12-09T00:59:00Z","delayed":false}}`
	if string(got) != want {
		t.Fatalf("details\n got %s\nwant %s", got, want)
	}

	t.Run("provider answers are reused for 60 seconds", func(t *testing.T) {
		now = detailsNow.Add(59 * time.Second)
		if _, _, err := service.Details(ctx, "NVDA"); err != nil {
			t.Fatal(err)
		}
		if providers.finnhub.calls != 1 || providers.dailyBars.calls != 1 || providers.minuteBars.calls != 1 || providers.clock.calls != 1 {
			t.Fatalf("calls: finnhub %d, daily %d, minute %d, clock %d; want 1 each",
				providers.finnhub.calls, providers.dailyBars.calls, providers.minuteBars.calls, providers.clock.calls)
		}
		now = detailsNow.Add(61 * time.Second)
		if _, _, err := service.Details(ctx, "NVDA"); err != nil {
			t.Fatal(err)
		}
		if providers.finnhub.calls != 1 || providers.dailyBars.calls != 2 || providers.minuteBars.calls != 2 || providers.clock.calls != 2 {
			t.Fatalf("after 61 s calls: finnhub %d (7-day cache), daily %d, minute %d, clock %d",
				providers.finnhub.calls, providers.dailyBars.calls, providers.minuteBars.calls, providers.clock.calls)
		}
	})

	t.Run("trading in any session marks the price delayed", func(t *testing.T) {
		now = detailsNow.Add(5 * time.Minute)                      // past the 60 s cache of the previous subtest
		providers.minuteBars.bar.Time = now.Add(-15 * time.Minute) // e.g. after-hours: clock closed, bars still coming
		details, _, err := service.Details(ctx, "NVDA")
		if err != nil {
			t.Fatal(err)
		}
		if details.Market.IsOpen || !details.Source.Delayed {
			t.Fatalf("market %+v, source %+v: want clock closed and delayed", details.Market, details.Source)
		}
		providers.minuteBars.bar.Time = time.Date(2026, 12, 9, 5, 30, 0, 0, time.UTC)
	})

	t.Run("Alpaca down serves the newest stored close", func(t *testing.T) {
		alpacaDown := errors.New("alpaca: status 500")
		providers.minuteBars.err, providers.clock.err, providers.dailyBars.err = alpacaDown, alpacaDown, alpacaDown
		defer func() { providers.minuteBars.err, providers.clock.err, providers.dailyBars.err = nil, nil, nil }()
		now = detailsNow.Add(20 * time.Minute)
		details, providerErrs, err := service.Details(ctx, "NVDA")
		if err != nil {
			t.Fatal(err)
		}
		if len(providerErrs) != 3 || details.Market != nil || !details.Source.Delayed {
			t.Fatalf("providerErrs %v, market %+v, source %+v", providerErrs, details.Market, details.Source)
		}
		if details.Price.Last != 129.86 || *details.Price.PreviousClose != 130.87 || details.Price.Time != time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC) {
			t.Fatalf("price = %+v, want the 12-08 close compared to 12-07", details.Price)
		}
		if details.Profile == nil {
			t.Fatal("profile should still come from the database")
		}
	})

	t.Run("unknown and inactive symbols are not found", func(t *testing.T) {
		if _, err := service.db.Exec(ctx, `UPDATE symbols SET active = false WHERE symbol = 'ACME'`); err != nil {
			t.Fatal(err)
		}
		for _, symbol := range []string{"ZZZZ", "ACME"} {
			if _, _, err := service.Details(ctx, symbol); !errors.Is(err, ErrSymbolNotFound) {
				t.Fatalf("%s: err = %v, want ErrSymbolNotFound", symbol, err)
			}
		}
	})

	t.Run("watchlist flag", func(t *testing.T) {
		if _, err := service.db.Exec(ctx, `INSERT INTO watchlist_items (symbol, position) VALUES ('NVDA', 0)`); err != nil {
			t.Fatal(err)
		}
		details, _, err := service.Details(ctx, "NVDA")
		if err != nil || !details.InWatchlist {
			t.Fatalf("inWatchlist = %v, err = %v", details.InWatchlist, err)
		}
	})
}

func TestDetailsEverythingDownOnNewSymbol(t *testing.T) {
	now := detailsNow
	providers := newFakeProviders()
	down := errors.New("down")
	providers.finnhub.err, providers.dailyBars.err, providers.minuteBars.err, providers.clock.err = down, down, down, down
	service := providers.service(t, &now)

	details, providerErrs, err := service.Details(context.Background(), "SPY")
	if err != nil {
		t.Fatal(err)
	}
	if len(providerErrs) != 4 || details.Profile != nil || details.Price != nil || details.Market != nil ||
		details.Source.AsOfTime != nil || !details.Source.Delayed || details.Name != "State Street SPDR S&P 500 ETF Trust" {
		t.Fatalf("details = %+v, providerErrs = %v", details, providerErrs)
	}
	if len(details.Changes) != 5 {
		t.Fatalf("changes = %+v, want all five ranges", details.Changes)
	}
	for _, change := range details.Changes {
		if change.Amount != nil || change.Percent != nil {
			t.Fatalf("%s should be null", change.Range)
		}
	}
}

func TestDetailsETF(t *testing.T) {
	now := detailsNow
	service := newFakeProviders().service(t, &now)
	details, _, err := service.Details(context.Background(), "TQQQ")
	if err != nil {
		t.Fatal(err)
	}
	if details.Type != "etf" || details.Profile != nil || details.Name != "ProShares UltraPro QQQ" {
		t.Fatalf("type %q, profile %+v, name %q", details.Type, details.Profile, details.Name)
	}
}

func TestTradingActive(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	for _, testCase := range []struct {
		name   string
		latest *minuteBar
		want   bool
	}{
		{"bar 15 minutes old (regular, pre, after or overnight)", &minuteBar{found: true, bar: provider.Bar{Time: now.Add(-15 * time.Minute)}}, true},
		{"bar exactly 20 minutes old", &minuteBar{found: true, bar: provider.Bar{Time: now.Add(-20 * time.Minute)}}, true},
		{"bar 21 minutes old", &minuteBar{found: true, bar: provider.Bar{Time: now.Add(-21 * time.Minute)}}, false},
		{"Saturday, newest bar Friday 20:00 New York", &minuteBar{found: true, bar: provider.Bar{Time: time.Date(2026, 12, 12, 0, 59, 0, 0, time.UTC)}}, false},
		{"no bar in 7 days", &minuteBar{found: false}, false},
		{"Alpaca down", nil, false},
	} {
		if got := tradingActive(testCase.latest, now); got != testCase.want {
			t.Errorf("%s: got %v, want %v", testCase.name, got, testCase.want)
		}
	}
}
