package stocks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/storetest"
)

func TestSymbolType(t *testing.T) {
	testCases := []struct {
		name         string
		profileFound bool
		symbolName   string
		want         string
	}{
		{"profile found", true, "Northern Trust Corporation", "stock"},
		{"ETF word", false, "State Street SPDR S&P 500 ETF Trust", "etf"},
		{"ETN word", false, "iPath Series B S&P 500 VIX Short-Term Futures ETN", "etf"},
		{"fund word, any case", false, "United States Oil FUND, LP", "etf"},
		{"issuer without ETF word", false, "ProShares UltraPro QQQ", "etf"},
		{"issuer, other case", false, "t-rex 2X Long NVIDIA Daily Target", "etf"},
		{"word inside another word", false, "Trustmark Holdings", "unknown"},
		{"no hint", false, "Acme Robotics Inc", "unknown"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := symbolType(testCase.profileFound, testCase.symbolName); got != testCase.want {
				t.Fatalf("symbolType(%v, %q) = %q, want %q", testCase.profileFound, testCase.symbolName, got, testCase.want)
			}
		})
	}
}

type fakeFinnhub struct {
	profiles map[string]provider.CompanyProfile
	err      error
	calls    int
}

func (fake *fakeFinnhub) CompanyProfile(_ context.Context, symbol string) (provider.CompanyProfile, bool, error) {
	fake.calls++
	profile, found := fake.profiles[symbol]
	return profile, found, fake.err
}

var nvidiaProfile = provider.CompanyProfile{Name: "NVIDIA Corporation", Industry: "Semiconductors", LogoURL: "https://logo/nvda.png",
	Website: "https://www.nvidia.com", IPODate: "1999-01-22", MarketCapMillionsUSD: 3129625.8832}

func seedSymbols(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	_, err := db.Exec(context.Background(), `INSERT INTO symbols (symbol, name, exchange) VALUES
		('NVDA', 'NVIDIA Corporation Common Stock', 'NASDAQ'),
		('SPY', 'State Street SPDR S&P 500 ETF Trust', 'ARCA'),
		('TQQQ', 'ProShares UltraPro QQQ', 'NASDAQ'),
		('ACME', 'Acme Robotics Inc', 'NYSE')`)
	if err != nil {
		t.Fatal(err)
	}
}

func symbolTypeOf(t *testing.T, db *pgxpool.Pool, symbol string) string {
	t.Helper()
	var symbolType string
	if err := db.QueryRow(context.Background(), `SELECT type FROM symbols WHERE symbol = $1`, symbol).Scan(&symbolType); err != nil {
		t.Fatal(err)
	}
	return symbolType
}

func TestLoadProfile(t *testing.T) {
	ctx := context.Background()
	db := storetest.Pool(t)
	seedSymbols(t, db)
	finnhub := &fakeFinnhub{profiles: map[string]provider.CompanyProfile{"NVDA": nvidiaProfile}}
	now := time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)

	profile, providerErr, err := LoadProfile(ctx, db, finnhub, "NVDA", "NVIDIA Corporation Common Stock", now)
	if err != nil || providerErr != nil {
		t.Fatal(err, providerErr)
	}
	if !profile.ProfileFound || profile.Name.String != "NVIDIA Corporation" || profile.Industry.String != "Semiconductors" ||
		profile.MarketCap.Int64 != 3129625883200 || profile.IpoDate.Time.Format(time.DateOnly) != "1999-01-22" ||
		!profile.FetchedAt.Time.Equal(now) {
		t.Fatalf("stored profile = %+v", profile)
	}
	if got := symbolTypeOf(t, db, "NVDA"); got != "stock" {
		t.Fatalf("NVDA type = %q", got)
	}

	for _, testCase := range []struct{ symbol, name, wantType string }{
		{"SPY", "State Street SPDR S&P 500 ETF Trust", "etf"},
		{"TQQQ", "ProShares UltraPro QQQ", "etf"},
		{"ACME", "Acme Robotics Inc", "unknown"},
	} {
		profile, _, err := LoadProfile(ctx, db, finnhub, testCase.symbol, testCase.name, now)
		if err != nil {
			t.Fatal(err)
		}
		if profile.ProfileFound || profile.Name.Valid || profile.MarketCap.Valid {
			t.Fatalf("%s: want a not-found row, got %+v", testCase.symbol, profile)
		}
		if got := symbolTypeOf(t, db, testCase.symbol); got != testCase.wantType {
			t.Fatalf("%s type = %q, want %q", testCase.symbol, got, testCase.wantType)
		}
	}

	t.Run("within 7 days Finnhub is not asked, found or not", func(t *testing.T) {
		finnhub.calls = 0
		for _, symbol := range []string{"NVDA", "SPY"} {
			if _, _, err := LoadProfile(ctx, db, finnhub, symbol, "", now.Add(6*24*time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
		if finnhub.calls != 0 {
			t.Fatalf("Finnhub calls = %d, want 0", finnhub.calls)
		}
	})

	t.Run("after 7 days Finnhub is asked again", func(t *testing.T) {
		finnhub.calls = 0
		later := now.Add(8 * 24 * time.Hour)
		profile, _, err := LoadProfile(ctx, db, finnhub, "NVDA", "", later)
		if err != nil {
			t.Fatal(err)
		}
		if finnhub.calls != 1 || !profile.FetchedAt.Time.Equal(later) {
			t.Fatalf("calls = %d, fetchedAt = %v", finnhub.calls, profile.FetchedAt.Time)
		}
	})

	t.Run("Finnhub down keeps the stored profile", func(t *testing.T) {
		down := &fakeFinnhub{err: errors.New("status 429")}
		profile, providerErr, err := LoadProfile(ctx, db, down, "NVDA", "", now.Add(30*24*time.Hour))
		if err != nil || providerErr == nil {
			t.Fatalf("err = %v, providerErr = %v", err, providerErr)
		}
		if profile == nil || profile.Name.String != "NVIDIA Corporation" {
			t.Fatalf("profile = %+v, want the stored one", profile)
		}
	})

	t.Run("Finnhub down with nothing stored", func(t *testing.T) {
		if _, err := db.Exec(ctx, `INSERT INTO symbols (symbol, name, exchange) VALUES ('NEW', 'New Co', 'NYSE')`); err != nil {
			t.Fatal(err)
		}
		profile, providerErr, err := LoadProfile(ctx, db, &fakeFinnhub{err: errors.New("timeout")}, "NEW", "New Co", now)
		if err != nil || providerErr == nil || profile != nil {
			t.Fatalf("profile = %+v, providerErr = %v, err = %v", profile, providerErr, err)
		}
		if got := symbolTypeOf(t, db, "NEW"); got != "unknown" {
			t.Fatalf("type = %q, want unknown (nothing saved)", got)
		}
	})
}
