// Command api serves the StockSense REST API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stock-sense-api/internal/config"
	"stock-sense-api/internal/httpapi"
	"stock-sense-api/internal/insight"
	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/stocks"
	"stock-sense-api/internal/store"
	"stock-sense-api/internal/store/queries"
	"stock-sense-api/internal/watchlist"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	alpacaData := provider.NewAlpaca(cfg.AlpacaDataURL, cfg.AlpacaKeyID, cfg.AlpacaSecretKey)
	alpacaTrading := provider.NewAlpaca(cfg.AlpacaTradeURL, cfg.AlpacaKeyID, cfg.AlpacaSecretKey)
	finnhub := provider.NewFinnhub(cfg.FinnhubBaseURL, cfg.FinnhubAPIKey)
	stockDetails := stocks.NewService(db.Pool, finnhub, alpacaData, alpacaData, alpacaTrading)
	var ai insight.Generator // stays nil without a key: stored insights are still served, none are written
	if cfg.GeminiAPIKey != "" {
		gemini, err := provider.NewGemini(ctx, "", cfg.GeminiAPIKey)
		if err != nil {
			return err
		}
		ai = gemini
	}
	insights := insight.NewService(db.Pool, ai, finnhub, stockDetails)

	listener, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Handler:           httpapi.New(db, queries.New(db.Pool), stockDetails, watchlist.NewService(db.Pool, alpacaData, stockDetails), insights, cfg.APIKey, cfg.CORSAllowedOrigins, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Info("api listening", "port", cfg.Port, "env", cfg.Env)
	return serve(ctx, httpServer, listener, cfg.ShutdownTimeout)
}

// serve runs until ctx is done, then gives running requests up to shutdownTimeout to finish.
func serve(ctx context.Context, httpServer *http.Server, listener net.Listener, shutdownTimeout time.Duration) error {
	stopped := make(chan error, 1)
	go func() { stopped <- httpServer.Serve(listener) }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		_ = httpServer.Close() // cancels the slow requests, so closing the database does not wait for them
		return fmt.Errorf("requests still running at shutdown: %w", err)
	}
	return nil
}
