-- +goose Up
-- 20-trading-day average of close × volume from SIP daily bars; ranks search results (B2).
-- Empty until update-dollar-volume runs; empty values rank last.
ALTER TABLE symbols ADD COLUMN avg_dollar_volume NUMERIC;

-- +goose Down
ALTER TABLE symbols DROP COLUMN avg_dollar_volume;
