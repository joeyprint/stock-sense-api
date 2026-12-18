## MODIFIED Requirements

### Requirement: Quote per item
Each active item SHALL carry `quote: { last, time, previousClose, changePercent, sparkline, sparklineDay }`. `last`, `time`, `previousClose` and `changePercent` SHALL equal the details route's latest price and 1D change; `sparkline` is the stored daily closes from the 1M reference day onward, oldest first; `sparklineDay` is as the "Day line per item" requirement says. `quote` SHALL be `null` for an inactive stock and for a stock with no minute bar and no stored daily bars.

#### Scenario: Same numbers as details
- **WHEN** NVDA's newest minute bar closes at 124.45 and the details page shows a 1D change of -0.89%
- **THEN** NVDA's watchlist `quote` has `last: 124.45` and `changePercent: -0.89`

#### Scenario: Alpaca fails
- **WHEN** Alpaca errors while a page is loading
- **THEN** the API still responds 200; each quote uses the last cached minute bar or, without one, the newest stored daily close; `source.delayed` is true

#### Scenario: No data yet
- **WHEN** a stock was added while Alpaca was down and has no stored bars and no minute bar
- **THEN** its `quote` is `null`

## ADDED Requirements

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
