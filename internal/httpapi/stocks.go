package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"stock-sense-api/internal/indicator"
	"stock-sense-api/internal/stocks"
)

// StockDetailer builds the stock details page and its chart; tests pass a fake.
type StockDetailer interface {
	Details(ctx context.Context, symbol string) (stocks.Details, []error, error)
	Candles(ctx context.Context, symbol, rangeName string) (stocks.Candles, []error, error)
	Indicators(ctx context.Context, symbol, rangeName string, ids []string) (stocks.Indicators, []error, error)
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

// indicatorRanges are the chart ranges that have indicators: all of them.
var indicatorRanges = []string{"1H", "1D", "1M", "6M", "1Y", "YTD"}

func (server *Server) stockIndicators(w http.ResponseWriter, r *http.Request) {
	symbol := strings.ToUpper(r.PathValue("symbol"))
	rangeName, requested := r.URL.Query().Get("range"), r.URL.Query().Get("indicators")
	var problems []FieldError
	var messages []string
	if !symbolPattern.MatchString(symbol) {
		problems = append(problems, FieldError{Field: "symbol", Reason: ReasonInvalidFormat})
		messages = append(messages, "symbol must be 1-10 characters of A-Z or .")
	}
	rangeKnown := slices.Contains(indicatorRanges, rangeName)
	if !rangeKnown {
		reason := ReasonOutOfRange
		if rangeName == "" {
			reason = ReasonRequired
		}
		problems = append(problems, FieldError{Field: "range", Reason: reason})
		messages = append(messages, "range must be one of "+strings.Join(indicatorRanges, ", "))
	}
	ids := strings.Split(requested, ",")
	if requested == "" {
		problems = append(problems, FieldError{Field: "indicators", Reason: ReasonRequired})
		messages = append(messages, "indicators is required: comma-separated ids such as ema20,rsi14")
	} else if wrong := wrongIndicators(ids, rangeName, rangeKnown); wrong != "" {
		problems = append(problems, FieldError{Field: "indicators", Reason: ReasonOutOfRange})
		messages = append(messages, wrong)
	}
	if len(problems) > 0 {
		InvalidParams(w, strings.Join(messages, "; "), problems)
		return
	}
	indicators, providerErrs, err := server.stocks.Indicators(r.Context(), symbol, rangeName, ids)
	for _, providerErr := range providerErrs {
		server.log.Warn("provider failed", "requestId", w.Header().Get(requestIDHeader), "symbol", symbol, "range", rangeName, "err", providerErr)
	}
	switch {
	case errors.Is(err, stocks.ErrSymbolNotFound):
		Error(w, http.StatusNotFound, CodeResourceNotFound, "no active symbol "+symbol)
	case errors.Is(err, stocks.ErrCandlesUnavailable):
		Error(w, http.StatusServiceUnavailable, CodeServiceUnavailable, "price data is unavailable right now; try again in a minute")
	case err != nil:
		server.internalError(w, "stock indicators", err)
	default:
		OK(w, indicators)
	}
}

// wrongIndicators says which ids are unknown, listed twice or not available on the range, and what is
// available; "" when every id is fine. 1H and 1D take the session indicators (VWAP), the daily ranges the rest.
func wrongIndicators(ids []string, rangeName string, rangeKnown bool) string {
	var problems []string
	seen := map[string]bool{}
	for _, id := range ids {
		entry, found := indicator.Find(id)
		switch {
		case !found:
			problems = append(problems, fmt.Sprintf("unknown indicator %q", id))
		case seen[id]:
			problems = append(problems, id+" is listed twice")
		case rangeKnown && entry.Session != (rangeName == "1H" || rangeName == "1D"):
			problems = append(problems, id+" is not available on range "+rangeName)
		}
		seen[id] = true
	}
	if len(problems) == 0 {
		return ""
	}
	var session, daily []string
	for _, entry := range indicator.List {
		if entry.Session {
			session = append(session, entry.ID)
		} else {
			daily = append(daily, entry.ID)
		}
	}
	return strings.Join(problems, "; ") + " (1H, 1D: " + strings.Join(session, ", ") + "; 1M, 6M, 1Y, YTD: " + strings.Join(daily, ", ") + ")"
}
