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

	AlpacaKeyID     string
	AlpacaSecretKey string
	AlpacaDataURL   string
	AlpacaTradeURL  string
	FinnhubAPIKey   string

	ShutdownTimeout time.Duration
}

func Load() (Config, error) {
	c := Config{
		Env:             get("APP_ENV", "dev"),
		Port:            get("PORT", "8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		APIKey:          os.Getenv("API_KEY"),
		AlpacaKeyID:     os.Getenv("ALPACA_KEY_ID"),
		AlpacaSecretKey: os.Getenv("ALPACA_SECRET_KEY"),
		AlpacaDataURL:   get("ALPACA_DATA_URL", "https://data.alpaca.markets"),
		AlpacaTradeURL:  get("ALPACA_TRADE_URL", "https://paper-api.alpaca.markets"),
		FinnhubAPIKey:   os.Getenv("FINNHUB_API_KEY"),
		ShutdownTimeout: 10 * time.Second,
	}
	var missing []string
	if c.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if c.Env == "prod" && c.APIKey == "" {
		missing = append(missing, "API_KEY")
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("missing env: %s", strings.Join(missing, ", "))
	}
	return c, nil
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
