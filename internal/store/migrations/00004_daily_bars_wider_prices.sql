-- +goose Up
-- Split-adjusted prices of stocks with many reverse splits are huge (BINI: 5e17 in 2021) and
-- overflow NUMERIC(14,4), which would fail the whole update-daily-bars run (B8).
ALTER TABLE daily_bars
    ALTER COLUMN open  TYPE NUMERIC(24,4),
    ALTER COLUMN high  TYPE NUMERIC(24,4),
    ALTER COLUMN low   TYPE NUMERIC(24,4),
    ALTER COLUMN close TYPE NUMERIC(24,4);

-- +goose Down
ALTER TABLE daily_bars
    ALTER COLUMN open  TYPE NUMERIC(14,4),
    ALTER COLUMN high  TYPE NUMERIC(14,4),
    ALTER COLUMN low   TYPE NUMERIC(14,4),
    ALTER COLUMN close TYPE NUMERIC(14,4);
