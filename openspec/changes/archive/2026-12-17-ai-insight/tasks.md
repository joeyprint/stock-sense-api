# Tasks

API contract agreed on 16 Dec 2026 (B13.1, PR #25); model `gemini-3.5-flash-lite` picked on 17 Dec 2026 (B13.4 trial). Each group is one PR.

## 1. Storage and providers (PR)

- [x] 1.1 Migration `00005_ai_insights.sql` (decision 6) and sqlc queries: insert (on conflict do nothing), get by symbol and day, newest before a day, newest per active watchlist stock with previous label, market insert and newest, newest finished bar date. Verify (Postgres): one row per stock and day; previous label correct across 3 rows
- [x] 1.2 `Finnhub.CompanyNews` and `Finnhub.GeneralNews` on the existing limiter. Verify (httptest): query params, newest first, at most 30 / 40, error bodies not leaked
- [x] 1.3 `provider.Gemini` with `google.golang.org/genai` (read the SDK docs, no guessing): JSON schema output, usage, one retry on 429/503, blocked or cut-off = error. Config `GEMINI_API_KEY`. Verify: unit test with a fake HTTP server if the SDK allows a base URL, otherwise the `Writer` fake plus one manual call

## 2. Insight package and job (PR)

- [x] 2.1 `internal/insight`: constants `Importance`, `Stance`, `Highlight`; `prompt`, `check`, `rank`. Verify: ids out of range dropped; bad enum or empty summary = error; rank order for each rule and ties by watchlist position; highlights listed
- [x] 2.2 `Service.Write`, `Service.Stock` (stored / write / stale / nil), `WriteMarket`, `Market`, `Ranked`; `stocks.Service.DailySignal`. Verify (Postgres, fake writer): every branch of the stock flow; no AI call when a row exists; previous label filled
- [x] 2.3 Job `ai-insight` and fourth step of `worker daily`. Verify: skips stocks with a row; 1 failure of 20 → exit 0 and a warn; all fail → error log, exit 0; no key → warn, no calls
- [x] 2.4 Run the job locally on 10 real stocks: at most about 3 of 10 rated HIGH with the narrower prompt, stances correct, summaries near 130–150 characters. Results in `docs/PLAN-PHASE2.md`. Real data stays out of the repo. Result 17 Dec 2026: see the plan

## 3. Routes (PR)

- [x] 3.1 `GET /api/v1/stocks/{symbol}/insight`, `GET /api/v1/insights`, `GET /api/v1/market/insight` as agreed in PR #25 (20 s timeout for the stock write). Verify: each answer shape, null cases, 400/404, paging errors
- [x] 3.2 `internal/httpapi/openapi.yaml` (schemas, `enum`s, test that the Go constants match) and Bruno requests in `~/Documents/bruno/StockSense/stocks/`, `insights/` and `market/`; `.env.example` gets `GEMINI_API_KEY` with a comment

## 4. Check and docs

- [x] 4.1 Done when (local, real data): after `worker daily` every eligible watchlist stock and the market have an insight; a stock outside the watchlist gets one on first view; stock route answers from the table in under 100 ms. `make lint test-all` passes
- [x] 4.2 Docs: B13 `done` in `docs/PLAN-PHASE2.md` and the plan artifact, CLAUDE.md status; tell the frontend session F10 can start; remind Joey to add `GEMINI_API_KEY` to Secret Manager before the v0.2.0 deploy; first week inside the free tier is checked after release (live check)
