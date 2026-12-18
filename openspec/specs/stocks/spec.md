# stocks Specification

## Purpose

Gives the stock details page everything about one active US stock or ETF in a single call: company profile, latest SIP price, % change per range and market status.

## Requirements

### Requirement: Stock details in one call
`GET /api/v1/stocks/{symbol}` SHALL return `{ data: { symbol, name, exchange, type, inWatchlist, profile, price, changes, market, source } }` for an active symbol. The symbol SHALL be matched case-insensitively and returned in upper case. `name` SHALL be the Finnhub company name when a profile exists, otherwise the stored symbol name.

#### Scenario: Known stock
- **WHEN** the client calls `GET /api/v1/stocks/nvda`
- **THEN** the response is 200 with `symbol` `NVDA`, `name` `NVIDIA Corporation`, `type` `stock` and every field above present

#### Scenario: Watchlist flag
- **WHEN** the symbol is in the watchlist
- **THEN** `inWatchlist` is true

### Requirement: Validate the symbol
The symbol SHALL be 1-10 characters of A-Z or `.` after upper-casing. Otherwise the API SHALL answer 400 `INVALID_PARAMETER` with `details: [{ field: "symbol", reason: "INVALID_FORMAT" }]`. A well-formed symbol that is not an active stored symbol SHALL answer 404 `RESOURCE_NOT_FOUND`.

#### Scenario: Bad characters
- **WHEN** the client calls `GET /api/v1/stocks/NV$A`
- **THEN** the response is 400 with reason `INVALID_FORMAT`

#### Scenario: Unknown or inactive symbol
- **WHEN** the client calls `GET /api/v1/stocks/ZZZZZ` or an inactive symbol
- **THEN** the response is 404 `RESOURCE_NOT_FOUND`

### Requirement: Company profile cached for 7 days
The profile SHALL come from Finnhub and be reused for 7 days, including the fact that Finnhub has no profile for the symbol. `profile` SHALL be `{ industry, logoUrl, website, marketCap, ipoDate, asOfTime }` with `marketCap` in whole US dollars, or `null` when Finnhub has no profile.

#### Scenario: Second view within 7 days
- **WHEN** a symbol's profile was fetched less than 7 days ago
- **THEN** the details call does not call Finnhub

#### Scenario: ETF without a profile
- **WHEN** Finnhub answers an empty profile for `SPY`
- **THEN** `profile` is `null` and a second view within 7 days does not call Finnhub

### Requirement: Stock or ETF type
When a profile is fetched, the symbol's type SHALL be set: `stock` when Finnhub has a profile; `etf` when it has none and the stored name contains the word ETF, ETN, Fund or Trust or starts with a known ETF issuer (ProShares, Direxion, iShares, SPDR, Invesco, Vanguard, GraniteShares, Leverage Shares, YieldMax, Roundhill, Tradr, Defiance, T-Rex); otherwise `unknown`.

#### Scenario: Leveraged ETF without the word ETF
- **WHEN** Finnhub has no profile for `TQQQ` named "ProShares UltraPro QQQ"
- **THEN** its type becomes `etf`

#### Scenario: No profile and no ETF hint
- **WHEN** Finnhub has no profile and the name has no ETF word or issuer
- **THEN** its type stays `unknown`

### Requirement: Latest price
`price` SHALL be `{ last, time, previousClose, extended }`. From 09:30 to 16:00 New York time `last` and `time` SHALL come from the newest SIP 1-minute bar at least 15 minutes old. Until the next 09:30 they SHALL be the newest session's official close at 16:00, with the newest pre-market or after-hours trade in `extended` (`{ session, last, time, change, changePercent }`, else null). Overnight trades SHALL NOT be shown. `previousClose` is the close before the header's day.

#### Scenario: Regular session
- **WHEN** the newest bar is at 15:59 New York time
- **THEN** `last` is that bar's close, `previousClose` the previous trading day's close and `extended` null

