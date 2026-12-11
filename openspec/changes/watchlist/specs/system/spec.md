## MODIFIED Requirements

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
