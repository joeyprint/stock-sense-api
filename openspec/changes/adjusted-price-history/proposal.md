# Proposal

## Why

Stored daily bars are not adjusted for stock splits, so charts and % changes are wrong for every stock that split in the last year: SNDK went 755.16 → 79.24 on 20 Nov 2026 and NFLX 1112.17 → 110.29 on 17 Nov 2025 without losing value. The indicators planned next (B10–B13) read the same bars, and the 2 years stored are also too short for EMA 200: on the left edge of NVDA's 1Y chart it gives 160.31 instead of 163.70.

## What Changes

- Prices and volumes from Alpaca are adjusted for splits.
- Daily history grows from 2 to 5 years.
- The morning `update-daily-bars` job fetches the whole 5 years again for every stored stock, so a new split corrects itself and existing 2-year histories are filled. It rewrites only rows whose values changed.
- The price columns of `daily_bars` become wide enough for stocks with many reverse splits (VCIG's adjusted price reaches 1.15 × 10¹⁰ and BINI's 5 × 10¹⁷, the column holds less than 10¹⁰).
- No route, parameter or response field changes. Values change only for stocks that split.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `stocks`: prices are split-adjusted; first view stores 5 years; `update-daily-bars` fetches the full history instead of topping up.
- `watchlist`: backfill on add and by the job is 5 years.

## Impact

- Code: `internal/provider/alpaca.go`, `internal/stocks/daily_bars.go`, `internal/job/daily_bars.go`, `internal/store/queries`, one migration, descriptions in `openapi.yaml`.
- Production: one migration and one run of the daily job after the release. Storage for 25 stocks grows from about 1.3 MB to about 3.5 MB.
- Not affected: frontend code, Bruno requests, search ranking (close × volume is the same before and after a split).
