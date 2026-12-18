# stock-sense-api

Go backend for StockSense, a single-user app for US stocks: search, stock details with charts, watchlist.
Later phases add portfolio/DCA, signals, AI chat and an indicator helper on top of this data.

Phase 2 plan: docs/PLAN-PHASE2.md. Phase 1 plan: docs/PLAN.md (source: the "แผน Phase 1 ข้อมูลหุ้น" artifact). Backend first, then the Next.js frontend in a separate repo.

## Commands
- `cp .env.example .env` then fill keys
- `make dev` starts Postgres (docker compose), runs migrations, serves on :8080
- `make test` (unit, no DB), `make test-all` (unit + DB tests, starts Postgres), `make lint`, `make build`
- `go run ./cmd/migrate [up|down|status]`
- `make deploy` releases the committed code to production (Cloud Run + Neon, Singapore): image, migrations, daily job, API. Setup, rollback and secrets: README "Deploy"

## Layout
- `cmd/api` HTTP server, `cmd/worker` scheduled jobs, `cmd/migrate` goose runner
- `internal/config` env settings · `internal/store` pgx pool + embedded migrations in `internal/store/migrations` · `internal/store/queries` SQL + sqlc-generated Go (`make generate`)
- `internal/httpapi` routes, middleware, `{data}` / `{error}` envelope
- `internal/provider` Alpaca + Finnhub clients · `internal/job` worker jobs · `internal/stocks` stock details service

## Rules
- Name variables so a reader understands them without context (`asset`, `testCase`, `recorder`, not `a`, `c`, `rr`). Only `w`, `r`, `t`, `ctx`, `err` stay short (Go-wide convention). Same for SQL aliases.
- Standard library `net/http` routing (Go 1.22+ patterns). Add a dependency only when it does real work.
- Add or change a route → update `internal/httpapi/openapi.yaml` in the same change (served at `/swagger`) and add/update its request in the Bruno collection `~/Documents/bruno/StockSense/<group>/`, one folder per route group: the path segment after `/api/v1/` (`stocks/` holds search, details and candles), `system/` for `/healthz` and `/api/v1/ping`.
- Specs live in OpenSpec: `openspec/specs/<feature>/spec.md` is current behavior. Start each plan step with `/openspec-propose`, build with `/openspec-apply-change`, finish with `/openspec-archive-change`.
- Every response uses the envelope in `internal/httpapi/respond.go`: `{data}` / `{error}`. JSON keys are camelCase. Errors go through `Error` / `InvalidParams` with a `Code...` constant (UPPER_SNAKE_CASE); messages never carry SQL, stack traces or provider bodies. Data from Alpaca or Finnhub carries `source: {provider, asOfTime, delayed}` inside `data`; data from our own DB has no `source`.
- The frontend never calls Alpaca or Finnhub directly. All provider calls go through `internal/provider` with a rate limiter (Alpaca Basic 200/min, SIP feed only and at least 15 min old, never IEX; Finnhub free about 60/min).
- Database access goes through sqlc: SQL in `internal/store/queries/<feature>.sql`, then `make generate`. Never edit the generated `*.sql.go`, `db.go`, `models.go`. Raw SQL in Go only for tests.
- New schema changes go in a new numbered goose file; never edit an applied migration.
- Never commit `.env` or API keys.
- Each plan step ends with its "done when" check from docs/PLAN.md passing, plus tests.
- Keep progress current: tick subtasks and set the step status (`todo` / `in progress` / `done`) in docs/PLAN.md "Backend progress" and in the `PROG` object of the plan artifact (slug 042cbdba-dacc-4551-a6e2-2cba8523bc5c). When a route ships, make its entry in the artifact's `EP` list match `openapi.yaml` and set `done:1`.

