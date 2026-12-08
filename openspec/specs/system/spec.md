# system Specification

## Purpose
Cross-cutting API behavior every feature relies on: health check, API key auth, the response envelope and machine-readable API docs.

## Requirements

### Requirement: Health check
The API SHALL expose `GET /healthz` without auth, reporting whether the API and its database are reachable.

#### Scenario: Database reachable
- **WHEN** a client calls `GET /healthz` and the database answers within 2 seconds
- **THEN** the API responds 200 with `{"data":{"status":"ok"},"meta":{...}}`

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
Every success response SHALL be `{ data, meta: { source, as_of, delayed } }` and every error SHALL be `{ error: { code, message } }`. `meta.delayed` SHALL be true whenever the data is not live: market prices come from the SIP feed at least 15 minutes old, so it is true while the US market is open, and also when stored data is served because a provider is down.

#### Scenario: Error shape
- **WHEN** any request fails
- **THEN** the body is `{"error":{"code":"<machine code>","message":"<human text>"}}`

### Requirement: API docs
The API SHALL serve its OpenAPI 3 spec at `GET /openapi.yaml` and Swagger UI at `GET /docs`, both without auth, and the spec SHALL list every route.

#### Scenario: Docs reachable with a key configured
- **WHEN** a key is configured and a client calls `GET /docs` or `GET /openapi.yaml` without a key
- **THEN** the API responds 200
