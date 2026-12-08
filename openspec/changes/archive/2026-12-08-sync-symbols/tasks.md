# Tasks

## 1. CI with Postgres (B0 leftover)

- [x] 1.1 Create `.github/workflows/ci.yml` from `docs/TODO-setup-files.md`, adding a `postgres:17` service and `DATABASE_URL` so database tests run; delete `docs/TODO-setup-files.md` and its mentions in CLAUDE.md; verify the YAML parses and `make lint test` passes locally
- [x] 1.2 Tick the B0 CI subtask and set B0 to `done` in docs/PLAN.md and the plan artifact `PROG`; verify both show B0 `done · 9/9`

## 2. Alpaca client

- [x] 2.1 Add `provider.Alpaca` with `Assets(ctx)` calling `GET /v2/assets?status=active&asset_class=us_equity` (key headers, 60 s timeout, base URL from config); verify with an `httptest.Server` test covering a 200 response, a non-200 error, and invalid JSON

## 3. Sync job

- [x] 3.1 Add `job.usable` dropping `OTC` assets; verify a unit test that OTC is skipped and counted
- [x] 3.2 Add a test helper that migrates a random schema (`search_path=<schema>,public`) and drops it after, skipping when `DATABASE_URL` is unset; verify a test using it passes against local Postgres and leaves no schema behind
- [x] 3.3 Implement `job.SyncSymbols` (one transaction: safety check, `unnest` upsert, deactivate missing) with a fake asset source; verify tests for: first run fills, rerun is idempotent, changed details update, missing becomes inactive, returning symbol reactivates, type is kept, empty or truncated list writes nothing

## 4. Worker command

- [x] 4.1 Wire `go run ./cmd/worker sync-symbols` (config, store, JSON slog, job map; usage and exit 2 for unknown job; error if Alpaca keys are missing); verify `go run ./cmd/worker` prints usage and `go run ./cmd/worker nope` exits 2
- [x] 4.2 Update README usage table and docs/PLAN.md B1 "done when" (~10k → ~13k, OTC excluded); verify `make lint` passes

## 5. Done when (docs/PLAN.md B1)

- [x] 5.1 Run `go run ./cmd/worker sync-symbols` against real Alpaca; verify the log counts and `SELECT count(*) FROM symbols WHERE active` is about 13,000
- [x] 5.2 Run it again; verify the active count and `SELECT count(*) FROM symbols` are unchanged
- [x] 5.3 Tick B1 subtasks in docs/PLAN.md and the plan artifact (schedule stays open, waiting for the host decision); verify both show the new status

## Workflow follow-up

- No HTTP route in this change, so no `openapi.yaml` or Bruno update.
- Archive with `/openspec-archive-change` after review, which moves the `symbols` spec into `openspec/specs/symbols/`.
