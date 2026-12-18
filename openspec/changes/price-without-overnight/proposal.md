## Why

After the close the app showed the wrong day's change: the latest price came from overnight trades (after 20:00 New York) and after-hours prices were compared to that same day's close, so NVDA on 17 Dec showed −2.85% while the day was +11.75%. Reported by the FE session for Joey on 18 Dec 2026.

## What Changes

- The latest price ignores overnight trading: from 20:00 to 04:00 New York it is the last bar before 20:00.
- `previousClose` is the close of the trading day before the price's day, also in after-hours, so the 1D change is the whole day (regular plus after-hours) until the next pre-market starts at 04:00.
- Same for every route that uses the latest price: stock details, watchlist quotes (and so `sparklineDay`'s day). No response shape changes.

## Capabilities

### New Capabilities

### Modified Capabilities
- `stocks`: latest price and its previous close; trading is active only in 04:00–20:00.

## Impact

- `internal/stocks/changes.go` (`beforeOvernight` replaces `previousCloseCutoff`), `internal/stocks/details.go`.
- Not changed: `1H` candles still show the last 60 minutes of any session, overnight included.
