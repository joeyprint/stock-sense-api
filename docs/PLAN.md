# Phase 1 plan: stock data (search, stock details, watchlist)

Goal: get US stock data into our own system first; dashboard, signals and the indicator helper come in Phase 2.
Order: Backend B0–B6, then Frontend F0–F5 (FE can start once B2 is done).
Sizes: S = 0.5–1 day, M = 2–3 days, L = 4–5 days.

Data flow: Alpaca + Finnhub → Go service (sync, cache, rate limit) → PostgreSQL → REST /api/v1 → Next.js PWA.

## Backend

| Step | What | Size | Done when |
|---|---|---|---|
| B0 | Project setup: Go module, Postgres (Neon/Supabase free), goose migrations, .env, docker compose, CI | S | `make dev` works and `GET /healthz` returns 200 |
| B1 | Daily sync of all active US equities from Alpaca `/v2/assets?status=active&asset_class=us_equity` at 05:30 Bangkok; upsert into `symbols`; mark missing ones inactive (never delete); ETF flag comes from the Finnhub profile in B3 | M | ~10k symbols in the table; job is idempotent |
| B2 | Search API with pg_trgm. Rank: exact ticker → ticker prefix → name prefix → similar name. Return `in_watchlist`. Limit 10 | S | "nv" returns NVDA first, under 100 ms |
| B3 | Stock details: Finnhub `/stock/profile2` cached 7 days in `company_profiles`; Alpaca IEX snapshot for price; % change for 1D/1M/6M/1Y/YTD from `daily_bars`; market status from Alpaca clock | M | `GET /stocks/NVDA` returns everything in one call; serves last stored data with `delayed: true` if a provider is down |
| B4 | Candles: backfill 2 years of daily bars on first view or watchlist add; update after US close; 1H/1D ranges use 1- or 5-minute IEX bars cached 60 s (not stored); 1M–YTD from `daily_bars`; times as UNIX seconds for Lightweight Charts | L | every range works, no duplicate or missing bars, stays within rate limits |
| B5 | Watchlist CRUD + reorder by symbol (adding twice is not an error); X-API-Key auth for now | S | add, remove, reorder persist across restarts |
| B6 | `GET /quotes?symbols=` via Alpaca multi-snapshot + 1-month sparkline; token-bucket limiter per provider with 429 retry; structured logs; OpenAPI spec; deploy | M | 20-symbol watchlist loads in one call under 500 ms; OpenAPI ready for FE |

## API

| Method | Path | Returns | Cache |
|---|---|---|---|
| GET | /api/v1/search?q=nv&limit=10 | matches + in_watchlist | none (DB) |
| GET | /api/v1/stocks/{symbol} | profile + latest price + % per range + market status | price 30 s, profile 7 d |
| GET | /api/v1/stocks/{symbol}/candles?range=1M | OHLCV bars | daily from DB, intraday 60 s |
| GET | /api/v1/quotes?symbols=AAPL,MSFT | price + % today + sparkline | 30 s |
| GET | /api/v1/watchlist | items in order | none |
| POST | /api/v1/watchlist | add `{symbol}` | – |
| DELETE | /api/v1/watchlist/{symbol} | remove | – |
| PATCH | /api/v1/watchlist/order | reorder `{symbols:[...]}` | – |

Envelope: `{ data, meta: { source, as_of, delayed } }`; errors `{ error: { code, message } }`.

## Frontend (after B2)

| Step | What | Size |
|---|---|---|
| F0 | Next.js App Router + TS + Tailwind + lucide; tokens from the hi-fi (7 palettes 50–900, 7 type levels, 8dp spacing, Lato + Chakra Petch); OpenAPI types; TanStack Query | S |
| F1 | Base components: Button, Chip, Card, Input, Segmented, Bottom sheet, TopBar, TabBar, Navbar; loading/empty/error states | M |
| F2 | Search: mobile sheet, desktop navbar field, 250 ms debounce, recent searches, optimistic star | M |
| F3 | Stock details: price header, Lightweight Charts candles + volume, ranges 1H–YTD, company info, star; Indicator button UI only | L |
| F4 | Watchlist on Overview: sparkline, price, ▲▼ change, refresh every 60 s while market is open | M |
| F5 | PWA manifest, Bangkok time, IEX source label, contrast and 48 px targets | S |

## Open decisions
- Host for the Go service (Fly.io or Render suggested; check prices).
- Neon vs Supabase.
- 1H chart range in Phase 1 (suggested yes, not stored).
- Backfill only viewed + watchlist symbols (suggested) vs all of S&P 500.
