package job

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/storetest"
)

type fakeSource struct {
	assets []provider.Asset
	err    error
}

func (fake fakeSource) Assets(context.Context) ([]provider.Asset, error) {
	return fake.assets, fake.err
}

var (
	apple     = provider.Asset{Symbol: "AAPL", Name: "Apple Inc.", Exchange: "NASDAQ", Tradable: true, Fractionable: true}
	spyETF    = provider.Asset{Symbol: "SPY", Name: "SPDR S&P 500 ETF", Exchange: "ARCA", Tradable: true}
	nestleOTC = provider.Asset{Symbol: "NSRGY", Name: "Nestle SA", Exchange: "OTC", Tradable: true}
)

type storedSymbol struct {
	name, exchange, assetType      string
	tradable, fractionable, active bool
}

func storedSymbols(t *testing.T, db *pgxpool.Pool) map[string]storedSymbol {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT symbol, name, exchange, type, tradable, fractionable, active FROM symbols`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	bySymbol := map[string]storedSymbol{}
	for rows.Next() {
		var symbol string
		var stored storedSymbol
		if err := rows.Scan(&symbol, &stored.name, &stored.exchange, &stored.assetType, &stored.tradable, &stored.fractionable, &stored.active); err != nil {
			t.Fatal(err)
		}
		bySymbol[symbol] = stored
	}
	return bySymbol
}

func syncWith(t *testing.T, db *pgxpool.Pool, assets ...provider.Asset) SyncResult {
	t.Helper()
	result, err := SyncSymbols(context.Background(), db, fakeSource{assets: assets})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestUsableAssetsSkipsOTC(t *testing.T) {
	kept, otcCount := usableAssets([]provider.Asset{apple, nestleOTC, spyETF})
	if otcCount != 1 || len(kept) != 2 || kept[0].Symbol != "AAPL" || kept[1].Symbol != "SPY" {
		t.Fatalf("kept = %+v, otcCount = %d", kept, otcCount)
	}
}

func TestSyncSymbols(t *testing.T) {
	db := storetest.Pool(t)

	// First run fills the list; OTC is skipped.
	result := syncWith(t, db, apple, spyETF, nestleOTC)
	if result != (SyncResult{Upserted: 2, SkippedOTC: 1}) {
		t.Fatalf("first run = %+v", result)
	}
	afterFirst := storedSymbols(t, db)
	wantApple := storedSymbol{name: "Apple Inc.", exchange: "NASDAQ", assetType: "unknown", tradable: true, fractionable: true, active: true}
	if len(afterFirst) != 2 || afterFirst["AAPL"] != wantApple || !afterFirst["SPY"].active {
		t.Fatalf("after first run: %+v", afterFirst)
	}

	// Rerun is idempotent.
	syncWith(t, db, apple, spyETF, nestleOTC)
	if afterRerun := storedSymbols(t, db); len(afterRerun) != 2 || afterRerun["AAPL"] != afterFirst["AAPL"] || afterRerun["SPY"] != afterFirst["SPY"] {
		t.Fatalf("rerun changed rows: %+v", afterRerun)
	}

	// Changed details are updated; the type set by B3 is kept.
	if _, err := db.Exec(context.Background(), `UPDATE symbols SET type = 'etf' WHERE symbol = 'SPY'`); err != nil {
		t.Fatal(err)
	}
	renamedApple := apple
	renamedApple.Name, renamedApple.Tradable = "Apple Inc. (renamed)", false
	syncWith(t, db, renamedApple, spyETF)
	afterUpdate := storedSymbols(t, db)
	if afterUpdate["AAPL"].name != "Apple Inc. (renamed)" || afterUpdate["AAPL"].tradable || afterUpdate["SPY"].assetType != "etf" {
		t.Fatalf("after update: %+v", afterUpdate)
	}

	// A missing symbol becomes inactive and is never deleted.
	result = syncWith(t, db, spyETF)
	if afterDrop := storedSymbols(t, db); result.Deactivated != 1 || len(afterDrop) != 2 || afterDrop["AAPL"].active {
		t.Fatalf("after AAPL dropped: %+v, %+v", result, afterDrop)
	}

	// A returning symbol is reactivated.
	syncWith(t, db, apple, spyETF)
	if !storedSymbols(t, db)["AAPL"].active {
		t.Fatal("AAPL not reactivated")
	}
}

func TestSyncSymbolsRefusesBadResponse(t *testing.T) {
	db := storetest.Pool(t)
	syncWith(t, db, apple, spyETF, provider.Asset{Symbol: "MSFT", Name: "Microsoft", Exchange: "NASDAQ"})
	before := storedSymbols(t, db)

	testCases := []struct {
		name    string
		source  fakeSource
		wantErr string
	}{
		{"provider error", fakeSource{err: errors.New("alpaca assets: status 500")}, "status 500"},
		{"empty list", fakeSource{}, "refusing sync"},
		{"only OTC", fakeSource{assets: []provider.Asset{nestleOTC}}, "refusing sync"},
		{"truncated", fakeSource{assets: []provider.Asset{apple}}, "refusing sync"}, // 1 of 3 active
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := SyncSymbols(context.Background(), db, testCase.source)
			if err == nil || !strings.Contains(err.Error(), testCase.wantErr) {
				t.Fatalf("err = %v, want %q", err, testCase.wantErr)
			}
			if after := storedSymbols(t, db); len(after) != len(before) || !after["MSFT"].active || !after["SPY"].active {
				t.Fatalf("rows changed: %+v", after)
			}
		})
	}
}
