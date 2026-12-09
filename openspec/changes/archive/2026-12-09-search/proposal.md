# Proposal

## Why

The frontend's first screen needs to find a stock by ticker or company name (B2). Ranking only by match type does not work on real data: 45 active tickers start with "NV", so "nv" would list NVA, NVC, NVD… and put NVDA 16th. A popularity signal is needed, and the 20-trading-day average dollar volume (close × volume) separates them clearly (NVDA ≈ 40,700M USD/day, NVA ≈ 1.7M).

## What Changes

- New route `GET /api/v1/search?query=&page=&pageSize=` returning `{ data: { items, page, pageSize, total, totalPages } }`; each item is `{ symbol, name, exchange, type, inWatchlist }`.
- Ranking: exact ticker → ticker prefix → name prefix → similar name (typo tolerant, query of 3+ characters), then by 20-day average dollar volume, then ticker A–Z. Active symbols only.
- Bad input answers 400 `INVALID_PARAMETER` with `details` (the `error-format` contract).
- New column `symbols.avg_dollar_volume` and a worker job `update-dollar-volume` that fills it from Alpaca SIP daily bars once a day after `sync-symbols`.

## Capabilities

### New Capabilities

- `search`: finding active stocks and ETFs by ticker or company name, ranked and paged.

### Modified Capabilities

- `symbols`: adds the daily dollar volume each symbol carries for ranking.

## Impact

- Database: migration `00002` adds `symbols.avg_dollar_volume NUMERIC` (nullable). No data loss.
- Code: `internal/provider` (Alpaca daily bars), `internal/job` (dollar volume job), `cmd/worker`, `internal/store/queries` (search + volume SQL via sqlc), `internal/httpapi` (route).
- Alpaca: about 28 data requests per daily run (1,000 symbols per request, paged), far under 200/min.
- Docs: `openapi.yaml`, Bruno folder `search/`, `docs/PLAN.md`, plan artifact.
