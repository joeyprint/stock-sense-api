# Proposal

## Why

Nobody is told when the 05:30 job fails; the only sign is yesterday's prices in the app. From B8 on this job also corrects split prices, and the AI insight (B13) will run in it, so a silent failure costs more each step.

## What Changes

- Google Cloud Monitoring emails Joey when a `stocksense-daily` run fails, logs a warning or an error, or cannot be started by the scheduler.
- At most one email an hour. A good morning sends nothing.
- README gets the setup commands and what to do when the email arrives.
- No route, database or Go code change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `system`: an email when the daily job has a problem.

## Impact

- README "Deploy" section only. No deploy needed.
- Google Cloud: two notification channels (email and Slack) and one alert policy in the production project.
- Cost: free today. Google plans to charge $0.35 a month per log alert, from 1 September 2027 at the earliest (pricing page read 14 Dec 2026).
- Not affected: API, frontend, database, the job itself.
