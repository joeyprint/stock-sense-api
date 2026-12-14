# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Daily bars on first view
The first details call for a symbol SHALL store 5 years of SIP daily bars in `daily_bars`; later calls, at most once a minute per symbol, SHALL fetch again from the newest stored date, so missing days are added and a bar still forming today gets its final values. Stored bars SHALL never be duplicated.

#### Scenario: First view
- **WHEN** `daily_bars` has no rows for NVDA and the client opens NVDA
- **THEN** about 1,250 daily bars for NVDA are stored and `1Y` has a number

#### Scenario: Today's bar is updated
- **WHEN** today's bar was stored during the session and the client opens the symbol after the close
- **THEN** that day still has one row, now with the final close and volume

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
