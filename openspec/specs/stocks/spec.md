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
`price` SHALL be `{ last, time, previousClose }`: `last` and `time` from the newest SIP 1-minute bar at least 15 minutes old in any session, and `previousClose` the regular close it is compared to for 1D. A bar at or after 16:00 New York time compares to that day's close; an earlier bar compares to the previous trading day's close. The price SHALL be reused for up to 60 seconds.

#### Scenario: After-hours bar
- **WHEN** the newest bar is at 18:30 New York time on a trading day
- **THEN** `last` is that bar's close and `previousClose` is that day's regular close

#### Scenario: Pre-market bar
- **WHEN** the newest bar is at 08:00 New York time
- **THEN** `previousClose` is the previous trading day's close

### Requirement: Change per range
`changes` SHALL list `1D`, `1M`, `6M`, `1Y`, `YTD` in that order, each `{ range, amount, percent }` with `percent` rounded to 2 decimals. The reference is `previousClose` for 1D; the newest daily close on or before the same date 1 month, 6 months or 1 year earlier; and the last close of the previous year for YTD. A range without a reference bar SHALL have `amount` and `percent` `null`.

#### Scenario: Recent listing
- **WHEN** a symbol has only 3 months of daily bars
- **THEN** `6M` and `1Y` have `null` amount and percent, and `1D` and `1M` have numbers

### Requirement: Daily bars on first view
The first details call for a symbol SHALL store 2 years of SIP daily bars in `daily_bars`; later calls, at most once a minute per symbol, SHALL fetch again from the newest stored date, so missing days are added and a bar still forming today gets its final values. Stored bars SHALL never be duplicated.

#### Scenario: First view
- **WHEN** `daily_bars` has no rows for NVDA and the client opens NVDA
- **THEN** about 500 daily bars for NVDA are stored and `1Y` has a number

#### Scenario: Today's bar is updated
- **WHEN** today's bar was stored during the session and the client opens the symbol after the close
- **THEN** that day still has one row, now with the final close and volume

### Requirement: Market status
`market` SHALL be `{ isOpen, nextOpen, nextClose }` from the Alpaca clock, reused for up to 60 seconds.

#### Scenario: Weekend
- **WHEN** the client calls on a Saturday
- **THEN** `market.isOpen` is false and `nextOpen` is the coming Monday's open (or the next trading day's)

### Requirement: Price source and delay
`source` SHALL be `{ provider: "alpaca", asOfTime, delayed }` with `asOfTime` the price bar time. `delayed` SHALL be true while the market is open, and true whenever stored data is served because a provider failed.

#### Scenario: Market open
- **WHEN** the market is open
- **THEN** `source.delayed` is true

### Requirement: Serve stored data when a provider is down
A provider failure SHALL NOT fail the call when the symbol exists. If Alpaca fails, `price` SHALL use the newest stored daily close (or be `null` if there is none) and `market` SHALL be `null`, with `delayed` true. If Finnhub fails, the stored profile of any age SHALL be used, or `null` if none.

#### Scenario: Alpaca down after a first view
- **WHEN** NVDA has stored daily bars and Alpaca answers 500
- **THEN** the response is 200 with `price.last` the newest stored close and `source.delayed` true

#### Scenario: Both providers down on a never-viewed symbol
- **WHEN** Alpaca and Finnhub both fail for a symbol never viewed
- **THEN** the response is 200 with `profile`, `price` and `market` `null` and every change `null`
