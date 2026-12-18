# watchlist Specification

## Purpose

Keeps the single user's list of stocks to follow, in the order they choose, and makes sure each listed stock has daily bars for its sparkline.

## Requirements

### Requirement: List the watchlist
The API SHALL expose `GET /api/v1/watchlist` (behind the API key) and answer `{ data: { items, page, pageSize, total, totalPages, source } }`, ordered by `position` and paged as the "Paginate the watchlist" requirement says. Each item is `{ symbol, name, exchange, type, active, position, addedAt, quote }`, with `addedAt` in UTC RFC 3339 and `quote` as the "Quote per item" requirement says.

#### Scenario: Two stocks
- **WHEN** the watchlist holds NVDA (position 0) and SPY (position 1) and the client sends no parameters
- **THEN** the API responds 200 with `items` NVDA then SPY, `page: 1`, `pageSize: 10`, `total: 2`, `totalPages: 1`

#### Scenario: Empty watchlist
- **WHEN** nothing has been added
- **THEN** the API responds 200 with `items: []`, `total: 0`, `totalPages: 0`

#### Scenario: A delisted stock
- **WHEN** a stock in the watchlist was later marked inactive by `sync-symbols`
- **THEN** it stays in `items` with `active: false` and `quote: null`

### Requirement: Add a stock
`POST /api/v1/watchlist` SHALL take `{ "symbol": "<ticker>" }`, upper-cased before use, add the stock at the end of the list and answer 201 with the item, including its `quote`. Adding a stock that is already listed SHALL answer 200 with the existing item and change nothing. The symbol SHALL be an active symbol, else 404 `RESOURCE_NOT_FOUND`. The watchlist SHALL hold at most 50 stocks; adding a 51st answers 409 `WATCHLIST_FULL`.

#### Scenario: New stock
- **WHEN** a client posts `{"symbol":"nvda"}` and the list holds 2 stocks
- **THEN** the API responds 201 with NVDA at `position: 2` with its `quote`, and `inWatchlist` is true for NVDA in search and details

#### Scenario: Added twice
- **WHEN** a client posts a symbol that is already listed
- **THEN** the API responds 200 with the existing item, and its position and `addedAt` do not change

#### Scenario: Unknown or inactive symbol
- **WHEN** a client posts a symbol that does not exist or is inactive
- **THEN** the API responds 404 `RESOURCE_NOT_FOUND`

#### Scenario: Full list
- **WHEN** the list holds 50 stocks and a client posts a new one
- **THEN** the API responds 409 `WATCHLIST_FULL` and nothing is added

#### Scenario: Bad body
- **WHEN** the body is not JSON, `symbol` is missing, or `symbol` has characters outside `A-Z` and `.` or is longer than 10
- **THEN** the API responds 400 `INVALID_PARAMETER` with detail `body` `INVALID_FORMAT`, `symbol` `REQUIRED`, or `symbol` `INVALID_FORMAT`

### Requirement: Backfill on add
When a stock is added (201) and has no stored daily bars, the API SHALL backfill 5 years of SIP daily bars before answering. A backfill failure SHALL NOT fail the add: the API answers 201 and logs a warning with the request ID.

#### Scenario: Stock never viewed
- **WHEN** a client adds a stock whose details page was never opened
- **THEN** `daily_bars` holds its last 5 years of bars when the 201 arrives

#### Scenario: Alpaca down
- **WHEN** Alpaca fails during the backfill
- **THEN** the API responds 201, logs a warning, and the next `update-daily-bars` run backfills the stock

### Requirement: Remove a stock
`DELETE /api/v1/watchlist/{symbol}` SHALL remove the stock and answer 204, also when it was not listed. The remaining stocks keep their order. Stored daily bars are kept.

#### Scenario: Remove
- **WHEN** a client deletes NVDA from NVDA, SPY
- **THEN** the API responds 204 and the list is SPY

#### Scenario: Not listed
- **WHEN** a client deletes a symbol that is not listed
- **THEN** the API responds 204

### Requirement: Reorder
`PATCH /api/v1/watchlist/order` SHALL take `{ "symbols": [...] }` holding every listed symbol exactly once, set each `position` to its index, and answer 200 with `{ items, source }` in the new order: every item, unpaginated, each with its `quote`. A list that is missing a symbol, has an extra one, or repeats one SHALL answer 400 `INVALID_PARAMETER` with detail `{ field: "symbols", reason: "MISMATCH" }` and a message naming the missing, extra and repeated symbols; nothing changes.

#### Scenario: New order
- **WHEN** the list is NVDA, SPY, AAPL and a client sends `["AAPL","NVDA","SPY"]`
- **THEN** the API responds 200 with AAPL, NVDA, SPY at positions 0, 1, 2, each with its `quote`

#### Scenario: Missing a symbol
- **WHEN** the list is NVDA, SPY and a client sends `["SPY"]`
- **THEN** the API responds 400 with reason `MISMATCH`, the message names NVDA as missing, and the order is unchanged

### Requirement: Order survives restarts
The watchlist and its order SHALL live in Postgres, so they are the same after the API restarts.

#### Scenario: Restart
- **WHEN** the user adds, removes and reorders stocks, then the API restarts
- **THEN** `GET /api/v1/watchlist` answers the same list in the same order

