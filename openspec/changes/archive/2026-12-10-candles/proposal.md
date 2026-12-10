## Why

The stock details page needs a candlestick chart for 1H, 1D, 1M, 6M, 1Y and YTD (plan step B4). While planning it we also found that `source.delayed` only follows the regular session, so it reads `false` during pre-market, after-hours and overnight trading even though prices are moving.

## What Changes

- New `GET /api/v1/stocks/{symbol}/candles?range=` returning `{ symbol, range, intervalMinutes, bars, source }`, bar times as UNIX seconds for Lightweight Charts.
  - `1H`: 1-minute SIP bars, the last 60 minutes ending at the newest bar (any session).
  - `1D`: 5-minute SIP bars, 04:00–20:00 New York (pre-market + regular + after-hours) of the latest trading day.
  - `1M` / `6M` / `1Y` / `YTD`: daily bars from `daily_bars`, starting at the same reference bar that `changes` uses.
- Intraday bars are not stored: cached 60 s in memory; on an Alpaca failure the last good result is served with `delayed: true`, or 503 if there is none.
- **Behaviour change** for `GET /stocks/{symbol}` too: `delayed` is true while trading is active in any session (newest SIP minute bar at most 20 minutes old), no longer only while the Alpaca clock says open.
- New worker job `update-daily-bars`: tops up daily bars for every symbol already in `daily_bars`, 100 symbols per Alpaca request. Scheduling stays in B6.
- Not in this change: backfill on watchlist add moves to B5 (needs the watchlist API).

## Capabilities

### New Capabilities

### Modified Capabilities

- `stocks`: adds candles and the daily-bar job; changes the `delayed` rule.

## Impact

- Code: `internal/provider` (intraday bars), `internal/stocks` (candles, delayed rule), `internal/httpapi` (route), `internal/job` + `cmd/worker` (`update-daily-bars`), `internal/store/queries`.
- API: new route; `delayed` meaning widened on the details route. No schema migration.
- Docs: `openapi.yaml`, Bruno `stocks/`, `docs/PLAN.md` (B4, B5, B6, F3 note), plan artifact.
