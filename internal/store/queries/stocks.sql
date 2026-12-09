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
