# Design

## Context

The worker writes JSON logs with `level`; Cloud Run does not turn that into its own `severity` (checked 14 Dec 2026: every worker line has none). Failed runs and refused starts are logged by Google with a severity. The project has no alert policy yet. The job is retried once (`--max-retries=1`).

## Goals / Non-Goals

**Goals:**
- One rule that also covers jobs added later to `worker daily`.

**Non-Goals:**
- Alerts for API errors, uptime checks, notifications inside the app.

## Decisions

**One log alert, no Go code.** The filter:

```
(resource.type="cloud_run_job" AND resource.labels.job_name="stocksense-daily"
  AND (severity>=ERROR OR jsonPayload.level=("WARN" OR "ERROR")))
OR (resource.type="cloud_scheduler_job" AND resource.labels.job_id="stocksense-daily" AND severity>=ERROR)
```

- `jsonPayload.level` catches what the worker says, `severity` catches runs that die without saying anything.
- Alternative: send mail from the worker. Rejected: a crashed worker cannot send, and it needs a mail provider and key.
- Alternative: rename `level` to `severity` in the logger. Rejected: code and a deploy for something the filter already does.

**Email even when the retry succeeds.** The first attempt's error matches before the retry ends. Waiting for the final result would hide an unstable provider, and the README says how to check the retry.

**One email an hour, incident closed after 30 minutes.** A failed run writes several matching lines; one email is enough. Closing early lets the next morning's failure open a new incident.

**Email, plus Slack.** Joey added a Slack channel next to the email one. The policy sends to every channel of the project. Google says Slack should always have email as a second channel, because it can fail separately.

**Joey enters the email address.** The channel is created by hand in the Google Cloud console, so the address is never in the repo, a command or this chat. This also avoids the `gcloud beta` component, which is not installed.

**Test with a run that cannot change data.** Start the production job once with `ALPACA_TRADE_URL=http://127.0.0.1:9`, for that run only. `sync-symbols` calls Alpaca before it writes, so the run fails at the first step.

## Risks / Trade-offs

- [Nothing runs at all, for example the scheduler is paused] → no log, so no email. Accepted: only we can pause it. A "no successful run in 24 hours" check would need a metric alert; add it if this ever happens.
- [Email lands in spam] → the test run shows it.
- [Scheduler failure and warning paths are not triggered for real] → the filter parts are checked against existing logs; the real test covers the failed run.
- [A later job logs many harmless warnings] → at most one email an hour; fix the log level in that job.
- Rollback: delete or disable the policy. Nothing else depends on it.
