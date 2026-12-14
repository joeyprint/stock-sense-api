# Tasks

No route changes, so there is no request/response to confirm and no Bruno update. One commit per numbered group, each shown for review before committing.

## 1. Adjusted prices and 5 years (commit 1)

- [x] 1.1 Migration 00004: price columns of `daily_bars` to `NUMERIC(24,4)`. Verify: a DB test stores a bar priced 5e17, and `go run ./cmd/migrate down` then `up` works on the local database
- [x] 1.2 Request `adjustment=split` for daily, intraday and latest-minute bars. Verify: `alpaca_test.go` checks the parameter on all three
- [x] 1.3 One history-start function (5 years) used by first view and backfill on add; update the "2 years" text in `openapi.yaml`. Verify: `TestRefreshDailyBars` expects 5 years on the first call and still the newest stored day on later calls

## 2. Job fetches the full history (commit 2)

- [x] 2.1 The upsert skips unchanged rows and returns the changed count. Verify: a DB test saves the same bars twice and gets 0 the second time
- [x] 2.2 `update-daily-bars` fetches 5 years for stored and unfilled watchlist symbols in one list of batches; remove the query it no longer needs; log `barsChanged`. Verify: tests for a split rewriting old bars, a 2-year history growing, a second run changing nothing, the unfilled warning, and a provider error stopping the run

## 3. Check locally

- [x] 3.1 Save details, six candle ranges and watchlist for AAPL and SNDK before and after, running the job on the local database. Verify: for AAPL no finished day differs; SNDK, NFLX, TQQQ and NVDL have no split jump; a second run reports 0 changed rows for finished days; first view of a new stock is not slower than 1 s more than before
- [x] 3.2 `make lint test-all` and `make generate-check` pass

## 4. Release (ask the user before starting)

- [x] 4.1 `make deploy`, then run `stocksense-daily` once. Verify: the job succeeds and production `GET /stocks/SNDK` shows a 6M change that matches TradingView. Result 14 Dec 2026: −65.19%. TradingView's 6M (−63.79%) starts from the first bar's open (236.37), ours from its close (247.51) as in Phase 1, so the percentages differ while the bars are the same
- [x] 4.2 Tick B8 in `docs/PLAN-PHASE2.md` and in the artifact. Verify: both show B8 done