#### Scenario: After-hours bar
- **WHEN** the newest bar is at 18:30 New York time on a trading day
- **THEN** `last` is that day's official close, `previousClose` the previous trading day's close, and `extended` is `AFTER_HOURS` with the 18:30 close

#### Scenario: Overnight
- **WHEN** it is 22:13 New York time and trades happened after 20:00
- **THEN** `extended` holds the last bar before 20:00 and the header still shows that day's close

#### Scenario: Pre-market bar
- **WHEN** the newest bar is at 08:00 New York time
- **THEN** `last` is the previous trading day's close with its own 1D change, and `extended` is `PRE_MARKET` with the 08:00 close

#### Scenario: Reused for a minute
- **WHEN** the same symbol is opened twice within 60 seconds
- **THEN** the second call asks Alpaca for no new price

### Requirement: Change per range
`changes` SHALL list `1D`, `1M`, `6M`, `1Y`, `YTD` in that order, each `{ range, amount, percent }` with `percent` rounded to 2 decimals. The reference is `previousClose` for 1D; the newest daily close on or before the same date 1 month, 6 months or 1 year earlier; and the last close of the previous year for YTD. A range without a reference bar SHALL have `amount` and `percent` `null`.

#### Scenario: Recent listing
- **WHEN** a symbol has only 3 months of daily bars
- **THEN** `6M` and `1Y` have `null` amount and percent, and `1D` and `1M` have numbers

### Requirement: Daily bars on first view
The first details call for a symbol SHALL store 5 years of SIP daily bars in `daily_bars`; later calls, at most once a minute per symbol, SHALL fetch again from the newest stored date, so missing days are added and a bar still forming today gets its final values. Stored bars SHALL never be duplicated.

#### Scenario: First view
- **WHEN** `daily_bars` has no rows for NVDA and the client opens NVDA
- **THEN** about 1,250 daily bars for NVDA are stored and `1Y` has a number

#### Scenario: Today's bar is updated
- **WHEN** today's bar was stored during the session and the client opens the symbol after the close
- **THEN** that day still has one row, now with the final close and volume

### Requirement: Market status
`market` SHALL be `{ isOpen, nextOpen, nextClose }` from the Alpaca clock, reused for up to 60 seconds.

#### Scenario: Weekend
- **WHEN** the client calls on a Saturday
- **THEN** `market.isOpen` is false and `nextOpen` is the coming Monday's open (or the next trading day's)

### Requirement: Price source and delay
`source` SHALL be `{ provider: "alpaca", asOfTime, delayed }` with `asOfTime` the time of the newest trade shown: `price.extended.time` when present, else `price.time`. `delayed` SHALL be true while trading is active, meaning the newest SIP minute bar between 04:00 and 20:00 New York time is at most 20 minutes old (pre-market, regular or after-hours), and true whenever stored data is served because a provider failed. It SHALL be false otherwise, when the shown price still matches the market.

#### Scenario: Market open
- **WHEN** the regular session is trading and the newest minute bar is 15 minutes old
- **THEN** `source.delayed` is true

#### Scenario: After-hours trading
- **WHEN** the regular session is closed and the newest minute bar, from after-hours trading, is 16 minutes old
- **THEN** `source.delayed` is true and `source.asOfTime` is that bar's time

#### Scenario: No trading
- **WHEN** the newest minute bar is from Friday 20:00 New York time and it is Saturday
- **THEN** `source.delayed` is false

### Requirement: Serve stored data when a provider is down
A provider failure SHALL NOT fail the call when the symbol exists. If Alpaca fails, `price` SHALL use the newest stored daily close (or be `null` if there is none) and `market` SHALL be `null`, with `delayed` true. If Finnhub fails, the stored profile of any age SHALL be used, or `null` if none.

#### Scenario: Alpaca down after a first view
- **WHEN** NVDA has stored daily bars and Alpaca answers 500
- **THEN** the response is 200 with `price.last` the newest stored close and `source.delayed` true

