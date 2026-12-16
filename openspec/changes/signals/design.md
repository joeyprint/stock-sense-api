# Design

## Context

- `internal/indicator` (B10): `Bar` → `[]Line`, NaN = no value; `indicator.Find(id)` and `indicator.Weekly(days)`.
- Details (`stocks.Service.Details`) refreshes the symbol's daily bars, then reads from the DB. The watchlist page calls `QuoteSource.Quotes`, which refreshes the bars of the page's stocks (at most once a minute each).
- A stored daily bar for today can still be forming: `RefreshDailyBars` rewrites it on later calls.
- The trial for B12.1 (12 real stocks to 11 Dec 2026) used exactly these rules; its numbers are in `docs/PLAN-PHASE2.md`.

## Goals / Non-Goals

**Goals:** one function decides the signal, so details and watchlist cannot disagree; rules readable as a table in code; codes and labels as named constants.

**Non-Goals:** news (question 7 for B13), a signals table or job, signals on intraday bars, history of past signals in the API.

## Decisions

1. **`internal/signals` is pure:** `signals.Compute(days []indicator.Bar) *Signal`, given finished daily bars oldest first; nil under 60 bars. No DB, no clock. Types: `Signal{AsOfDate, Daily, Monthly *Rating, Risk}`, `Rating{Score, Label, Reasons}`, `Reason{Code, Value *float64, Points int}`, `Brief{AsOfDate, Score, Label}` for the watchlist.
2. **Constants:** `type Label string` with `LabelAdd`, `LabelHold`, `LabelCaution`; `type Code string` with one constant per reason code. `openapi.yaml` lists the same values as `enum`; a test checks every constant appears there, so the two cannot drift.
3. **One rule set, two bar sizes:** `rate(bars, fast, slow)` runs the six rules; daily calls it with `ema50`/`ema200`, monthly with weekly bars and `ema20`/`ema50`. The codes for the EMA rules come from the pair, which is why daily and monthly codes differ.
4. **Finished bars in `internal/stocks`:** `finishedBars(bars, now)` drops a bar dated today (New York) before 16:15 New York. The bar was refreshed just before in the same request, so after 16:15 it holds the final values. `shortcut:` if that refresh fails, a forming bar can count as finished until the 05:30 job rewrites it; acceptable for a daily view.
5. **One loader for both screens:** `stocks.Service.Signals(ctx, symbols)` reads all stored bars of the symbols in one query (new sqlc `DailyBarsOf(symbols)`), splits them per symbol, drops unfinished bars and calls `signals.Compute`. Details calls it for one symbol after its refresh; the watchlist calls it after `Quotes` through one more method on its `QuoteSource` interface. All stored bars (about 1,260 per stock) are used because EMA 200 needs the long history to match the chart (B8 finding).
6. **Rounding:** `value` of RSI and ADX to 1 decimal, stop-loss and ATR to 2, as shown in the hi-fi.

## Risks / Trade-offs

- [Watchlist reads ~25,000 rows for 20 stocks] → one indexed query (primary key symbol, date); B12 done-when measures before/after and must stay under +100 ms. Fallback if not: a cache keyed by symbol and `asOfDate`, then a table.
- [Daily label changes about 16 times a year] → by design for a chart signal; the monthly rating changes about 5 times a year.
- [Rules are our own weights, not a published standard] → approved by Joey after the 12-stock trial; changing a weight is one line plus the test table.

## Migration Plan

No schema change. Ships with v0.2.0 after B13; rollback is the previous image.
