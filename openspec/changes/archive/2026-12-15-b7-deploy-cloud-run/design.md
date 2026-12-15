# Design

## Context

See proposal.md for why. Already in place on 13 Dec 2026: a Google Cloud project with billing, the Run, Build, Artifact Registry, Secret Manager and Scheduler APIs, five secrets (`API_KEY`, `DATABASE_URL`, `ALPACA_KEY_ID`, `ALPACA_SECRET_KEY`, `FINNHUB_API_KEY`), and an empty Neon database. Migrations, all tests and a copy of the dev data ran on Postgres 18 without changes.

Constraints that shape the design:
- The provider rate limiters and the quote cache live in process memory.
- Neon Free sleeps after 5 idle minutes and includes 100 compute hours a month (about 400 hours at the smallest size).
- Cloud Run sends SIGTERM and kills the process 10 seconds later.
- The repository is public.

## Goals / Non-Goals

**Goals:**
- One command deploys, in a safe order, and can be repeated.
- Nothing runs, and nothing is billed, while nobody uses the app.

**Non-Goals:**
- Zero-wait first request after idle.
- Staging, infrastructure as code, deploy from CI.

## Decisions

1. **API and database both in Singapore.** A page makes several queries, so the two must be close. Singapore is near the user, which makes search and the 1M–YTD charts fast. Alternative: both in Virginia, near Alpaca; prices would load faster but every request would cross the Pacific. Cost: the first watchlist load after idle opens new connections to Alpaca in the US.
2. **One image, three binaries, `distroless/static`.** The service and both jobs always run the same version. The binaries are static (no cgo) and already embed migrations, the OpenAPI file and time zones. Alternative: Google buildpacks need no Dockerfile but build one binary per image.
3. **0 to 1 instance.** A second instance would have its own rate limiter and could exceed Alpaca's 200 a minute. One instance handles a single user easily.
4. **Migrations run as a Cloud Run Job before the release.** `make deploy` waits for it and stops on failure. Alternative: migrate when the API starts, which slows every cold start and lets a bad migration take the API down.
5. **Deploy is a Makefile target, not a script or CI.** Four `gcloud` steps: build, migrate, update the daily job, release the service. The image tag is the commit's short hash, and the target refuses a tree with uncommitted changes, so a running version always maps to a commit. CI deploy would need Google credentials in GitHub; add it when manual deploys become a burden.
6. **`GCP_PROJECT` and `CLOUDSDK_ACTIVE_CONFIG_NAME` live in `.env`.** The Makefile already loads and exports it, so `gcloud` uses the StockSense account without touching the machine's default one, and the project ID stays out of the public repo.
7. **Own service account with access to the five secrets only.** The default account has the Editor role on the whole project, too much for a public service. The same account starts the daily job from Scheduler (invoker on that job only).
8. **The API is public and guarded by `X-API-Key`.** The web server, Bruno and curl all work with the key. Alternative: Google IAM between web and API, which would add token code to the web app and break simple clients.
9. **Secrets use `:latest`.** A changed secret applies on the next instance start, without editing the Makefile. Google suggests pinning versions; with one user and one instance the simpler form wins.
10. **`DATABASE_URL` is Neon's direct connection.** At most one API instance and one job connect, so a pooler adds nothing, and migrations need a direct connection.
11. **Nothing polls `/healthz`.** It pings the database and would keep Neon awake. Cloud Run's default port check decides when an instance is ready. Cloud Run also reserves some paths ending in `z`, so `/healthz` may not be reachable from outside; `GET /api/v1/ping` is the outside check.
12. **Shutdown waits for `Shutdown` to return, limited to 8 seconds** (was 10), inside Cloud Run's 10-second limit.
13. **Daily job: 10-minute timeout, 1 retry.** A normal run took 23 s from Bangkok, and running it again is harmless.

## Risks / Trade-offs

- [First request after idle waits for the API and Neon to start] → accepted; measured after deploy.
- [Live check 13, 20 stocks under 500 ms with a cold cache, may fail after idle] → from Bangkok it took 0.31–0.33 s with open connections and about 1 s without. Measure both from production and record them; the user decides if the limit changes.
- [A failed morning run is silent] → charts miss a day until the next run, which continues from the last stored bar. Failed runs show in the Cloud Run console. An alert can follow.
- [Neon Free restores only 6 hours back] → prices can be fetched again; only the watchlist would be lost. Revisit before portfolio data is stored.
- [Spend cap reached] → API and morning job stop until the next month or until the cap is lifted.
- [Old images fill the 0.5 GB free storage] → a cleanup policy keeps the newest 5.

## Migration Plan

1. One-time setup: image repository with cleanup policy, service account, secret access.
2. `make deploy` (first run creates everything in order).
3. Run the daily job once to fill the empty database, then create the 05:30 schedule.
4. Check from outside, then from the phone.

Rollback: send traffic back to the previous Cloud Run revision. Migrations are not rolled back automatically, so each one must keep working with the previous version.
