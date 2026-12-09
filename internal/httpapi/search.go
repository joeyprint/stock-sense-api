package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"stock-sense-api/internal/store/queries"
)

// SymbolSearcher is the part of the generated queries search needs; tests pass a fake.
type SymbolSearcher interface {
	SearchSymbols(ctx context.Context, arg queries.SearchSymbolsParams) ([]queries.SearchSymbolsRow, error)
	CountSymbolMatches(ctx context.Context, query string) (int64, error)
}

const (
	maxQueryLength  = 50
	defaultPageSize = 10
	maxPageSize     = 50
)

type searchItem struct {
	Symbol      string `json:"symbol"`
	Name        string `json:"name"`
	Exchange    string `json:"exchange"`
	Type        string `json:"type"`
	InWatchlist bool   `json:"inWatchlist"`
}

type searchPage struct {
	Items      []searchItem `json:"items"`
	Page       int64        `json:"page"`
	PageSize   int64        `json:"pageSize"`
	Total      int64        `json:"total"`
	TotalPages int64        `json:"totalPages"`
}

// wholeNumber reads an optional whole-number parameter within [min, max].
// It returns the value, or a FieldError naming what is wrong.
func wholeNumber(params url.Values, field string, fallback, min, max int64) (int64, *FieldError) {
	raw := params.Get(field)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	switch {
	case errors.Is(err, strconv.ErrRange):
		return 0, &FieldError{Field: field, Reason: ReasonOutOfRange}
	case err != nil:
		return 0, &FieldError{Field: field, Reason: ReasonNotANumber}
	case value < min || value > max:
		return 0, &FieldError{Field: field, Reason: ReasonOutOfRange}
	}
	return value, nil
}

func (server *Server) searchSymbols(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	query := strings.TrimSpace(params.Get("query"))
	var problems []FieldError
	switch {
	case query == "":
		problems = append(problems, FieldError{Field: "query", Reason: ReasonRequired})
	case utf8.RuneCountInString(query) > maxQueryLength:
		problems = append(problems, FieldError{Field: "query", Reason: ReasonTooLong})
	}
	// page stays within int32 so page × pageSize cannot overflow the offset.
	page, pageProblem := wholeNumber(params, "page", 1, 1, 1<<31-1)
	pageSize, pageSizeProblem := wholeNumber(params, "pageSize", defaultPageSize, 1, maxPageSize)
	for _, problem := range []*FieldError{pageProblem, pageSizeProblem} {
		if problem != nil {
			problems = append(problems, *problem)
		}
	}
	if len(problems) > 0 {
		InvalidParams(w, "query is required (1-50 characters), page must be 1 or more, pageSize 1-50", problems)
		return
	}

	rows, err := server.symbols.SearchSymbols(r.Context(), queries.SearchSymbolsParams{
		Query:     query,
		PageSize:  int32(pageSize),
		RowOffset: (page - 1) * pageSize,
	})
	if err != nil {
		server.internalError(w, "search symbols", err)
		return
	}
	result := searchPage{Items: make([]searchItem, len(rows)), Page: page, PageSize: pageSize}
	for index, row := range rows {
		result.Items[index] = searchItem{Symbol: row.Symbol, Name: row.Name, Exchange: row.Exchange, Type: row.Type, InWatchlist: row.InWatchlist}
		result.Total = row.Total
	}
	// A page past the end has no row to carry the total, so count separately.
	if len(rows) == 0 && page > 1 {
		if result.Total, err = server.symbols.CountSymbolMatches(r.Context(), query); err != nil {
			server.internalError(w, "count symbol matches", err)
			return
		}
	}
	result.TotalPages = (result.Total + pageSize - 1) / pageSize
	OK(w, result)
}

// internalError logs the cause and answers 500 without exposing it.
func (server *Server) internalError(w http.ResponseWriter, action string, err error) {
	server.log.Error(action+" failed", "requestId", w.Header().Get(requestIDHeader), "err", err)
	Error(w, http.StatusInternalServerError, CodeInternalError, "something went wrong on our side; quote the requestId if you report it")
}
