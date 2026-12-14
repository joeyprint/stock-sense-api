# Spec Delta

## ADDED Requirements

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
