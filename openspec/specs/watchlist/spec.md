# watchlist Specification

## Purpose

Keeps the single user's list of stocks to follow, in the order they choose, and makes sure each listed stock has daily bars for its sparkline.

## Requirements

### Requirement: List the watchlist
The API SHALL expose `GET /api/v1/watchlist` (behind the API key) and answer `{ data: { items } }`, ordered by `position`. Each item is `{ symbol, name, exchange, type, active, position, addedAt }`, with `addedAt` in UTC RFC 3339. Data comes from our database only, so there is no `source`.

#### Scenario: Two stocks
- **WHEN** the watchlist holds NVDA (position 0) and SPY (position 1)
- **THEN** the API responds 200 with `items` NVDA then SPY

#### Scenario: Empty watchlist
- **WHEN** nothing has been added
- **THEN** the API responds 200 with `items: []`

#### Scenario: A delisted stock
- **WHEN** a stock in the watchlist was later marked inactive by `sync-symbols`
- **THEN** it stays in `items` with `active: false`

### Requirement: Add a stock
`POST /api/v1/watchlist` SHALL take `{ "symbol": "<ticker>" }`, upper-cased before use, add the stock at the end of the list and answer 201 with the item. Adding a stock that is already listed SHALL answer 200 with the existing item and change nothing. The symbol SHALL be an active symbol, else 404 `RESOURCE_NOT_FOUND`. The watchlist SHALL hold at most 50 stocks; adding a 51st answers 409 `WATCHLIST_FULL`.

#### Scenario: New stock
- **WHEN** a client posts `{"symbol":"nvda"}` and the list holds 2 stocks
- **THEN** the API responds 201 with NVDA at `position: 2`, and `inWatchlist` is true for NVDA in search and details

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
When a stock is added (201) and has no stored daily bars, the API SHALL backfill 2 years of SIP daily bars before answering. A backfill failure SHALL NOT fail the add: the API answers 201 and logs a warning with the request ID.

#### Scenario: Stock never viewed
- **WHEN** a client adds a stock whose details page was never opened
- **THEN** `daily_bars` holds its last 2 years of bars when the 201 arrives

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
`PATCH /api/v1/watchlist/order` SHALL take `{ "symbols": [...] }` holding every listed symbol exactly once, set each `position` to its index, and answer 200 with `{ items }` in the new order. A list that is missing a symbol, has an extra one, or repeats one SHALL answer 400 `INVALID_PARAMETER` with detail `{ field: "symbols", reason: "MISMATCH" }` and a message naming the missing, extra and repeated symbols; nothing changes.

#### Scenario: New order
- **WHEN** the list is NVDA, SPY, AAPL and a client sends `["AAPL","NVDA","SPY"]`
- **THEN** the API responds 200 with AAPL, NVDA, SPY at positions 0, 1, 2

#### Scenario: Missing a symbol
- **WHEN** the list is NVDA, SPY and a client sends `["SPY"]`
- **THEN** the API responds 400 with reason `MISMATCH`, the message names NVDA as missing, and the order is unchanged

### Requirement: Order survives restarts
The watchlist and its order SHALL live in Postgres, so they are the same after the API restarts.

#### Scenario: Restart
- **WHEN** the user adds, removes and reorders stocks, then the API restarts
- **THEN** `GET /api/v1/watchlist` answers the same list in the same order

### Requirement: Job backfills watchlist stocks
`update-daily-bars` SHALL also request 2 years of daily bars for watchlist stocks that have no stored bars. Stocks that still get no bars SHALL be counted in the job result and named in a warning log, and are tried again on the next run.

#### Scenario: Earlier backfill failed
- **WHEN** a watchlist stock has no stored bars and Alpaca is up
- **THEN** the job stores its last 2 years of bars

#### Scenario: Still no bars
- **WHEN** Alpaca returns no bars for a watchlist stock
- **THEN** the job result counts it and the log names it, and the next run asks again
