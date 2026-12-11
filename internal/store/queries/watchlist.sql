-- name: ListWatchlist :many
SELECT watchlist_items.symbol, symbols.name, symbols.exchange, symbols.type, symbols.active,
       watchlist_items.position, watchlist_items.added_at
FROM watchlist_items
JOIN symbols ON symbols.symbol = watchlist_items.symbol
ORDER BY watchlist_items.position, watchlist_items.added_at;

-- name: GetWatchlistItem :one
SELECT watchlist_items.symbol, symbols.name, symbols.exchange, symbols.type, symbols.active,
       watchlist_items.position, watchlist_items.added_at
FROM watchlist_items
JOIN symbols ON symbols.symbol = watchlist_items.symbol
WHERE watchlist_items.symbol = @symbol;

-- name: LockWatchlist :exec
-- Held until the transaction ends, so two adds cannot both pass the size check.
LOCK TABLE watchlist_items IN SHARE ROW EXCLUSIVE MODE;

-- name: CountWatchlist :one
SELECT count(*) FROM watchlist_items;

-- name: AddWatchlistItem :exec
-- New stocks go to the end.
INSERT INTO watchlist_items (symbol, position)
SELECT @symbol, COALESCE(max(position) + 1, 0) FROM watchlist_items;

-- name: RemoveWatchlistItem :exec
DELETE FROM watchlist_items WHERE symbol = @symbol;

-- name: WatchlistSymbols :many
SELECT symbol FROM watchlist_items;

-- name: ReorderWatchlist :exec
-- @symbols holds every listed symbol once (checked first); position becomes its index.
UPDATE watchlist_items SET position = array_position(@symbols::text[], symbol) - 1;

-- name: WatchlistSymbolsWithoutBars :many
-- Watchlist stocks whose backfill on add failed; update-daily-bars fills them in.
SELECT watchlist_items.symbol FROM watchlist_items
WHERE NOT EXISTS (SELECT 1 FROM daily_bars WHERE daily_bars.symbol = watchlist_items.symbol)
ORDER BY watchlist_items.symbol;
