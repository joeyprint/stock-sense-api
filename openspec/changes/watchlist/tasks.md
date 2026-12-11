# Tasks

One commit per numbered group, each shown for review before committing.

## 1. Confirm the contract

- [x] 1.1 Confirm with the user: `{ items }` shape without `note`, new stocks at the end, reorder must list every symbol once (400 `MISMATCH`), at most 50 (409 `WATCHLIST_FULL`), backfill failure still adds and the job picks it up, inactive stocks stay with `active: false`, B6 adds `quote` to each item and drops `/quotes` (approved 11 Dec 2026)

## 2. List, add, remove (commit 1)

- [x] 2.1 Add `internal/store/queries/watchlist.sql` (list, find, count with lock, insert at end, delete) and `make generate`
- [x] 2.2 Add `GET`, `POST`, `DELETE /api/v1/watchlist` with backfill on add (Decisions 3, 4, 8) and `CodeWatchlistFull`; verify DB and handler tests: 201 then 200 on re-add, position at end, 404 unknown and inactive, 409 at 50, 400 bad body / missing / bad symbol, delete listed and not listed, inactive shown with `active: false`, backfill stores bars, Alpaca down still 201 with a Warn log
- [x] 2.3 Update `openapi.yaml` (routes, `WatchlistEnvelope`, `WatchlistItemEnvelope`, `WATCHLIST_FULL`) and add Bruno `watchlist/` requests; verify the spec parses with all refs

## 3. Reorder (commit 2)

- [x] 3.1 Add `PATCH /api/v1/watchlist/order` (Decision 6) and the `MISMATCH` reason; verify tests: new order saved, missing / extra / repeated each 400 with the names in the message and order unchanged, empty list on an empty watchlist; `openapi.yaml` and Bruno

## 4. Job safety net (commit 3)

- [x] 4.1 Extend `update-daily-bars` to backfill watchlist stocks with no bars (Decision 5); verify DB tests: such a stock gets 2 years, one with no bars from Alpaca is counted and named in the log, symbols with bars keep their normal start

## 5. Check (commit 4)

- [ ] 5.1 Done when (docs/PLAN.md B5): live add, remove and reorder, restart the API, same list and order; a never-viewed stock has bars after add; `make lint test-all` passes; tick B5 in docs/PLAN.md and the artifact `PROG`, set the watchlist `EP` entries to `done:1` matching `openapi.yaml`
