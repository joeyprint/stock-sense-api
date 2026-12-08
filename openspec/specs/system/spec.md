# system Specification

## Purpose
Cross-cutting API behavior every feature relies on: health check, API key auth, the response envelope and machine-readable API docs.

## Requirements

### Requirement: Health check
The API SHALL expose `GET /healthz` without auth, reporting whether the API and its database are reachable.

#### Scenario: Database reachable
- **WHEN** a client calls `GET /healthz` and the database answers within 2 seconds
- **THEN** the API responds 200 with `{"data":{"status":"ok"}}`

#### Scenario: Database down
- **WHEN** a client calls `GET /healthz` and the database does not answer
- **THEN** the API responds 503 with error code `db_unavailable`

### Requirement: API key auth
Every route under `/api/` SHALL require the `X-API-Key` header to match the configured key. With no key configured (local dev) the check is skipped. In prod (`APP_ENV=prod`) the API SHALL refuse to start without a key.

#### Scenario: Missing or wrong key
- **WHEN** a key is configured and a request to `/api/...` has no `X-API-Key` header or a wrong one
- **THEN** the API responds 401 with error code `unauthorized`

#### Scenario: Correct key
- **WHEN** a key is configured and a request to `/api/...` sends the matching `X-API-Key`
- **THEN** the request reaches the route

### Requirement: Response envelope
Every success response SHALL be `{ data }` and every error SHALL be `{ error: { code, message } }`, with camelCase JSON keys.

#### Scenario: Error shape
- **WHEN** any request fails
- **THEN** the body is `{"error":{"code":"<machine code>","message":"<human text>"}}`

### Requirement: Provider data source
Any part of `data` that comes from a third-party provider (Alpaca, Finnhub) SHALL carry `source: { provider, asOfTime, delayed }`; data read only from our own database has none. `delayed` SHALL be true whenever that data is not live.

#### Scenario: Delayed SIP price
- **WHEN** a response includes a price from Alpaca while the US market is open
- **THEN** that part of `data` has `source` with `provider: "alpaca"`, the time of the price in `asOfTime`, and `delayed: true`

#### Scenario: Provider down
- **WHEN** Alpaca is unreachable and the API serves the last stored price
- **THEN** its `source.delayed` is true and `asOfTime` is when that price was stored

### Requirement: API docs
The API SHALL serve its OpenAPI 3 spec at `GET /openapi.yaml` and Swagger UI at `GET /docs`, both without auth, and the spec SHALL list every route.

#### Scenario: Docs reachable with a key configured
- **WHEN** a key is configured and a client calls `GET /docs` or `GET /openapi.yaml` without a key
- **THEN** the API responds 200
