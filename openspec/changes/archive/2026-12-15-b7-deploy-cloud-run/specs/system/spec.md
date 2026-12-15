# Spec Delta

## ADDED Requirements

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
