# search Specification

## Purpose

Lets the user find an active US stock or ETF by ticker or company name, with the stocks they most likely mean ranked first.

## Requirements

### Requirement: Search route
The API SHALL expose `GET /api/v1/stocks/search` (behind the API key) and answer `{ data: { items, page, pageSize, total, totalPages } }`. Each item is `{ symbol, name, exchange, type, inWatchlist }`. Data comes from our database only, so there is no `source`.

#### Scenario: Matches found
- **WHEN** a client calls `GET /api/v1/stocks/search?query=nv`
- **THEN** the API responds 200 with up to 10 items, `page: 1`, `pageSize: 10`, `total` as the number of all matches and `totalPages` as `ceil(total / pageSize)`

#### Scenario: Nothing matches
- **WHEN** no active symbol matches the query
- **THEN** the API responds 200 with `items: []`, `total: 0` and `totalPages: 0`

### Requirement: Search parameters
`query` SHALL be required and 1 to 50 characters after trimming spaces, matched without regard to case. `page` SHALL be a whole number of at least 1 (default 1). `pageSize` SHALL be a whole number from 1 to 50 (default 10). Any bad parameter answers 400 `INVALID_PARAMETER` listing every bad field.

#### Scenario: Missing query and bad page size
- **WHEN** a client calls `GET /api/v1/stocks/search?pageSize=abc`
- **THEN** the API responds 400 `INVALID_PARAMETER` with `details` `[{"field":"query","reason":"REQUIRED"},{"field":"pageSize","reason":"NOT_A_NUMBER"}]`

#### Scenario: Out of range
- **WHEN** `query` is 51 characters, or `page` is 0, or `pageSize` is 51
- **THEN** the matching detail has reason `TOO_LONG` or `OUT_OF_RANGE`

#### Scenario: Page past the end
- **WHEN** `page` is beyond `totalPages`
- **THEN** the API responds 200 with `items: []` and the real `total` and `totalPages`

#### Scenario: Wildcards are literal
- **WHEN** `query` contains `%` or `_`
- **THEN** they match those characters only, not any text

### Requirement: Search ranking
Only active symbols SHALL be returned, ordered by match type: exact ticker, then ticker prefix, then company name prefix, then similar company name. Similar names are matched only for queries of 3 or more characters, so typos still find the company. Within a match type, higher 20-day average dollar volume comes first, symbols without one come last, and ties go by ticker A–Z.

#### Scenario: Popular ticker first
- **WHEN** the user searches `nv`
- **THEN** NVDA is the first item, in under 100 ms measured at the API

#### Scenario: Exact ticker beats prefix
- **WHEN** the user searches `app`
- **THEN** APP (exact ticker) is first, before AAPL and other matches

#### Scenario: Typo in a company name
- **WHEN** the user searches `nvidea`
- **THEN** NVDA is in the results

#### Scenario: Inactive symbols hidden
- **WHEN** a symbol has been marked inactive by the symbol sync
- **THEN** it never appears in search results

### Requirement: Watchlist flag
Each item SHALL carry `inWatchlist: true` when its symbol is in the watchlist, otherwise `false`, so the client can draw the star without a second call.

#### Scenario: Symbol in watchlist
- **WHEN** NVDA is in the watchlist and the user searches `nvda`
- **THEN** the NVDA item has `inWatchlist: true` and every other item `false`