#### Scenario: Both providers down on a never-viewed symbol
- **WHEN** Alpaca and Finnhub both fail for a symbol never viewed
- **THEN** the response is 200 with `profile`, `price` and `market` `null` and every change `null`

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
`1H` SHALL return 1-minute SIP bars (`intervalMinutes: 1`) from the 60 minutes ending at the newest bar that is at least 15 minutes old, in any session including overnight. `1D` SHALL return 5-minute SIP bars (`intervalMinutes: 5`) from 04:00 to 20:00 New York time (pre-market, regular session and after-hours) of the newest day whose regular session has started, the day the header price shows; a listing that has never opened gets its newest day. Intraday bars SHALL NOT be stored in the database.

#### Scenario: One hour during after-hours
- **WHEN** the newest SIP bar is at 17:44 New York time
- **THEN** `1H` returns the 1-minute bars from 16:45 to 17:44

#### Scenario: One day during overnight trading
- **WHEN** a client asks for `1D` at 23:00 New York time
- **THEN** the bars cover 04:00 to 20:00 of that same day and exclude the overnight bars

#### Scenario: One day on a weekend
- **WHEN** a client asks for `1D` on Saturday
- **THEN** the bars cover 04:00 to 20:00 of Friday

#### Scenario: One day in pre-market
- **WHEN** a client asks for `1D` at 08:00 New York time on Wednesday
- **THEN** the bars cover 04:00 to 20:00 of Tuesday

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
The worker SHALL provide `update-daily-bars`, which fetches the last 5 years of daily bars, ending 15 minutes ago, for every symbol that already has stored daily bars, requesting at most 100 symbols per Alpaca call. It SHALL add missing days, rewrite only days whose values changed, and log how many rows changed. Running it twice SHALL NOT create duplicate bars.

#### Scenario: Run after the close
- **WHEN** the job runs after a trading day
- **THEN** every symbol with stored bars gains that day's bar, and the newest previously stored day is rewritten with final values

#### Scenario: Split since the last run
- **WHEN** a stored stock split since the last run
- **THEN** all its bars of the last 5 years are on the new price scale after the run

#### Scenario: Shorter history stored
- **WHEN** a stock has only 2 years of stored bars
- **THEN** it has 5 years, or every bar since its listing, after the run

#### Scenario: Nothing new
- **WHEN** the job runs again and Alpaca returns the same bars
- **THEN** no row is written and the log reports 0 changed rows

### Requirement: Split-adjusted prices
Every price and volume from Alpaca that the API shows or stores SHALL be adjusted for stock splits and reverse splits, so a split alone never appears as a price move. Dividends SHALL NOT be adjusted for. After a split, stored history from before it SHALL be corrected by the next `update-daily-bars` run.

#### Scenario: Stock that split
- **WHEN** a stock split 10 for 1 inside the last year, `update-daily-bars` has run since, and the client asks for `1Y` candles
- **THEN** the bars before the split are on the new price scale, and `changes` for `1Y` measures from an adjusted close

#### Scenario: Stock that never split
- **WHEN** a stock had no split in the stored period
- **THEN** its bars equal the traded prices

#### Scenario: Many reverse splits
- **WHEN** a stock's adjusted historical price is as high as 5 × 10¹⁷
- **THEN** the bars are stored and the job continues with the other stocks

### Requirement: Signal in the details
`GET /api/v1/stocks/{symbol}` SHALL include `signal: { asOfDate, daily, monthly, risk }` as defined by the `signals` capability, computed from the stored daily bars after they are refreshed for the request. `signal` SHALL be null when the stock has fewer than 60 finished days. It carries no `source` of its own.

#### Scenario: Stock with five years of bars
- **WHEN** a client calls `GET /api/v1/stocks/META`
- **THEN** the answer holds `signal` with `asOfDate`, a daily and a monthly rating with reasons, and `risk`

#### Scenario: New listing
- **WHEN** a client calls details for a stock with 30 stored days
- **THEN** the answer is 200 with `signal: null` and every other field as before
