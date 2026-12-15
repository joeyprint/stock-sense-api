# Proposal

## Why

The API only runs on the developer's machine, so the phone cannot reach it and `worker daily` runs only when someone remembers it. Plan step B7 puts one production environment online and runs the morning jobs without help. F5 (PWA on the phone) waits for it.

## What Changes

- The API runs on Google Cloud Run in Singapore (`asia-southeast1`) over HTTPS, scaling from 0 to 1 instance. The database is the existing Neon Free project in Singapore (Postgres 18). Host, region and database were chosen by the user on 13 Dec 2026.
- One container image holds `api`, `worker` and `migrate`.
- `make deploy` builds the image, runs migrations, updates the daily job, then releases the API, stopping at the first failure. It is run by hand from a committed tree.
- `worker daily` runs every day at 05:30 Bangkok as a Cloud Run Job started by Cloud Scheduler.
- Settings come from Secret Manager (five secrets, already stored). The service runs as its own account that can read those secrets and nothing else.
- The API finishes running requests before it exits. Today the process exits as soon as shutdown starts, which cuts them off; Cloud Run stops instances often.
- CI tests on Postgres 18, the production version. Local Postgres stays on 17.
- Not in this change: the web app and how it is locked (frontend repo), deploy from CI, a custom domain, an alert when the morning job fails, backups beyond Neon Free's 6 hours.

No route, request or response changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `system`: adds graceful shutdown, migrations before release, the daily schedule, and where production secrets live.

## Impact

- Code: `cmd/api/main.go` (shutdown), new `Dockerfile` and `.dockerignore`, `Makefile` (`deploy`), `.github/workflows/ci.yml`.
- Local `.env` gains `GCP_PROJECT` and `CLOUDSDK_ACTIVE_CONFIG_NAME`, so deploys use the right Google account and the project ID stays out of the public repo.
- Google Cloud: one Artifact Registry repository, one service account, one Cloud Run service, two Cloud Run jobs, one Scheduler job.
- Cost: expected about $0 a month. A 150 THB monthly spend cap on Cloud Run and a 50 THB alert are in place.
- Docs: README, CLAUDE.md, `docs/PLAN.md`, the plan artifact.