### Requirement: Job backfills watchlist stocks
`update-daily-bars` SHALL also request 5 years of daily bars for watchlist stocks that have no stored bars. Stocks that still get no bars SHALL be counted in the job result and named in a warning log, and are tried again on the next run.

#### Scenario: Earlier backfill failed
- **WHEN** a watchlist stock has no stored bars and Alpaca is up
- **THEN** the job stores its last 5 years of bars

#### Scenario: Still no bars
- **WHEN** Alpaca returns no bars for a watchlist stock
- **THEN** the job result counts it and the log names it, and the next run asks again

### Requirement: Quote per item
Each active item SHALL carry `quote: { last, time, previousClose, changePercent, extended, sparkline }`. `last`, `time`, `previousClose`, `changePercent` and `extended` SHALL equal the details route's price and 1D change; `sparkline` is the stored daily closes from the 1M reference day onward, oldest first. `quote` SHALL be `null` for an inactive stock and for a stock with no minute bar and no stored daily bars.

#### Scenario: Same numbers as details
- **WHEN** NVDA's newest minute bar closes at 124.45 and the details page shows a 1D change of -0.89%
- **THEN** NVDA's watchlist `quote` has `last: 124.45` and `changePercent: -0.89`

#### Scenario: Alpaca fails
- **WHEN** Alpaca errors while a page is loading
- **THEN** the API still responds 200; each quote uses the last cached minute bar or, without one, the newest stored daily close; `source.delayed` is true

#### Scenario: No data yet
- **WHEN** a stock was added while Alpaca was down and has no stored bars and no minute bar
- **THEN** its `quote` is `null`

#### Scenario: After the close
- **WHEN** a page loads at 18:00 New York time and NVDA traded after-hours
- **THEN** NVDA's `quote.last` is the official close and `quote.extended` is `AFTER_HOURS`, as on the details page

### Requirement: Paginate the watchlist
`GET /api/v1/watchlist` SHALL take optional query `page` (integer from 1, default 1) and `pageSize` (integer 1–50, default 10) and fetch quotes only for the items on that page. A bad value SHALL answer 400 `INVALID_PARAMETER` with the same details as search (`NOT_A_NUMBER`, `OUT_OF_RANGE`).

#### Scenario: Second page
- **WHEN** the watchlist holds 23 stocks and the client asks `page=3&pageSize=10`
- **THEN** the API responds 200 with the stocks at list places 21–23, `total: 23`, `totalPages: 3`, and quotes are fetched for those 3 stocks only

#### Scenario: Page past the end
- **WHEN** the client asks for a page after the last one
- **THEN** the API responds 200 with `items: []` and the real `total` and `totalPages`

#### Scenario: Bad paging
- **WHEN** the client sends `pageSize=51` or `page=abc`
- **THEN** the API responds 400 `INVALID_PARAMETER` with detail `pageSize` `OUT_OF_RANGE` or `page` `NOT_A_NUMBER`

### Requirement: Quote freshness and source
Before computing quotes, the stored daily bars of those stocks SHALL be topped up with one multi-symbol Alpaca request, at most once a minute. List responses SHALL carry one `source: { provider: "alpaca", asOfTime, delayed }` in `data`: `asOfTime` is the newest trade time shown in any quote (its `extended.time` when present, else its `time`); `delayed` is true when any quote's minute bar is at most 20 minutes old or an Alpaca call failed.

#### Scenario: Market open
- **WHEN** a page loads while NVDA traded 15 minutes ago
- **THEN** `source.delayed` is true and `source.asOfTime` is NVDA's quote `time`

#### Scenario: Reloaded within a minute
- **WHEN** the same page loads twice within 60 seconds
- **THEN** the second load makes no Alpaca call

### Requirement: Signal per item
Each watchlist item SHALL include `signal: { asOfDate, score, label }`, equal to `signal.asOfDate` and `signal.daily` of `GET /api/v1/stocks/{symbol}` for the same stock at the same time. It SHALL be null for inactive stocks and stocks with fewer than 60 finished days. The answers of `GET`, `POST` and `PATCH` on the watchlist SHALL all carry it, and one page SHALL read its bars in one query.

#### Scenario: Same signal on both screens
- **WHEN** a client loads the watchlist and then the details of a stock in it
- **THEN** the item's `score` and `label` equal the details' `signal.daily` score and label

#### Scenario: Inactive stock
- **WHEN** a listed stock is inactive
- **THEN** its item has `signal: null`

### Requirement: Day line per item
`sparklineDay` SHALL be the closes of the finished regular-session 5-minute bars of one trading day, oldest first, point i at 09:30 + 5·i minutes New York. A slot without trades SHALL repeat the point before, the first one the previous close. The day SHALL be the latest bar's day once its first 5-minute bar is finished, else the last trading day.

#### Scenario: Day line while open
- **WHEN** the newest delayed data reaches 10:02 New York and NVDA traded in every 5-minute slot except 09:35
- **THEN** `sparklineDay` has 6 points and the second equals the first

#### Scenario: Day line before the open
- **WHEN** the newest minute bar is pre-market at 08:00 New York
- **THEN** `sparklineDay` is the previous trading day, 78 points (42 after a half day)

#### Scenario: No regular-session trade
- **WHEN** a listed stock had no regular-session trade on the line's day
- **THEN** its `sparklineDay` is `[]`
