## MODIFIED Requirements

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
