package watchlist

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store/storetest"
)

type fakeDailyBars struct {
	calls []string
	err   error
}

func (source *fakeDailyBars) DailyBars(ctx context.Context, symbols []string, start, end time.Time) (map[string][]provider.Bar, error) {
	source.calls = append(source.calls, symbols...)
	if source.err != nil {
		return nil, source.err
	}
	bars := map[string][]provider.Bar{}
	for _, symbol := range symbols {
		bars[symbol] = []provider.Bar{{Time: time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC), Open: 1, High: 2, Low: 1, Close: 2, Volume: 100}}
	}
	return bars, nil
}

func newTestService(t *testing.T) (*Service, *pgxpool.Pool, *fakeDailyBars) {
	db := storetest.Pool(t)
	_, err := db.Exec(context.Background(), `INSERT INTO symbols (symbol, name, exchange, type, active) VALUES
		('NVDA', 'NVIDIA Corporation', 'NASDAQ', 'stock', true),
		('SPY', 'SPDR S&P 500 ETF Trust', 'ARCA', 'etf', true),
		('GONE', 'Delisted Inc', 'NYSE', 'stock', false)`)
	if err != nil {
		t.Fatal(err)
	}
	source := &fakeDailyBars{}
	service := NewService(db, source)
	service.now = func() time.Time { return time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC) }
	return service, db, source
}

func storedBars(t *testing.T, db *pgxpool.Pool, symbol string) int {
	var count int
	if err := db.QueryRow(context.Background(), `SELECT count(*) FROM daily_bars WHERE symbol = $1`, symbol).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestAddListRemove(t *testing.T) {
	service, db, source := newTestService(t)
	ctx := context.Background()
	if items, err := service.List(ctx); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("empty list = %#v err %v, want a non-nil empty slice (JSON items: [])", items, err)
	}

	first, created, providerErr, err := service.Add(ctx, "NVDA")
	if err != nil || providerErr != nil || !created || first.Position != 0 || first.Name != "NVIDIA Corporation" || !first.Active {
		t.Fatalf("add NVDA = %+v created %v providerErr %v err %v", first, created, providerErr, err)
	}
	if storedBars(t, db, "NVDA") != 1 {
		t.Fatalf("NVDA was not backfilled")
	}
	second, created, _, err := service.Add(ctx, "SPY")
	if err != nil || !created || second.Position != 1 || second.Type != "etf" {
		t.Fatalf("add SPY = %+v created %v err %v", second, created, err)
	}

	again, created, _, err := service.Add(ctx, "NVDA")
	if err != nil || created || again.Position != 0 || !again.AddedAt.Equal(first.AddedAt) {
		t.Fatalf("re-add NVDA = %+v created %v err %v", again, created, err)
	}
	if len(source.calls) != 2 {
		t.Fatalf("Alpaca calls = %v, want one backfill per new stock", source.calls)
	}

	for _, symbol := range []string{"GONE", "NOPE"} {
		if _, _, _, err := service.Add(ctx, symbol); !errors.Is(err, ErrSymbolNotFound) {
			t.Fatalf("add %s err = %v, want ErrSymbolNotFound", symbol, err)
		}
	}

	if err := service.Remove(ctx, "NVDA"); err != nil {
		t.Fatal(err)
	}
	if err := service.Remove(ctx, "NVDA"); err != nil {
		t.Fatalf("remove twice: %v", err)
	}
	items, err := service.List(ctx)
	if err != nil || len(items) != 1 || items[0].Symbol != "SPY" {
		t.Fatalf("list = %+v err %v", items, err)
	}
	third, _, _, _ := service.Add(ctx, "NVDA")
	if third.Position != 2 {
		t.Fatalf("re-added NVDA position = %d, want 2 (end of list)", third.Position)
	}
}

