# Design

## Context

See proposal.md for why. Measured on real data on 14 Dec 2026:
- Alpaca `adjustment=split` removes the jumps of NFLX, SNDK, TQQQ and NVDL. AAPL, which did not split, is identical in both modes over 503 days.
- 5 years is about 1,254 bars a stock and fits one Alpaca page (10,000 bars); one stock takes 1.5–1.9 s from Bangkok.
- NVDA with 5 years gives the same EMA 20/50/200, weekly EMA 20/50 and RSI 14 as with 10 years, to 2 decimals.

Alpaca applies a split to all earlier bars at once, so history stored before the split is wrong as a whole. Topping up from the newest day cannot fix that.

## Goals / Non-Goals

**Goals:**
- A split needs no detection and no manual step.
- Requests stay as fast as today; the extra work runs in the morning job.

**Non-Goals:**
- Dividend adjustment. The chart shows traded prices, like TradingView's default.
- A table of splits, or correcting a split during its first trading day.

## Decisions

1. **The job fetches all 5 years every morning instead of detecting splits.** 100 stocks are about 13 pages against a limit of 200 requests a minute. It also fills the existing 2-year histories, so no separate backfill command. Alternative: compare the newest stored bar with the fetched one and refetch on a difference; fewer bars, but more code and a threshold that can miss small splits.
2. **Request-time top-up stays incremental.** A watchlist of 50 stocks would otherwise load 62,700 bars before answering.
3. **One function in `internal/stocks` decides where history starts**, used by first view, backfill on add and the job. Today "2 years" is written in two places.
4. **The job asks for stored symbols and unfilled watchlist symbols in one list.** Both now start at the same date, so the two batch loops and the newest-date query are no longer needed. Watchlist stocks that still get nothing are named in the log as before.
5. **The upsert skips rows that did not change** (`IS DISTINCT FROM`) and returns the changed count, which the job logs. Without it, every run would rewrite all rows on Neon.
6. **The latest minute bar is requested split-adjusted too**, so the shown price and the closes it is compared with use the same scale before the first trade after a split.
7. **Price columns go from `NUMERIC(14,4)` to `NUMERIC(24,4)`.** Same 4 decimals, so stored values and responses do not change; a wider precision needs no table rewrite. Without it, opening one such stock makes every later morning run fail: VCIG, which the app's search finds, reaches 1.15 × 10¹⁰ (checked 14 Dec 2026; BINI is not in our symbol list today). Alternative: skip such a stock, which needs an error path and leaves it without a chart.

## Risks / Trade-offs

- [On the first trading day after a split, 1M–YTD stay wrong until the next 05:30 run; 1D is right] → accepted; today they stay wrong for a year.
- [Rows older than 5 years are never corrected again] → they leave the window one day at a time and no chart reads them. Readers must ask for the last 5 years, not for every row.
- [A stock with an adjusted price of 10²⁰ or more would still fail the run] → not seen; B9 sends an email when the job fails.
- [First view and first add store 2.5 times more bars] → still one Alpaca page; measured again in task 3.1.

## Migration Plan

1. `make deploy`: migration 00004 widens the columns, then the job and the API are released. The previous API version also works with the wider columns.
2. Run the daily job once. Until it finishes, stocks that split look as wrong as today.
3. Rollback: send traffic back to the previous revision. The 5 years of adjusted bars can stay, the old version reads them correctly.
