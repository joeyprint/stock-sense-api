# Proposal

## Why

Errors today are `{ error: { code, message } }` with lowercase codes (`unauthorized`, `db_unavailable`), nothing says which field was wrong, and nothing ties a failed request to its log line. B2 adds the first route with real input validation, so the error contract should be settled before more routes copy the old one.

## What Changes

- **BREAKING** Error codes become UPPER_SNAKE_CASE: `unauthorized` → `AUTH_INVALID_API_KEY`, `db_unavailable` → `SERVICE_UNAVAILABLE`. New shared codes: `INVALID_PARAMETER`, `RESOURCE_NOT_FOUND`, `INTERNAL_ERROR`.
- Error body becomes `{ error: { code, message, details?, requestId, timestamp } }`. `details` lists the bad fields as `{ field, reason }` with reason one of `REQUIRED`, `TOO_LONG`, `NOT_A_NUMBER`, `OUT_OF_RANGE`.
- Every response carries an `X-Request-Id` header: the caller's value when it sends a valid one, otherwise a new UUID. The same id is in the error body and in the request log line.
- Unknown routes answer with the JSON error `RESOURCE_NOT_FOUND` instead of Go's plain-text 404.
- Error messages never include internals (SQL, stack traces, provider bodies); those go to the log only.

No client uses the API yet (the frontend starts after B2), so the breaking codes affect nobody.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `system`: the Response envelope requirement gains the new error shape and codes; Health check and API key auth change their error codes; new requirements for request IDs and unknown routes.

## Impact

- Code: `internal/httpapi` (respond.go, server.go, tests).
- Docs: `internal/httpapi/openapi.yaml` (Error schema, `X-Request-Id` header), `docs/PLAN.md` envelope line, plan artifact.
- Bruno: `~/Documents/bruno/StockSense/system/` requests.
- Dependencies: none (Go 1.27 standard library `uuid`).
