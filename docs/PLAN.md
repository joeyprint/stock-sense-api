# Phase 1 plan: stock data (search, stock details, watchlist)

Goal: get US stock data into our own system first; dashboard, signals and the indicator helper come in Phase 2.
Order: Backend B0–B6, then Frontend F0–F4, then B7 (deploy to production), which closes Phase 1. F5 moved to Phase 2 as its first task; the app icon and manifest (PWA install) are in Phase 2 too. Agreed 11 Dec 2026. FE could start once B2 was done.
Sizes: S = 0.5–1 day, M = 2–3 days, L = 4–5 days.

### Where things stand (15 Dec 2026)
Phase 1 is closed: backend B0–B7 and frontend F0–F4 are done, and the API and the web app are in production (API v0.1.0, now v0.1.1). Work continues in Phase 2 (`docs/PLAN-PHASE2.md`). Live checks below still run when their window comes.

Locally nothing runs the daily jobs, so run `go run ./cmd/worker daily` by hand before a work session (about 25 s).

Market data: Alpaca SIP feed only (all US exchanges, matches Nasdaq), at least 15 minutes old: the free plan's limit. No IEX. While the market is open, prices are 15 minutes late and provider data carries `source.delayed: true`; once it closes the data is complete.

Data flow: Alpaca + Finnhub → Go service (sync, cache, rate limit) → PostgreSQL → REST /api/v1 → Next.js PWA.

## Backend

| Step | What | Size | Done when |
|---|---|---|---|
| B0 | Project setup: Go module, Postgres (Neon/Supabase free), goose migrations, .env, docker compose, CI | S | `make dev` works and `GET /healthz` returns 200 |
| B1 | Daily sync of all active US equities from Alpaca `/v2/assets?status=active&asset_class=us_equity` at 05:30 Bangkok; upsert into `symbols`; mark missing ones inactive (never delete); ETF flag comes from the Finnhub profile in B3; OTC excluded (no SIP prices) | M | ~13k active symbols (OTC excluded); rerun is idempotent |
| B2 | Error format first (UPPER_SNAKE_CASE codes, `details`, `X-Request-Id`). Search API with pg_trgm. Rank: exact ticker → ticker prefix → name prefix → similar name, then by 20-day average dollar volume. Return `inWatchlist`. Paged with `page` / `pageSize` (default 10, max 50) | M | "nv" returns NVDA first, under 100 ms |
| B3 | Stock details: Finnhub `/stock/profile2` cached 7 days in `company_profiles`; latest price from the newest SIP 1-minute bar at least 15 minutes old (any session); 2 years of daily bars on first view; % change for 1D/1M/6M/1Y/YTD from `daily_bars`; market status from Alpaca clock | M | `GET /stocks/NVDA` returns everything in one call; serves last stored data with `delayed: true` if a provider is down |
| B4 | Candles: 1H = 1-minute and 1D = 5-minute SIP bars (04:00–20:00 New York) ending 15 minutes ago, cached 60 s (not stored); 1M–YTD from `daily_bars`; `update-daily-bars` job after US close; `delayed` follows trading in any session; times as UNIX seconds for Lightweight Charts | L | every range works, no duplicate or missing bars, stays within rate limits |
| B5 | Watchlist list/add/remove/reorder (adding twice is not an error, at most 50, new at the end, reorder sends every symbol); backfill 2 years of daily bars on add (moved from B4) with `update-daily-bars` as safety net; X-API-Key auth for now | S | add, remove, reorder persist across restarts |
| B6 | Watchlist pagination + `quote` (price, % today, 1-month sparkline) on each item, no separate `/quotes`; token-bucket limiter per provider with 429 retry; `worker daily` command; structured logs; OpenAPI spec | M | 20-symbol watchlist loads in one call under 500 ms; OpenAPI ready for FE |
| B7 | Deploy to production (one hosted environment; local `make dev` is dev); schedule `worker daily` at 05:30 Bangkok; optional alert on the job's Warn log | M | Phone reaches the API over HTTPS and the jobs run every morning without help |

## Backend progress

Status: `todo` · `in progress` · `done`. Tick a box when its subtask is merged; a step is `done` when every box is ticked, including its "done when" check.
**Before building any endpoint, its request and response (params, body, example JSON, status and error codes) go to Joey for review; code starts only after approval.**
Every step that adds a route also ends with: `openapi.yaml` updated, Bruno request in `StockSense/<group>/`, OpenSpec change archived.

