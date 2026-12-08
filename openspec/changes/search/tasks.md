# Tasks

## 1. Confirm the contract

- [x] 1.1 Confirm request/response with the user: `query`, `page`, `pageSize` (default 10), `{ items, page, pageSize, total, totalPages }`, 400 `INVALID_PARAMETER`, ranking by 20-day dollar volume (approved 8 Dec 2026)

## 2. Dollar volume

- [ ] 2.1 Add migration `00002_symbols_dollar_volume.sql` (nullable `avg_dollar_volume NUMERIC`, down drops it); verify `make migrate` then `migrate-down` / `up` round-trips and `make generate` picks up the column
- [ ] 2.2 Add `provider.Alpaca.DailyBars(ctx, symbols, start, end)` (SIP, 1Day, raw, limit 10000, follows `next_page_token`); verify with an `httptest` test covering two pages, a non-200 error, and the query parameters sent
- [ ] 2.3 Add `job.UpdateDollarVolume` (batches of 1,000, latest 20 bars, mean of close × volume, one transaction) with its sqlc queries; verify DB tests: values computed, a symbol without bars keeps its old value, a provider error changes nothing
- [ ] 2.4 Register `update-dollar-volume` in `cmd/worker`, add it to the README usage table; verify a real run fills the column and NVDA's value is the largest among `NV%` tickers

## 3. Search

- [ ] 3.1 Add the ranking query to `internal/store/queries/search.sql` (escaped pattern, tiers, dollar volume, `inWatchlist`, `total`) plus a count query; verify DB tests for each tier order, inactive hidden, `%`/`_` literal, watchlist flag
- [ ] 3.2 Add `GET /api/v1/search` with parameter validation collecting every `FieldError`; verify handler tests for every 400 case in the spec, defaults, page past the end, and the response shape
- [ ] 3.3 Update `openapi.yaml` (route, parameters, `SearchPage` schema, 400 example) and add Bruno `search/` requests (`search.yml`, `searchInvalid.yml`); verify the spec parses and the requests' YAML parses

## 4. Check

- [ ] 4.1 Done when (docs/PLAN.md B2): live `curl` of `query=nv` returns NVDA first in under 100 ms, `query=nvidea` finds NVDA, `query=app` returns APP first; `make lint test-all` passes; tick B2 in docs/PLAN.md and the plan artifact `PROG`, set the search `EP` entry to `done:1` matching `openapi.yaml`

## Workflow follow-up

- Archive the change after review; B6 adds `update-dollar-volume` to the daily schedule after `sync-symbols`.
