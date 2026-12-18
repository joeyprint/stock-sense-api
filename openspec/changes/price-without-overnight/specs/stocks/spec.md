## MODIFIED Requirements

### Requirement: Latest price
`price` SHALL be `{ last, time, previousClose }`: `last` and `time` from the newest SIP 1-minute bar at least 15 minutes old between 04:00 and 20:00 New York time (pre-market, regular session or after-hours; overnight trades are not shown), and `previousClose` the regular close of the trading day before that bar's day, which the 1D change compares to. The price SHALL be reused for up to 60 seconds.

#### Scenario: After-hours bar
- **WHEN** the newest bar is at 18:30 New York time on a trading day
- **THEN** `last` is that bar's close and `previousClose` is the previous trading day's close

#### Scenario: Overnight
- **WHEN** it is 22:13 New York time and trades happened after 20:00
- **THEN** `last` is the close of the last bar before 20:00 and `previousClose` is the previous trading day's close

#### Scenario: Pre-market bar
- **WHEN** the newest bar is at 08:00 New York time
- **THEN** `previousClose` is the previous trading day's close

### Requirement: Price source and delay
`source` SHALL be `{ provider: "alpaca", asOfTime, delayed }` with `asOfTime` the price bar time. `delayed` SHALL be true while trading is active, meaning the newest SIP minute bar between 04:00 and 20:00 New York time is at most 20 minutes old (pre-market, regular or after-hours), and true whenever stored data is served because a provider failed. It SHALL be false otherwise, when the shown price still matches the market.

#### Scenario: Market open
- **WHEN** the regular session is trading and the newest minute bar is 15 minutes old
- **THEN** `source.delayed` is true

#### Scenario: After-hours trading
- **WHEN** the regular session is closed and the newest minute bar, from after-hours trading, is 16 minutes old
- **THEN** `source.delayed` is true

#### Scenario: No trading
- **WHEN** the newest minute bar is from Friday 20:00 New York time and it is Saturday
- **THEN** `source.delayed` is false
