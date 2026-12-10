-- name: GetCompanyProfile :one
SELECT * FROM company_profiles WHERE symbol = @symbol;

-- name: SaveCompanyProfile :exec
-- Stores the Finnhub answer (or "no profile") and the stock/etf type it implies, in one statement.
WITH saved AS (
    INSERT INTO company_profiles (symbol, name, industry, logo_url, website, ipo_date, market_cap, profile_found, fetched_at)
    VALUES (@symbol, sqlc.narg(name), sqlc.narg(industry), sqlc.narg(logo_url), sqlc.narg(website),
            sqlc.narg(ipo_date), sqlc.narg(market_cap), @profile_found, @fetched_at)
    ON CONFLICT (symbol) DO UPDATE SET
        name = EXCLUDED.name, industry = EXCLUDED.industry, logo_url = EXCLUDED.logo_url,
        website = EXCLUDED.website, ipo_date = EXCLUDED.ipo_date, market_cap = EXCLUDED.market_cap,
        profile_found = EXCLUDED.profile_found, fetched_at = EXCLUDED.fetched_at
)
UPDATE symbols SET type = @symbol_type WHERE symbols.symbol = @symbol;

-- name: NewestDailyBarDate :one
SELECT max(date)::date AS newest FROM daily_bars WHERE symbol = @symbol;

-- name: SaveDailyBars :execrows
-- Upsert: the newest stored day is fetched again, so a bar still forming today gets its final values.
INSERT INTO daily_bars (symbol, date, open, high, low, close, volume)
SELECT @symbol, incoming.date, incoming.open, incoming.high, incoming.low, incoming.close, incoming.volume
FROM (SELECT unnest(@dates::date[]) AS date, unnest(@opens::float8[]) AS open, unnest(@highs::float8[]) AS high,
             unnest(@lows::float8[]) AS low, unnest(@closes::float8[]) AS close, unnest(@volumes::bigint[]) AS volume) AS incoming
ON CONFLICT (symbol, date) DO UPDATE SET
    open = EXCLUDED.open, high = EXCLUDED.high, low = EXCLUDED.low, close = EXCLUDED.close, volume = EXCLUDED.volume;

-- name: DailyClosesSince :many
SELECT date, close::float8 AS close FROM daily_bars WHERE symbol = @symbol AND date >= @since ORDER BY date;

-- name: GetActiveSymbol :one
SELECT symbols.symbol, symbols.name, symbols.exchange, symbols.type,
       EXISTS (SELECT 1 FROM watchlist_items WHERE watchlist_items.symbol = symbols.symbol) AS in_watchlist
FROM symbols
WHERE symbols.symbol = @symbol AND symbols.active;

-- name: DailyBarsSince :many
SELECT date, open::float8 AS open, high::float8 AS high, low::float8 AS low, close::float8 AS close, volume
FROM daily_bars WHERE symbol = @symbol AND date >= @since ORDER BY date;

-- name: NewestDailyBarDates :many
-- Every symbol with stored daily bars, oldest newest-date first (update-daily-bars batches in this order).
SELECT symbol, max(date)::date AS newest FROM daily_bars GROUP BY symbol ORDER BY newest, symbol;
