package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"stock-sense-api/internal/stocks"
)

// StockDetailer builds the stock details page; tests pass a fake.
type StockDetailer interface {
	Details(ctx context.Context, symbol string) (stocks.Details, []error, error)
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
