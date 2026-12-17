package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"stock-sense-api/internal/insight"
	"stock-sense-api/internal/signals"
	"stock-sense-api/internal/stocks"
)

type fakeInsights struct {
	stock     *insight.Stock
	problems  []error
	err       error
	market    *insight.Market
	gotSymbol string
	gotPage   [2]int
}

func (fake *fakeInsights) Stock(_ context.Context, symbol string) (*insight.Stock, []error, error) {
	fake.gotSymbol = symbol
	return fake.stock, fake.problems, fake.err
}

func (fake *fakeInsights) Ranked(_ context.Context, page, pageSize int) (insight.Page, error) {
	fake.gotPage = [2]int{page, pageSize}
	return insight.Page{Items: []insight.Ranked{{Symbol: "NVDA", Highlights: []insight.Highlight{insight.HighlightLabelChanged}}},
		Page: page, PageSize: pageSize, Total: 1, TotalPages: 1}, fake.err
}

func (fake *fakeInsights) Market(context.Context) (*insight.Market, error) {
	return fake.market, fake.err
}

func insightServer(fake *fakeInsights, logs *bytes.Buffer) http.Handler {
	return New(fakeDB{}, nil, nil, nil, fake, "", nil, slog.New(slog.NewJSONHandler(logs, nil))).Handler()
}

func TestStockInsight(t *testing.T) {
	previous := signals.LabelHold
	stored := &insight.Stock{Symbol: "NVDA", AsOfDate: "2026-12-15", CreatedAt: time.Date(2026, 12, 15, 22, 31, 0, 0, time.UTC), Stale: true,
		Signal: insight.Signal{Score: -90, Label: signals.LabelCaution, PreviousLabel: &previous}, ChangePercent: -1.8,
		Importance: insight.ImportanceHigh, Summary: "สรุป", Points: []string{"a"},
		News: []insight.NewsItem{{Headline: "h", Source: "Yahoo", URL: "https://x", PublishedAt: time.Date(2026, 12, 16, 7, 44, 0, 0, time.UTC), Why: "w", Stance: insight.StanceAgainst}}}
	testCases := []struct {
		name       string
		path       string
		fake       fakeInsights
		wantStatus int
		wantBody   []string
	}{
		{"stored insight, symbol upper-cased", "/api/v1/stocks/nvda/insight", fakeInsights{stock: stored, problems: []error{errors.New("gemini: status 503")}}, 200,
			[]string{`"symbol":"NVDA"`, `"stale":true`, `"signal":{"score":-90,"label":"CAUTION","previousLabel":"HOLD"}`, `"importance":"HIGH"`, `"stance":"AGAINST"`, `"publishedAt":"2026-12-16T07:44:00Z"`}},
		{"no insight", "/api/v1/stocks/NEW/insight", fakeInsights{}, 200, []string{`{"data":null}`}},
		{"bad symbol", "/api/v1/stocks/NV1/insight", fakeInsights{}, 400, []string{`"field":"symbol"`, `"reason":"INVALID_FORMAT"`}},
		{"unknown stock", "/api/v1/stocks/ZZZZ/insight", fakeInsights{err: stocks.ErrSymbolNotFound}, 404, []string{"RESOURCE_NOT_FOUND"}},
		{"database down", "/api/v1/stocks/NVDA/insight", fakeInsights{err: errors.New("pool closed")}, 500, []string{"INTERNAL"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			recorder := get(insightServer(&testCase.fake, &logs), testCase.path, nil)
			if recorder.Code != testCase.wantStatus {
				t.Fatalf("status %d: %s", recorder.Code, recorder.Body)
			}
			for _, want := range testCase.wantBody {
				if !strings.Contains(recorder.Body.String(), want) {
					t.Errorf("body is missing %s: %s", want, recorder.Body)
				}
			}
			if strings.Contains(recorder.Body.String(), "pool closed") || strings.Contains(logs.String(), `"level":"WARN"`) {
				t.Errorf("leaked error or warned: %s %s", recorder.Body, logs.String())
			}
		})
	}
}

func TestListInsights(t *testing.T) {
	var logs bytes.Buffer
	fake := &fakeInsights{}
	handler := insightServer(fake, &logs)
	recorder := get(handler, "/api/v1/insights", nil)
	if recorder.Code != 200 || fake.gotPage != [2]int{1, 10} || !strings.Contains(recorder.Body.String(), `"highlights":["LABEL_CHANGED"]`) || !strings.Contains(recorder.Body.String(), `"totalPages":1`) {
		t.Fatalf("default paging: %d %v %s", recorder.Code, fake.gotPage, recorder.Body)
	}
	if get(handler, "/api/v1/insights?page=2&pageSize=50", nil); fake.gotPage != [2]int{2, 50} {
		t.Errorf("paging = %v", fake.gotPage)
	}
	for _, query := range []string{"pageSize=51", "page=0", "page=x"} {
		if recorder := get(handler, "/api/v1/insights?"+query, nil); recorder.Code != 400 {
			t.Errorf("%s: status %d", query, recorder.Code)
		}
	}
}

func TestMarketInsight(t *testing.T) {
	var logs bytes.Buffer
	fake := &fakeInsights{}
	if recorder := get(insightServer(fake, &logs), "/api/v1/market/insight", nil); recorder.Code != 200 || recorder.Body.String() != `{"data":null}`+"\n" {
		t.Errorf("never written: %d %q", recorder.Code, recorder.Body)
	}
	fake.market = &insight.Market{AsOfDate: "2026-12-15", Items: []insight.MarketItem{{Headline: "SPX", Why: "w"}}}
	if recorder := get(insightServer(fake, &logs), "/api/v1/market/insight", nil); !strings.Contains(recorder.Body.String(), `"asOfDate":"2026-12-15"`) || !strings.Contains(recorder.Body.String(), `"headline":"SPX"`) {
		t.Errorf("body = %s", recorder.Body)
	}
}
