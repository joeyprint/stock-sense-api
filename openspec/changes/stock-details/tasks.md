# Tasks

One commit per numbered group, each shown for review before committing.

## 1. Confirm the contract

- [x] 1.1 Confirm request/response with the user: `GET /api/v1/stocks/{symbol}` returning `{ symbol, name, exchange, type, inWatchlist, profile, price, changes, market, source }`, 400 `INVALID_FORMAT`, 404, 200 with fallbacks when a provider fails; daily-bar backfill moved from B4; latest bar in any session; market from the Alpaca clock only (approved 9 Dec 2026)

## 2. Company profile (commit 1)

- [x] 2.1 Add migration `00003_company_profiles_finnhub.sql` (Decision 1); verify `migrate up` / `down` / `up` round-trips and `make generate` picks up the columns
- [x] 2.2 Add `provider.Finnhub.CompanyProfile` and `FINNHUB_BASE_URL` default in config; verify an `httptest` test for a full profile, `{}` → not found, a 429 error, and the token sent as a header
- [x] 2.3 Add profile queries (get, upsert + set type in one transaction) and the type rule; verify DB tests: stored profile, not-found row, type `stock` / `etf` (word and issuer) / `unknown`, sync-symbols still leaves type alone

## 3. Prices and clock (commit 2)

- [x] 3.1 Add `Bar` open/high/low, `Alpaca.LatestMinuteBar(ctx, symbol, end)` and `Alpaca.Clock(ctx)`; verify `httptest` tests for the query sent (`1Min`, `sip`, `sort=desc`, `limit=1`, end 15 min old), no bars, and the clock fields
- [x] 3.2 Add daily-bar queries (newest date, insert ignoring duplicates, closes since a date) and the backfill/top-up step; verify DB tests: first view stores 2 years, a later call starts at the newest stored day and updates it, no duplicates, provider failure stores nothing

## 4. Stock details route (commit 3)

- [ ] 4.1 Add range and previousClose calculation; verify unit tests for 1D before/after 16:00 New York, 1M/6M/1Y/YTD references, missing references → `null`, rounding
- [ ] 4.2 Add `GET /api/v1/stocks/{symbol}` with the 60 s caches and fallbacks, and `ReasonInvalidFormat`; verify handler tests for 400, 404, the full response, Finnhub down, Alpaca down with and without stored bars, cache reuse
- [ ] 4.3 Update `openapi.yaml` (route, `StockDetails` schema, 400/404 examples, `INVALID_FORMAT`) and add Bruno `stocks/` (`getStock.yml`, `getStockInvalid.yml`); verify the spec parses with all refs and the YAML parses

## 5. Check (commit 4)

- [ ] 5.1 Done when (docs/PLAN.md B3): live `GET /api/v1/stocks/NVDA` returns profile, price, all five changes and market in one call; `SPY` and `TQQQ` come back as `etf` with `profile: null`; a second NVDA call makes no Finnhub call; `make lint test-all` passes; tick B3 in docs/PLAN.md and the artifact `PROG`, set the stocks `EP` to `done:1` matching `openapi.yaml`
