# indicators Specification

## Purpose

Computes technical indicators (trend, momentum, volatility, volume) from price bars, with the same results as TradingView's default settings. Charts, signals and AI insights all use these values.

## Requirements

### Requirement: Indicator values
The system SHALL compute EMA 20, EMA 50, EMA 200, Supertrend (10, 3), Bollinger Bands (20, 2), RSI 14, MACD (12, 26, 9), ADX 14, ATR 14, 20-day average volume and VWAP with TradingView's default formulas. On 5 years of daily bars, the latest finished day's EMA, RSI, MACD, ADX, ATR and Bollinger values SHALL equal TradingView's to 2 decimals when both use the same prices.

#### Scenario: Same day as TradingView
- **WHEN** RSI 14, EMA 50, EMA 200 and MACD are computed for NVDA up to 11 Dec 2026
- **THEN** they are 32.60, 172.88, 193.18 and −15.17, as on TradingView

#### Scenario: Supertrend changes direction
- **WHEN** the close falls below the Supertrend `up` line
- **THEN** that day has a value on the `down` line and none on the `up` line

### Requirement: One value per bar
Every line SHALL have exactly one entry per input bar, in the same order. A bar without enough history before it SHALL have no value, never 0 or a guess.

#### Scenario: Young listing
- **WHEN** a stock has 60 daily bars
- **THEN** EMA 50 has no value for the first 49 bars and a value from the 50th, and EMA 200 has 60 entries without a value

#### Scenario: No bars
- **WHEN** there are no bars
- **THEN** every line is empty and nothing fails

### Requirement: Bars without movement
Bars with the same price every day or no volume SHALL never give an infinite or invalid value.

#### Scenario: Price does not move
- **WHEN** 60 bars all have the same open, high, low and close
- **THEN** RSI is 50, ADX and ATR are 0, and both Bollinger bands equal the price

#### Scenario: No volume yet
- **WHEN** the first bars of a day have zero volume
- **THEN** VWAP has no value until a bar has volume

### Requirement: Weekly bars
Daily bars SHALL be joined by calendar week, Monday to Friday, of their New York trading date: first open, highest high, lowest low, last close, summed volume. The newest week may be unfinished.

#### Scenario: Holiday on Monday
- **WHEN** a week has four trading days because Monday is a holiday
- **THEN** it is one weekly bar that opens with Tuesday's open

#### Scenario: Week across the new year
- **WHEN** a week has days in December and January
- **THEN** it is one weekly bar

### Requirement: Indicators for a chart range
The API SHALL expose `GET /api/v1/stocks/{symbol}/indicators?range=&indicators=` (behind the API key) and answer `{ data: { symbol, range, intervalMinutes, indicators, source } }`. `indicators` SHALL list the requested indicators in the order asked, each as `{ id, placement, levels, zone, lines }`; `placement` is `overlay` (drawn on the price) or `panel` (drawn below it), `levels` the level lines (`[]` when none), and each line `{ name, points }` with points `{ time, value }`.

#### Scenario: Two indicators on one year
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1Y&indicators=rsi14,macd`
- **THEN** the response is 200 with `rsi14` first (one line `rsi`, levels `[30, 70]`) and `macd` second (lines `macd`, `signal`, `histogram`, levels `[0]`), and every line's times equal the `1Y` candle times

#### Scenario: Supertrend
- **WHEN** a client asks for `supertrend`
- **THEN** it gets lines `up` and `down`, and at each time at most one of them has a value

### Requirement: Same times as the candles
Each line SHALL have exactly one point for every bar that `GET /api/v1/stocks/{symbol}/candles` returns for the same range, with the same `time`, oldest first. The latest value SHALL be the last point. `source` SHALL be the source the candles route gives for that range.

#### Scenario: Drawn on the chart
- **WHEN** a client loads candles and indicators for `6M`
- **THEN** both have the same number of points and the same times in the same order

### Requirement: Indicators per range
Ranges `1M`, `6M`, `1Y` and `YTD` SHALL accept `ema20`, `ema50`, `ema200`, `supertrend`, `bb20` (overlay) and `rsi14`, `macd`, `adx14`, `atr14`, `volumeAvg20` (panel), computed from daily bars. Range `1D` SHALL accept only `vwap`, computed from that day's 5-minute bars starting at 04:00 New York. Range `1H` SHALL accept only `vwap`, the same session VWAP as `1D` on 1-minute bars.

#### Scenario: VWAP on one day
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1D&indicators=vwap`
- **THEN** the response is 200 with `intervalMinutes: 5` and one `vwap` point for each `1D` candle, the first one at the 04:00 bar

#### Scenario: VWAP on one hour
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1H&indicators=vwap` at 15:58 New York
- **THEN** the response is 200 with `intervalMinutes: 1`, one `vwap` point for each `1H` candle, and each value is the VWAP of the 1-minute bars from 04:00 to that candle

#### Scenario: One hour across 20:00
- **WHEN** the 1H candles run from 19:31 to 20:30 New York
- **THEN** the candles up to 19:59 have VWAP values and the later ones have `value: null`

### Requirement: Values use the whole stored history
Values SHALL be computed from all stored daily bars of the symbol, not only those in the range, so a short range still shows long averages. A point SHALL have `value: null` while the stored history is too short for that indicator.

#### Scenario: Long average on a short range
- **WHEN** a stock with 5 years of bars is asked for `ema200` on `1M`
- **THEN** every point has a value

#### Scenario: Young listing
- **WHEN** a stock with 30 stored days is asked for `ema50` on `YTD`
- **THEN** every point is present and every `value` is null

### Requirement: Zones
`zone` SHALL describe the latest value: for `rsi14` `OVERSOLD` below 30, `OVERBOUGHT` above 70, else `NEUTRAL`; for `adx14` `WEAK` below 25, else `STRONG`. It SHALL be `null` for every other indicator and whenever the latest value is null.

#### Scenario: Oversold
- **WHEN** the latest RSI 14 is 28.4
- **THEN** `rsi14` has `zone: "OVERSOLD"`

### Requirement: Validate indicator parameters
A missing `range` or `indicators` SHALL get 400 `INVALID_PARAMETER` with reason `REQUIRED`. A `range` other than `1H`, `1D`, `1M`, `6M`, `1Y`, `YTD`, and an `indicators` list with an unknown id, an id twice, or an id that the range does not accept SHALL get 400 with reason `OUT_OF_RANGE` and a message naming the problem. A malformed symbol SHALL get 400 with reason `INVALID_FORMAT`. An unknown or inactive symbol SHALL get 404 `RESOURCE_NOT_FOUND`.

#### Scenario: VWAP on a daily range
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1Y&indicators=vwap`
- **THEN** the response is 400 with `{ field: "indicators", reason: "OUT_OF_RANGE" }`

#### Scenario: RSI on one hour
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1H&indicators=rsi14`
- **THEN** the response is 400 with `{ field: "indicators", reason: "OUT_OF_RANGE" }`

#### Scenario: Nothing asked
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1Y`
- **THEN** the response is 400 with `{ field: "indicators", reason: "REQUIRED" }`

### Requirement: Indicator source and fallback
When Alpaca is down, daily ranges SHALL still answer from stored bars with `delayed: true`. Ranges `1H` and `1D` SHALL answer from the last fetched bars with `delayed: true`, and with 503 `SERVICE_UNAVAILABLE` when nothing was fetched yet, as the candles route does.

#### Scenario: Alpaca down on one day with nothing fetched
- **WHEN** Alpaca is down and the 1D bars of the symbol were never fetched
- **THEN** `range=1D&indicators=vwap` gets 503 `SERVICE_UNAVAILABLE`
