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

	"stock-sense-api/internal/watchlist"
)

type fakeWatchlist struct {
	items       []watchlist.Item
	created     bool
	providerErr error
	err         error
	gotSymbol   string
}

func (fake *fakeWatchlist) List(context.Context) ([]watchlist.Item, error) {
	return fake.items, fake.err
}

func (fake *fakeWatchlist) Add(_ context.Context, symbol string) (watchlist.Item, bool, error, error) {
	fake.gotSymbol = symbol
	if len(fake.items) == 0 {
		return watchlist.Item{}, fake.created, fake.providerErr, fake.err
	}
	return fake.items[0], fake.created, fake.providerErr, fake.err
}

func (fake *fakeWatchlist) Reorder(_ context.Context, symbols []string) ([]watchlist.Item, error) {
	fake.gotSymbol = strings.Join(symbols, ",")
	return fake.items, fake.err
}

func (fake *fakeWatchlist) Remove(_ context.Context, symbol string) error {
	fake.gotSymbol = symbol
	return fake.err
}

func watchlistServer(fake *fakeWatchlist, logs io.Writer) http.Handler {
	return New(fakeDB{}, nil, nil, fake, "", slog.New(slog.NewJSONHandler(logs, nil))).Handler()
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
	recorder := get(watchlistServer(&fakeWatchlist{items: []watchlist.Item{delisted}}, io.Discard), "/api/v1/watchlist", nil)
	want := `{"data":{"items":[{"symbol":"GONE","name":"Delisted Inc","exchange":"NYSE","type":"stock","active":false,"position":0,"addedAt":"2026-12-10T09:12:00Z"}]}}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("status %d body %s", recorder.Code, recorder.Body)
	}

	empty := get(watchlistServer(&fakeWatchlist{items: []watchlist.Item{}}, io.Discard), "/api/v1/watchlist", nil)
	if strings.TrimSpace(empty.Body.String()) != `{"data":{"items":[]}}` {
		t.Fatalf("empty list body = %s, want items: []", empty.Body)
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
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `{"data":{"items":[{"symbol":"GONE"`) || fake.gotSymbol != "SPY,NVDA" {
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
