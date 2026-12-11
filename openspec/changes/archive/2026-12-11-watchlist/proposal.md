## Why

The Overview screen (hi-fi "J1 · 1 Overview", frontend step F4) lists the user's watchlist, and the search results and stock details already show a star (`inWatchlist`). Plan step B5 adds the API behind that list. Adding a stock must also backfill its daily bars, so its sparkline (B6) has data without opening the details page first; this subtask moved here from B4.

## What Changes

- New routes, behind the API key, data from our own DB (no `source`):
  - `GET /api/v1/watchlist` → `{ items: [{ symbol, name, exchange, type, active, position, addedAt }] }` in the user's order.
  - `POST /api/v1/watchlist` with `{ "symbol": "NVDA" }` → 201 with the item; 200 with the existing item when it is already there.
  - `DELETE /api/v1/watchlist/{symbol}` → 204, also when the symbol is not in the list.
  - `PATCH /api/v1/watchlist/order` with `{ "symbols": [...] }` → 200 with the list in the new order. The list must hold every watchlist symbol exactly once.
- New stocks go to the end. At most 50 stocks; the 51st answers 409 `WATCHLIST_FULL` (new code).
- Adding a stock with no stored daily bars backfills 2 years of SIP daily bars before answering. If Alpaca fails, the add still succeeds and the failure is logged.
- `update-daily-bars` also backfills watchlist stocks that have no bars yet, so a failed backfill is picked up by the next run.
- Inactive stocks stay in the list with `active: false` so the user can see and remove them.
- New `details` reason `MISMATCH` for a reorder list that does not match the watchlist.
- Not in this change: `note` per stock (no screen shows it; the column stays); price, change and sparkline per item (B6 adds `quote` to each item and drops the separate `/quotes` route).

## Capabilities

### New Capabilities

- `watchlist`: the user's list of stocks, its order and the backfill on add.

### Modified Capabilities

- `system`: adds the `MISMATCH` reason.

## Impact

- Code: `internal/httpapi` (4 routes), `internal/store/queries/watchlist.sql`, `internal/job` (`update-daily-bars` backfill), reuse of `stocks.RefreshDailyBars`.
- API: 4 new routes, new code `WATCHLIST_FULL`, new reason `MISMATCH`. No migration: `watchlist_items` exists since 00001.
- Docs: `openapi.yaml`, Bruno `watchlist/`, `docs/PLAN.md` (B5, B6, F4), plan artifact.
