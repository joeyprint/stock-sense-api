# Design

## Context

- `symbols` (13,263 active rows) already has GIN trigram indexes on `symbol` and `name` (migration 00001); `watchlist_items.symbol` is unique.
- Errors go through `httpapi.Error` / `InvalidParams` (`error-format`, done). Queries go through sqlc in `internal/store/queries`.
- Alpaca data API: `GET /v2/stocks/bars?symbols=…&timeframe=1Day&feed=sip` accepted 1,000 symbols per call in a test (8 Dec 2026, ~1.9 s, 416 KB); `limit` (max 10,000) counts bars across all symbols, so 20 days × 1,000 symbols needs `next_page_token` paging.
- Prototype on the dev DB (8 Dec 2026): the ranking query took 5 ms for `nv` and 40–55 ms for typo queries using `word_similarity`, including psql overhead.

## Goals / Non-Goals

**Goals:**
- One SQL statement returns the page and the total, so a search is one round trip.
- The dollar volume job is separate from `sync-symbols`, so a data-API failure never blocks the symbol list.

**Non-Goals:**
- Cleaning names ("… Common Stock"): B3 takes clean names from Finnhub.
- The shared rate limiter: B6. This job sends ~28 sequential requests, far under 200/min (`shortcut:` comment in code).
- Scheduling: B6 runs `sync-symbols` then `update-dollar-volume` daily at 05:30 Bangkok.

## Decisions

### 1. Ranking in one query
```sql
SELECT symbol, name, exchange, type,
       EXISTS (SELECT 1 FROM watchlist_items WHERE watchlist_items.symbol = symbols.symbol) AS in_watchlist,
       count(*) OVER () AS total
FROM symbols
WHERE active AND (symbol LIKE upper(@pattern) || '%' OR lower(name) LIKE lower(@pattern) || '%'
                  OR (length(@query) >= 3 AND word_similarity(@query, name) >= 0.4))
ORDER BY CASE WHEN symbol = upper(@query) THEN 1 WHEN symbol LIKE upper(@pattern) || '%' THEN 2
              WHEN lower(name) LIKE lower(@pattern) || '%' THEN 3 ELSE 4 END,
         avg_dollar_volume DESC NULLS LAST, symbol
LIMIT @page_size OFFSET @offset
```
- `@pattern` is the query with `\`, `%`, `_` escaped in Go, so user input is never a wildcard.
- Threshold 0.4 on `word_similarity`: the `<%` operator's default 0.6 missed `nvidea` → NVIDIA (0.57) and `appel` → Apple (0.5). Explicit function means a scan of 13k rows, measured 40–55 ms; fine for one user. If it grows slow, set `pg_trgm.word_similarity_threshold` and use `<%` to hit the GIN index.
- `count(*) OVER ()` gives `total` with the page. On a page past the end it returns no rows, so the handler runs a plain `COUNT` query only in that case to report the real `total`.
- Alternative: Postgres full-text search. Rejected: ticker prefixes and typos are what matter here, and trigrams already cover both.

### 2. Dollar volume column and job
- Migration `00002_symbols_dollar_volume.sql`: `ALTER TABLE symbols ADD COLUMN avg_dollar_volume NUMERIC` (nullable; down drops it).
- `provider.Alpaca.DailyBars(ctx, symbols, start, end)` calls the data API with `feed=sip`, `timeframe=1Day`, `adjustment=raw`, `limit=10000`, following `next_page_token`. Window: the last 35 calendar days up to yesterday, which covers 20 trading days through holidays and stays clear of the 15-minute SIP limit.
- `job.UpdateDollarVolume` reads active symbols, asks for bars in batches of 1,000, keeps each symbol's latest 20 bars, averages close × volume, and writes all values in one transaction with a bulk `unnest` update (sqlc). Any request error aborts before writing (spec: Provider error).
- Separate worker job `update-dollar-volume` rather than a step inside `sync-symbols`: each job stays atomic and can be rerun alone.

### 3. Parameter parsing in the handler
The handler trims `query`, then validates all three parameters and collects every `FieldError` before answering, so one 400 lists every problem. Length is counted in characters (runes), not bytes.

## Risks / Trade-offs

- [Raw names include suffixes like "Common Stock", so name-prefix matches work but look noisy] → accepted until B3.
- [Dollar volume favors leveraged ETFs that trade heavily (e.g. NVDL)] → acceptable: they still rank below the exact ticker and below NVDA itself.
- [Similarity scan cost grows with the table] → 13k rows today; switch to the indexed `<%` form if it passes ~50 ms at the API.
- [Symbols with no bars rank last within their match type] → fine: they are illiquid or brand new.

## Migration Plan

Run `make migrate` (adds the nullable column), then `go run ./cmd/worker update-dollar-volume` once to fill it. Search works before the job runs, ordered by ticker only. Rollback: `migrate-down` drops the column.
