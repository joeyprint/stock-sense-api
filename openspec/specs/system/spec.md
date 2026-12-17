# system Specification

## Purpose
Cross-cutting API behavior every feature relies on: health check, API key auth, CORS, the response envelope and machine-readable API docs.

## Requirements

### Requirement: Health check
The API SHALL expose `GET /healthz` without auth, reporting whether the API and its database are reachable.

#### Scenario: Database reachable
- **WHEN** a client calls `GET /healthz` and the database answers within 2 seconds
- **THEN** the API responds 200 with `{"data":{"status":"ok"}}`

#### Scenario: Database down
- **WHEN** a client calls `GET /healthz` and the database does not answer
- **THEN** the API responds 503 with error code `SERVICE_UNAVAILABLE`

### Requirement: API key auth
Every route under `/api/` SHALL require the `X-API-Key` header to match the configured key. With no key configured (local dev) the check is skipped. In prod (`APP_ENV=prod`) the API SHALL refuse to start without a key.

#### Scenario: Missing or wrong key
- **WHEN** a key is configured and a request to `/api/...` has no `X-API-Key` header or a wrong one
- **THEN** the API responds 401 with error code `AUTH_INVALID_API_KEY`, the same code for both cases

#### Scenario: Correct key
- **WHEN** a key is configured and a request to `/api/...` sends the matching `X-API-Key`
- **THEN** the request reaches the route

### Requirement: CORS
The API SHALL let browsers call it from the origins listed in `CORS_ALLOWED_ORIGINS` (comma-separated). A response to an allowed origin SHALL carry `Access-Control-Allow-Origin: <that origin>` and `Access-Control-Expose-Headers: X-Request-Id`. A preflight (`OPTIONS` with `Access-Control-Request-Method`) SHALL get 204 without the API key check, since browsers do not send `X-API-Key` on a preflight. Any other origin SHALL get no CORS headers.

#### Scenario: Preflight from an allowed origin
- **WHEN** a key is configured and the browser sends a preflight from an allowed origin without `X-API-Key`
- **THEN** the API responds 204 with `Access-Control-Allow-Origin`, `Access-Control-Allow-Methods: GET, POST, PATCH, DELETE, OPTIONS` and `Access-Control-Allow-Headers: Content-Type, X-API-Key`

#### Scenario: Request from an allowed origin
- **WHEN** a request comes from an allowed origin, whatever its status
- **THEN** the response carries `Access-Control-Allow-Origin` and exposes `X-Request-Id`

#### Scenario: Origin not allowed
- **WHEN** a request or preflight comes from an origin not in the list
- **THEN** the response has no `Access-Control-*` headers

### Requirement: Response envelope
Every success response SHALL be `{ data }` and every error SHALL be `{ error: { code, message, details?, requestId, timestamp } }`, with camelCase JSON keys. `code` SHALL be UPPER_SNAKE_CASE and stable for clients to branch on; `message` is human text; `timestamp` is UTC RFC 3339. Messages SHALL NOT expose internals such as SQL, stack traces or provider response bodies.

#### Scenario: Error shape
- **WHEN** any request fails
- **THEN** the body is `{"error":{"code":"<UPPER_SNAKE_CASE>","message":"<human text>","requestId":"<same as X-Request-Id>","timestamp":"<UTC RFC 3339>"}}`

#### Scenario: Internal failure
- **WHEN** a route fails because of our own code or database
- **THEN** the API responds 500 with code `INTERNAL_ERROR` and a generic message, and the cause appears only in the log

### Requirement: Provider data source
Any part of `data` that comes from a third-party provider (Alpaca, Finnhub) SHALL carry `source: { provider, asOfTime, delayed }`; data read only from our own database has none. `delayed` SHALL be true whenever that data is not live.

#### Scenario: Delayed SIP price
- **WHEN** a response includes a price from Alpaca while the US market is open
- **THEN** that part of `data` has `source` with `provider: "alpaca"`, the time of the price in `asOfTime`, and `delayed: true`

#### Scenario: Provider down
- **WHEN** Alpaca is unreachable and the API serves the last stored price
- **THEN** its `source.delayed` is true and `asOfTime` is when that price was stored

### Requirement: API docs
The API SHALL serve its OpenAPI 3 spec at `GET /openapi.yaml` and Swagger UI at `GET /swagger`, both without auth, and the spec SHALL list every route.

#### Scenario: Docs reachable with a key configured
- **WHEN** a key is configured and a client calls `GET /swagger` or `GET /openapi.yaml` without a key
- **THEN** the API responds 200

### Requirement: Invalid parameters
A request with a missing or malformed parameter SHALL get 400 with code `INVALID_PARAMETER` and a `details` array listing every bad field as `{ field, reason }`. `field` uses the parameter name as the client sent it; `reason` is one of `REQUIRED`, `TOO_LONG`, `NOT_A_NUMBER`, `OUT_OF_RANGE`, `INVALID_FORMAT`, `MISMATCH`.

#### Scenario: Two bad fields
- **WHEN** a client sends a request where `query` is missing and `pageSize` is `abc`
- **THEN** the API responds 400 with code `INVALID_PARAMETER` and `details` `[{"field":"query","reason":"REQUIRED"},{"field":"pageSize","reason":"NOT_A_NUMBER"}]`

#### Scenario: Errors without details
- **WHEN** an error is not about request parameters
- **THEN** the error body has no `details` key

#### Scenario: Wrong format
- **WHEN** a path parameter has characters it may not contain
- **THEN** its detail has reason `INVALID_FORMAT`

#### Scenario: List does not match
- **WHEN** a list in the body must match stored data and does not
- **THEN** its detail has reason `MISMATCH`

