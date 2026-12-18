## MODIFIED Requirements

### Requirement: Latest price
`price` SHALL be `{ last, time, previousClose, extended }`. From 09:30 to 16:00 New York time `last` and `time` SHALL come from the newest SIP 1-minute bar at least 15 minutes old. Until the next 09:30 they SHALL be the newest session's official close at 16:00, with the newest pre-market or after-hours trade in `extended` (`{ session, last, time, change, changePercent }`, else null). Overnight trades SHALL NOT be shown. `previousClose` is the close before the header's day.

#### Scenario: Regular session
- **WHEN** the newest bar is at 15:59 New York time
- **THEN** `last` is that bar's close, `previousClose` the previous trading day's close and `extended` null

#### Scenario: After-hours bar
- **WHEN** the newest bar is at 18:30 New York time on a trading day
- **THEN** `last` is that day's official close, `previousClose` the previous trading day's close, and `extended` is `AFTER_HOURS` with the 18:30 close

#### Scenario: Overnight
- **WHEN** it is 22:13 New York time and trades happened after 20:00
- **THEN** `extended` holds the last bar before 20:00 and the header still shows that day's close

#### Scenario: Pre-market bar
- **WHEN** the newest bar is at 08:00 New York time
- **THEN** `last` is the previous trading day's close with its own 1D change, and `extended` is `PRE_MARKET` with the 08:00 close

#### Scenario: Reused for a minute
- **WHEN** the same symbol is opened twice within 60 seconds
- **THEN** the second call asks Alpaca for no new price

### Requirement: Price source and delay
`source` SHALL be `{ provider: "alpaca", asOfTime, delayed }` with `asOfTime` the time of the newest trade shown: `price.extended.time` when present, else `price.time`. `delayed` SHALL be true while trading is active, meaning the newest SIP minute bar between 04:00 and 20:00 New York time is at most 20 minutes old (pre-market, regular or after-hours), and true whenever stored data is served because a provider failed. It SHALL be false otherwise, when the shown price still matches the market.

#### Scenario: Market open
- **WHEN** the regular session is trading and the newest minute bar is 15 minutes old
- **THEN** `source.delayed` is true

#### Scenario: After-hours trading
- **WHEN** the regular session is closed and the newest minute bar, from after-hours trading, is 16 minutes old
- **THEN** `source.delayed` is true and `source.asOfTime` is that bar's time

#### Scenario: No trading
- **WHEN** the newest minute bar is from Friday 20:00 New York time and it is Saturday
- **THEN** `source.delayed` is false

### Requirement: Intraday ranges
`1H` SHALL return 1-minute SIP bars (`intervalMinutes: 1`) from the 60 minutes ending at the newest bar that is at least 15 minutes old, in any session including overnight. `1D` SHALL return 5-minute SIP bars (`intervalMinutes: 5`) from 04:00 to 20:00 New York time (pre-market, regular session and after-hours) of the newest day whose regular session has started, the day the header price shows; a listing that has never opened gets its newest day. Intraday bars SHALL NOT be stored in the database.

#### Scenario: One hour during after-hours
- **WHEN** the newest SIP bar is at 17:44 New York time
- **THEN** `1H` returns the 1-minute bars from 16:45 to 17:44

#### Scenario: One day during overnight trading
- **WHEN** a client asks for `1D` at 23:00 New York time
- **THEN** the bars cover 04:00 to 20:00 of that same day and exclude the overnight bars

#### Scenario: One day on a weekend
- **WHEN** a client asks for `1D` on Saturday
- **THEN** the bars cover 04:00 to 20:00 of Friday

#### Scenario: One day in pre-market
- **WHEN** a client asks for `1D` at 08:00 New York time on Wednesday
- **THEN** the bars cover 04:00 to 20:00 of Tuesday
