# Proposal

## Why

The frontend (F7) draws indicators on the stock chart, and the frontend never computes prices itself. B10 already computes every indicator from stored bars; nothing serves them yet.

## What Changes

- New route `GET /api/v1/stocks/{symbol}/indicators?range=&indicators=` behind the API key. Contract agreed with Joey on 15 Dec 2026 (query parameter named `indicators`, not `ids`, so it reads clearly).
- Ranges `1M`, `6M`, `1Y`, `YTD`: `ema20`, `ema50`, `ema200`, `supertrend`, `bb20`, `rsi14`, `macd`, `adx14`, `atr14`, `volumeAvg20`. Range `1D`: `vwap` only, counted from 04:00 New York. `1H` has none.
- Every indicator answers the same shape: `lines[]` of `{ time, value }`, one point for each bar the candles route returns for that range, `value: null` while history is too short.
- `zone` for the "?" panel: `rsi14` `OVERSOLD` / `NEUTRAL` / `OVERBOUGHT`, `adx14` `WEAK` / `STRONG`, `null` for the rest.
- `openapi.yaml` and the Bruno collection gain the route. No existing response changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `indicators`: the values are now served over HTTP for a chart range.

## Impact

- Code: `internal/stocks` (new service method), `internal/indicator` (zone and which bars each indicator takes), `internal/httpapi` (route, validation), `openapi.yaml`, Bruno `stocks/`.
- No database change, no new dependency, no new provider call: it reads the bars candles already use.
- Production: one release after Joey approves; the frontend can start F7.
