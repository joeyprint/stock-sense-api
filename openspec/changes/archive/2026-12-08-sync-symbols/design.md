# Design

## Context

- `symbols` already exists (migration 00001): `symbol` PK, `name`, `exchange`, `type` (default `unknown`), `tradable`, `fractionable`, `active`, `updated_at`. `company_profiles`, `daily_bars` and `watchlist_items` reference it by foreign key, which is why rows are never deleted.
- `cmd/worker` is a stub that prints usage; `internal/provider` and `internal/job` are empty packages.
- `config.Config` already carries `AlpacaKeyID`, `AlpacaSecretKey`, `AlpacaTradeURL` (default `https://paper-api.alpaca.markets`).
- Measured Dec 2026: one unpaginated JSON array of ~14,470 assets (~6.5 MB), 1,209 on `OTC`, no empty names, no duplicate symbols.
- Only dependencies: pgx and goose. No HTTP client library.

## Goals / Non-Goals

**Goals:**
- One run is atomic: either the whole list is applied or nothing changes.
- The sync logic is testable without Alpaca, and the database part runs against real Postgres.

**Non-Goals:**
- Scheduling, retries, and the shared rate limiter (see proposal).
- Any HTTP route.

## Decisions

### 1. Alpaca client: `net/http`, decode only the fields we store
`provider.Alpaca` with `Assets(ctx) ([]Asset, error)`, where `Asset` has `Symbol`, `Name`, `Exchange`, `Tradable`, `Fractionable`. Auth via `APCA-API-KEY-ID` / `APCA-API-SECRET-KEY` headers, a 60 s client timeout, base URL from config so tests point it at `httptest.Server`. Non-200 returns an error carrying the status and the first bytes of the body.
- Alternative: Alpaca's Go SDK. Rejected: a dependency for one GET.
- No rate limiter here: one request per run, far under 200/min. Marked in code as `shortcut: no limiter, one request per run; B6 adds the token bucket`.

### 2. Filtering is a pure function
`job.usable(assets) (kept []provider.Asset, otc int)` drops `Exchange == "OTC"`. Unit-tested without a database.

### 3. One transaction, two set-based statements
Inside a single transaction:
1. `SELECT count(*) FROM symbols WHERE active` → safety check: abort if the kept list is empty or smaller than half of that count.
2. Upsert all rows in one statement with `unnest`:
   `INSERT INTO symbols (symbol, name, exchange, tradable, fractionable, active, updated_at) SELECT ..., true, now() FROM unnest($1::text[], $2::text[], $3::text[], $4::bool[], $5::bool[]) ON CONFLICT (symbol) DO UPDATE SET name, exchange, tradable, fractionable = excluded..., active = true, updated_at = now()`. `type` is not in the column list, so it is never touched.
3. `UPDATE symbols SET active = false, updated_at = now() WHERE active AND symbol <> ALL($1)`.
- Alternative: row-by-row upserts (13k round trips, slow) or `COPY` into a temp table (more code). `unnest` sends ~13k rows in one round trip with the installed pgx.
- Update (8 Dec 2026): the three statements live in `internal/store/queries/symbols.sql` and are called through sqlc-generated functions (`CountActiveSymbols`, `UpsertSymbols`, `DeactivateMissingSymbols`); sqlc chosen over hand-written pgx calls, GORM may be revisited later.

### 4. Worker dispatch
`cmd/worker` loads config, opens the store, builds a JSON `slog` logger (same as `cmd/api`), and runs the job named in `os.Args[1]` from a small `map[string]func(...)`. Unknown or missing job → usage and exit 2. Missing Alpaca keys → error before any request.

### 5. Database tests in an isolated schema
The job test connects with `DATABASE_URL`, creates a random schema, runs the embedded migrations into it via `search_path=<schema>,public` (so `pg_trgm` from `public` still resolves), and drops the schema afterwards. It skips when `DATABASE_URL` is unset. This keeps `make test` from touching the dev `symbols` table.
- CI gets a Postgres service so these tests run there too; the missing `ci.yml` (B0 leftover) is created with it.

## Risks / Trade-offs

- [Alpaca returns a short or empty list during an incident] → safety check aborts before writing (spec: Refuse a suspicious response).
- [OTC exclusion hides some large foreign ADRs (e.g. Nestlé, Tencent)] → accepted for Phase 1; re-enable by changing the filter when an OTC price source exists.
- [6.5 MB response held in memory] → fine for a daily job; decode streams from the body.
- [Paper vs live trading URL could list different assets] → both serve the same asset master; config can switch the URL.

## Migration Plan

No schema change. First run fills the empty table. Rollback: revert the code; rows already written are valid data for later steps (or `TRUNCATE symbols` while nothing references it yet).
