# symbols Specification

## Purpose

Keeps our own list of US stocks and ETFs, synced from Alpaca, so search, stock details and the watchlist read from our database instead of the provider.

## Requirements

### Requirement: Sync active US equities from Alpaca
The `sync-symbols` job SHALL fetch every active US equity from Alpaca and upsert each one into the symbol list with its symbol, name, exchange, tradable and fractionable values, marking it active and recording when it was last synced. Running the job again with the same Alpaca data SHALL leave the same rows, with no duplicates.

#### Scenario: First run fills the list
- **WHEN** the symbol list is empty and Alpaca returns AAPL (NASDAQ, tradable, fractionable) and SPY (ARCA, tradable)
- **THEN** the list holds AAPL and SPY, both active, with those values

#### Scenario: Rerun is idempotent
- **WHEN** the job runs twice in a row against the same Alpaca data
- **THEN** the number of symbols and their values are the same after both runs

#### Scenario: Changed details are updated
- **WHEN** a stored symbol comes back from Alpaca with a new name, exchange or tradable value
- **THEN** the stored symbol shows the new values

### Requirement: Exclude OTC symbols
The job SHALL skip assets whose exchange is OTC, because the SIP market data the app uses has no prices for them.

#### Scenario: OTC asset is skipped
- **WHEN** Alpaca returns an asset on exchange `OTC`
- **THEN** it is not added to the symbol list

### Requirement: Never delete symbols
A stored symbol that no longer appears in Alpaca's active list (or is now OTC) SHALL be marked inactive, not deleted, so watchlist items and stored bars that refer to it keep working. A symbol that comes back SHALL become active again.

#### Scenario: Missing symbol becomes inactive
- **WHEN** a stored active symbol is absent from the latest Alpaca response
- **THEN** it stays in the list with active set to false

#### Scenario: Returning symbol is reactivated
- **WHEN** an inactive stored symbol appears in the latest Alpaca response
- **THEN** it is marked active again

### Requirement: Keep the stock or ETF type
The job SHALL NOT change a symbol's type. New symbols start as `unknown`; stock details (B3) sets stock or etf later.

#### Scenario: Type survives a sync
- **WHEN** a stored symbol has type `etf` and the job runs
- **THEN** its type is still `etf`

### Requirement: Refuse a suspicious response
The job SHALL write nothing and exit with an error if Alpaca fails, or if the usable (non-OTC) list is empty or has fewer than half as many symbols as are currently active, so a provider glitch cannot deactivate the market.

#### Scenario: Provider error
- **WHEN** Alpaca responds with a non-200 status or invalid JSON
- **THEN** the symbol list is unchanged and the job exits non-zero with the reason

#### Scenario: Truncated list
- **WHEN** 13,000 symbols are active and Alpaca returns 2,000 usable assets
- **THEN** the symbol list is unchanged and the job exits non-zero

### Requirement: Run on demand
The job SHALL run with `go run ./cmd/worker sync-symbols`, log how many symbols were upserted, skipped as OTC and deactivated, and exit 0 on success.

#### Scenario: Successful run
- **WHEN** the job finishes against real Alpaca data
- **THEN** it logs the counts and about 13,000 symbols are active

### Requirement: Daily dollar volume
Each active symbol SHALL carry its average dollar volume (close × volume) over its last 20 trading days, from Alpaca SIP daily bars, refreshed once a day after the symbol sync by running `go run ./cmd/worker update-dollar-volume`. It is used for search ranking only and is not returned by the API.

#### Scenario: Value filled
- **WHEN** the job runs and Alpaca returns daily bars for a symbol
- **THEN** that symbol's average dollar volume is the mean of close × volume over its latest 20 bars (fewer if it has traded for less time)

#### Scenario: No bars for a symbol
- **WHEN** Alpaca returns no bars for a symbol in the window (new listing, halted)
- **THEN** its previous value is kept, or it stays empty and ranks last

#### Scenario: Provider error
- **WHEN** an Alpaca request fails during the run
- **THEN** the job stops with an error and no symbol's value changes in that run
