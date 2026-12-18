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

	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/stocks"
)

type fakeDetailer struct {
	details      stocks.Details
	candles      stocks.Candles
	indicators   stocks.Indicators
	gotIDs       []string
	providerErrs []error
	err          error
	gotSymbol    string
	gotRange     string
}

func (fake *fakeDetailer) Candles(_ context.Context, symbol, rangeName string) (stocks.Candles, []error, error) {
	fake.gotSymbol, fake.gotRange = symbol, rangeName
	return fake.candles, fake.providerErrs, fake.err
}

func (fake *fakeDetailer) Indicators(_ context.Context, symbol, rangeName string, ids []string) (stocks.Indicators, []error, error) {
	fake.gotSymbol, fake.gotRange, fake.gotIDs = symbol, rangeName, ids
	return fake.indicators, fake.providerErrs, fake.err
}

func (fake *fakeDetailer) Details(_ context.Context, symbol string) (stocks.Details, []error, error) {
	fake.gotSymbol = symbol
	return fake.details, fake.providerErrs, fake.err
}

func stocksServer(detailer *fakeDetailer, logs io.Writer) http.Handler {
	return New(fakeDB{}, nil, detailer, nil, nil, "", nil, slog.New(slog.NewJSONHandler(logs, nil))).Handler()
}

