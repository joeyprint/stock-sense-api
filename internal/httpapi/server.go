// Package httpapi exposes the REST API under /api/v1.
package httpapi

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"time"
)

// Pinger is the part of the store the health check needs.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Server struct {
	db     Pinger
	apiKey string
	log    *slog.Logger
}

func New(db Pinger, apiKey string, log *slog.Logger) *Server {
	return &Server{db: db, apiKey: apiKey, log: log}
}

func (server *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.healthz)
	mux.HandleFunc("GET /openapi.yaml", serveSpec)
	mux.HandleFunc("GET /docs", serveDocs)

	api := http.NewServeMux()
	api.HandleFunc("GET /api/v1/ping", func(w http.ResponseWriter, r *http.Request) {
		OK(w, map[string]string{"pong": "ok"})
	})
	// B2–B6 routes go here:
	//   GET    /api/v1/search?q=&limit=
	//   GET    /api/v1/stocks/{symbol}
	//   GET    /api/v1/stocks/{symbol}/candles?range=
	//   GET    /api/v1/quotes?symbols=
	//   GET    /api/v1/watchlist
	//   POST   /api/v1/watchlist
	//   DELETE /api/v1/watchlist/{symbol}
	//   PATCH  /api/v1/watchlist/order
	mux.Handle("/api/", server.requireKey(api))

	return server.logRequests(mux)
}

func (server *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := server.db.Ping(ctx); err != nil {
		Error(w, http.StatusServiceUnavailable, "db_unavailable", "database is not reachable")
		return
	}
	OK(w, map[string]string{"status": "ok"})
}

// requireKey checks X-API-Key. With no key configured (local dev) it lets requests through.
func (server *Server) requireKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.apiKey != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-API-Key")), []byte(server.apiKey)) != 1 {
			Error(w, http.StatusUnauthorized, "unauthorized", "missing or wrong X-API-Key")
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
		server.log.Info("http", "method", r.Method, "path", r.URL.Path, "status", recorder.status, "ms", time.Since(start).Milliseconds())
	})
}
