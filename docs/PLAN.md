# Phase 1 plan: stock data (search, stock details, watchlist)

Goal: get US stock data into our own system first; dashboard, signals and the indicator helper come in Phase 2.
Order: Backend B0–B6, then Frontend F0–F5 (FE can start once B2 is done).
Sizes: S = 0.5–1 day, M = 2–3 days, L = 4–5 days.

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
| B5 | Watchlist CRUD + reorder by symbol (adding twice is not an error); backfill 2 years of daily bars on add (moved from B4); X-API-Key auth for now | S | add, remove, reorder persist across restarts |
| B6 | `GET /quotes?symbols=` via one multi-symbol SIP bars request (15 min delayed, follow `next_page_token`) + 1-month sparkline; token-bucket limiter per provider with 429 retry; structured logs; OpenAPI spec; deploy | M | 20-symbol watchlist loads in one call under 500 ms; OpenAPI ready for FE |

## Backend progress

Status: `todo` · `in progress` · `done`. Tick a box when its subtask is merged; a step is `done` when every box is ticked, including its "done when" check.
**Before building any endpoint, its request and response (params, body, example JSON, status and error codes) go to Joey for review; code starts only after approval.**
Every step that adds a route also ends with: `openapi.yaml` updated, Bruno request in `StockSense/<feature>/`, OpenSpec change archived.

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
- Moved to B6: daily 05:30 Bangkok schedule (needs the host decision)

### B2 Search API · `done`
- [x] Request/response confirmed with the user (8 Dec 2026)
- [x] OpenSpec change `error-format`: UPPER_SNAKE_CASE codes, `details`, `X-Request-Id` on every response
- [x] `pg_trgm` extension and trigram indexes on symbol and name (in migration 00001)
- [x] `avg_dollar_volume` column (`go run ./cmd/worker update-dollar-volume`, B6 schedules it after sync-symbols): 20-trading-day average of close × volume from SIP daily bars, refreshed after sync-symbols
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

### B4 Candles · `in progress`
- [x] Request/response confirmed with the user (10 Dec 2026): `range` enum, `intervalMinutes` integer, 1D = 04:00–20:00 New York
- [ ] `delayed` true while trading in any session (newest SIP minute bar ≤ 20 min old), on details too
- [ ] 1H (1-minute) and 1D (5-minute) SIP bars, cached 60 s, not stored; last good result on Alpaca failure, else 503
- [ ] 1M/6M/1Y/YTD from `daily_bars`, first bar = the `changes` reference
- [ ] `GET /api/v1/stocks/{symbol}/candles?range=` with UNIX-second times + tests
- [ ] `update-daily-bars` job for every symbol with stored bars, 100 per Alpaca call
- [ ] Done when: every range works, no duplicate or missing bars, within rate limits

### B5 Watchlist · `todo`
- [x] `watchlist_items` table (in migration 00001)
- [ ] `GET` / `POST` / `DELETE /api/v1/watchlist`, adding twice is not an error
- [ ] Backfill 2 years of SIP daily bars when a symbol is added (moved from B4)
- [ ] `PATCH /api/v1/watchlist/order`
- [ ] Tests
- [ ] Done when: add, remove, reorder persist across restarts

### B6 Quotes + ops · `todo`
- [ ] `GET /api/v1/quotes?symbols=`: one multi-symbol SIP bars request, follow `next_page_token`, 1-month sparkline
- [ ] Token-bucket limiter per provider with 429 retry
- [x] Structured request logs (slog JSON)
- [ ] OpenAPI covers every route
- [ ] Deploy (needs the host decision)
- [ ] Schedule `sync-symbols`, `update-dollar-volume` and `update-daily-bars` daily at 05:30 Bangkok (moved from B1/B2/B4)
- [ ] Done when: 20-symbol watchlist loads in one call under 500 ms

## API

| Method | Path | Returns | Cache |
|---|---|---|---|
| GET | /api/v1/stocks/search?query=nv&page=1&pageSize=10 | `{ items, page, pageSize, total, totalPages }`, items carry `inWatchlist` | none (DB) |
| GET | /api/v1/stocks/{symbol} | profile + latest price + % per range + market status | price 60 s, profile 7 d |
| GET | /api/v1/stocks/{symbol}/candles?range=1M | OHLCV bars | daily from DB, intraday 60 s |
| GET | /api/v1/quotes?symbols=AAPL,MSFT | price + % today + sparkline | 60 s |
| GET | /api/v1/watchlist | items in order | none |
| POST | /api/v1/watchlist | add `{symbol}` | – |
| DELETE | /api/v1/watchlist/{symbol} | remove | – |
| PATCH | /api/v1/watchlist/order | reorder `{symbols:[...]}` | – |

Envelope: `{ data }`; errors `{ error: { code, message, details?, requestId, timestamp } }` with UPPER_SNAKE_CASE codes (`INVALID_PARAMETER`, `AUTH_INVALID_API_KEY`, `RESOURCE_NOT_FOUND`, `INTERNAL_ERROR`, `SERVICE_UNAVAILABLE`); `details` lists bad fields as `{ field, reason }`. Every response has `X-Request-Id`. JSON keys are camelCase. Data from Alpaca or Finnhub carries `source: { provider, asOfTime, delayed }` inside `data`.

## Frontend (after B2)

| Step | What | Size |
|---|---|---|
| F0 | Next.js App Router + TS + Tailwind + lucide; tokens from the hi-fi (7 palettes 50–900, 7 type levels, 8dp spacing, Lato + Chakra Petch); OpenAPI types; TanStack Query | S |
| F1 | Base components: Button, Chip, Card, Input, Segmented, Bottom sheet, TopBar, TabBar, Navbar; loading/empty/error states | M |
| F2 | Search: mobile sheet, desktop navbar field, 250 ms debounce, recent searches, optimistic star | M |
| F3 | Stock details: price header, Lightweight Charts candles + volume, ranges 1H–YTD, company info, star; Indicator button UI only; shade pre-market and after-hours on the 1D chart (explained later in the Indicator Helper) | L |
| F4 | Watchlist on Overview: sparkline, price, ▲▼ change, refresh every 60 s while market is open | M |
| F5 | PWA manifest, Bangkok time, "SIP, 15 min delayed" label while the market is open, contrast and 48 px targets | S |

## Open decisions
- Host for the Go service (Fly.io or Render suggested; check prices).
- Neon vs Supabase.
- 1H chart range in Phase 1 (suggested yes, not stored).
- Backfill only viewed + watchlist symbols (suggested) vs all of S&P 500.
