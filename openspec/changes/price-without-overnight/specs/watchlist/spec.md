## MODIFIED Requirements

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

### Requirement: Quote freshness and source
Before computing quotes, the stored daily bars of those stocks SHALL be topped up with one multi-symbol Alpaca request, at most once a minute. List responses SHALL carry one `source: { provider: "alpaca", asOfTime, delayed }` in `data`: `asOfTime` is the newest trade time shown in any quote (its `extended.time` when present, else its `time`); `delayed` is true when any quote's minute bar is at most 20 minutes old or an Alpaca call failed.

#### Scenario: Market open
- **WHEN** a page loads while NVDA traded 15 minutes ago
- **THEN** `source.delayed` is true and `source.asOfTime` is NVDA's quote `time`

#### Scenario: Reloaded within a minute
- **WHEN** the same page loads twice within 60 seconds
- **THEN** the second load makes no Alpaca call