### B0 Project setup · `done`
- [x] Go module and layout: `cmd/api`, `cmd/worker`, `cmd/migrate`, `internal/*`
- [x] Config from env, `.env.example`
- [x] Postgres via docker compose (`DB_PORT` override) + goose migration for the 4 tables
- [x] `/healthz`, X-API-Key middleware, `{data}` / `{error}` envelope
- [x] Makefile (`dev`, `test`, `lint`, `build`, `migrate`)
- [x] README, OpenAPI spec + Swagger UI at `/swagger`
- [x] OpenSpec (`openspec/specs/system`) and Bruno collection (`StockSense/system`)
- [x] Done when: `make dev` works and `GET /healthz` returns 200
- [x] CI: `.github/workflows/ci.yml` (vet, gofmt, tests with Postgres, build)

### B1 Sync symbols · `done`
- [x] Decide: drop OTC symbols (no SIP prices for them)
- [x] OpenSpec spec `openspec/specs/symbols` (change archived 8 Dec 2026)
- [x] Alpaca client: `GET /v2/assets?status=active&asset_class=us_equity`
- [x] `sync-symbols` job: upsert into `symbols`, mark missing ones inactive (never delete), refuse a short list
- [x] `go run ./cmd/worker sync-symbols`
- [x] Tests with a fake Alpaca: rerun adds no duplicates, missing symbol becomes inactive
- [x] Done when: real run gave 13,263 active symbols (1,213 OTC skipped) and a rerun changed nothing (8 Dec 2026)
- Moved to B7: daily 05:30 Bangkok schedule (needs the host decision)

### B2 Search API · `done`
- [x] Request/response confirmed with the user (8 Dec 2026)
- [x] OpenSpec change `error-format`: UPPER_SNAKE_CASE codes, `details`, `X-Request-Id` on every response
- [x] `pg_trgm` extension and trigram indexes on symbol and name (in migration 00001)
- [x] `avg_dollar_volume` column (`go run ./cmd/worker update-dollar-volume`, B7 schedules it after sync-symbols): 20-trading-day average of close × volume from SIP daily bars, refreshed after sync-symbols
- [x] Ranking query: exact ticker → ticker prefix → name prefix → similar name, then dollar volume
- [x] `inWatchlist` flag in each result
- [x] `GET /api/v1/stocks/search?query=&page=&pageSize=` returning `{ items, page, pageSize, total, totalPages }`; 400 `INVALID_PARAMETER` on bad input
- [x] Tests
- [x] Done when: "nv" returns NVDA first in 21 ms at the API; "nvidea" finds NVDA (73 ms); "app" returns APP first (8 Dec 2026)

### B3 Stock details · `done`
- [x] Request/response confirmed with the user (9 Dec 2026)
- [x] Finnhub client `/stock/profile2`; `company_profiles` cached 7 days (also remembers "no profile"); migration 00003
- [x] `symbols.type`: stock if Finnhub has a profile, etf if not and the name has ETF/ETN/Fund/Trust or an ETF issuer, else unknown
- [x] Latest price from the newest SIP 1-minute bar at least 15 minutes old, any session; Alpaca clock for market status
- [x] 2 years of SIP daily bars on first view, topped up on later views (moved from B4)
- [x] % change for 1D/1M/6M/1Y/YTD from `daily_bars`
- [x] Serve stored data with `delayed: true` when a provider is down
- [x] `GET /api/v1/stocks/{symbol}` + tests
- [x] Done when: `GET /stocks/NVDA` returns everything in one call; SPY and TQQQ come back as etf

### B4 Candles · `done`
- [x] Request/response confirmed with the user (10 Dec 2026): `range` enum, `intervalMinutes` integer, 1D = 04:00–20:00 New York
- [x] `delayed` true while trading in any session (newest SIP minute bar ≤ 20 min old), on details too
- [x] 1H (1-minute) and 1D (5-minute) SIP bars, cached 60 s, not stored; last good result on Alpaca failure, else 503
- [x] 1M/6M/1Y/YTD from `daily_bars`, first bar = the `changes` reference
- [x] `GET /api/v1/stocks/{symbol}/candles?range=` with UNIX-second times + tests
- [x] `update-daily-bars` job for every symbol with stored bars, 100 per Alpaca call
- [x] Done when: every range works, no duplicate or missing bars, within rate limits (10 Dec 2026: all six ranges 200, sorted and unique, 1D 82 bars 04:00–10:45 New York with none missing, daily first close = `changes` reference, repeat calls 2–5 ms from cache)

