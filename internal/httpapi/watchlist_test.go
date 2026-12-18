package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/stocks"
	"stock-sense-api/internal/watchlist"
)

type fakeWatchlist struct {
	items       []watchlist.Item
	created     bool
	providerErr error
	err         error
	gotSymbol   string
	gotPage     [2]int // page, pageSize
}

var alpacaSource = stocks.Source{Provider: "alpaca"}

func (fake *fakeWatchlist) List(_ context.Context, page, pageSize int) (watchlist.Page, error, error) {
	fake.gotPage = [2]int{page, pageSize}
	return watchlist.Page{Items: fake.items, Page: page, PageSize: pageSize, Total: len(fake.items), TotalPages: 1, Source: alpacaSource},
		fake.providerErr, fake.err
}

func (fake *fakeWatchlist) Add(_ context.Context, symbol string) (watchlist.Item, bool, error, error) {
	fake.gotSymbol = symbol
	if len(fake.items) == 0 {
		return watchlist.Item{}, fake.created, fake.providerErr, fake.err
	}
	return fake.items[0], fake.created, fake.providerErr, fake.err
}

func (fake *fakeWatchlist) Reorder(_ context.Context, symbols []string) (watchlist.Listing, error, error) {
	fake.gotSymbol = strings.Join(symbols, ",")
	return watchlist.Listing{Items: fake.items, Source: alpacaSource}, fake.providerErr, fake.err
}

func (fake *fakeWatchlist) Remove(_ context.Context, symbol string) error {
	fake.gotSymbol = symbol
	return fake.err
}

func watchlistServer(fake *fakeWatchlist, logs io.Writer) http.Handler {
	return New(fakeDB{}, nil, nil, fake, nil, "", nil, slog.New(slog.NewJSONHandler(logs, nil))).Handler()
}

