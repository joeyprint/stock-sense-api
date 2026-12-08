# Proposal

## Why

Search (B2), stock details (B3) and the watchlist (B5) all need our own list of US stocks and ETFs. The `symbols` table exists but is empty. B1 fills it from Alpaca and keeps it current, so every later step reads from our database instead of calling the provider.

## What Changes

- New worker job `sync-symbols`, run with `go run ./cmd/worker sync-symbols`. It fetches every active US equity from Alpaca (`GET /v2/assets?status=active&asset_class=us_equity`) and upserts it into `symbols`.
- OTC symbols are excluded (decided 8 Dec 2026): our SIP market data has no OTC prices, so they would show up in search with no price or chart. About 13,260 of Alpaca's ~14,470 active assets remain.
- Symbols that drop out of the list are marked inactive, never deleted, so watchlist rows and stored bars keep their foreign keys.
- A safety check stops the job before any write if Alpaca returns a suspiciously short list, so a provider glitch cannot deactivate the whole market.
- `type` stays `unknown`; B3 fills stock or etf from Finnhub.
- First Alpaca client in `internal/provider`.

Out of scope: the 05:30 Bangkok daily schedule (waits for the host decision), the shared token-bucket limiter (B6; this job makes one request a day), Finnhub.

## Capabilities

### New Capabilities
- `symbols`: the list of tradable US stocks and ETFs we know about, where it comes from, which ones count as active, and how it stays current.

### Modified Capabilities
<!-- none: the system spec (health, auth, envelope, docs) is unchanged -->

## Impact

- Code: `internal/provider` (Alpaca client), `internal/job` (sync logic), `cmd/worker` (job dispatch). No HTTP routes, so no `openapi.yaml` or Bruno change in this step.
- Config: uses the existing `ALPACA_KEY_ID`, `ALPACA_SECRET_KEY`, `ALPACA_TRADE_URL` (default paper API) and `DATABASE_URL`.
- Database: writes to `symbols` only; no schema change.
- Provider usage: one request per run (~6.5 MB response).
- Docs: `docs/PLAN.md` B1 "done when" changes from ~10k to ~13k symbols.