### B5 Watchlist · `done`
Plan: OpenSpec change `watchlist` (approved 11 Dec 2026). No `note` in the API; `{ items }` shape so B6 can add `quote`.
- [x] `watchlist_items` table (in migration 00001)
- [x] `GET` / `POST` / `DELETE /api/v1/watchlist`: adding twice answers 200, new stocks at the end, at most 50 (409 `WATCHLIST_FULL`), inactive stocks stay with `active: false`
- [x] Backfill 2 years of SIP daily bars when a symbol is added (moved from B4); a failure still adds and logs
- [x] `PATCH /api/v1/watchlist/order`: must list every symbol once, else 400 `MISMATCH`
- [x] `update-daily-bars` backfills watchlist stocks that have no bars (safety net)
- [x] Tests
- [x] Done when: add, remove, reorder persist across restarts. Passed 11 Dec 2026: AMZN (never viewed) added 201 with 501 daily bars in 1.2 s; reorder SPY, AMZN, NVDA, AAPL; remove NVDA; after an API restart the list was SPY, AMZN, AAPL in the same order; no warnings; `make lint test-all` passes

### B6 Quotes + ops · `done`
Plan: OpenSpec change `watchlist-quotes` (approved 11 Dec 2026). Pagination like search; `quote` only for the page; one `source` in `data`; POST and PATCH answer with quotes.
- [x] Agree request/response (pagination, `quote`, `source`)
- [x] Token-bucket limiter per provider (`golang.org/x/time/rate`) with 429 retry: one bucket per provider for the whole process, burst = per-minute limit
- [x] `stocks` quotes for many symbols: parallel minute bars through the details cache, one multi-symbol daily top-up a minute
- [x] `GET /api/v1/watchlist?page=&pageSize=` with `quote` on each item (default 10, max 50); POST and PATCH answer with quotes; replaces the planned `/quotes` route. Live 11 Dec 2026, 20 stocks: 0.41 s when the 60 s cache has expired but Alpaca connections are open, 1.05 s on the first load after a restart (new TLS connections, ~0.5 s each from Bangkok), 15 ms cached
- [x] `go run ./cmd/worker daily` runs sync-symbols, update-dollar-volume, update-daily-bars in order, stopping at the first failure. Live 11 Dec 2026: 23 s (13,282 symbols, 13,265 dollar volumes, 23 daily bars)
- [x] Structured request logs (slog JSON)
- [x] OpenAPI covers every route (checked 11 Dec 2026)
- [x] Done when: 20-symbol watchlist loads in one call under 500 ms while Alpaca connections are open (criterion agreed 11 Dec 2026). Passed 11 Dec 2026 from Bangkok: 0.31 and 0.33 s after the 60 s cache expired, 15 ms cached, every item quoted, no warnings; `make lint test-all` passes. A load that has to open new connections (first after a restart, and once after a 62 s gap) took about 1 s; live check 13 re-measures from the B7 host

### B7 Deploy · `done`
- [x] Choose host for the Go service and Postgres: Google Cloud Run + Neon Postgres 18, both in Singapore (13 Dec 2026)
- [x] Deploy to production with `make deploy` (one environment; local `make dev` stays dev). Live 13 Dec 2026 as v0.1.0: `/api/v1/ping` answers 200 with the key and 401 without it, search "nv" returns NVDA first. From Bangkok: search about 0.2 s, first request after 22 idle minutes 0.85 s with Neon awake, and 1.7–2.4 s in real use when both the API and Neon had to start (14 Dec). `/healthz` is blocked by Cloud Run from outside (404)
- [x] Schedule `worker daily` at 05:30 Bangkok (moved from B1/B2/B4/B6): Cloud Scheduler starts the Cloud Run job; one manual trigger through the scheduler succeeded 13 Dec 2026
- [x] Alert when the job logs that watchlist stocks still have no daily bars: done as B9 (Phase 2), 14 Dec 2026
- [x] Done when: the phone reaches the API over HTTPS and the jobs run every morning without help. Phone over HTTPS passed 13 Dec 2026; the 05:30 job ran without help on 14 and 15 Dec 2026 (15 Dec: 30 s, exit 0, no warnings)

