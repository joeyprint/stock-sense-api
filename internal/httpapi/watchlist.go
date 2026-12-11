package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"stock-sense-api/internal/watchlist"
)

// Watchlister keeps the user's watchlist; tests pass a fake.
type Watchlister interface {
	List(ctx context.Context, page, pageSize int) (result watchlist.Page, providerErr, err error)
	Add(ctx context.Context, symbol string) (item watchlist.Item, created bool, providerErr, err error)
	Remove(ctx context.Context, symbol string) error
	Reorder(ctx context.Context, symbols []string) (listing watchlist.Listing, providerErr, err error)
}

func (server *Server) listWatchlist(w http.ResponseWriter, r *http.Request) {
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
	result, providerErr, err := server.watchlist.List(r.Context(), int(page), int(pageSize))
	if err != nil {
		server.internalError(w, "list watchlist", err)
		return
	}
	server.warnQuotes(w, providerErr)
	OK(w, result)
}

// warnQuotes logs provider failures behind a quoted answer; the answer itself still goes out.
func (server *Server) warnQuotes(w http.ResponseWriter, providerErr error) {
	if providerErr != nil {
		server.log.Warn("watchlist quotes used stored data", "requestId", w.Header().Get(requestIDHeader), "err", providerErr)
	}
}

func (server *Server) addToWatchlist(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Symbol *string `json:"symbol"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		InvalidParams(w, `body must be JSON like {"symbol":"NVDA"}`, []FieldError{{Field: "body", Reason: ReasonInvalidFormat}})
		return
	}
	if body.Symbol == nil || strings.TrimSpace(*body.Symbol) == "" {
		InvalidParams(w, "symbol is required", []FieldError{{Field: "symbol", Reason: ReasonRequired}})
		return
	}
	symbol := strings.ToUpper(strings.TrimSpace(*body.Symbol))
	if !symbolPattern.MatchString(symbol) {
		InvalidParams(w, "symbol must be 1-10 characters of A-Z or .", []FieldError{{Field: "symbol", Reason: ReasonInvalidFormat}})
		return
	}
	item, created, providerErr, err := server.watchlist.Add(r.Context(), symbol)
	switch {
	case errors.Is(err, watchlist.ErrSymbolNotFound):
		Error(w, http.StatusNotFound, CodeResourceNotFound, "no active symbol "+symbol)
		return
	case errors.Is(err, watchlist.ErrFull):
		Error(w, http.StatusConflict, CodeWatchlistFull, "the watchlist already holds 50 stocks; remove one first")
		return
	case err != nil:
		server.internalError(w, "add to watchlist", err)
		return
	}
	if providerErr != nil {
		server.log.Warn("provider failed while adding; update-daily-bars retries a missing backfill", "requestId", w.Header().Get(requestIDHeader), "symbol", symbol, "err", providerErr)
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, envelope{Data: item})
}

func (server *Server) removeFromWatchlist(w http.ResponseWriter, r *http.Request) {
	symbol := strings.ToUpper(r.PathValue("symbol"))
	if !symbolPattern.MatchString(symbol) {
		InvalidParams(w, "symbol must be 1-10 characters of A-Z or .", []FieldError{{Field: "symbol", Reason: ReasonInvalidFormat}})
		return
	}
	if err := server.watchlist.Remove(r.Context(), symbol); err != nil {
		server.internalError(w, "remove from watchlist", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (server *Server) reorderWatchlist(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Symbols []string `json:"symbols"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		InvalidParams(w, `body must be JSON like {"symbols":["SPY","NVDA"]}`, []FieldError{{Field: "body", Reason: ReasonInvalidFormat}})
		return
	}
	if body.Symbols == nil {
		InvalidParams(w, "symbols is required", []FieldError{{Field: "symbols", Reason: ReasonRequired}})
		return
	}
	for index, symbol := range body.Symbols {
		body.Symbols[index] = strings.ToUpper(strings.TrimSpace(symbol))
	}
	listing, providerErr, err := server.watchlist.Reorder(r.Context(), body.Symbols)
	var mismatch *watchlist.MismatchError
	if errors.As(err, &mismatch) {
		InvalidParams(w, mismatch.Error(), []FieldError{{Field: "symbols", Reason: ReasonMismatch}})
		return
	}
	if err != nil {
		server.internalError(w, "reorder watchlist", err)
		return
	}
	server.warnQuotes(w, providerErr)
	OK(w, listing)
}
