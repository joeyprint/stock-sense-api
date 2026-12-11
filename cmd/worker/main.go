// Command worker runs scheduled jobs: go run ./cmd/worker <job>
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"stock-sense-api/internal/config"
	"stock-sense-api/internal/job"
	"stock-sense-api/internal/provider"
	"stock-sense-api/internal/store"
)

var jobs = map[string]func(ctx context.Context, cfg config.Config, db *store.Store, log *slog.Logger) error{
	"sync-symbols":         syncSymbols,
	"update-dollar-volume": updateDollarVolume,
	"update-daily-bars":    updateDailyBars,
}

func main() {
	if len(os.Args) < 2 || jobs[os.Args[1]] == nil {
		jobNames := make([]string, 0, len(jobs))
		for jobName := range jobs {
			jobNames = append(jobNames, jobName)
		}
		sort.Strings(jobNames)
		fmt.Fprintf(os.Stderr, "usage: worker <job>\njobs: %s\n", strings.Join(jobNames, ", "))
		os.Exit(2)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(os.Args[1], log); err != nil {
		log.Error("job failed", "job", os.Args[1], "err", err)
		os.Exit(1)
	}
}

func run(jobName string, log *slog.Logger) error {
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
	return jobs[jobName](ctx, cfg, db, log)
}

func syncSymbols(ctx context.Context, cfg config.Config, db *store.Store, log *slog.Logger) error {
	if cfg.AlpacaKeyID == "" || cfg.AlpacaSecretKey == "" {
		return errors.New("ALPACA_KEY_ID and ALPACA_SECRET_KEY are required")
	}
	result, err := job.SyncSymbols(ctx, db.Pool, provider.NewAlpaca(cfg.AlpacaTradeURL, cfg.AlpacaKeyID, cfg.AlpacaSecretKey))
	if err != nil {
		return err
	}
	log.Info("sync-symbols done", "upserted", result.Upserted, "skippedOtc", result.SkippedOTC, "deactivated", result.Deactivated)
	return nil
}

// updateDollarVolume runs after sync-symbols so it covers newly listed symbols.
func updateDollarVolume(ctx context.Context, cfg config.Config, db *store.Store, log *slog.Logger) error {
	if cfg.AlpacaKeyID == "" || cfg.AlpacaSecretKey == "" {
		return errors.New("ALPACA_KEY_ID and ALPACA_SECRET_KEY are required")
	}
	dataAPI := provider.NewAlpaca(cfg.AlpacaDataURL, cfg.AlpacaKeyID, cfg.AlpacaSecretKey)
	result, err := job.UpdateDollarVolume(ctx, db.Pool, dataAPI, time.Now())
	if err != nil {
		return err
	}
	log.Info("update-dollar-volume done", "symbols", result.Symbols, "updated", result.Updated, "withoutBars", result.WithoutBars)
	return nil
}

// updateDailyBars tops up daily bars for symbols already stored (viewed so far); run after the US close.
func updateDailyBars(ctx context.Context, cfg config.Config, db *store.Store, log *slog.Logger) error {
	if cfg.AlpacaKeyID == "" || cfg.AlpacaSecretKey == "" {
		return errors.New("ALPACA_KEY_ID and ALPACA_SECRET_KEY are required")
	}
	dataAPI := provider.NewAlpaca(cfg.AlpacaDataURL, cfg.AlpacaKeyID, cfg.AlpacaSecretKey)
	result, err := job.UpdateDailyBars(ctx, db.Pool, dataAPI, time.Now())
	if err != nil {
		return err
	}
	log.Info("update-daily-bars done", "symbols", result.Symbols, "requests", result.Requests, "barsSaved", result.BarsSaved, "withoutBars", result.WithoutBars)
	if len(result.Unfilled) > 0 {
		log.Warn("watchlist stocks still have no daily bars; the next run asks again", "symbols", result.Unfilled)
	}
	return nil
}
