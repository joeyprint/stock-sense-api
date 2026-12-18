## Why

After the close the app showed the wrong day's change: the latest price came from overnight trades (after 20:00 New York) and after-hours prices were compared to that same day's close, so NVDA on 17 Dec showed −2.85% while the day was +11.75%. Reported by the FE session for Joey on 18 Dec 2026. Joey then chose the Dime app's layout (design A): the header shows the official close and the day's change; pre-market and after-hours trades go on a separate line.

## What Changes

- Header price: 09:30–16:00 New York the live SIP bar as before; from the close until the next 09:30 (after-hours, nights, weekends, holidays, pre-market) the official close of the newest session, with the close before it as `previousClose`, so 1D is that session's change, like the Dime app.
- New `extended: { session: PRE_MARKET | AFTER_HOURS, last, time, change, changePercent } | null` in `price` (details) and `quote` (watchlist GET, POST, PATCH): the newest trade between 04:00 and 20:00 outside the regular session, against the official close.
- Overnight trades (20:00–04:00) are never shown: the latest bar is asked only up to 19:59.
- `source.asOfTime` is the newest trade shown (the extended one when present).
- `1D` candles: the newest day whose regular session has started, so in pre-market the chart still shows the day before, like the header. Pre-market and after-hours bars stay in the data; the FE shows the regular-session part.
- Daily ranges (1M–YTD) and their candles measure from the header's day.

## Capabilities

### New Capabilities

### Modified Capabilities
- `stocks`: latest price, its source time, the `1D` day.
- `watchlist`: quote carries `extended`; source time.

## Impact

- `internal/stocks/details.go` (`latestPrice`, `Extended`), `changes.go` (`beforeOvernight`, `regularOpening`), `quotes.go`, `candles.go` (`latestSessionDay`, daily session date), `openapi.yaml`, Bruno docs.
- Not changed: `1H` candles still show the last 60 minutes of any session, overnight included (open question for Joey); `sparklineDay` already followed the same day.
