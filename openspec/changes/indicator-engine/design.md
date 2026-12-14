# Design

## Context

`daily_bars` holds 5 years of split-adjusted bars (B8). A throwaway prototype on 14 Dec 2026 used real Alpaca bars up to 11 Dec:

| NVDA | Prototype | TA-Lib | TradingView |
|---|---|---|---|
| RSI 14 | 32.5973 | 32.5973 | 32.5973 |
| EMA 50 | 172.8821 | 172.8821 | 172.8821 |
| EMA 200 | 193.1752 | 193.1752 | 193.1751 |
| MACD | −15.1686 | −15.1686 | −15.1686 |
| ADX 14 | 44.3817 | 44.3817 | 44.3817 |
| ATR 14 | 10.0927 | 10.0927 | 10.0927 |
| Bollinger upper | 170.5400 | 170.5400 | 170.5400 |
| Weekly RSI 14 | 31.1447 | – | 31.1447 |

AAPL matches the same way. SNDK differs by up to 0.01 because some of its bars differ between the two sources. Volume differs by about 1% on TradingView, so average volume and VWAP will not match exactly.

## Goals / Non-Goals

**Goals:**
- A new indicator = one function, one row in the list, one test.

**Non-Goals:**
- Zones such as `OVERSOLD` and JSON (B11), scores (B12), periods chosen by the user, caching.

## Decisions

**Own small types.** `Bar{Time, Open, High, Low, Close, Volume}` in, `Line{Name, Values []float64}` out. `indicator` imports no other package of ours, so rules can change without touching routes or SQL. B11 converts stored bars.

**Missing value = NaN inside Go.** It keeps the math plain. JSON cannot hold NaN, so B11 turns it into `null` in one place.

**Our own formulas, no Go library.** About 200 lines that match two outside sources. A library would add a dependency and its own rules for the first bars.

**TradingView's starting values.** EMA starts from a simple average, RSI, ATR and ADX use Wilder's average. TA-Lib starts ATR, ADX and MACD slightly differently; the difference shrinks with every bar and is gone well before bar 400.

**Price that never moves: RSI 50, ADX 0.** Same as TA-Lib. TradingView's published formula gives 100, which would read as overbought.

**VWAP covers the bars it is given.** The caller passes one day. Whether the day starts at 04:00 or 09:30 is decided with the API in B11.

**Test data is made up, not market data.** The repo is public, and Alpaca's prices are not ours to republish. `testdata/reference.json` holds 500 generated bars with TA-Lib's values; Supertrend comes from pandas-ta-classic, since TA-Lib has none. The short Python script that made it sits next to it, so it can be rebuilt; tests and CI need only the JSON. Where starting values differ, tests compare the last 100 bars. First bars are checked by hand-computed cases.

**Real prices are compared by hand.** At the end a one-off run compares NVDA and AAPL with TradingView, and Joey looks at Supertrend on the TradingView chart.

## Risks / Trade-offs

- [Supertrend has no number to compare on TradingView] → compared with pandas-ta-classic: same line and direction on AAPL, NVDA and SNDK after the first 105 bars; Joey checks the chart.
- [Very young listings have values that depend on the starting rule] → same rule as TradingView; B12 gives no signal under 60 days.
- Rollback: nothing uses the package; delete it.