func TestStockDetailsResponse(t *testing.T) {
	asOf, crossAge := time.Date(2026, 12, 9, 5, 40, 0, 0, time.UTC), 2.0
	detailer := &fakeDetailer{details: stocks.Details{Symbol: "BRK.B", Name: "Berkshire Hathaway Inc", Exchange: "NYSE", Type: "stock",
		Price:   &stocks.Price{Last: 512.3, Time: asOf},
		Changes: []stocks.Change{{Range: "1D"}},
		Signal: &signals.Signal{AsOfDate: "2026-12-08",
			Daily: signals.Rating{Score: 35, Label: signals.LabelHold, Reasons: []signals.Reason{
				{Code: signals.CodeSupertrendUp, Points: 25}, {Code: signals.CodeMACDCrossUp, Value: &crossAge, Points: 10}}},
			Risk: signals.Risk{StopLoss: 498.1, ATR: 7.1}},
		Source: stocks.Source{Provider: "alpaca", AsOfTime: &asOf, Delayed: true}}}
	var logs bytes.Buffer
	detailer.providerErrs = []error{errors.New("alpaca clock: status 500")}

	recorder := get(stocksServer(detailer, &logs), "/api/v1/stocks/brk.b", nil)
	if recorder.Code != http.StatusOK || detailer.gotSymbol != "BRK.B" {
		t.Fatalf("status %d, symbol passed %q", recorder.Code, detailer.gotSymbol)
	}
	want := `{"data":{"symbol":"BRK.B","name":"Berkshire Hathaway Inc","exchange":"NYSE","type":"stock","inWatchlist":false,` +
		`"profile":null,"price":{"last":512.3,"time":"2026-12-09T05:40:00Z","previousClose":null,"extended":null},` +
		`"changes":[{"range":"1D","amount":null,"percent":null}],"market":null,` +
		`"signal":{"asOfDate":"2026-12-08","daily":{"score":35,"label":"HOLD","reasons":[{"code":"SUPERTREND_UP","value":null,"points":25},` +
		`{"code":"MACD_CROSS_UP","value":2,"points":10}]},"monthly":null,"risk":{"stopLoss":498.1,"atr":7.1}},` +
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
	handler := New(fakeDB{}, searcher, detailer, nil, nil, "", nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()

	get(handler, "/api/v1/stocks/search?query=nv", nil)
	if searcher.gotParams.Query != "nv" || detailer.gotSymbol != "" {
		t.Fatalf("/stocks/search: search query %q, details symbol %q; want search only", searcher.gotParams.Query, detailer.gotSymbol)
	}
	get(handler, "/api/v1/stocks/SEARCH", nil)
	if detailer.gotSymbol != "SEARCH" {
		t.Fatalf("/stocks/SEARCH: details symbol %q, want SEARCH", detailer.gotSymbol)
	}
}

func TestStockCandles(t *testing.T) {
	asOf := time.Date(2026, 12, 10, 0, 55, 0, 0, time.UTC)
	detailer := &fakeDetailer{
		candles: stocks.Candles{Symbol: "NVDA", Range: "1D", IntervalMinutes: 5,
			Bars:   []stocks.Candle{{Time: 1796806800, Open: 129.1, High: 129.4, Low: 128.9, Close: 129.2, Volume: 182340}},
			Source: stocks.Source{Provider: "alpaca", AsOfTime: &asOf}},
		providerErrs: []error{errors.New("alpaca latest bar: status 500")},
	}
	var logs bytes.Buffer
	recorder := get(stocksServer(detailer, &logs), "/api/v1/stocks/nvda/candles?range=1D", nil)
	want := `{"data":{"symbol":"NVDA","range":"1D","intervalMinutes":5,` +
		`"bars":[{"time":1796806800,"open":129.1,"high":129.4,"low":128.9,"close":129.2,"volume":182340}],` +
		`"source":{"provider":"alpaca","asOfTime":"2026-12-10T00:55:00Z","delayed":false}}}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("%d %s\nwant %s", recorder.Code, recorder.Body, want)
	}
	if detailer.gotSymbol != "NVDA" || detailer.gotRange != "1D" || !strings.Contains(logs.String(), "status 500") {
		t.Fatalf("symbol %q range %q logs %s", detailer.gotSymbol, detailer.gotRange, logs.String())
	}
}

func TestStockCandlesErrors(t *testing.T) {
	for _, testCase := range []struct {
		path string
		want []FieldError
	}{
		{"/api/v1/stocks/NVDA/candles", []FieldError{{"range", ReasonRequired}}},
		{"/api/v1/stocks/NVDA/candles?range=2W", []FieldError{{"range", ReasonOutOfRange}}},
		{"/api/v1/stocks/NVDA/candles?range=1d", []FieldError{{"range", ReasonOutOfRange}}},
		{"/api/v1/stocks/NV$A/candles?range=5Y", []FieldError{{"symbol", ReasonInvalidFormat}, {"range", ReasonOutOfRange}}},
	} {
		t.Run(testCase.path, func(t *testing.T) {
			detailer := &fakeDetailer{}
			recorder := get(stocksServer(detailer, io.Discard), testCase.path, nil)
			var body struct {
				Error struct {
					Code    string       `json:"code"`
					Details []FieldError `json:"details"`
				} `json:"error"`
			}
			_ = json.Unmarshal(recorder.Body.Bytes(), &body)
			if recorder.Code != http.StatusBadRequest || body.Error.Code != CodeInvalidParameter || !slices.Equal(body.Error.Details, testCase.want) {
				t.Fatalf("%d %s, want details %v", recorder.Code, recorder.Body, testCase.want)
			}
			if detailer.gotRange != "" {
				t.Fatal("candles were loaded despite bad parameters")
			}
		})
	}

	t.Run("unknown symbol", func(t *testing.T) {
		recorder := get(stocksServer(&fakeDetailer{err: stocks.ErrSymbolNotFound}, io.Discard), "/api/v1/stocks/ZZZZ/candles?range=1M", nil)
		assertError(t, recorder, http.StatusNotFound, CodeResourceNotFound)
	})

	t.Run("Alpaca down with nothing cached", func(t *testing.T) {
		var logs bytes.Buffer
		detailer := &fakeDetailer{err: stocks.ErrCandlesUnavailable, providerErrs: []error{errors.New("alpaca bars: status 503")}}
		recorder := get(stocksServer(detailer, &logs), "/api/v1/stocks/NVDA/candles?range=1H", nil)
		assertError(t, recorder, http.StatusServiceUnavailable, CodeServiceUnavailable)
		if strings.Contains(recorder.Body.String(), "alpaca") || !strings.Contains(logs.String(), "status 503") {
			t.Fatalf("cause must be logged, not returned: body %s", recorder.Body)
		}
	})

	t.Run("database failure", func(t *testing.T) {
		var logs bytes.Buffer
		recorder := get(stocksServer(&fakeDetailer{err: errors.New("pq: relation daily_bars does not exist")}, &logs), "/api/v1/stocks/NVDA/candles?range=1M", nil)
		assertError(t, recorder, http.StatusInternalServerError, CodeInternalError)
		if strings.Contains(recorder.Body.String(), "daily_bars") || !strings.Contains(logs.String(), "daily_bars") {
			t.Fatalf("cause must be logged, not returned: body %s", recorder.Body)
		}
	})
}

func TestStockIndicators(t *testing.T) {
	asOf := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	value, zone := 58.4, "NEUTRAL"
	detailer := &fakeDetailer{indicators: stocks.Indicators{Symbol: "NVDA", Range: "1Y", IntervalMinutes: 1440,
		Indicators: []stocks.IndicatorSeries{{ID: "rsi14", Placement: "panel", Levels: []float64{30, 70}, Zone: &zone,
			Lines: []stocks.SeriesLine{{Name: "rsi", Points: []stocks.Point{{Time: 1796860800}, {Time: 1796947200, Value: &value}}}}}},
		Source: stocks.Source{Provider: "alpaca", AsOfTime: &asOf}}}
	recorder := get(stocksServer(detailer, io.Discard), "/api/v1/stocks/nvda/indicators?range=1Y&indicators=rsi14,ema200", nil)
	want := `{"data":{"symbol":"NVDA","range":"1Y","intervalMinutes":1440,"indicators":[{"id":"rsi14","placement":"panel","levels":[30,70],"zone":"NEUTRAL",` +
		`"lines":[{"name":"rsi","points":[{"time":1796860800,"value":null},{"time":1796947200,"value":58.4}]}]}],` +
		`"source":{"provider":"alpaca","asOfTime":"2026-12-11T00:00:00Z","delayed":false}}}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("%d %s\nwant %s", recorder.Code, recorder.Body, want)
	}
	if detailer.gotSymbol != "NVDA" || detailer.gotRange != "1Y" || !slices.Equal(detailer.gotIDs, []string{"rsi14", "ema200"}) {
		t.Fatalf("symbol %q range %q ids %v", detailer.gotSymbol, detailer.gotRange, detailer.gotIDs)
	}
	if recorder := get(stocksServer(detailer, io.Discard), "/api/v1/stocks/NVDA/indicators?range=1D&indicators=vwap", nil); recorder.Code != http.StatusOK {
		t.Fatalf("vwap on 1D: %d %s", recorder.Code, recorder.Body)
	}
	if recorder := get(stocksServer(detailer, io.Discard), "/api/v1/stocks/NVDA/indicators?range=1H&indicators=vwap", nil); recorder.Code != http.StatusOK {
		t.Fatalf("vwap on 1H: %d %s", recorder.Code, recorder.Body)
	}
}

