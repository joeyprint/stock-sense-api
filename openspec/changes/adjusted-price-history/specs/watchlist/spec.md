# Spec Delta

## MODIFIED Requirements

### Requirement: Backfill on add
When a stock is added (201) and has no stored daily bars, the API SHALL backfill 5 years of SIP daily bars before answering. A backfill failure SHALL NOT fail the add: the API answers 201 and logs a warning with the request ID.

#### Scenario: Stock never viewed
- **WHEN** a client adds a stock whose details page was never opened
- **THEN** `daily_bars` holds its last 5 years of bars when the 201 arrives

#### Scenario: Alpaca down
- **WHEN** Alpaca fails during the backfill
- **THEN** the API responds 201, logs a warning, and the next `update-daily-bars` run backfills the stock

### Requirement: Job backfills watchlist stocks
`update-daily-bars` SHALL also request 5 years of daily bars for watchlist stocks that have no stored bars. Stocks that still get no bars SHALL be counted in the job result and named in a warning log, and are tried again on the next run.

#### Scenario: Earlier backfill failed
- **WHEN** a watchlist stock has no stored bars and Alpaca is up
- **THEN** the job stores its last 5 years of bars

#### Scenario: Still no bars
- **WHEN** Alpaca returns no bars for a watchlist stock
- **THEN** the job result counts it and the log names it, and the next run asks again
