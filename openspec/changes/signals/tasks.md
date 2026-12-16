# Tasks

Rule table approved on 16 Dec 2026 (B12.1); request/response agreed on 16 Dec 2026 (B12.2, with `points` per reason and constants for codes and labels). Each group is one PR.

## 1. Signals package (PR)

- [x] 1.1 `internal/signals`: `Label` and `Code` constants, types, `Compute` with the six rules, labels, reasons and risk. Verify: every rule on both sides; RSI 70/50/30 edges; ADX 25 edge; MACD cross 0 and 10 bars ago vs 11; scores ±100; labels at 40, 39, −39, −40; points add up to score; 59 bars → nil; 120 bars → no EMA 200 reason and monthly nil; same input → same output
- [x] 1.2 Run the package on local real data to 11 Dec 2026 and check it reproduces the B12.1 trial results (12 stocks, `docs/PLAN-PHASE2.md`). Real market data stays out of the repo; tests use made-up bars. Result 16 Dec 2026: daily and monthly scores, labels and stop-losses equal the trial for all 12 stocks

## 2. Details and watchlist (PR)

- [x] 2.1 sqlc `DailyBarsOf(symbols)`; `stocks.Service.Signals` with `finishedBars`. Verify (Postgres): bar dated today dropped before 16:15 New York and kept after; one query for several symbols
- [x] 2.2 `signal` in details. Verify: present for 5 years of bars, null for 30 days, other fields unchanged
- [x] 2.3 `signal` in watchlist items for GET, POST and PATCH. Verify: equals details' daily rating; null for inactive
- [x] 2.4 `openapi.yaml` (schemas, `enum` for labels and codes, test that the Go constants match), Bruno examples. Update specs via archive later

## 3. Check and docs

- [x] 3.1 Done when (local server, real data): details and watchlist show the same signal for every watchlist stock; reasons match the chart lines on 3 stocks; 20-stock watchlist load time before and after written in `docs/PLAN-PHASE2.md`, growing less than 100 ms. `make lint test-all` passes. Result 16 Dec 2026 (local, real data to 15 Dec, 20 stocks, quotes cached): watchlist 9–21 ms before, 31–64 ms after (median about 12 → 47 ms, +35 ms); details and watchlist equal on 20 of 20; on NVDA, META and KO the price vs EMA 50, Supertrend side, RSI and ADX reasons equal the indicators route at `asOfDate` 2026-12-15
- [ ] 3.2 Docs: B12 `done` in `docs/PLAN-PHASE2.md`, artifact endpoint drafts marked agreed and matching `openapi.yaml`, CLAUDE.md status; tell the frontend session F8 can start
