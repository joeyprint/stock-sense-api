## 1. Agree the API

- [x] 1.1 Confirm request and response with the user: pagination, `quote` fields, `source` in `data`, quotes on POST and PATCH responses (agreed 11 Dec 2026)

## 2. Rate limiter (commit 1)

- [x] 2.1 Token-bucket limiter per provider client (Alpaca 200/min, Finnhub 60/min) with `golang.org/x/time/rate`
- [x] 2.2 429 retry once after the reset hint; tests with a fake server

## 3. Quotes (commit 2)

- [x] 3.1 `stocks.Service.Quotes(ctx, symbols)`: parallel minute bars through the shared cache, one multi-symbol daily top-up a minute, previous close, 1D percent, 1M sparkline, source
- [x] 3.2 Tests: same numbers as details, Alpaca down, no data, cache within 60 s

## 4. Watchlist pagination and quote (commit 3)

- [ ] 4.1 `GET /watchlist` pagination with quotes for the page; POST and PATCH answer with quotes; inactive → `quote: null`
- [ ] 4.2 Tests for paging, bad parameters and quotes
- [ ] 4.3 Update `internal/httpapi/openapi.yaml` and Bruno `StockSense/watchlist/`

## 5. Daily command (commit 4)

- [ ] 5.1 `go run ./cmd/worker daily` runs the three jobs in order and stops at the first failure; README

## 6. Done when

- [ ] 6.1 Done when (docs/PLAN.md B6): a 20-stock watchlist loads in one call under 500 ms; `make lint test-all` passes; tick B6 in docs/PLAN.md and the artifact `PROG`, set the watchlist `EP` entries to match `openapi.yaml`
