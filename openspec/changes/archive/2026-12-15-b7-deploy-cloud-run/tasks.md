# Tasks

No route changes, so there is no request/response to confirm and no `openapi.yaml` or Bruno update.

## 1. Graceful shutdown (commit 1)

- [x] 1.1 In `cmd/api/main.go`, wait for `Shutdown` to finish before closing the database and returning; set `ShutdownTimeout` to 8 s. Verify with a test in `cmd/api`: a request running when the context is cancelled gets its full response, and a request slower than the timeout returns an error

## 2. Image and CI (commit 2)

- [x] 2.1 Add `Dockerfile` (golang:1.27 build, distroless static runtime, non-root, `/api` `/worker` `/migrate`) and `.dockerignore` that lets in only Go sources and module files. Verify: `docker build` passes, the image has no `.env`, and `/migrate up`, `/worker` (usage text) and `/api` run from it against the local database
- [x] 2.2 Change the CI Postgres image to 18. Verify: the CI run on GitHub passes

## 3. Deploy command (commit 3)

- [x] 3.1 Add `make deploy`: refuse a dirty tree or a missing `GCP_PROJECT`, build and push, run the migrate job and wait, update the daily job, release the service. Add `GCP_PROJECT` and `CLOUDSDK_ACTIVE_CONFIG_NAME` to `.env.example` (empty) and to the local `.env`. Verify: `make -n deploy` prints the steps in order with no secret values, and a dirty tree is refused
- [x] 3.2 README: one-time setup commands, deploy, rollback, changing a secret, reading job results. Verify: the setup commands are the ones run in 4.1

## 4. First deploy (ask the user before starting)

- [x] 4.1 One-time setup: image repository with the keep-5 cleanup policy, service account, access to the five secrets. Verify: the account has no project-wide role
- [x] 4.2 `make deploy`. Verify: the migrate job succeeded, and from outside `GET /api/v1/ping` answers 200 with the key and 401 without it; note whether `/healthz` is reachable
- [x] 4.3 Run the daily job once. Verify: it succeeds and search for "nv" returns NVDA first
- [x] 4.4 Create the Scheduler job (05:30 `Asia/Bangkok`) and trigger it once. Verify: it starts a run that succeeds
- [x] 4.5 Measure from outside: first request after idle, search, and a 20-stock watchlist with and without open connections (live check 13); remove the test stocks afterwards. Verify: results are written in `docs/PLAN.md`
- [x] 4.6 Send the API URL to the frontend session. Verify: it confirms the web server can call `/api/v1/ping`

## 5. Done when

- [x] 5.1 Done when (docs/PLAN.md B7): the phone reaches the API over HTTPS, the jobs run on two mornings in a row without help (live check 8), and `make lint test-all` passes
- [x] 5.2 Update `docs/PLAN.md` (B7, open decisions), CLAUDE.md (commands, status) and the plan artifact `PROG`. Verify: B7 shows `done` in both
