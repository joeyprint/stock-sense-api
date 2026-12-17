package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"stock-sense-api/internal/store/queries"
)

type fakeSearcher struct {
	rows       []queries.SearchSymbolsRow
	count      int64
	err        error
	gotParams  queries.SearchSymbolsParams
	countCalls int
}

func (fake *fakeSearcher) SearchSymbols(_ context.Context, params queries.SearchSymbolsParams) ([]queries.SearchSymbolsRow, error) {
	fake.gotParams = params
	return fake.rows, fake.err
}

func (fake *fakeSearcher) CountSymbolMatches(context.Context, string) (int64, error) {
	fake.countCalls++
	return fake.count, fake.err
}

func searchServer(searcher *fakeSearcher) http.Handler {
	return New(fakeDB{}, searcher, nil, nil, nil, "", nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler()
}

func TestSearchResponse(t *testing.T) {
	searcher := &fakeSearcher{rows: []queries.SearchSymbolsRow{
		{Symbol: "NVDA", Name: "NVIDIA Corporation Common Stock", Exchange: "NASDAQ", Type: "unknown", InWatchlist: true, Total: 52},
		{Symbol: "NVO", Name: "Novo-Nordisk A/S", Exchange: "NYSE", Type: "unknown", Total: 52},
	}}
	recorder := get(searchServer(searcher), "/api/v1/stocks/search?query=%20%20nv%20", nil)

	want := `{"data":{"items":[` +
		`{"symbol":"NVDA","name":"NVIDIA Corporation Common Stock","exchange":"NASDAQ","type":"unknown","inWatchlist":true},` +
		`{"symbol":"NVO","name":"Novo-Nordisk A/S","exchange":"NYSE","type":"unknown","inWatchlist":false}],` +
		`"page":1,"pageSize":10,"total":52,"totalPages":6}}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("%d %s\nwant %s", recorder.Code, recorder.Body, want)
	}
	if searcher.gotParams != (queries.SearchSymbolsParams{Query: "nv", PageSize: 10, RowOffset: 0}) {
		t.Fatalf("params = %+v, want trimmed query and defaults", searcher.gotParams)
	}

	get(searchServer(searcher), "/api/v1/stocks/search?query=nv&page=3&pageSize=5", nil)
	if searcher.gotParams.RowOffset != 10 || searcher.gotParams.PageSize != 5 {
		t.Fatalf("page 3 of 5: params = %+v", searcher.gotParams)
	}
}

func TestSearchEmptyPages(t *testing.T) {
	// Nothing matches: no count query, empty list (not null), zero pages.
	noMatch := &fakeSearcher{}
	recorder := get(searchServer(noMatch), "/api/v1/stocks/search?query=zzzz", nil)
	if !strings.Contains(recorder.Body.String(), `{"items":[],"page":1,"pageSize":10,"total":0,"totalPages":0}`) || noMatch.countCalls != 0 {
		t.Fatalf("no match: %s, count calls %d", recorder.Body, noMatch.countCalls)
	}
	// Past the last page: the real total comes from the count query.
	pastEnd := &fakeSearcher{count: 52}
	recorder = get(searchServer(pastEnd), "/api/v1/stocks/search?query=nv&page=9", nil)
	if !strings.Contains(recorder.Body.String(), `{"items":[],"page":9,"pageSize":10,"total":52,"totalPages":6}`) || pastEnd.countCalls != 1 {
		t.Fatalf("past end: %s, count calls %d", recorder.Body, pastEnd.countCalls)
	}
}

func TestSearchInvalidParameters(t *testing.T) {
	testCases := []struct {
		name  string
		query url.Values
		want  []FieldError
	}{
		{"missing query and bad page size", url.Values{"pageSize": {"abc"}},
			[]FieldError{{"query", ReasonRequired}, {"pageSize", ReasonNotANumber}}},
		{"only spaces", url.Values{"query": {"   "}}, []FieldError{{"query", ReasonRequired}}},
		{"query too long", url.Values{"query": {strings.Repeat("a", 51)}}, []FieldError{{"query", ReasonTooLong}}},
		{"page zero", url.Values{"query": {"nv"}, "page": {"0"}}, []FieldError{{"page", ReasonOutOfRange}}},
		{"page not whole", url.Values{"query": {"nv"}, "page": {"1.5"}}, []FieldError{{"page", ReasonNotANumber}}},
		{"page beyond int32", url.Values{"query": {"nv"}, "page": {"3000000000"}}, []FieldError{{"page", ReasonOutOfRange}}},
		{"page beyond int64", url.Values{"query": {"nv"}, "page": {"99999999999999999999"}}, []FieldError{{"page", ReasonOutOfRange}}},
		{"page size too big", url.Values{"query": {"nv"}, "pageSize": {"51"}}, []FieldError{{"pageSize", ReasonOutOfRange}}},
		{"page size negative", url.Values{"query": {"nv"}, "pageSize": {"-1"}}, []FieldError{{"pageSize", ReasonOutOfRange}}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			searcher := &fakeSearcher{}
			recorder := get(searchServer(searcher), "/api/v1/stocks/search?"+testCase.query.Encode(), nil)
			var body struct {
				Error struct {
					Code    string       `json:"code"`
					Details []FieldError `json:"details"`
				} `json:"error"`
			}
			_ = json.Unmarshal(recorder.Body.Bytes(), &body)
			if recorder.Code != http.StatusBadRequest || body.Error.Code != "INVALID_PARAMETER" || !slices.Equal(body.Error.Details, testCase.want) {
				t.Fatalf("%d %s, want details %v", recorder.Code, recorder.Body, testCase.want)
			}
			if searcher.gotParams != (queries.SearchSymbolsParams{}) {
				t.Fatal("database was queried despite bad parameters")
			}
		})
	}

	// 50 Thai characters are 150 bytes but still within the 50-character limit.
	if recorder := get(searchServer(&fakeSearcher{}), "/api/v1/stocks/search?query="+url.QueryEscape(strings.Repeat("ก", 50)), nil); recorder.Code != http.StatusOK {
		t.Fatalf("50 multibyte characters: status %d", recorder.Code)
	}
}

func TestSearchDatabaseError(t *testing.T) {
	recorder := get(searchServer(&fakeSearcher{err: errors.New("pq: relation symbols does not exist")}), "/api/v1/stocks/search?query=nv", nil)
	assertError(t, recorder, http.StatusInternalServerError, "INTERNAL_ERROR")
	if strings.Contains(recorder.Body.String(), "relation") {
		t.Fatal("database error leaked into the response")
	}
}
