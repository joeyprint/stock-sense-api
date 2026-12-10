package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"stock-sense-api/internal/stocks"
)

// StockDetailer builds the stock details page and its chart; tests pass a fake.
type StockDetailer interface {
	Details(ctx context.Context, symbol string) (stocks.Details, []error, error)
	Candles(ctx context.Context, symbol, rangeName string) (stocks.Candles, []error, error)
}

// Every stored symbol is A-Z or "." and at most 8 long (checked 9 Dec 2026).
var symbolPattern = regexp.MustCompile(`^[A-Z.]{1,10}$`)

func (server *Server) stockDetails(w http.ResponseWriter, r *http.Request) {
	symbol := strings.ToUpper(r.PathValue("symbol"))
	if !symbolPattern.MatchString(symbol) {
		InvalidParams(w, "symbol must be 1-10 characters of A-Z or .", []FieldError{{Field: "symbol", Reason: ReasonInvalidFormat}})
		return
	}
	details, providerErrs, err := server.stocks.Details(r.Context(), symbol)
	if errors.Is(err, stocks.ErrSymbolNotFound) {
		Error(w, http.StatusNotFound, CodeResourceNotFound, "no active symbol "+symbol)
		return
	}
	if err != nil {
		server.internalError(w, "stock details", err)
		return
	}
	for _, providerErr := range providerErrs {
		server.log.Warn("provider failed; serving stored data", "requestId", w.Header().Get(requestIDHeader), "symbol", symbol, "err", providerErr)
	}
	OK(w, details)
}

func (server *Server) stockCandles(w http.ResponseWriter, r *http.Request) {
	symbol := strings.ToUpper(r.PathValue("symbol"))
	rangeName := r.URL.Query().Get("range")
	var problems []FieldError
	var messages []string
	if !symbolPattern.MatchString(symbol) {
		problems = append(problems, FieldError{Field: "symbol", Reason: ReasonInvalidFormat})
		messages = append(messages, "symbol must be 1-10 characters of A-Z or .")
	}
	if !slices.Contains(stocks.Ranges, rangeName) {
		reason := ReasonOutOfRange
		if rangeName == "" {
			reason = ReasonRequired
		}
		problems = append(problems, FieldError{Field: "range", Reason: reason})
		messages = append(messages, "range must be one of "+strings.Join(stocks.Ranges, ", "))
	}
	if len(problems) > 0 {
		InvalidParams(w, strings.Join(messages, "; "), problems)
		return
	}
	candles, providerErrs, err := server.stocks.Candles(r.Context(), symbol, rangeName)
	for _, providerErr := range providerErrs {
		server.log.Warn("provider failed", "requestId", w.Header().Get(requestIDHeader), "symbol", symbol, "range", rangeName, "err", providerErr)
	}
	switch {
	case errors.Is(err, stocks.ErrSymbolNotFound):
		Error(w, http.StatusNotFound, CodeResourceNotFound, "no active symbol "+symbol)
	case errors.Is(err, stocks.ErrCandlesUnavailable):
		Error(w, http.StatusServiceUnavailable, CodeServiceUnavailable, "price data is unavailable right now; try again in a minute")
	case err != nil:
		server.internalError(w, "stock candles", err)
	default:
		OK(w, candles)
	}
}
