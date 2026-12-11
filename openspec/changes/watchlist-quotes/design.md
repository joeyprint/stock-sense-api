## Context

B5 shipped the watchlist without prices. The details route (`internal/stocks`) already computes the latest price and 1D change per symbol, with a 60-second cache for the newest SIP minute bar and a once-a-minute daily bar top-up. Alpaca's daily bar closes at the official regular-session close (NVDA 10 Dec 2026: daily close 125.57, overnight minute bar 124.45), so daily bars alone cannot give the price the details page shows. Decisions below were agreed with the user on 11 Dec 2026.

## Goals / Non-Goals

**Goals:**
- One call returns a page of watchlist rows with price, 1D change and sparkline, matching the details page number for number.
- Stay within Alpaca 200/min and Finnhub 60/min under bursts.
- One worker command for all daily jobs, ready for any scheduler.

**Non-Goals:**
- Deploy, scheduling and alerts (B7).
- Streaming or sub-minute refresh.

## Decisions

1. **Latest price: one request per stock, in parallel, sharing the details cache.** Simplest code and guaranteed to match the details page. Alternative (one multi-symbol 1-minute request for the last hour, per-stock fallback for quiet stocks) saves quota in market hours but still falls back for nearly every stock on weekends, for more code. Cost: a 10-row page is at most 10 Alpaca calls a minute.
2. **Pagination like search** (`page`, `pageSize` 1–50, default 10). Quotes are fetched only for the page. Max list size equals max `pageSize` (50), so a client that needs every symbol (reorder mode) asks `pageSize=50` once; no new route.
3. **PATCH answers every item with quotes, unpaginated.** The client sent every symbol, so it gets every row back; reorders are rare, so the extra calls are acceptable.
4. **Daily bars top-up: one multi-symbol request per load, at most once a minute,** reusing the `update-daily-bars` batch code. Needed because `previousClose` after 16:00 New York uses that day's close, which the scheduled job only stores later.
5. **`source` once in `data`.** All quotes come from Alpaca; `delayed` is true if any quote is from active trading or any call failed.
6. **Quotes live in `internal/stocks`** (`Service.Quotes(ctx, symbols)`), reusing the minute bar cache, `previousCloseCutoff` and the 1M reference date. `internal/watchlist` takes a quote source interface and fills `quote` on active items.
7. **Rate limiter in `internal/provider`** with `golang.org/x/time/rate`, one limiter per client, burst equal to the per-minute limit. 429: wait for `Retry-After` / `X-RateLimit-Reset` (capped at 60 s, 1 s when missing), retry once.
8. **`worker daily`** calls the three existing jobs in order and stops at the first error, so the scheduler sees a failed run.

## Notes for the frontend (F4)

- Infinite scroll: load the next `page` near the bottom; stop at `totalPages`.
- After a delete, later items move up one place; reload the pages already loaded (or adjust the offset), else the next page skips one stock.
- A new stock always goes to the end; skip inserting it if the last page is not loaded yet.
- Refresh every 60 seconds only the pages on screen.
- Reorder mode: load `pageSize=50` first, then send the full list.
- `quote: null` → show "—" for price and sparkline; inactive rows stay greyed (B5 notes).

## Risks / Trade-offs

- [A 50-stock reorder makes up to 50 Alpaca calls at once] → the limiter's burst covers it; most are cached already.
- [Offset pagination shifts after a delete] → documented for the frontend above.
- [Cold page load may miss 500 ms] → measured in the done-when check; parallel calls and the shared cache keep it near one Alpaca round trip.
