-- +goose Up
-- Finnhub /stock/profile2 fields used by stock details (B3). Finnhub has no sector.
-- profile_found = false remembers "Finnhub had no profile" (ETFs on the free plan),
-- so the symbol is asked again only once fetched_at is 7 days old.
ALTER TABLE company_profiles
    ADD COLUMN name TEXT,
    ADD COLUMN ipo_date DATE,
    ADD COLUMN profile_found BOOLEAN NOT NULL DEFAULT TRUE,
    DROP COLUMN sector,
    ALTER COLUMN market_cap TYPE BIGINT USING market_cap::bigint; -- whole US dollars

-- +goose Down
ALTER TABLE company_profiles
    ALTER COLUMN market_cap TYPE NUMERIC,
    ADD COLUMN sector TEXT,
    DROP COLUMN profile_found,
    DROP COLUMN ipo_date,
    DROP COLUMN name;
