// Package httpapi exposes the REST API under /api/v1.
package httpapi

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"time"
	"uuid"
)

// Pinger is the part of the store the health check needs.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Server struct {
	db        Pinger
	symbols   SymbolSearcher
	stocks    StockDetailer
	watchlist Watchlister
	insights  InsightReader
	apiKey    string
	origins   []string // browser origins allowed by CORS
	log       *slog.Logger
}

func New(db Pinger, symbols SymbolSearcher, stocks StockDetailer, watchlist Watchlister, insights InsightReader, apiKey string, allowedOrigins []string, log *slog.Logger) *Server {
	return &Server{db: db, symbols: symbols, stocks: stocks, watchlist: watchlist, insights: insights, apiKey: apiKey, origins: allowedOrigins, log: log}
}

func (server *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.healthz)
	mux.HandleFunc("GET /openapi.yaml", serveSpec)
	mux.HandleFunc("GET /swagger", serveDocs)
	mux.HandleFunc("/", notFound)

	api := http.NewServeMux()
	api.HandleFunc("GET /api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		OK(w, map[string]string{"pong": "ok"})
	})
	api.HandleFunc("GET /api/v1/stocks/search", server.searchSymbols)
	api.HandleFunc("GET /api/v1/stocks/{symbol}", server.stockDetails)
	api.HandleFunc("GET /api/v1/stocks/{symbol}/candles", server.stockCandles)
	api.HandleFunc("GET /api/v1/stocks/{symbol}/indicators", server.stockIndicators)
	api.HandleFunc("GET /api/v1/stocks/{symbol}/insight", server.stockInsight)
	api.HandleFunc("GET /api/v1/insights", server.listInsights)
	api.HandleFunc("GET /api/v1/market/insight", server.marketInsight)
	api.HandleFunc("GET /api/v1/watchlist", server.listWatchlist)
	api.HandleFunc("POST /api/v1/watchlist", server.addToWatchlist)
	api.HandleFunc("DELETE /api/v1/watchlist/{symbol}", server.removeFromWatchlist)
	api.HandleFunc("PATCH /api/v1/watchlist/order", server.reorderWatchlist)
	api.HandleFunc("/api/", notFound)
	mux.Handle("/api/", server.requireKey(api))

	return withRequestID(server.logRequests(server.cors(mux)))
}

func notFound(w http.ResponseWriter, r *http.Request) {
	Error(w, http.StatusNotFound, CodeResourceNotFound, "no route for "+r.Method+" "+r.URL.Path)
}

func (server *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := server.db.Ping(ctx); err != nil {
		server.log.Error("healthz: database ping failed", "requestId", w.Header().Get(requestIDHeader), "err", err)
		Error(w, http.StatusServiceUnavailable, CodeServiceUnavailable, "database is not reachable")
		return
	}
	OK(w, map[string]string{"status": "ok"})
}

// requireKey checks X-API-Key. With no key configured (local dev) it lets requests through.
func (server *Server) requireKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.apiKey != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-API-Key")), []byte(server.apiKey)) != 1 {
			Error(w, http.StatusUnauthorized, CodeInvalidAPIKey, "missing or wrong X-API-Key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// cors adds CORS headers for allowed origins and answers preflight requests with 204
// before requireKey runs, since browsers never send X-API-Key on a preflight.
func (server *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Add("Vary", "Origin")
		allowed := slices.Contains(server.origins, r.Header.Get("Origin"))
		if allowed {
			header.Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
			header.Set("Access-Control-Expose-Headers", requestIDHeader)
		}
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if allowed {
				header.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				header.Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (recorder *statusRecorder) WriteHeader(code int) {
	recorder.status = code
	recorder.ResponseWriter.WriteHeader(code)
}

func (server *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		server.log.Info("http", "requestId", w.Header().Get(requestIDHeader), "method", r.Method, "path", r.URL.Path, "status", recorder.status, "ms", time.Since(start).Milliseconds())
	})
}

const requestIDHeader = "X-Request-Id"

// safeRequestID keeps odd or huge caller ids out of headers and logs.
var safeRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// withRequestID reuses a safe incoming X-Request-Id or makes a new UUID, and sets it
// on the response before anything else runs, so every response and log line has it.
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get(requestIDHeader)
		if !safeRequestID.MatchString(requestID) {
			requestID = uuid.New().String()
		}
		w.Header().Set(requestIDHeader, requestID)
		next.ServeHTTP(w, r)
	})
}
