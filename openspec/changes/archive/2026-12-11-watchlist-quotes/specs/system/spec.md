## ADDED Requirements

### Requirement: Provider rate limits
Every call to Alpaca and Finnhub SHALL pass a token-bucket limiter per provider: Alpaca 200 requests a minute, Finnhub 60 a minute. A call waits for a token while its request context allows. A 429 answer SHALL wait for the provider's reset hint (`Retry-After` or `X-RateLimit-Reset`, at most 60 seconds, 1 second when absent) and retry once; a second 429 returns the error to the caller.

#### Scenario: Burst of quote calls
- **WHEN** 50 Alpaca calls start at once and the bucket is full
- **THEN** all 50 proceed without waiting, and the next calls are spaced to stay within 200 a minute

#### Scenario: Provider answers 429
- **WHEN** Finnhub answers 429 once and then 200
- **THEN** the caller gets the profile after the wait, and no error is logged

### Requirement: Daily jobs command
`go run ./cmd/worker daily` SHALL run `sync-symbols`, `update-dollar-volume` and `update-daily-bars` in that order, log each job's result, and stop with a non-zero exit at the first job that fails.

#### Scenario: All jobs pass
- **WHEN** the command runs and every job succeeds
- **THEN** it logs three results in order and exits 0

#### Scenario: A job fails
- **WHEN** `update-dollar-volume` fails
- **THEN** `update-daily-bars` does not run and the command exits non-zero