func TestStockIndicatorsErrors(t *testing.T) {
	for _, testCase := range []struct {
		path        string
		want        []FieldError
		wantMessage string
	}{
		{"/api/v1/stocks/NVDA/indicators?indicators=rsi14", []FieldError{{"range", ReasonRequired}}, "range must be one of"},
		{"/api/v1/stocks/NVDA/indicators?range=1Y", []FieldError{{"indicators", ReasonRequired}}, "indicators is required"},
		{"/api/v1/stocks/NVDA/indicators?range=1H&indicators=rsi14", []FieldError{{"indicators", ReasonOutOfRange}}, "rsi14 is not available on range 1H"},
		{"/api/v1/stocks/NVDA/indicators?range=5Y&indicators=rsi14", []FieldError{{"range", ReasonOutOfRange}}, "1H, 1D, 1M, 6M, 1Y, YTD"},
		{"/api/v1/stocks/NVDA/indicators?range=1Y&indicators=rsi14,sma7", []FieldError{{"indicators", ReasonOutOfRange}}, `unknown indicator \"sma7\"`},
		{"/api/v1/stocks/NVDA/indicators?range=1Y&indicators=rsi14,rsi14", []FieldError{{"indicators", ReasonOutOfRange}}, "rsi14 is listed twice"},
		{"/api/v1/stocks/NVDA/indicators?range=1Y&indicators=vwap", []FieldError{{"indicators", ReasonOutOfRange}}, "vwap is not available on range 1Y"},
		{"/api/v1/stocks/NVDA/indicators?range=1D&indicators=rsi14", []FieldError{{"indicators", ReasonOutOfRange}}, "1H, 1D: vwap;"},
		{"/api/v1/stocks/NVDA/indicators?range=1Y&indicators=rsi14,", []FieldError{{"indicators", ReasonOutOfRange}}, `unknown indicator \"\"`},
		{"/api/v1/stocks/NV$A/indicators?range=5Y", []FieldError{{"symbol", ReasonInvalidFormat}, {"range", ReasonOutOfRange}, {"indicators", ReasonRequired}}, "symbol must be"},
	} {
		t.Run(testCase.path, func(t *testing.T) {
			detailer := &fakeDetailer{}
			recorder := get(stocksServer(detailer, io.Discard), testCase.path, nil)
			var body struct {
				Error struct {
					Code    string       `json:"code"`
					Details []FieldError `json:"details"`
				} `json:"error"`
			}
			_ = json.Unmarshal(recorder.Body.Bytes(), &body)
			if recorder.Code != http.StatusBadRequest || body.Error.Code != CodeInvalidParameter || !slices.Equal(body.Error.Details, testCase.want) ||
				!strings.Contains(recorder.Body.String(), testCase.wantMessage) {
				t.Fatalf("%d %s, want details %v and %q", recorder.Code, recorder.Body, testCase.want, testCase.wantMessage)
			}
			if detailer.gotRange != "" {
				t.Fatal("indicators were computed despite bad parameters")
			}
		})
	}

	t.Run("unknown symbol", func(t *testing.T) {
		recorder := get(stocksServer(&fakeDetailer{err: stocks.ErrSymbolNotFound}, io.Discard), "/api/v1/stocks/ZZZZ/indicators?range=1M&indicators=ema20", nil)
		assertError(t, recorder, http.StatusNotFound, CodeResourceNotFound)
	})

	t.Run("Alpaca down with nothing cached", func(t *testing.T) {
		var logs bytes.Buffer
		detailer := &fakeDetailer{err: stocks.ErrCandlesUnavailable, providerErrs: []error{errors.New("alpaca bars: status 503")}}
		recorder := get(stocksServer(detailer, &logs), "/api/v1/stocks/NVDA/indicators?range=1D&indicators=vwap", nil)
		assertError(t, recorder, http.StatusServiceUnavailable, CodeServiceUnavailable)
		if strings.Contains(recorder.Body.String(), "alpaca") || !strings.Contains(logs.String(), "status 503") {
			t.Fatalf("cause must be logged, not returned: body %s", recorder.Body)
		}
	})

	t.Run("database failure", func(t *testing.T) {
		var logs bytes.Buffer
		recorder := get(stocksServer(&fakeDetailer{err: errors.New("pq: relation daily_bars does not exist")}, &logs), "/api/v1/stocks/NVDA/indicators?range=1M&indicators=ema20", nil)
		assertError(t, recorder, http.StatusInternalServerError, CodeInternalError)
		if strings.Contains(recorder.Body.String(), "daily_bars") {
			t.Fatalf("cause must be logged, not returned: body %s", recorder.Body)
		}
	})
}
