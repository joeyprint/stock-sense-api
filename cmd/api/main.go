// Command api serves the StockSense REST API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stock-sense-api/internal/config"
	"stock-sense-api/internal/httpapi"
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

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.New(db, queries.New(db.Pool), stockDetails, watchlist.NewService(db.Pool, alpacaData, stockDetails), cfg.APIKey, cfg.CORSAllowedOrigins, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	log.Info("api listening", "port", cfg.Port, "env", cfg.Env)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
