## ADDED Requirements

### Requirement: Candles for a chart range
The API SHALL expose `GET /api/v1/stocks/{symbol}/candles?range=` (behind the API key) and answer `{ data: { symbol, range, intervalMinutes, bars, source } }`. `range` SHALL be one of `1H`, `1D`, `1M`, `6M`, `1Y`, `YTD`. Each bar SHALL be `{ time, open, high, low, close, volume }` with `time` in UNIX seconds, sorted oldest first, with no two bars sharing a `time`. A symbol with no bars in the range SHALL get 200 with `bars: []`.

#### Scenario: One day chart
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/candles?range=1D`
- **THEN** the response is 200 with `range: "1D"`, `intervalMinutes: 5` and 5-minute bars sorted by `time`

#### Scenario: No bars yet
- **WHEN** a symbol has no trades in the requested range
- **THEN** the response is 200 with `bars: []`

### Requirement: Validate candle parameters
A missing `range` SHALL get 400 `INVALID_PARAMETER` with reason `REQUIRED`; any other value than the six ranges SHALL get reason `OUT_OF_RANGE`. The symbol SHALL follow the same rules as the stock details route: wrong format → 400 `INVALID_FORMAT`, unknown or inactive → 404 `RESOURCE_NOT_FOUND`.

#### Scenario: Unknown range
- **WHEN** a client calls `GET /api/v1/stocks/NVDA/candles?range=2W`
- **THEN** the response is 400 with `details: [{ field: "range", reason: "OUT_OF_RANGE" }]`

#### Scenario: Unknown symbol
- **WHEN** a client calls `GET /api/v1/stocks/ZZZZ/candles?range=1M`
- **THEN** the response is 404 `RESOURCE_NOT_FOUND`

### Requirement: Intraday ranges
`1H` SHALL return 1-minute SIP bars (`intervalMinutes: 1`) from the 60 minutes ending at the newest bar that is at least 15 minutes old, in any session including overnight. `1D` SHALL return 5-minute SIP bars (`intervalMinutes: 5`) from 04:00 to 20:00 New York time (pre-market, regular session and after-hours) of the latest day that has bars in that window. Intraday bars SHALL NOT be stored in the database.

#### Scenario: One hour during after-hours
- **WHEN** the newest SIP bar is at 17:44 New York time
- **THEN** `1H` returns the 1-minute bars from 16:45 to 17:44

#### Scenario: One day during overnight trading
- **WHEN** a client asks for `1D` at 23:00 New York time
- **THEN** the bars cover 04:00 to 20:00 of that same day and exclude the overnight bars

#### Scenario: One day on a weekend
- **WHEN** a client asks for `1D` on Saturday
- **THEN** the bars cover 04:00 to 20:00 of Friday

### Requirement: Daily ranges
`1M`, `6M`, `1Y` and `YTD` SHALL return daily bars (`intervalMinutes: 1440`, one bar per trading day) from stored daily bars, starting at the same reference bar that `changes` uses for that range and ending at the newest stored bar. A daily bar's `time` SHALL be 00:00 UTC of its trading date. Before answering, the daily bars SHALL be topped up from Alpaca at most once a minute per symbol, shared with the stock details route.

#### Scenario: Chart matches the change
- **WHEN** a client asks for `1M` and the details route reports a 1M change
- **THEN** the first bar's close is that change's reference close

#### Scenario: Trading date
- **WHEN** a daily bar is for trading date 2026-11-09
- **THEN** its `time` is 1794182400 (2026-11-09T00:00:00Z)

### Requirement: Candle source and fallback
`source` SHALL be `{ provider: "alpaca", asOfTime, delayed }` with `asOfTime` the newest bar's time. Intraday results SHALL be reused for 60 seconds. When Alpaca fails, an intraday range SHALL return the last result fetched for that symbol and range with `delayed: true`, or 503 `SERVICE_UNAVAILABLE` if there is none; a daily range SHALL return the stored bars with `delayed: true`.

#### Scenario: Alpaca down with an earlier result
- **WHEN** Alpaca fails and `1D` for NVDA was fetched earlier
- **THEN** the response is 200 with those bars and `delayed: true`

#### Scenario: Alpaca down with nothing fetched
- **WHEN** Alpaca fails and `1H` for NVDA was never fetched
- **THEN** the response is 503 `SERVICE_UNAVAILABLE`

### Requirement: Daily bar update job
The worker SHALL provide `update-daily-bars`, which tops up daily bars for every symbol that already has stored daily bars, starting at each symbol's newest stored day and ending 15 minutes ago, requesting at most 100 symbols per Alpaca call. Running it twice SHALL not create duplicate bars.

#### Scenario: Run after the close
- **WHEN** the job runs after a trading day
- **THEN** every symbol with stored bars gains that day's bar, and the newest previously stored day is rewritten with final values

## MODIFIED Requirements

### Requirement: Price source and delay
`source` SHALL be `{ provider: "alpaca", asOfTime, delayed }` with `asOfTime` the price bar time. `delayed` SHALL be true while trading is active in any session, meaning the newest SIP minute bar is at most 20 minutes old (pre-market, regular, after-hours or overnight), and true whenever stored data is served because a provider failed. It SHALL be false otherwise, when the shown price still matches the market.

#### Scenario: Market open
- **WHEN** the regular session is trading and the newest minute bar is 15 minutes old
- **THEN** `source.delayed` is true

#### Scenario: After-hours trading
- **WHEN** the regular session is closed and the newest minute bar, from after-hours trading, is 16 minutes old
- **THEN** `source.delayed` is true

#### Scenario: No trading
- **WHEN** the newest minute bar is from Friday 20:00 New York time and it is Saturday
- **THEN** `source.delayed` is false