## Status
- B0 done: skeleton, config, Postgres + migration for symbols, company_profiles, daily_bars, watchlist_items, /healthz, X-API-Key middleware, CI.
- B1 done: `go run ./cmd/worker sync-symbols` (Alpaca `/v2/assets`, OTC excluded).
- B2 done: error format + `X-Request-Id`; `GET /api/v1/stocks/search`; `go run ./cmd/worker update-dollar-volume` ranks results.
- B3 done: `GET /api/v1/stocks/{symbol}` (Finnhub profile cached 7 days in `company_profiles`, latest SIP minute bar, Alpaca clock, 1D/1M/6M/1Y/YTD from `daily_bars`, 5-year backfill on first view); logic in `internal/stocks`.
- B4 done: `GET /api/v1/stocks/{symbol}/candles?range=` (1H 1-minute, 1D 5-minute 04:00–20:00 New York, 1M–YTD daily from the `changes` reference); `delayed` follows trading in any session; `go run ./cmd/worker update-daily-bars`.
- B5 done: `GET/POST /api/v1/watchlist`, `DELETE /api/v1/watchlist/{symbol}`, `PATCH /api/v1/watchlist/order` (at most 50, new stocks at the end, inactive stocks stay with `active: false`, 5-year backfill on add); logic in `internal/watchlist`; `update-daily-bars` also backfills watchlist stocks with no bars.
- B6 done: `GET /api/v1/watchlist?page=&pageSize=` with `quote` per item and one `source` (quotes in `internal/stocks/quotes.go`, sharing the details cache); POST/PATCH answer with quotes; token-bucket limiter per provider with 429 retry (`internal/provider/limit.go`); `go run ./cmd/worker daily`.
- B7 done (closes Phase 1): API live on Cloud Run with Neon Postgres 18, `worker daily` scheduled at 05:30 Bangkok, first released as v0.1.0 (`main` = what runs in production, work happens on `develop`).
- B8 done: split-adjusted prices and 5 years of daily bars (v0.1.1); `update-daily-bars` refetches the full history each morning and writes only changed rows.
- B9 done: email and Slack message when the daily job fails, logs a warning or error, or cannot start (Cloud Monitoring alert, no code; README "Deploy").
- B10 done: `internal/indicator` turns daily bars into lines (EMA 20/50/200, Supertrend, Bollinger, VWAP, RSI, MACD, ADX, ATR, average volume) from one catalog `indicator.List`, plus `Weekly`; pure math, no API yet. TradingView conventions; tests compare with `testdata/reference.json` (made-up bars).
- B11 done: `GET /api/v1/stocks/{symbol}/indicators?range=&indicators=` in `internal/stocks/indicators.go`: computes on all stored daily bars (1D: VWAP on the 5-minute candles) and returns one point per candle at the candle times; zones for RSI and ADX. Not released: Phase 2 ships once as v0.2.0 after B13.
- B12 done: `signal` in `GET /api/v1/stocks/{symbol}` (daily, monthly from weekly bars, risk) and a daily brief on each watchlist item, from `internal/signals` (pure: fixed rule table, `Label` and `Code` constants that a test keeps equal to the `openapi.yaml` enums). Computed when read from finished daily bars (a day counts from 16:15 New York), one bar query per page; no table, no job. Chart signal only, no news.
- B13 done: AI insights from Gemini (`gemini-3.5-flash-lite`, free tier) on the chart signal + Finnhub news, in `internal/insight`: `GET /api/v1/stocks/{symbol}/insight` (stored, else written on first view within 20 s, else the older one with `stale`), `GET /api/v1/insights` (watchlist, ranked, paged), `GET /api/v1/market/insight`; tables `ai_insights`, `market_insights`; `worker ai-insight` is the 4th step of `daily`. The AI gives a tone, the code sets the stance; facts (score, label, headlines, links) never come from the AI. Needs `GEMINI_API_KEY` in the API and the job.
- B14 done: `vwap` on `range=1H`, the session VWAP from 04:00 New York on 1-minute bars (continues the 1D line; overnight candles null).
- B15 done: `quote.sparklineDay` on each watchlist item, regular-session 5-minute closes of one day (point i at 09:30 + 5i, 0-78 points), in `internal/stocks/day_line.go`: one Alpaca request for all listed stocks, kept until the next 5-minute bar.
- Released v0.2.0 (18 Dec 2026): B10–B15 plus the Dime-style header price (`extended` for pre-market and after-hours). Next: the VWAP check against TradingView, then Phase 2 frontend follow-ups. DB tests use `storetest.Pool(t)`. Untested live behaviour is listed in docs/PLAN.md "Live checks to run later".
