# Spec Delta

## ADDED Requirements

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
