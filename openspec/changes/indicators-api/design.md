# Design

## Context

- `internal/indicator` (B10) turns `[]Bar` into `[]Line` with NaN for "no value yet"; `indicator.List` is the one catalog (id, placement, levels, compute).
- `stocks.Service.Candles` already decides which bars a range shows: daily ranges read `daily_bars` after `refreshDailyBars`, `1D` serves cached 5-minute bars (04:00–20:00 New York of the latest session) with a stale copy or `ErrCandlesUnavailable` when Alpaca fails. It also builds `source`.
- The FE draws indicators on top of the candles, so their times must be identical.

## Goals / Non-Goals

**Goals:** identical times to candles without touching the candles code; one place that knows which indicator suits which range and what its zones are.

**Non-Goals:** weekly indicators (B12 uses them internally), `1H`, caching (only if the 300 ms check fails), changing any existing response.

## Decisions

1. **Ask `Candles` for the range, then compute on the whole history and pick values at the candle times.** `stocks.Indicators` calls `service.Candles(ctx, symbol, range)` (which also refreshes bars, checks the symbol and gives `source`), then:
   - daily ranges: reads every stored daily bar of the symbol (about 1,260 rows), computes each indicator once, and maps `time → index` to emit one point per candle bar;
   - `1D`: computes VWAP straight from the candle bars, which are already that one session from 04:00.
   *Instead of* the plan's B11.2 refactor (moving "which bars belong to this range" out of `dailyCandles`): this leaves the candles code and its tests untouched, and times match by construction. Cost: one extra query of ~1,260 rows, a few ms. If the job rewrites a bar between the two reads, a time missing from the history gets `value: null` instead of a wrong value.
2. **Catalog rows grow two fields** in `internal/indicator`: `Session bool` (computed on one session's intraday bars: only `vwap`) and `Zone func(last float64) string` (only `rsi14`, `adx14`). Adding an indicator stays one function plus one row; the handler and service never list ids.
3. **Validation in `httpapi`** with the catalog: split `indicators` on `,`, check each id exists, appears once and that `Session` matches the range (`1D` ↔ `Session`). `range` accepts `stocks.Ranges` minus `1H`. Messages name the bad ids. Same `FieldError` style as candles.
4. **`value` is `*float64`** so NaN becomes JSON `null`; `levels` is never nil so it encodes as `[]`; `zone` is `*string`.
5. **Errors follow `Candles`:** `ErrSymbolNotFound` → 404, `ErrCandlesUnavailable` → 503, provider errors covered by stored data are logged as warnings like candles.

## Risks / Trade-offs

- [Two reads per request] → bars are tiny; the done-when check measures 4 indicators on 1Y under 300 ms on the server.
- [Response size: all 10 daily indicators on 1Y ≈ 15 lines × 252 points ≈ 100 KB] → the FE asks only for what is shown (at most 5 overlays and 2 panels).
- [VWAP from 04:00 differs from a 09:30 VWAP] → agreed with Joey; checked against TradingView's VWAP with extended hours on a 5-minute chart.

## Migration Plan

New route only. Release with `make deploy` after Joey approves; rollback is the previous image.
