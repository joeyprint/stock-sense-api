## MODIFIED Requirements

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
