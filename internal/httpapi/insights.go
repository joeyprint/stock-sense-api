package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"stock-sense-api/internal/insight"
	"stock-sense-api/internal/stocks"
)

// InsightReader serves the AI insights (B13).
type InsightReader interface {
	Stock(ctx context.Context, symbol string) (*insight.Stock, []error, error)
	Ranked(ctx context.Context, page, pageSize int) (insight.Page, error)
	Market(ctx context.Context) (*insight.Market, error)
}

// stockInsight answers {data: null} when the stock has no signal yet, or when writing failed and
// no older insight exists; the page then hides the card.
func (server *Server) stockInsight(w http.ResponseWriter, r *http.Request) {
	symbol := strings.ToUpper(r.PathValue("symbol"))
	if !symbolPattern.MatchString(symbol) {
		InvalidParams(w, "symbol must be 1-10 characters of A-Z or .", []FieldError{{Field: "symbol", Reason: ReasonInvalidFormat}})
		return
	}
	result, problems, err := server.insights.Stock(r.Context(), symbol)
	for _, problem := range problems {
		// info, not warn: B9 emails on warnings, and a busy Gemini fails now and then (stale insight served)
		server.log.Info("insight not written; serving older data", "requestId", w.Header().Get(requestIDHeader), "symbol", symbol, "err", problem)
	}
	switch {
	case errors.Is(err, stocks.ErrSymbolNotFound):
		Error(w, http.StatusNotFound, CodeResourceNotFound, "no active symbol "+symbol)
	case err != nil:
		server.internalError(w, "stock insight", err)
	default:
		OK(w, result)
	}
}

func (server *Server) listInsights(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	page, pageProblem := wholeNumber(params, "page", 1, 1, 1<<31-1)
	pageSize, pageSizeProblem := wholeNumber(params, "pageSize", defaultPageSize, 1, maxPageSize)
	var problems []FieldError
	for _, problem := range []*FieldError{pageProblem, pageSizeProblem} {
		if problem != nil {
			problems = append(problems, *problem)
		}
	}
	if len(problems) > 0 {
		InvalidParams(w, "page must be 1 or more, pageSize 1-50", problems)
		return
	}
	result, err := server.insights.Ranked(r.Context(), int(page), int(pageSize))
	if err != nil {
		server.internalError(w, "list insights", err)
		return
	}
	OK(w, result)
}

func (server *Server) marketInsight(w http.ResponseWriter, r *http.Request) {
	result, err := server.insights.Market(r.Context())
	if err != nil {
		server.internalError(w, "market insight", err)
		return
	}
	OK(w, result)
}
