## Why

The watchlist row shows a 1-month sparkline only; the hi-fi row (FE F12) shows today's price line. Plan step B15, contract approved by Joey on 18 Dec 2026 (PR #32).

## What Changes

- Each watchlist `quote` (GET, POST, PATCH) gets `sparklineDay`: the regular-session 5-minute closes of one trading day, point i at 09:30 + 5·i minutes New York, 0–78 points.
- Slots without trades repeat the point before (the previous close for the first). The line grows while the market is open and shows the last full trading day otherwise. `sparkline` (1M) is unchanged.

## Capabilities

### New Capabilities

### Modified Capabilities
- `watchlist`: the quote per item carries `sparklineDay`.

## Impact

- `internal/provider/alpaca.go` (`FiveMinuteBars`, many symbols in one request), `internal/stocks/day_line.go`, `internal/stocks/quotes.go`, `openapi.yaml`, Bruno `watchlist/`.
- One extra Alpaca request per 5-minute bar while the market is open, none for a finished day. No new route, table or dependency.
