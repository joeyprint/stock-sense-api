package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"stock-sense-api/internal/stocks"
)

type fakeDetailer struct {
	details      stocks.Details
	providerErrs []error
	err          error
	gotSymbol    string
}

func (fake *fakeDetailer) Details(_ context.Context, symbol string) (stocks.Details, []error, error) {
	fake.gotSymbol = symbol
	return fake.details, fake.providerErrs, fake.err
}

func stocksServer(detailer *fakeDetailer, logs io.Writer) http.Handler {
	return New(fakeDB{}, nil, detailer, "", slog.New(slog.NewJSONHandler(logs, nil))).Handler()
}

func TestStockDetailsResponse(t *testing.T) {
	asOf := time.Date(2026, 12, 9, 5, 40, 0, 0, time.UTC)
	detailer := &fakeDetailer{details: stocks.Details{Symbol: "BRK.B", Name: "Berkshire Hathaway Inc", Exchange: "NYSE", Type: "stock",
		Price:   &stocks.Price{Last: 512.3, Time: asOf},
		Changes: []stocks.Change{{Range: "1D"}},
		Source:  stocks.Source{Provider: "alpaca", AsOfTime: &asOf, Delayed: true}}}
	var logs bytes.Buffer
	detailer.providerErrs = []error{errors.New("alpaca clock: status 500")}

	recorder := get(stocksServer(detailer, &logs), "/api/v1/stocks/brk.b", nil)
	if recorder.Code != http.StatusOK || detailer.gotSymbol != "BRK.B" {
		t.Fatalf("status %d, symbol passed %q", recorder.Code, detailer.gotSymbol)
	}
	want := `{"data":{"symbol":"BRK.B","name":"Berkshire Hathaway Inc","exchange":"NYSE","type":"stock","inWatchlist":false,` +
		`"profile":null,"price":{"last":512.3,"time":"2026-12-09T05:40:00Z","previousClose":null},` +
		`"changes":[{"range":"1D","amount":null,"percent":null}],"market":null,` +
		`"source":{"provider":"alpaca","asOfTime":"2026-12-09T05:40:00Z","delayed":true}}}`
	if got := strings.TrimSpace(recorder.Body.String()); got != want {
		t.Fatalf("body\n got %s\nwant %s", got, want)
	}
	if !strings.Contains(logs.String(), "alpaca clock: status 500") || !strings.Contains(logs.String(), recorder.Header().Get("X-Request-Id")) {
		t.Fatalf("provider failure not logged with the request id: %s", logs.String())
	}
	if strings.Contains(recorder.Body.String(), "status 500") {
		t.Fatal("provider error leaked into the response")
	}
}

func TestStockDetailsErrors(t *testing.T) {
	for _, path := range []string{"/api/v1/stocks/NV$A", "/api/v1/stocks/ABCDEFGHIJK", "/api/v1/stocks/NV1"} {
		t.Run("bad format "+path, func(t *testing.T) {
			detailer := &fakeDetailer{}
			recorder := get(stocksServer(detailer, io.Discard), path, nil)
			var body struct {
				Error struct {
					Code    string       `json:"code"`
					Details []FieldError `json:"details"`
				} `json:"error"`
			}
			_ = json.Unmarshal(recorder.Body.Bytes(), &body)
			if recorder.Code != http.StatusBadRequest || body.Error.Code != CodeInvalidParameter ||
				!slices.Equal(body.Error.Details, []FieldError{{"symbol", ReasonInvalidFormat}}) {
				t.Fatalf("%d %s", recorder.Code, recorder.Body)
			}
			if detailer.gotSymbol != "" {
				t.Fatal("details were loaded despite a bad symbol")
			}
		})
	}

	t.Run("unknown symbol", func(t *testing.T) {
		recorder := get(stocksServer(&fakeDetailer{err: stocks.ErrSymbolNotFound}, io.Discard), "/api/v1/stocks/ZZZZ", nil)
		assertError(t, recorder, http.StatusNotFound, CodeResourceNotFound)
	})

	t.Run("database failure", func(t *testing.T) {
		var logs bytes.Buffer
		recorder := get(stocksServer(&fakeDetailer{err: errors.New("pq: relation daily_bars does not exist")}, &logs), "/api/v1/stocks/NVDA", nil)
		assertError(t, recorder, http.StatusInternalServerError, CodeInternalError)
		if strings.Contains(recorder.Body.String(), "daily_bars") || !strings.Contains(logs.String(), "daily_bars") {
			t.Fatalf("cause must be logged, not returned: body %s", recorder.Body)
		}
	})
}

// /stocks/search is a literal route; it must win over /stocks/{symbol} without hiding real tickers.
func TestStocksSearchAndDetailsRoutes(t *testing.T) {
	searcher := &fakeSearcher{}
	detailer := &fakeDetailer{}
	handler := New(fakeDB{}, searcher, detailer, "", slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()

	get(handler, "/api/v1/stocks/search?query=nv", nil)
	if searcher.gotParams.Query != "nv" || detailer.gotSymbol != "" {
		t.Fatalf("/stocks/search: search query %q, details symbol %q; want search only", searcher.gotParams.Query, detailer.gotSymbol)
	}
	get(handler, "/api/v1/stocks/SEARCH", nil)
	if detailer.gotSymbol != "SEARCH" {
		t.Fatalf("/stocks/SEARCH: details symbol %q, want SEARCH", detailer.gotSymbol)
	}
}
