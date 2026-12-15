## ADDED Requirements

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
Ranges `1M`, `6M`, `1Y` and `YTD` SHALL accept `ema20`, `ema50`, `ema200`, `supertrend`, `bb20` (overlay) and `rsi14`, `macd`, `adx14`, `atr14`, `volumeAvg20` (panel), computed from daily bars. Range `1D` SHALL accept only `vwap`, computed from that day's 5-minute bars starting at 04:00 New York. Range `1H` SHALL have no indicators.

#### Scenario: VWAP on one day
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1D&indicators=vwap`
- **THEN** the response is 200 with `intervalMinutes: 5` and one `vwap` point for each `1D` candle, the first one at the 04:00 bar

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
A missing `range` or `indicators` SHALL get 400 `INVALID_PARAMETER` with reason `REQUIRED`. A `range` other than `1D`, `1M`, `6M`, `1Y`, `YTD`, and an `indicators` list with an unknown id, an id twice, or an id that the range does not accept SHALL get 400 with reason `OUT_OF_RANGE` and a message naming the problem. A malformed symbol SHALL get 400 with reason `INVALID_FORMAT`. An unknown or inactive symbol SHALL get 404 `RESOURCE_NOT_FOUND`.

#### Scenario: VWAP on a daily range
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1Y&indicators=vwap`
- **THEN** the response is 400 with `{ field: "indicators", reason: "OUT_OF_RANGE" }`

#### Scenario: Nothing asked
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/indicators?range=1Y`
- **THEN** the response is 400 with `{ field: "indicators", reason: "REQUIRED" }`

### Requirement: Indicator source and fallback
When Alpaca is down, daily ranges SHALL still answer from stored bars with `delayed: true`. Range `1D` SHALL answer from the last fetched 5-minute bars with `delayed: true`, and with 503 `SERVICE_UNAVAILABLE` when nothing was fetched yet, as the candles route does.

#### Scenario: Alpaca down on one day with nothing fetched
- **WHEN** Alpaca is down and the 1D bars of the symbol were never fetched
- **THEN** `range=1D&indicators=vwap` gets 503 `SERVICE_UNAVAILABLE`
