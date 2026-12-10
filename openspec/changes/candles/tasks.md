# Tasks

One commit per numbered group, each shown for review before committing.

## 1. Confirm the contract

- [x] 1.1 Confirm request/response with the user: `GET /api/v1/stocks/{symbol}/candles?range=` returning `{ symbol, range, intervalMinutes, bars, source }`, `range` enum only, `intervalMinutes` integer, `1D` 04:00–20:00 New York, daily bars for 1M–YTD, 503 when Alpaca is down with nothing cached, new `delayed` rule, backfill on watchlist add moved to B5 (approved 10 Dec 2026)

## 2. Delayed rule (commit 1)

- [x] 2.1 Change `delayed` on `GET /stocks/{symbol}` to the newest-minute-bar rule (Decision 4); verify tests for regular session, after-hours, overnight, weekend and Alpaca down; update the `delayed` description in `openapi.yaml` and the stocks spec

## 3. Intraday bars (commit 2)

- [x] 3.1 Add `Alpaca.IntradayBars(ctx, symbol, timeframe, start, end)` (`feed=sip`, follows `next_page_token`); verify an `httptest` test for the query sent and pagination
- [x] 3.2 Add the `1H` and `1D` window selection (Decision 2); verify unit tests for after-hours, overnight, weekend, holiday and a day with no pre-market bars

## 4. Candles route (commit 3)

- [ ] 4.1 Add `DailyBarsSince` query and the daily-range selection (Decision 3); verify DB tests: first bar equals the `changes` reference, `time` at 00:00 UTC, YTD in January, a new listing with few bars
- [ ] 4.2 Add `GET /api/v1/stocks/{symbol}/candles` with the 60 s cache and fallback (Decision 5); verify handler and service tests for 400 `REQUIRED` / `OUT_OF_RANGE` / `INVALID_FORMAT`, 404, each range, cache reuse, Alpaca down with and without an earlier result (503)
- [ ] 4.3 Update `openapi.yaml` (route, `CandlesEnvelope`, examples) and add Bruno `stocks/getCandles.yml` and `getCandlesInvalid.yml`; verify the spec parses with all refs

## 5. Daily bar job (commit 4)

- [ ] 5.1 Add `update-daily-bars` (Decision 6) and the worker command; verify DB tests with a fake Alpaca: batches of 100, only symbols with stored bars, newest day rewritten, second run adds nothing; README worker command list

## 6. Check (commit 5)

- [ ] 6.1 Done when (docs/PLAN.md B4): live NVDA candles for all six ranges, sorted with no duplicate `time`, `1D` within 04:00–20:00 New York, daily `1M` first close equals the details 1M reference; a second call within a minute makes no Alpaca call; `make lint test-all` passes; tick B4 in docs/PLAN.md and the artifact `PROG`, set the candles `EP` to `done:1` matching `openapi.yaml`