func send(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

var delisted = watchlist.Item{Symbol: "GONE", Name: "Delisted Inc", Exchange: "NYSE", Type: "stock", Active: false,
	Position: 0, AddedAt: time.Date(2026, 12, 10, 9, 12, 0, 0, time.UTC)}

func TestListWatchlist(t *testing.T) {
	previousClose, changePercent := 125.57, -0.89
	listed := watchlist.Item{Symbol: "NVDA", Name: "NVIDIA Corporation", Exchange: "NASDAQ", Type: "stock", Active: true,
		Position: 1, AddedAt: time.Date(2026, 12, 10, 9, 15, 0, 0, time.UTC),
		Quote: &stocks.Quote{Last: 124.45, Time: time.Date(2026, 12, 11, 5, 47, 0, 0, time.UTC), PreviousClose: &previousClose,
			ChangePercent: &changePercent, Sparkline: []float64{118.2, 125.57}, SparklineDay: []float64{125.1, 124.45}},
		Signal: &signals.Brief{AsOfDate: "2026-12-10", Score: -45, Label: signals.LabelCaution}}
	fake := &fakeWatchlist{items: []watchlist.Item{delisted, listed}}
	recorder := get(watchlistServer(fake, io.Discard), "/api/v1/watchlist", nil)
	want := `{"data":{"items":[` +
		`{"symbol":"GONE","name":"Delisted Inc","exchange":"NYSE","type":"stock","active":false,"position":0,"addedAt":"2026-12-10T09:12:00Z","quote":null,"signal":null},` +
		`{"symbol":"NVDA","name":"NVIDIA Corporation","exchange":"NASDAQ","type":"stock","active":true,"position":1,"addedAt":"2026-12-10T09:15:00Z",` +
		`"quote":{"last":124.45,"time":"2026-12-11T05:47:00Z","previousClose":125.57,"changePercent":-0.89,"extended":null,"sparkline":[118.2,125.57],"sparklineDay":[125.1,124.45]},` +
		`"signal":{"asOfDate":"2026-12-10","score":-45,"label":"CAUTION"}}],` +
		`"page":1,"pageSize":10,"total":2,"totalPages":1,"source":{"provider":"alpaca","asOfTime":null,"delayed":false}}}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("status %d body\n got %s\nwant %s", recorder.Code, recorder.Body, want)
	}
	if fake.gotPage != [2]int{1, 10} {
		t.Fatalf("defaults %v, want page 1 size 10", fake.gotPage)
	}

	paged := &fakeWatchlist{items: []watchlist.Item{}}
	get(watchlistServer(paged, io.Discard), "/api/v1/watchlist?page=3&pageSize=50", nil)
	if paged.gotPage != [2]int{3, 50} {
		t.Fatalf("paging %v, want 3, 50", paged.gotPage)
	}
}

func TestListWatchlistBadPaging(t *testing.T) {
	recorder := get(watchlistServer(&fakeWatchlist{}, io.Discard), "/api/v1/watchlist?page=abc&pageSize=51", nil)
	if recorder.Code != http.StatusBadRequest ||
		!strings.Contains(recorder.Body.String(), `"details":[{"field":"page","reason":"NOT_A_NUMBER"},{"field":"pageSize","reason":"OUT_OF_RANGE"}]`) {
		t.Fatalf("status %d body %s", recorder.Code, recorder.Body)
	}
}

func TestListWatchlistQuoteFailureLogged(t *testing.T) {
	var logs bytes.Buffer
	recorder := get(watchlistServer(&fakeWatchlist{items: []watchlist.Item{}, providerErr: errors.New("alpaca: status 500")}, &logs), "/api/v1/watchlist", nil)
	if recorder.Code != http.StatusOK || !strings.Contains(logs.String(), `"level":"WARN"`) || !strings.Contains(logs.String(), recorder.Header().Get("X-Request-Id")) {
		t.Fatalf("status %d, logs %s", recorder.Code, logs.String())
	}
}

func TestAddToWatchlist(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		created    bool
		wantStatus int
	}{{"new", true, http.StatusCreated}, {"already listed", false, http.StatusOK}} {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeWatchlist{items: []watchlist.Item{delisted}, created: testCase.created}
			recorder := send(watchlistServer(fake, io.Discard), http.MethodPost, "/api/v1/watchlist", `{"symbol":" brk.b "}`)
			if recorder.Code != testCase.wantStatus || !strings.Contains(recorder.Body.String(), `"symbol":"GONE"`) || fake.gotSymbol != "BRK.B" {
				t.Fatalf("status %d body %s symbol %q", recorder.Code, recorder.Body, fake.gotSymbol)
			}
		})
	}
}

func TestAddToWatchlistBackfillFailureLogged(t *testing.T) {
	var logs bytes.Buffer
	fake := &fakeWatchlist{items: []watchlist.Item{delisted}, created: true, providerErr: errors.New("alpaca: status 500")}
	recorder := send(watchlistServer(fake, &logs), http.MethodPost, "/api/v1/watchlist", `{"symbol":"NVDA"}`)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", recorder.Code)
	}
	if !strings.Contains(logs.String(), `"level":"WARN"`) || !strings.Contains(logs.String(), recorder.Header().Get("X-Request-Id")) {
		t.Fatalf("backfill failure not logged with the request id: %s", logs.String())
	}
}

func TestAddToWatchlistErrors(t *testing.T) {
	for _, testCase := range []struct {
		name, body  string
		err         error
		wantStatus  int
		wantCode    string
		wantDetails string
	}{
		{"not JSON", `symbol=NVDA`, nil, 400, CodeInvalidParameter, `[{"field":"body","reason":"INVALID_FORMAT"}]`},
		{"no symbol", `{}`, nil, 400, CodeInvalidParameter, `[{"field":"symbol","reason":"REQUIRED"}]`},
		{"bad symbol", `{"symbol":"NV$DA"}`, nil, 400, CodeInvalidParameter, `[{"field":"symbol","reason":"INVALID_FORMAT"}]`},
		{"unknown or inactive", `{"symbol":"GONE"}`, watchlist.ErrSymbolNotFound, 404, CodeResourceNotFound, ""},
		{"full", `{"symbol":"NVDA"}`, watchlist.ErrFull, 409, CodeWatchlistFull, ""},
		{"database down", `{"symbol":"NVDA"}`, errors.New("pq: relation watchlist_items"), 500, CodeInternalError, ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := send(watchlistServer(&fakeWatchlist{err: testCase.err}, io.Discard), http.MethodPost, "/api/v1/watchlist", testCase.body)
			if testCase.wantDetails == "" {
				assertError(t, recorder, testCase.wantStatus, testCase.wantCode)
				if strings.Contains(recorder.Body.String(), "watchlist_items") {
					t.Fatalf("internal error leaked: %s", recorder.Body)
				}
				return
			}
			if recorder.Code != testCase.wantStatus || !strings.Contains(recorder.Body.String(), `"details":`+testCase.wantDetails) {
				t.Fatalf("status %d body %s", recorder.Code, recorder.Body)
			}
		})
	}
}

func TestRemoveFromWatchlist(t *testing.T) {
	fake := &fakeWatchlist{}
	recorder := send(watchlistServer(fake, io.Discard), http.MethodDelete, "/api/v1/watchlist/nvda", "")
	if recorder.Code != http.StatusNoContent || recorder.Body.Len() != 0 || fake.gotSymbol != "NVDA" {
		t.Fatalf("status %d body %q symbol %q", recorder.Code, recorder.Body, fake.gotSymbol)
	}
	bad := send(watchlistServer(fake, io.Discard), http.MethodDelete, "/api/v1/watchlist/NV$DA", "")
	if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), `"reason":"INVALID_FORMAT"`) {
		t.Fatalf("status %d body %s", bad.Code, bad.Body)
	}
}

func TestReorderWatchlist(t *testing.T) {
	fake := &fakeWatchlist{items: []watchlist.Item{delisted}}
	recorder := send(watchlistServer(fake, io.Discard), http.MethodPatch, "/api/v1/watchlist/order", `{"symbols":["spy"," nvda "]}`)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `{"data":{"items":[{"symbol":"GONE"`) || !strings.Contains(recorder.Body.String(), `"source":{"provider":"alpaca"`) || fake.gotSymbol != "SPY,NVDA" {
		t.Fatalf("status %d body %s symbols %q", recorder.Code, recorder.Body, fake.gotSymbol)
	}
}

func TestReorderWatchlistErrors(t *testing.T) {
	mismatch := &watchlist.MismatchError{Missing: []string{"NVDA"}, Extra: []string{"TSLA"}}
	for _, testCase := range []struct {
		name, body  string
		err         error
		wantDetails string
		wantMessage string
	}{
		{"not JSON", `[`, nil, `[{"field":"body","reason":"INVALID_FORMAT"}]`, ""},
		{"no symbols", `{}`, nil, `[{"field":"symbols","reason":"REQUIRED"}]`, ""},
		{"mismatch", `{"symbols":["SPY","TSLA"]}`, mismatch, `[{"field":"symbols","reason":"MISMATCH"}]`, "missing NVDA; extra TSLA"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := send(watchlistServer(&fakeWatchlist{err: testCase.err}, io.Discard), http.MethodPatch, "/api/v1/watchlist/order", testCase.body)
			if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"details":`+testCase.wantDetails) || !strings.Contains(recorder.Body.String(), testCase.wantMessage) {
				t.Fatalf("status %d body %s", recorder.Code, recorder.Body)
			}
		})
	}
	failed := send(watchlistServer(&fakeWatchlist{err: errors.New("deadlock detected")}, io.Discard), http.MethodPatch, "/api/v1/watchlist/order", `{"symbols":[]}`)
	assertError(t, failed, http.StatusInternalServerError, CodeInternalError)
}
