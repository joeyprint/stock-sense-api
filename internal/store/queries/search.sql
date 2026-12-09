-- Search ranks active symbols by match type, then by 20-day dollar volume.
-- input.pattern is the query with \ % _ escaped, so user input is never a LIKE wildcard.
-- Similar names (typos) need 3+ characters; threshold 0.4 because the <% default of 0.6
-- misses "nvidea" → NVIDIA (0.57). It scans ~13k rows in ~50 ms.

-- name: SearchSymbols :many
WITH input AS (
    SELECT @query::text AS query,
           replace(replace(replace(@query::text, '\', '\\'), '%', '\%'), '_', '\_') AS pattern
)
SELECT
    symbols.symbol,
    symbols.name,
    symbols.exchange,
    symbols.type,
    EXISTS (SELECT 1 FROM watchlist_items WHERE watchlist_items.symbol = symbols.symbol) AS in_watchlist,
    count(*) OVER () AS total
FROM symbols, input
WHERE symbols.active
  AND (symbols.symbol LIKE upper(input.pattern) || '%'
       OR lower(symbols.name) LIKE lower(input.pattern) || '%'
       OR (length(input.query) >= 3 AND word_similarity(input.query, symbols.name) >= 0.4))
ORDER BY
    CASE
        WHEN symbols.symbol = upper(input.query) THEN 1
        WHEN symbols.symbol LIKE upper(input.pattern) || '%' THEN 2
        WHEN lower(symbols.name) LIKE lower(input.pattern) || '%' THEN 3
        ELSE 4
    END,
    symbols.avg_dollar_volume DESC NULLS LAST,
    symbols.symbol
LIMIT @page_size::int OFFSET @row_offset::bigint;

-- name: CountSymbolMatches :one
-- Only for a page past the end, where SearchSymbols returns no row to carry the total.
WITH input AS (
    SELECT @query::text AS query,
           replace(replace(replace(@query::text, '\', '\\'), '%', '\%'), '_', '\_') AS pattern
)
SELECT count(*)
FROM symbols, input
WHERE symbols.active
  AND (symbols.symbol LIKE upper(input.pattern) || '%'
       OR lower(symbols.name) LIKE lower(input.pattern) || '%'
       OR (length(input.query) >= 3 AND word_similarity(input.query, symbols.name) >= 0.4));
