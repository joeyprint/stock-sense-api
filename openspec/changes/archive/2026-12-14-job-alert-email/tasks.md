# Tasks

No route changes, so there is no request/response to confirm and no `openapi.yaml` or Bruno update.

## 1. README (PR)

- [x] 1.1 Add to README "Deploy": the command that creates the alert policy, how the email channel is created, and what to do when the email arrives (list the runs, read the errors, run the job again). Verify: the filter, run with `gcloud logging read`, matches nothing in the last 7 days; with `INFO` in place of `WARN` it finds the known runs; no email address or project ID in the diff

## 2. Set up in production (ask the user before starting)

- [x] 2.1 Joey creates the email channel in the Google Cloud console (also added Slack)
- [x] 2.2 Create the policy with the README command. Verify: one enabled policy with every channel (email and Slack)
- [x] 2.3 Start the job once with `ALPACA_TRADE_URL=http://127.0.0.1:9`. Verify: the run is listed as failed, one email arrives within 10 minutes, and the app still shows the same prices. Result 14 Dec 2026: first error 14:43:34, email in the inbox 14:44:15
- [x] 2.4 Start the job once normally. Verify: it succeeds and none of its log lines match the alert (no email alone proves nothing within the hour after 2.3)

## 3. Done when

- [x] 3.1 A job made to fail on purpose sent an email within 10 minutes; tick B9 in `docs/PLAN-PHASE2.md` and the artifact