## Live checks to run later

Things tests cover but real data has not shown yet. Thai times are for US winter (EST, until 13 Mar 2027); from 14 Mar 2027 (US daylight saving) they are one hour earlier. Ask Claude to run one when its window comes. Status: **pass**, **fail** or **todo**.

| # | Check | When (Thai time) | Needs | Status | Result |
|---|---|---|---|---|---|
| 1 | `delayed: true` during after-hours with the market clock closed | 04:15–08:00, Tue–Sat | B4 round 1 (done) | pass | 18 Dec 07:30 (Thu 19:30 New York): NVDA and SPY price bar 19:15, clock closed with `nextOpen` 09:30 Friday, `delayed: true` on details and 1H |
| 2 | `delayed: true` during overnight trading | 09:15–15:45, Mon–Fri | B4 round 1 (done) | pass | 11 Dec 14:45: NVDA price bar 02:30 New York, clock closed, `delayed: true` on details and candles |
| 3 | `delayed: false` on the weekend (no trading since Friday 20:00 New York) | Sat 08:20 – Mon 08:00 | B4 round 1 (done) | pass | 12 Dec 10:09 (Fri 22:09 New York): NVDA and SPY last bar 19:59 Friday, `delayed: false` on details, 1H, 1D, 1M and watchlist; clock `nextOpen` Monday |
| 4 | `1D` candles start a new day at pre-market (first bar 04:00 New York) | 16:15–21:30, Mon–Fri | B4 round 3 (done) | pass | 11 Dec 16:42 (04:42 New York): NVDA and SPY show only 11 Dec, 6 five-minute bars 04:00–04:25, no gaps, `delayed: true`; details 1D compares with the 10 Dec close |
| 5 | `1D` candles during overnight show the previous day 04:00–20:00 only | 09:15–15:45, Mon–Fri | B4 round 3 (done) | pass | 11 Dec 14:45: 192 five-minute bars, 10 Dec 04:00–19:55 New York, no gaps, no overnight bars |
| 6 | `1H` candles during overnight | 09:15–15:45, Mon–Fri | B4 round 3 (done) | pass | 11 Dec 14:45: 60 one-minute bars 01:31–02:30 New York, `delayed: true` |
| 7 | Half-day session: `1D` on the 13:00 New York early close | after 25 Dec 2026 01:15 (24 Dec New York, confirmed on the Alpaca calendar); later ones: check `/v2/calendar` | B4 round 3 (done) | todo | |
| 8 | `update-daily-bars` rewrites the previous day's volume on the next run | two mornings in a row after the job is scheduled | B4 round 4, B7 schedule | pass | Runs at 05:30 without help on 14, 15, 16, 17 and 18 Dec, all exit 0. 15 Dec: `barsChanged=21`, only the new 14 Dec bars (05:30 is 17:30 New York, after-hours volume still missing). 16 Dec: 63 (21 new 15 Dec bars, 42 older rows rewritten). 17 and 18 Dec: 39 each (21 new, 18 rewritten). Counts from the job log, the stored volumes were not compared one by one |
| 9 | Finnhub 429 (more than 60 new symbols a minute): stored profile served, `profile: null` otherwise | any time | best after the B6 rate limiter | pass | 14 Dec: Finnhub itself answered 429 after 59 calls, with `x-ratelimit-reset` 52 s ahead. The app, run against a local server replaying that 429 (not Finnhub): NVDA kept its 8-day-old profile, TSLA got `profile: null` with price and changes, AAPL got its profile on the retry. All answered 200 but only after about 54 s, because the app waits for the reset even when a stored profile exists |
| 10 | Swagger UI at `/swagger` looks right in a browser | any time | Chrome extension connected | pass | 14 Dec, headless Chrome: page renders, all 9 operations in 4 groups, Authorize button and schemas shown; `Try it out` not clicked |
| 11 | Search "nvidea" stays under 100 ms as `symbols` grows | after each `sync-symbols` growth | none | pass | 11 Dec, 13,263 symbols: first call 100 ms (cold), then 44–72 ms, NVDA first; rerun after growth |
| 12 | `1H` candles during after-hours | 04:15–08:00, Tue–Sat | B4 round 3 (done) | pass | 18 Dec 07:30 (Thu 19:30 New York): 1-minute bars 18:16–19:15, `delayed: true`. NVDA 60 bars, no gaps; SPY 57 bars, 3 minutes missing because nothing traded in them (Alpaca makes no bar for a minute without trades) |
| 13 | 20-stock watchlist page under 500 ms with a cold cache, measured from the production host (new connections are much cheaper near Alpaca than from Bangkok) | any time after deploy | B7 | pass | Accepted by Joey 14 Dec: about 700 ms is fine, the 500 ms limit no longer applies here. 13 Dec from production: 528, 532 and 773 ms on the server (0.67–1.07 s seen from Bangkok) after the 60 s cache expired, about 50 ms cached, every item quoted. 11 Dec from Bangkok: 0.31–0.33 s with open connections, about 1 s when connections had to be opened |
| 14 | AI insights: after the 05:30 run every eligible watchlist stock and the market have one before 06:00 (B13) | 06:00, Tue–Sat, after the v0.2.0 deploy | `GEMINI_API_KEY` in Secret Manager | todo | |
| 15 | Gemini free tier holds for a week: no 429 in the `ai-insight` logs, and the daily limit of Flash-Lite is known (B13) | first week after v0.2.0 | #14 | todo | |

