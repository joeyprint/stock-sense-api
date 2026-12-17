// Package config loads settings from environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	Env         string // "dev" or "prod"
	Port        string
	DatabaseURL string
	APIKey      string // single-user key sent in the X-API-Key header
	// CORSAllowedOrigins are browser origins allowed to call the API, from comma-separated CORS_ALLOWED_ORIGINS.
	CORSAllowedOrigins []string

	AlpacaKeyID     string
	AlpacaSecretKey string
	AlpacaDataURL   string
	AlpacaTradeURL  string
	FinnhubBaseURL  string
	FinnhubAPIKey   string
	GeminiAPIKey    string // empty: no AI insights are written

	ShutdownTimeout time.Duration
}

func Load() (Config, error) {
	loaded := Config{
		Env:                getEnv("APP_ENV", "dev"),
		Port:               getEnv("PORT", "8080"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		APIKey:             os.Getenv("API_KEY"),
		CORSAllowedOrigins: splitList(os.Getenv("CORS_ALLOWED_ORIGINS")),
		AlpacaKeyID:        os.Getenv("ALPACA_KEY_ID"),
		AlpacaSecretKey:    os.Getenv("ALPACA_SECRET_KEY"),
		AlpacaDataURL:      getEnv("ALPACA_DATA_URL", "https://data.alpaca.markets"),
		AlpacaTradeURL:     getEnv("ALPACA_TRADE_URL", "https://paper-api.alpaca.markets"),
		FinnhubBaseURL:     getEnv("FINNHUB_BASE_URL", "https://finnhub.io/api/v1"),
		FinnhubAPIKey:      os.Getenv("FINNHUB_API_KEY"),
		GeminiAPIKey:       os.Getenv("GEMINI_API_KEY"),
		ShutdownTimeout:    8 * time.Second, // Cloud Run kills the process 10 s after SIGTERM
	}
	var missing []string
	if loaded.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if loaded.Env == "prod" && loaded.APIKey == "" {
		missing = append(missing, "API_KEY")
	}
	if len(missing) > 0 {
		return loaded, fmt.Errorf("missing env: %s", strings.Join(missing, ", "))
	}
	return loaded, nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// splitList turns "a, b,," into [a b].
func splitList(value string) []string {
	var items []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}
