# Design

## Context

- `internal/httpapi/respond.go` has `OK(w, data)` and `Error(w, status, code, message)`; errors are `{ error: { code, message } }`.
- `server.go` wraps the whole mux in `logRequests` (one slog JSON line per request) and wraps `/api/` in `requireKey`.
- Unknown paths fall through to `http.ServeMux`'s plain-text 404.
- Callers of `Error`: `healthz` (`db_unavailable`) and `requireKey` (`unauthorized`). B2 search is the next caller.
- Go 1.27 ships a standard `uuid` package (`uuid.New()`), so no dependency is needed.

## Goals / Non-Goals

**Goals:**
- One place builds every error body, so codes, `requestId` and `timestamp` cannot drift between routes.
- The request id is set before any handler runs, so every response (success, error, docs) carries it.

**Non-Goals:**
- Panic recovery: Go's server already logs a panic and drops the connection; a recover middleware can come later if it is needed.
- CORS: the frontend's server side calls the API, so `Access-Control-Expose-Headers: X-Request-Id` waits until a browser calls it directly.
- `documentation_url` per error code: no per-code docs page exists yet.
- A distinct 405 code: a wrong method on a known path also gets `RESOURCE_NOT_FOUND` (see Risks).

## Decisions

### 1. Request id middleware, outermost
`withRequestID` wraps the mux outside `logRequests`. It takes the incoming `X-Request-Id` if it matches `^[A-Za-z0-9._-]{1,64}$`, otherwise `uuid.New().String()`, and sets it on the response header. `logRequests` and `Error` read it back from that header, so no context value is needed. `logRequests` adds `requestId` to its log line.
- Alternative: generate only, ignore the caller's id. Rejected: the frontend can then match its own logs to ours.
- Validating the incoming value keeps log injection and huge headers out.

### 2. `Error` reads the id from the response header
`Error(w, status, code, message)` keeps its signature and reads `w.Header().Get("X-Request-Id")`, which the middleware set before the handler ran. A second helper `InvalidParams(w, details)` writes the 400 with `details`.
- Alternative: pass `r` into `Error` to read the context. Rejected: changes every call site for a value already on `w`.
- Go 1.27 is the first release with the standard `uuid` package, so `go.mod` moves from `go 1.26` to `go 1.27` (README prerequisite too).
- Codes live as exported constants (`CodeInvalidParameter`, ...) next to `Error`, so a typo is a compile error.

### 3. JSON 404 through catch-all patterns
Register `/` on the root mux and `/api/` on the API mux, each answering `RESOURCE_NOT_FOUND`. Go 1.22 patterns prefer the more specific route, so real routes still win.

### 4. `details` omitted when empty
`Details []FieldError \`json:"details,omitempty"\``, so non-parameter errors have no `details` key (spec: Errors without details).

## Risks / Trade-offs

- [A wrong method on a known path, e.g. `POST /healthz`, now gets 404 `RESOURCE_NOT_FOUND` instead of Go's 405, because the catch-all matches first] → acceptable for a GET-heavy API; add `METHOD_NOT_ALLOWED` when write routes arrive in B5 if it matters.
- [Breaking codes] → no client exists yet; Bruno and `openapi.yaml` change in the same commit.

## Migration Plan

Code and docs change together in one commit on `develop`. Rollback: revert that commit.
