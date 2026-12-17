-- name: SaveInsight :execrows
-- Two first views at once both write; the first row wins and the other is dropped.
INSERT INTO ai_insights (symbol, as_of_date, model, score, label, change_percent, importance, summary,
                         points, news, input_tokens, output_tokens)
VALUES (@symbol, @as_of_date, @model, @score, @label, @change_percent, @importance, @summary,
        @points, @news, @input_tokens, @output_tokens)
ON CONFLICT (symbol, as_of_date) DO NOTHING;

-- name: NewestInsight :one
-- The newest insight of a stock on or before @up_to, with the label of the one before it.
SELECT insight.symbol, insight.as_of_date, insight.score, insight.label, insight.change_percent,
       insight.importance, insight.summary, insight.points, insight.news, insight.created_at,
       COALESCE(previous.label, '')::text AS previous_label -- empty: no earlier insight
FROM ai_insights AS insight
LEFT JOIN LATERAL (
    SELECT earlier.label FROM ai_insights AS earlier
    WHERE earlier.symbol = insight.symbol AND earlier.as_of_date < insight.as_of_date
    ORDER BY earlier.as_of_date DESC LIMIT 1
) AS previous ON TRUE
WHERE insight.symbol = @symbol AND insight.as_of_date <= @up_to
ORDER BY insight.as_of_date DESC
LIMIT 1;

-- name: WatchlistInsights :many
-- The newest insight of each active watchlist stock, in watchlist order; stocks without one are left out.
SELECT insight.symbol, symbols.name, insight.as_of_date, insight.score, insight.label, insight.change_percent,
       insight.importance, insight.summary, insight.created_at, COALESCE(previous.label, '')::text AS previous_label -- empty: no earlier insight
FROM watchlist_items
JOIN symbols ON symbols.symbol = watchlist_items.symbol AND symbols.active
JOIN LATERAL (
    SELECT * FROM ai_insights WHERE ai_insights.symbol = watchlist_items.symbol
    ORDER BY ai_insights.as_of_date DESC LIMIT 1
) AS insight ON TRUE
LEFT JOIN LATERAL (
    SELECT earlier.label FROM ai_insights AS earlier
    WHERE earlier.symbol = insight.symbol AND earlier.as_of_date < insight.as_of_date
    ORDER BY earlier.as_of_date DESC LIMIT 1
) AS previous ON TRUE
ORDER BY watchlist_items.position, watchlist_items.added_at;

-- name: SaveMarketInsight :execrows
INSERT INTO market_insights (as_of_date, model, items, input_tokens, output_tokens)
VALUES (@as_of_date, @model, @items, @input_tokens, @output_tokens)
ON CONFLICT (as_of_date) DO NOTHING;

-- name: NewestMarketInsight :one
SELECT as_of_date, items, created_at FROM market_insights ORDER BY as_of_date DESC LIMIT 1;

-- name: NewestWatchlistBarDate :one
-- Latest trading day before @before among watchlist stocks: the market insight's day, and its stale check.
SELECT max(daily_bars.date)::date AS newest FROM daily_bars
WHERE daily_bars.symbol IN (SELECT symbol FROM watchlist_items) AND daily_bars.date < @before;
