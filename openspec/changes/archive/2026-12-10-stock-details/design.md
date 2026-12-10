# Design

## Context

- All 13,263 active symbols are A-Z or `.` (longest 8) with type `unknown`; `daily_bars` is empty (checked 9 Dec 2026).
- Finnhub free `/stock/profile2` (checked 9 Dec 2026): NVDA returns `name`, `finnhubIndustry`, `logo`, `weburl`, `ipo`, `marketCapitalization` (millions USD); no sector. ETFs (SPY, GLD) return `{}` with HTTP 200. `BRK.B` answers with ticker `BRK.A` but the right logo.
- Alpaca free plan: `/v2/stocks/{symbol}/snapshot?feed=sip` is 403; `/v2/stocks/bars?timeframe=1Min&feed=sip&end=<now-15m>&sort=desc&limit=1` works and includes overnight bars (newest was 21:45 New York). `/v2/clock` gives `is_open`, `next_open`, `next_close`.
- ETF names in Alpaca: 13 of 15 well-known ETFs contain ETF/ETN/Fund/Trust; `TQQQ` and `SQQQ` ("ProShares UltraPro …") do not. `PDI` "PIMCO Dynamic Income Fund" is a closed-end fund and matches.
- `provider.Alpaca` already has `DailyBars` (paged, SIP, raw) and `getJSON`; the handler pattern and `internalError` live in `internal/httpapi/search.go`.

## Goals / Non-Goals

**Goals:**
- One handler assembles the page from four sources (DB symbol row, profile, price, daily bars) and never fails because a provider did.
- Each part lands as its own reviewed commit (see tasks.md).

**Non-Goals:**
- Clean names in search results: search keeps Alpaca names; only details uses the Finnhub name.
- Typing all 13k symbols up front (Finnhub 60/min means ~4 hours); type fills in as symbols are viewed.
- Pre/after/overnight market status labels: only what the Alpaca clock gives.
- The shared rate limiter (B6) and the nightly daily-bar job and candles route (B4).

## Decisions

### 1. Migration 00003
```sql
ALTER TABLE company_profiles
  ADD COLUMN name TEXT,
  ADD COLUMN ipo_date DATE,
  ADD COLUMN profile_found BOOLEAN NOT NULL DEFAULT TRUE,
  DROP COLUMN sector;
```
`profile_found = false` stores "Finnhub had nothing" with its `fetched_at`, so an ETF is asked once per 7 days instead of on every view. `industry` holds `finnhubIndustry`; `market_cap` stores whole dollars (millions × 1,000,000).

### 2. Type rule in Go, set in the same statement as the profile upsert
Found → `stock`. Not found → `etf` if the name matches `\b(ETF|ETN|Fund|Trust)\b` (case-insensitive) or starts with an issuer from a short list, else `unknown`. Closed-end funds such as PDI become `etf`: accepted, the type only drives a label. A profile and the type are written in one transaction.

### 3. Daily bars: backfill and refresh in the request
Read the newest stored date for the symbol. None → fetch from now − 2 years. Otherwise fetch from that date (inclusive) and upsert (`ON CONFLICT (symbol, date) DO UPDATE`). Checked on 9 Dec 2026: a daily bar's close is the official regular close (129.86 vs 129.72 for the last minute bar) but its volume includes extended hours, so today's bar keeps changing until the evening; refetching the newest day fixes it. `end` is sent as a full time (now − 15 minutes) because an end date of today gets 403. The handler runs this at most once a minute per symbol (same cache as the price), so it is one small Alpaca call per minute per viewed symbol; B4's nightly job keeps unviewed symbols current.
Alternative: return `null` changes until B4. Rejected by the user (9 Dec 2026).

### 4. In-memory caches for price and clock
A small map with expiry (60 s) keyed by symbol for the minute bar, and one entry for the clock, guarded by a mutex. No dependency. Single process, single user, so no shared cache needed.

### 5. previousClose and ranges from `daily_bars`
All references come from stored daily closes, so the handler is one query per call after the backfill: newest close before the price's session date (or on it, when the bar is at/after 16:00 New York), and the newest close on or before each range date. Computed in Go from one `SELECT date, close ... WHERE date >= today − 1 year − 7 days` (about 260 rows).

### 6. Failure handling
Each provider call has its own error path; a failure is logged with the request id and that part falls back (Decision table in the spec). Only DB errors give 500.

### 7. Finnhub client
`provider.Finnhub{baseURL, token}` with `CompanyProfile(ctx, symbol) (profile, found bool, err)`; token in the `X-Finnhub-Token` header, never the URL (keeps it out of logs). Empty object → `found = false`. Non-200 → error with status and a 200-byte body excerpt, as in `getJSON`.

## Risks / Trade-offs

- First view of a symbol makes up to 4 provider calls (~1-2 s). Fine for one user; later views hit caches.
- No rate limiter until B6: opening many new symbols within a minute could pass Finnhub's 60/min and get 429; that falls back to the stored profile or `null`.
- The 16:00 New York rule ignores early-close days (13:00); on those afternoons 1D compares to the previous day until 16:00.