### Requirement: Request ID
Every response SHALL carry an `X-Request-Id` header. When the request sends an `X-Request-Id` of 1 to 64 characters from `A-Z a-z 0-9 - _ .`, the API SHALL reuse it; otherwise it SHALL generate a new UUID. The same id SHALL appear as `requestId` in any error body and in the request's log line.

#### Scenario: Generated id
- **WHEN** a request has no `X-Request-Id` header
- **THEN** the response has an `X-Request-Id` header holding a new UUID, and the request log line has the same `requestId`

#### Scenario: Caller's id reused
- **WHEN** a request sends `X-Request-Id: fe-1234`
- **THEN** the response header is `X-Request-Id: fe-1234` and an error body, if any, has `"requestId":"fe-1234"`

#### Scenario: Unsafe id replaced
- **WHEN** a request sends an `X-Request-Id` longer than 64 characters or with other characters
- **THEN** the API ignores it and generates a new UUID

### Requirement: Unknown routes
A request that matches no route SHALL get the JSON error 404 `RESOURCE_NOT_FOUND`, inside and outside `/api/`.

#### Scenario: Unknown path
- **WHEN** a client calls `GET /api/v1/nothing-here` with a valid key
- **THEN** the API responds 404 with code `RESOURCE_NOT_FOUND` in the standard error body

### Requirement: Provider rate limits
Every call to Alpaca and Finnhub SHALL pass a token-bucket limiter per provider: Alpaca 200 requests a minute, Finnhub 60 a minute. A call waits for a token while its request context allows. A 429 answer SHALL wait for the provider's reset hint (`Retry-After` or `X-RateLimit-Reset`, at most 60 seconds, 1 second when absent) and retry once; a second 429 returns the error to the caller.

#### Scenario: Burst of quote calls
- **WHEN** 50 Alpaca calls start at once and the bucket is full
- **THEN** all 50 proceed without waiting, and the next calls are spaced to stay within 200 a minute

#### Scenario: Provider answers 429
- **WHEN** Finnhub answers 429 once and then 200
- **THEN** the caller gets the profile after the wait, and no error is logged

### Requirement: Daily jobs command
`go run ./cmd/worker daily` SHALL run `sync-symbols`, `update-dollar-volume`, `update-daily-bars` and `ai-insight` in that order, log each job's result, and stop with a non-zero exit at the first job that fails. `ai-insight` does not fail on AI errors (see the `insights` capability), so the daily bars are never held back by the AI.

#### Scenario: All jobs pass
- **WHEN** the command runs and every job succeeds
- **THEN** it logs four results in order and exits 0

#### Scenario: A job fails
- **WHEN** `update-dollar-volume` fails
- **THEN** `update-daily-bars` and `ai-insight` do not run and the command exits non-zero

#### Scenario: AI down
- **WHEN** every AI call of `ai-insight` fails
- **THEN** the command still exits 0 and the error log triggers the email

### Requirement: Email when the daily job has a problem
In production, the operator SHALL get an email within 10 minutes when a run of the daily job fails, when it logs a warning or an error, or when the scheduler cannot start it. There SHALL be at most one email an hour. The email address SHALL NOT be in the repository.

#### Scenario: A job fails
- **WHEN** Alpaca refuses every call and the run ends as failed
- **THEN** one email arrives within 10 minutes, even though both attempts logged an error

#### Scenario: Crash without an error log
- **WHEN** the run is stopped by its time limit or crashes before it can log
- **THEN** the email still arrives, because the run is recorded as failed

#### Scenario: Warning in a successful run
- **WHEN** the run succeeds but logs that watchlist stocks still have no daily bars
- **THEN** an email arrives

#### Scenario: Scheduler cannot start the job
- **WHEN** the 05:30 start is refused, for example because a permission was removed
- **THEN** an email arrives

#### Scenario: Normal morning
- **WHEN** the run succeeds without warnings
- **THEN** no email is sent

### Requirement: Graceful shutdown
When the API is told to stop (SIGTERM or interrupt), it SHALL stop accepting new connections, let running requests finish for up to 8 seconds, and only then close the database and exit.

#### Scenario: Request running at shutdown
- **WHEN** the API receives SIGTERM while a request that needs 1 more second is running
- **THEN** that request gets its full response and the process exits 0 afterwards

#### Scenario: Request slower than the limit
- **WHEN** a request is still running 8 seconds after SIGTERM
- **THEN** the API stops waiting and exits with an error in the log

### Requirement: Migrations before release
A production deploy SHALL apply pending database migrations before the new API version receives traffic. When a migration fails, the previous version SHALL keep serving.

#### Scenario: Migration succeeds
- **WHEN** a deploy includes a new migration and it succeeds
- **THEN** the new API version is released after it

#### Scenario: Migration fails
- **WHEN** a migration fails during a deploy
- **THEN** the deploy stops with an error and the previous API version still answers requests

### Requirement: Scheduled daily jobs
In production the `daily` worker command SHALL run every day at 05:30 Asia/Bangkok without anyone starting it, and a failed run SHALL be recorded as failed.

#### Scenario: Morning run
- **WHEN** the clock reaches 05:30 in Bangkok
- **THEN** the `daily` command runs against the production database and its result is recorded

#### Scenario: Run fails
- **WHEN** one of the daily jobs fails on every attempt
- **THEN** the run is listed as failed with its log, and the next morning's run still starts

### Requirement: Production secrets
Production keys and the database URL SHALL be read from a managed secret store when the process starts. They SHALL NOT be in the repository, the container image or the deploy output.

#### Scenario: Image has no secrets
- **WHEN** the image is built from a working folder that contains `.env`
- **THEN** the image contains neither that file nor its values

#### Scenario: Secret missing
- **WHEN** a deploy refers to a secret that does not exist
- **THEN** the deploy fails and the previous version keeps serving
