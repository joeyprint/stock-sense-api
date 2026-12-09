# Proposal

## Why

The frontend needs one call that returns everything the stock details page shows: company info, the latest SIP price, % change per range and market status (docs/PLAN.md B3). Today `symbols.type` is `unknown` for all 13,263 symbols and `daily_bars` is empty, so neither ETF labels nor range changes exist yet.

## What Changes

- New `GET /api/v1/stocks/{symbol}` returning `{ symbol, name, exchange, type, inWatchlist, profile, price, changes, market, source }`.
- Finnhub client for `/stock/profile2`; profiles cached 7 days in `company_profiles`, including "Finnhub has no profile" so ETFs are not asked again within 7 days.
- Stock or ETF type set on `symbols` when a profile is fetched.
- Latest price from the newest SIP 1-minute bar at least 15 minutes old, any session (pre-market, regular, after-hours, overnight).
- 2 years of SIP daily bars fetched into `daily_bars` on first view, topped up on later views (moved here from B4 because range changes need it; B4 keeps the nightly job and the candles route).
- Market status from the Alpaca clock: `isOpen`, `nextOpen`, `nextClose`.
- Stored data served with `source.delayed: true` when a provider is down.
- New field-error reason `INVALID_FORMAT`.
- Migration 00003: `company_profiles` gains `name`, `ipo_date`, `profile_found`; drops unused `sector`.

## Capabilities

### New Capabilities
- `stocks`: one stock's details: profile, latest price, range changes, market status, and how they behave when a provider fails.

### Modified Capabilities
- `system`: adds the `INVALID_FORMAT` field-error reason.

## Impact

- New code: `internal/provider/finnhub.go`, Alpaca clock + latest minute bar, `internal/httpapi/stocks.go`, `internal/store/queries/stocks.sql`.
- Alpaca `Bar` gains open/high/low for `daily_bars`.
- `openapi.yaml`, Bruno `stocks/`, docs/PLAN.md (B3 gets the daily-bar backfill, B4 drops it), plan artifact.
- Provider calls per view: Finnhub at most once per symbol per 7 days; Alpaca clock and minute bar at most once per 60 s; daily bars once on first view plus a small top-up. Still no shared rate limiter until B6.
