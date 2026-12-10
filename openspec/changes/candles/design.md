## Context

B3 already gives us: `Alpaca.DailyBars` (multi-symbol, paginated), `Alpaca.LatestMinuteBar`, `stocks.RefreshDailyBars` (2-year backfill, then top-up from the newest stored day), the `changes` reference rule (`monthsBack`, `closeBefore`), New York time with embedded tzdata, and `stocks.Service` with 60 s caches (`latestBars`, `barsRefreshed`). Probing Alpaca on 9 Dec 2026: one day of NVDA SIP bars is 960 one-minute or 192 five-minute bars between 04:00 and 20:00 New York, nothing from 20:00 to 21:00, then overnight bars; a whole day fits in one response page.

## Goals / Non-Goals

**Goals:** six chart ranges in one route; no stored intraday data; one Alpaca call per symbol and range per minute at most; `delayed` that is right in every session.

**Non-Goals:** backfill on watchlist add (B5); scheduling the job and the rate limiter (B6); custom ranges or intervals; drawing session shading (frontend, F3).

## Decisions

### 1. `range` enum and `intervalMinutes` integer
One `range` value per chart button, the same values as `changes[].range`. The bar size goes out as an integer number of minutes (`1`, `5`, `1440`) so the client never parses a unit; `1440` means one trading day, not 24 hours of bars. Rejected: `range` + `rangeUnit` (allows combinations the screen never uses; `YTD` does not fit).

### 2. Intraday windows
- `1H`: take the newest minute bar (already cached by the details route), then ask for `1Min` bars from `newest − 59 min` to `newest + 1 min`. Ending at the newest bar, not at the clock, means a weekend still shows Friday's last hour.
- `1D`: ask for `5Min` bars from 5 days before `now − 15 min` (covers a weekend plus a holiday), keep bars whose New York time is 04:00–19:55, and return those on the newest New York date that has any. One request, at most about 1,200 bars.
- Both use `feed=sip` and an end at least 15 minutes old, like every other Alpaca call.

### 3. Daily ranges reuse the change reference
The first bar is the bar `closeBefore` picks for that range (on or before `monthsBack(date, n)`, or the last bar of the previous year for YTD), so the line starts where the % change is measured. Read with a new query `DailyBarsSince(symbol, date)`. Time is `date` at 00:00 UTC: Lightweight Charts treats it as a business day and shows the same date in every time zone.

### 4. Delayed rule
`delayed = now − newestMinuteBar.time ≤ 20 min` (15 min SIP delay plus slack for a bar or two without trades), or a provider failed. Detects trading in every session without a session calendar. The Alpaca clock stays only for `market`. Applied in one helper used by both routes. Thin symbols that go 20 minutes without a trade during the session read `false`; acceptable because their shown price is then still the latest trade.

### 5. Caching and fallback
A new `expiringCache` keyed `symbol|range` holds intraday results for 60 s. On failure, a second map with no expiry (`lastIntraday`) supplies the last good result with `delayed: true`; with nothing there the handler returns 503 `SERVICE_UNAVAILABLE`. Same `shortcut:` note as the B3 caches: never evicted, fine for one user. Daily ranges never 503: they serve what is stored.

### 6. `update-daily-bars` job
List symbols with stored bars and their newest date (`SELECT symbol, max(date) … GROUP BY symbol`), sort by newest date, batch 100, call `DailyBars(batch, oldestNewestInBatch, now − 15 min)`, upsert with the existing `SaveDailyBars` per symbol. Running at 05:30 Bangkok (B6) is before after-hours ends, so the last day's volume may be short; the next run starts at that day again and rewrites it.

## Risks / Trade-offs

- [Half-day sessions (13:00 close)] → `1D` still shows 04:00–20:00; there are simply fewer bars after 13:00. Not checked against real data yet.
- [Chart vs price after 20:00] → during overnight trading `price.last` is newer than the last `1D` bar; the `1H` chart shows it.
- [No rate limiter until B6] → caches keep it to one call per symbol and range per minute; many symbols in a minute could still hit 200/min.

## Notes for the frontend and the Indicator Helper

The `1D` chart includes pre-market (04:00–09:30 New York, 16:00–21:30 Thai in winter) and after-hours (16:00–20:00 New York, 04:00–08:00 Thai). F3 should shade those two zones; the Indicator Helper (Phase 2) should explain them: thin volume, wider spreads and bigger swings, and the jump at 09:30 when the regular session opens. Thai times move one hour earlier during US daylight saving (March–November).
