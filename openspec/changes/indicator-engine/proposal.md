# Proposal

## Why

Phase 2 shows indicators on the chart (B11), scores stocks (B12) and explains them (B13). All three need the same numbers, so they are computed in one place, and they must equal what Joey sees on TradingView or nobody will trust them.

## What Changes

- New package `internal/indicator`: price bars in, lines out. It does not touch the database, the network or the clock.
- 11 indicators: EMA 20, EMA 50, EMA 200, Supertrend (10, 3), Bollinger (20, 2), RSI 14, MACD (12, 26, 9), ADX 14, ATR 14, 20-day average volume, VWAP.
- Daily bars can be joined into weekly bars, for the monthly signal in B12.
- One list describes every indicator: id, where it is drawn, level lines, how it is computed.
- Nothing calls the package yet: no route, database, job or app change, and no deploy.

## Capabilities

### New Capabilities

- `indicators`: how indicator values are computed from stored bars.

### Modified Capabilities

None.

## Impact

- Code: only new files in `internal/indicator`. No new Go dependency.
- Not affected: API, frontend, production.
