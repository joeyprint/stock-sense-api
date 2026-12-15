# Tasks

No route changes, so there is no request/response to confirm and no `openapi.yaml` or Bruno update. Each group is one PR.

## 1. Base and EMA (PR)

- [x] 1.1 `Bar`, `Line`, the list of indicators, simple average, EMA and Wilder average; EMA 20/50/200 as the first rows. Verify: hand-computed small cases, first value on bar 20/50/200, no bars
- [x] 1.2 `testdata/reference.json` with 500 made-up bars and the expected values of every indicator, plus the script that made it. Verify: EMA matches on every bar

## 2. Momentum (PR)

- [x] 2.1 RSI 14 and MACD (12, 26, 9). Verify: reference values, flat price gives RSI 50, only rising gives 100

## 3. Trend (PR)

- [x] 3.1 ATR 14, ADX 14 and Supertrend (10, 3). Verify: reference values, one line at a time for Supertrend, flat price gives 0

## 4. Volatility and volume (PR)

- [x] 4.1 Bollinger (20, 2), 20-day average volume, VWAP. Verify: reference values, VWAP without volume has no value

## 5. Weekly bars and real prices (PR)

- [x] 5.1 Daily bars to weekly bars. Verify: Monday holiday, week across the new year, unfinished week
- [x] 5.2 One test that runs over the whole list: ids are unique, every line has one entry per bar for 0, 1, 60 and 500 bars, no infinite value
- [x] 5.3 Compare with TradingView on local data for one finished day: NVDA and AAPL, daily and weekly. Verify: RSI 14, EMA 50, EMA 200 and MACD equal to 2 decimals; Joey checks Supertrend on the chart. Result 14 Dec 2026, bars up to 11 Dec: 14 values each for NVDA and AAPL equal to 2 decimals (also EMA 20, MACD signal, ADX, ATR, Bollinger). Supertrend checked against pandas-ta-classic on the same prices instead of the TradingView chart (Joey has no paid TradingView plan): NVDA 155.77 `down` since 14 Oct, AAPL 333.07 `up` since 3 Sep, equal in both
- [ ] 5.4 `make lint test-all` passes; tick B10 in `docs/PLAN-PHASE2.md` and the artifact
