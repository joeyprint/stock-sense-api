-- name: CountActiveSymbols :one
SELECT count(*) FROM symbols WHERE active;

-- name: UpsertSymbols :execrows
-- Bulk upsert in one round trip; type is left alone (B3 sets stock or etf).
INSERT INTO symbols (symbol, name, exchange, tradable, fractionable, active, updated_at)
SELECT
    unnest(@symbols::text[]),
    unnest(@names::text[]),
    unnest(@exchanges::text[]),
    unnest(@tradable::bool[]),
    unnest(@fractionable::bool[]),
    true,
    now()
ON CONFLICT (symbol) DO UPDATE SET
    name = excluded.name,
    exchange = excluded.exchange,
    tradable = excluded.tradable,
    fractionable = excluded.fractionable,
    active = true,
    updated_at = now();

-- name: DeactivateMissingSymbols :execrows
UPDATE symbols SET active = false, updated_at = now()
WHERE active AND NOT (symbol = ANY(@kept_symbols::text[]));

-- name: ListActiveSymbols :many
SELECT symbol FROM symbols WHERE active ORDER BY symbol;

-- name: SetDollarVolumes :execrows
-- Bulk update in one round trip; symbols not listed keep their value.
UPDATE symbols
SET avg_dollar_volume = incoming.avg_dollar_volume
FROM (SELECT unnest(@symbols::text[]) AS symbol, unnest(@avg_dollar_volumes::float8[]) AS avg_dollar_volume) AS incoming
WHERE symbols.symbol = incoming.symbol;
