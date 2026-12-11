## Why

The Overview screen (frontend step F4) shows each watchlist stock with its price, today's change and a 1-month sparkline. B5 shipped the list without prices. Plan step B6 adds them to the watchlist response so the frontend loads a page of rows in one call, and adds the provider rate limiter that many parallel quote calls need. Deploy and job scheduling move to a new step B7, after the frontend, because they wait on the host choice.

## What Changes

- `GET /api/v1/watchlist` gains pagination, `page` (from 1, default 1) and `pageSize` (1–50, default 10), like search. **BREAKING** for a client that expected every item without parameters; no client exists yet.
  - Answers `{ items, page, pageSize, total, totalPages, source }`. Quotes are fetched only for the requested page.
- Each item gains `quote: { last, time, previousClose, changePercent, sparkline }`, or `null` when the stock is inactive or has no price data. `last`, `previousClose` and `changePercent` follow the same rules as the 1D change on `GET /api/v1/stocks/{symbol}`. `sparkline` is the daily closes from the 1M reference day onward, oldest first.
- `source: { provider, asOfTime, delayed }` sits once in `data` (one provider for every quote). `delayed` is true when any listed stock traded within 20 minutes or a provider call failed.
- `POST /api/v1/watchlist` answers the item with its `quote`. `PATCH /api/v1/watchlist/order` answers every item with its `quote` and a `source`, unpaginated. Request bodies do not change.
- Every Alpaca and Finnhub call goes through a token-bucket limiter (Alpaca 200/min, Finnhub 60/min, `golang.org/x/time/rate`). A 429 waits for the provider's reset hint and retries once.
- New worker command `go run ./cmd/worker daily` runs `sync-symbols`, `update-dollar-volume` and `update-daily-bars` in order, so any scheduler calls one command (scheduling itself is B7).
- Not in this change: deploy, job scheduling, alerts on the job's Warn log (all B7); a separate `/quotes` route (dropped 11 Dec 2026).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `watchlist`: pagination, `quote` on items, `source` on list responses.
- `system`: provider rate limiter with 429 retry; the `daily` worker command.

## Impact

- Code: `internal/provider` (limiter, 429 retry), `internal/stocks` (quotes for many symbols, sharing the details caches), `internal/watchlist` (pagination, quotes), `internal/httpapi/watchlist.go`, `cmd/worker`.
- Dependency: `golang.org/x/time/rate`.
- Docs: `openapi.yaml`, Bruno `StockSense/watchlist/`, `docs/PLAN.md` (B6, new B7, F4 notes), the plan artifact.
