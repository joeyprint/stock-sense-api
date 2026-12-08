# Tasks

## 1. Confirm the contract

- [x] 1.1 Confirm the error body, codes, `details` reasons and `X-Request-Id` behavior with the user (approved 8 Dec 2026: header on every response, codes UPPER_SNAKE_CASE)

## 2. Request id

- [ ] 2.1 Add the `withRequestID` middleware outermost in `Handler()` (reuse a valid incoming `X-Request-Id`, else `uuid.New()`), and add `requestId` to the `logRequests` line; verify with tests for a generated id, a reused `fe-1234`, and a 65-character id being replaced

## 3. Error body and codes

- [ ] 3.1 Rework `respond.go`: code constants, `{ code, message, details?, requestId, timestamp }`, `InvalidParams(w, details)`; switch `healthz` to `SERVICE_UNAVAILABLE` and `requireKey` to `AUTH_INVALID_API_KEY`; verify tests assert the full error body (code, matching `requestId`, UTC timestamp, no `details` key) for both
- [ ] 3.2 Add catch-all `/` and `/api/` handlers answering 404 `RESOURCE_NOT_FOUND`; verify a test for an unknown path inside and outside `/api/`, and that `/healthz`, `/docs`, `/api/v1/ping` still answer 200

## 4. Docs and requests

- [ ] 4.1 Update `internal/httpapi/openapi.yaml`: Error schema with the new fields and code enum, `FieldError` schema, `X-Request-Id` response header on every route, 404 on `/api/v1/ping`; verify the spec parses and `/docs` renders it
- [ ] 4.2 Update the Bruno `system` requests (docs note on the new error codes and `X-Request-Id`); verify the YAML parses
- [ ] 4.3 Update the envelope line in `docs/PLAN.md` and CLAUDE.md, and the error notes in the plan artifact `EP` list; verify they match `openapi.yaml`

## 5. Check

- [ ] 5.1 `make lint test-all` passes, and a live `curl -i` against `make dev` shows `X-Request-Id` on a 200 and the full error body on a 401 and a 404

## Workflow follow-up

- Archive the change after review, then start the `search` change (B2).