func TestInactiveStockStaysListed(t *testing.T) {
	service, db, _ := newTestService(t)
	ctx := context.Background()
	if _, _, _, err := service.Add(ctx, "NVDA"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE symbols SET active = false WHERE symbol = 'NVDA'`); err != nil {
		t.Fatal(err)
	}
	items, err := service.List(ctx)
	if err != nil || len(items) != 1 || items[0].Active {
		t.Fatalf("list = %+v err %v, want NVDA with active false", items, err)
	}
}

func TestBackfillFailureStillAdds(t *testing.T) {
	service, db, source := newTestService(t)
	source.err = errors.New("alpaca: 500")
	item, created, providerErr, err := service.Add(context.Background(), "NVDA")
	if err != nil || !created || providerErr == nil || item.Symbol != "NVDA" {
		t.Fatalf("add = %+v created %v providerErr %v err %v", item, created, providerErr, err)
	}
	if storedBars(t, db, "NVDA") != 0 {
		t.Fatal("bars stored despite the provider error")
	}
}

func TestStoredBarsSkipBackfill(t *testing.T) {
	service, db, source := newTestService(t)
	if _, err := db.Exec(context.Background(), `INSERT INTO daily_bars (symbol, date, open, high, low, close, volume) VALUES ('NVDA', '2026-12-08', 1, 1, 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := service.Add(context.Background(), "NVDA"); err != nil {
		t.Fatal(err)
	}
	if len(source.calls) != 0 {
		t.Fatalf("Alpaca calls = %v, want none for a stock with stored bars", source.calls)
	}
}

func TestFullWatchlist(t *testing.T) {
	service, db, _ := newTestService(t)
	ctx := context.Background()
	for index := range MaxItems {
		symbol := fmt.Sprintf("T%c%c", 'A'+index/26, 'A'+index%26)
		if _, err := db.Exec(ctx, `WITH listed AS (INSERT INTO symbols (symbol, name, exchange) VALUES ($1, $1, 'NYSE'))
			INSERT INTO watchlist_items (symbol, position) VALUES ($1, 0)`, symbol); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, _, err := service.Add(ctx, "NVDA"); !errors.Is(err, ErrFull) {
		t.Fatalf("51st add err = %v, want ErrFull", err)
	}
	if _, created, _, err := service.Add(ctx, "TAA"); err != nil || created {
		t.Fatalf("re-adding a listed stock on a full list: created %v err %v, want 200", created, err)
	}
}

func TestReorder(t *testing.T) {
	service, _, _ := newTestService(t)
	ctx := context.Background()
	if items, err := service.Reorder(ctx, []string{}); err != nil || len(items) != 0 {
		t.Fatalf("empty reorder on an empty list = %v err %v", items, err)
	}
	for _, symbol := range []string{"NVDA", "SPY"} {
		if _, _, _, err := service.Add(ctx, symbol); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Remove(ctx, "NVDA"); err != nil { // leaves a gap at position 0
		t.Fatal(err)
	}
	if _, _, _, err := service.Add(ctx, "NVDA"); err != nil {
		t.Fatal(err)
	}

	items, err := service.Reorder(ctx, []string{"NVDA", "SPY"})
	if err != nil || len(items) != 2 || items[0].Symbol != "NVDA" || items[0].Position != 0 || items[1].Symbol != "SPY" || items[1].Position != 1 {
		t.Fatalf("reorder = %+v err %v", items, err)
	}

	for _, testCase := range []struct {
		sent        []string
		wantMessage string
	}{
		{[]string{"SPY"}, "missing NVDA"},
		{[]string{"SPY", "NVDA", "TSLA"}, "extra TSLA"},
		{[]string{"SPY", "NVDA", "SPY"}, "repeated SPY"},
		{[]string{"SPY", "SPY", "TSLA"}, "missing NVDA; extra TSLA; repeated SPY"},
	} {
		_, err := service.Reorder(ctx, testCase.sent)
		var mismatch *MismatchError
		if !errors.As(err, &mismatch) || !strings.HasSuffix(err.Error(), testCase.wantMessage) {
			t.Fatalf("reorder %v err = %v, want mismatch ending %q", testCase.sent, err, testCase.wantMessage)
		}
	}
	items, _ = service.List(ctx)
	if items[0].Symbol != "NVDA" || items[1].Symbol != "SPY" {
		t.Fatalf("a rejected reorder changed the order: %+v", items)
	}
}
