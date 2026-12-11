## Context

`watchlist_items (id, symbol UNIQUE → symbols, position, note, added_at)` exists since migration 00001. Search and details already read it for `inWatchlist`. `stocks.RefreshDailyBars` backfills 2 years when a symbol has no bars (B3). `update-daily-bars` (B4) tops up only symbols that already have bars. Single user, so no per-user column.

## Goals / Non-Goals

**Goals:** list, add, remove, reorder; backfill on add with a safety net; the shape B6 can extend with `quote`.

**Non-Goals:** `note` (no screen shows it); prices and sparklines (B6); several lists or users.

## Decisions

1. **Response shape** `{ items }` like search, so B6 can add `quote` to each item and other keys beside `items` without breaking clients. No `quote: null` placeholder now; B6 adds it.
2. **Position** = `max(position) + 1` on add (0 for the first). Delete leaves gaps; `ORDER BY position, added_at` still gives the right order, and the next reorder renumbers 0..n-1. Gaps are never shown to the client as meaning anything beyond order.
3. **Add is one transaction**: lock the table rows with `SELECT … FOR UPDATE` on a count, return the existing row if present (200), else check the limit (409), else insert (201). Single user, so contention is not a concern; the lock only makes the 50 limit exact.
4. **Backfill after the insert commits**, by calling `stocks.RefreshDailyBars` only when the symbol has no stored bars (same check it already does). Failure logs Warn and still answers 201. Takes ~0.5 s on first add of a new stock; adds of stocks already viewed cost nothing.
5. **Safety net in `update-daily-bars`**: new query lists watchlist symbols with no daily bars; they go in their own batch(es) of up to 100 with start = now − 2 years. Symbols still without bars are already counted in `WithoutBars`; the job also logs their names at Warn. No retry limit: the watchlist is at most 50 stocks, so a stock that never gets bars costs at most one shared request per run.
6. **Reorder check** in Go: compare the sent list with the stored symbols as sets plus a duplicate check; on mismatch answer 400 `MISMATCH` with a message like `symbols must list every watchlist symbol once: missing NVDA; extra TSLA; repeated SPY`. On match, update all positions in one statement (`unnest` the array with ordinality).
7. **Inactive stocks** are joined from `symbols` with `active`; nothing filters them out. `GET /stocks/{symbol}` still answers 404 for them, so the frontend must not open the details page for an inactive row.
8. **Symbol in POST body** is upper-cased, then checked with the same pattern as the path (`^[A-Z.]{1,10}$`). DELETE uses the path symbol with the same check.

## Notes for the frontend (F4)

- Inactive row (`active: false`): grey, a "หยุดซื้อขาย" label under the name, no price or sparkline. Tapping it opens a sheet ("หุ้นนี้ถูกถอดออกจากตลาดแล้ว") with a "ลบออกจาก Watchlist" button, not the details page.
- A stock just added while Alpaca was down has no sparkline until the next job run: show "—".
- Reorder sends the whole list in the new order; on 400 `MISMATCH` (another tab changed the list), refetch `GET /watchlist`.
- 409 `WATCHLIST_FULL`: tell the user the list holds 50 stocks and to remove one first.

## Risks / Trade-offs

- The first add of a never-viewed stock waits for Alpaca (~0.5 s) → acceptable; the star can update optimistically.
- A 51-stock race between two tabs is prevented by the lock in Decision 3.
- No rate limiter until B6 → many adds of new stocks in a minute rely on Alpaca's 200/min budget.
