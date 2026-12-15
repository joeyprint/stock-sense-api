# Tasks

Request/response agreed with Joey on 15 Dec 2026 (API gate, B11.1). Each group is one PR.

## 1. Service (PR)

- [x] 1.1 Catalog fields `Session` (only `vwap`) and `Zone` (`rsi14`: 30/70, `adx14`: 25) in `internal/indicator`. Verify: zone at 29.9, 30, 70, 70.1, 24.9, 25 and NaN; only `vwap` is `Session`
- [x] 1.2 `stocks.Indicators` for daily ranges: `Candles` for times and `source`, all stored bars for the math, one point per candle, null while history is short, zone from the last point. Verify (Postgres): times equal candles for `1M`, `6M`, `1Y`, `YTD`; `ema200` has values on `1M` with 5 years stored; a 30-day listing gets nulls; order as asked
- [x] 1.3 `1D` VWAP from the candle bars. Verify: values on made-up 5-minute bars; stale candles give `delayed: true`; nothing fetched gives `ErrCandlesUnavailable`

## 2. Route (PR)

- [x] 2.1 `GET /api/v1/stocks/{symbol}/indicators` handler and validation. Verify: 200; 400 for missing range, missing indicators, `1H`, unknown id, id twice, `vwap` on `1Y`, `rsi14` on `1D`, bad symbol; 404; 503
- [x] 2.2 `openapi.yaml` and Bruno `stocks/getIndicators.yml` plus `stocks/getIndicatorsInvalid.yml`
- [x] 2.3 Done when (local server, real data): 4 indicators on `1Y` under 300 ms on the server; every `time` equals the candles `time` for NVDA on all 5 ranges; NVDA RSI 14 on `1Y` ends at the B10 value; VWAP's start checked against TradingView's VWAP with extended hours on a 5-minute chart. `make lint test-all` passes. Result 15 Dec 2026, local data: 1Y with 4 indicators 8–18 ms once the bars are fresh (first call 1.2 s: the candles route's own Alpaca refresh from Bangkok); times equal candles on all 5 ranges and `source` is the same; 11 Dec values equal B10 and TradingView (RSI 32.5973, EMA 20 148.1738, MACD −15.1686, signal −14.8524, Supertrend 155.77 `down`). VWAP start against TradingView moved to the v0.2.0 release checks in `docs/PLAN-PHASE2.md`
- [x] 2.4 Docs: B11 `done` in `docs/PLAN-PHASE2.md`, the artifact's endpoint draft marked agreed and matching `openapi.yaml`, CLAUDE.md status; tell the frontend session F7 can start. Release with `make deploy` only after Joey says so. Joey, 15 Dec 2026: no release now; all of Phase 2 ships as v0.2.0 after B13
