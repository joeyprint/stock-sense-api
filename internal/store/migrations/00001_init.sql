-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- US stocks and ETFs, synced daily from Alpaca /v2/assets (B1)
CREATE TABLE symbols (
    symbol        TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    exchange      TEXT NOT NULL,
    type          TEXT NOT NULL DEFAULT 'unknown' CHECK (type IN ('stock', 'etf', 'unknown')),
    tradable      BOOLEAN NOT NULL DEFAULT TRUE,
    fractionable  BOOLEAN NOT NULL DEFAULT FALSE,
    active        BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX symbols_symbol_trgm ON symbols USING gin (symbol gin_trgm_ops);
CREATE INDEX symbols_name_trgm   ON symbols USING gin (name gin_trgm_ops);

-- Company profile from Finnhub /stock/profile2, refreshed when older than 7 days (B3)
CREATE TABLE company_profiles (
    symbol      TEXT PRIMARY KEY REFERENCES symbols(symbol),
    sector      TEXT,
    industry    TEXT,
    logo_url    TEXT,
    market_cap  NUMERIC,
    website     TEXT,
    fetched_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Daily OHLCV bars: 2-year backfill on first view, then updated after US close (B4)
CREATE TABLE daily_bars (
    symbol  TEXT NOT NULL REFERENCES symbols(symbol),
    date    DATE NOT NULL,
    open    NUMERIC(14,4) NOT NULL,
    high    NUMERIC(14,4) NOT NULL,
    low     NUMERIC(14,4) NOT NULL,
    close   NUMERIC(14,4) NOT NULL,
    volume  BIGINT NOT NULL,
    PRIMARY KEY (symbol, date)
);

-- Single-user watchlist (B5)
CREATE TABLE watchlist_items (
    id        BIGSERIAL PRIMARY KEY,
    symbol    TEXT NOT NULL UNIQUE REFERENCES symbols(symbol),
    position  INT NOT NULL DEFAULT 0,
    note      TEXT,
    added_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE watchlist_items;
DROP TABLE daily_bars;
DROP TABLE company_profiles;
DROP TABLE symbols;