## API

| Method | Path | Returns | Cache |
|---|---|---|---|
| GET | /api/v1/stocks/search?query=nv&page=1&pageSize=10 | `{ items, page, pageSize, total, totalPages }`, items carry `inWatchlist` | none (DB) |
| GET | /api/v1/stocks/{symbol} | profile + latest price + % per range + market status | price 60 s, profile 7 d |
| GET | /api/v1/stocks/{symbol}/candles?range=1M | OHLCV bars | daily from DB, intraday 60 s |
| GET | /api/v1/watchlist?page=1&pageSize=10 | `{ items, page, pageSize, total, totalPages }` in order; B6 adds `quote` (price + % today + sparkline) to each and `source` | list none, quote 60 s |
| POST | /api/v1/watchlist | add `{symbol}`: 201 new, 200 already there | – |
| DELETE | /api/v1/watchlist/{symbol} | remove, 204 | – |
| PATCH | /api/v1/watchlist/order | reorder `{symbols:[...]}` | – |

Envelope: `{ data }`; errors `{ error: { code, message, details?, requestId, timestamp } }` with UPPER_SNAKE_CASE codes (`INVALID_PARAMETER`, `AUTH_INVALID_API_KEY`, `RESOURCE_NOT_FOUND`, `INTERNAL_ERROR`, `SERVICE_UNAVAILABLE`); `details` lists bad fields as `{ field, reason }`. Every response has `X-Request-Id`. JSON keys are camelCase. Data from Alpaca or Finnhub carries `source: { provider, asOfTime, delayed }` inside `data`.

## Frontend (after B2)

| Step | What | Size |
|---|---|---|
| F0 | Next.js App Router + TS + Tailwind + lucide; tokens from the hi-fi (7 palettes 50–900, 7 type levels, 8dp spacing, Lato + Chakra Petch); OpenAPI types; TanStack Query | S |
| F1 | Base components: Button, Chip, Card, Input, Segmented, Bottom sheet, TopBar, TabBar, Navbar; loading/empty/error states | M |
| F2 | Search: mobile sheet, desktop navbar field, 250 ms debounce, recent searches, optimistic star | M |
| F3 | Stock details: price header, Lightweight Charts candles + volume, ranges 1H–YTD, company info, star; Indicator button UI only; shade pre-market and after-hours on the 1D chart (explained later in the Indicator Helper) | L |
| F4 | Watchlist on Overview: sparkline, price, ▲▼ change, refresh every 60 s while market is open; inactive row grey with "หยุดซื้อขาย", opens a remove sheet instead of details; "—" while `quote` is null. Infinite scroll by `page` (10 a page); after a delete reload loaded pages (later items move up one); new stocks go to the end; refresh only visible pages; reorder mode loads `pageSize=50` first | M |
| F5 | Moved to Phase 2, first task: Bangkok time, "ล่าช้า 15 นาที" label while the market is open, contrast and 48 px targets | S |

## Open decisions
- 1H chart range in Phase 1 (suggested yes, not stored).
- Backfill only viewed + watchlist symbols (suggested) vs all of S&P 500.
