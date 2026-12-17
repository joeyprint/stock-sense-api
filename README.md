<h1 align="center">Welcome to stock-sense-api 👋</h1>
<p>
  <img alt="Version" src="https://img.shields.io/badge/version-0.1.0-blue.svg?cacheSeconds=2592000" />
  <img src="https://img.shields.io/badge/go-%3E%3D1.26-blue.svg" />
  <img src="https://img.shields.io/badge/docker-compose-blue.svg" />
  <a href="docs/PLAN.md" target="_blank">
    <img alt="Documentation" src="https://img.shields.io/badge/documentation-yes-brightgreen.svg" />
  </a>
</p>

> Go + PostgreSQL backend for StockSense: search US stocks, view stock details with charts, and keep a watchlist. The Next.js frontend lives in a separate repo and only talks to this API; it never calls Alpaca or Finnhub directly.

📖 **API docs:** [Swagger UI → http://localhost:8080/swagger](http://localhost:8080/swagger) · [OpenAPI spec](http://localhost:8080/openapi.yaml) (open after `make dev`; use your `PORT` if you changed it)

## Prerequisites

- Go >= 1.27 (`brew install go`)
- Docker Desktop (runs Postgres 17 via `docker compose`)
- `make`
- Your own API keys (don't share keys: rate limits are per key, Alpaca Basic 200/min and Finnhub free about 60/min)
  - Alpaca: https://app.alpaca.markets (Paper account keys work for market data)
  - Finnhub: https://finnhub.io/dashboard

## Install

```sh
git clone https://github.com/joeyprint/stock-sense-api.git && cd stock-sense-api
cp .env.example .env   # then fill in ALPACA_KEY_ID, ALPACA_SECRET_KEY, FINNHUB_API_KEY
go mod download
```

Everyone runs their own local Postgres; there is no shared dev database. If port 5432 is already taken by another Postgres, set `DB_PORT=5433` (or any free port) in `.env` and change the port in `DATABASE_URL` to match.

## Usage

```sh
make dev                       # start Postgres, run migrations, serve the API on http://localhost:8080
curl localhost:8080/healthz    # check the API and database are up
```

API docs: [Swagger UI](http://localhost:8080/swagger) · [OpenAPI spec](http://localhost:8080/openapi.yaml)
If `API_KEY` is set, click **Authorize** and enter the key before trying requests.

| Command                              | What it does                                                     |
| ------------------------------------ | ---------------------------------------------------------------- |
| `make db-up` / `make db-down`        | start / stop Postgres                                            |
| `make migrate` / `make migrate-down` | apply / roll back migrations                                     |
| `go run ./cmd/migrate status`        | show which migrations have run                                   |
| `make generate`                      | regenerate Go code after editing `internal/store/queries/*.sql` (sqlc) |
| `make build`                         | build `bin/api`, `bin/worker`, `bin/migrate`                     |
| `go run ./cmd/worker sync-symbols`   | sync active US stocks/ETFs from Alpaca into `symbols` (OTC excluded) |
| `go run ./cmd/worker update-dollar-volume` | 20-day average dollar volume per symbol from Alpaca SIP bars (search ranking); run after `sync-symbols` |
| `go run ./cmd/worker update-daily-bars` | fetch 5 years of split-adjusted SIP daily bars for every symbol already stored and write what changed (charts, % changes); run after the US close |
| `go run ./cmd/worker daily`          | run `sync-symbols`, `update-dollar-volume`, `update-daily-bars` in order, stopping at the first failure; the command to schedule each morning (B7) |

Without `make`, load `.env` yourself, since the code only reads environment variables:

```sh
set -a; source .env; set +a
docker compose up -d --wait db
go run ./cmd/migrate up
go run ./cmd/api
```

### Local database

Postgres runs in Docker (`make db-up`) and only listens on your own machine. Every teammate has their own copy with the same local-only login:

| | |
|---|---|
| Connection URL | `postgres://admin:St0ckS3nsE@localhost:5432/stocksense` |
| Host / Port | `localhost` / `5432` (or your `DB_PORT`) |
| Database | `stocksense` |
| User / Password | `admin` / `St0ckS3nsE` |

- Terminal: `docker compose exec db psql -U admin -d stocksense`
- GUI (TablePlus, DBeaver, pgAdmin, DataGrip): paste the connection URL, or fill in the fields above.
- Fill it with data: `go run ./cmd/worker sync-symbols` (about 13k symbols, a few seconds).

These credentials are for local development only. Never reuse them for staging or prod.

`password authentication failed for user "admin"` usually means you reached a different Postgres on that port (another project's container). Use the port from `DB_PORT` in your `.env`, e.g. `localhost:5433`.

### After every pull

```sh
git pull
go mod download   # in case of new dependencies
make migrate      # apply migrations others added
```

To reset your local database: `docker compose down -v && make dev` (`-v` deletes all local DB data).

### With the frontend

- Run the API with `make dev` and point the frontend at `http://localhost:8080`.
- The browser may call the API only from origins in `CORS_ALLOWED_ORIGINS` (comma-separated, e.g. `http://localhost:3000`, exact scheme, host and port). Other origins get no CORS headers, so the browser blocks them. The frontend can read `X-Request-Id`.
- With `API_KEY` empty (local dev) the API skips the key check.
- With `API_KEY` set (required when `APP_ENV=prod`), the frontend sends `X-API-Key: <API_KEY>` on every `/api/...` request.

## Deploy

Production runs on Google Cloud Run in Singapore (`asia-southeast1`) with Neon Postgres 18. Reasons: `openspec/changes/b7-deploy-cloud-run/design.md`.

```sh
make deploy   # release the current commit: build, migrate, update the daily job, then the API
```

It needs a clean git tree and `GCP_PROJECT` in `.env`. It stops at the first failure, and the previous version keeps serving. Run `gcloud` by hand after `set -a; source .env; set +a`, so it uses the same account.

| Task | Command (add `--project=$GCP_PROJECT --region=asia-southeast1`) |
|---|---|
| API URL | `gcloud run services describe stocksense-api --format='value(status.url)'` |
| Results of the 05:30 job | `gcloud run jobs executions list --job=stocksense-daily` |
| Errors and warnings of the job, last 2 days | `gcloud logging read '(resource.labels.job_name="stocksense-daily" OR resource.labels.job_id="stocksense-daily") AND (severity>=ERROR OR jsonPayload.level=("WARN" OR "ERROR"))' --freshness=2d` (without `--region`) |
| Run the daily job now | `gcloud run jobs execute stocksense-daily --wait` |
| List versions | `gcloud run revisions list --service=stocksense-api` |
| Roll back the API | `gcloud run services update-traffic stocksense-api --to-revisions=<revision>=100` |

- A rollback does not undo migrations, so each migration must also work with the previous version. After a rollback, traffic stays on that revision until `gcloud run services update-traffic stocksense-api --to-latest`.
- Add a new secret (as `GEMINI_API_KEY` for v0.2.0): `printf %s "$value" | gcloud secrets create <NAME> --data-file=-`, then the `add-iam-policy-binding` line from the setup below for that name, then `make deploy`. Deploy fails while a secret in the `Makefile` is missing.
- Change a secret: `printf %s "$value" | gcloud secrets versions add <NAME> --data-file=-`, then `make deploy`. Destroy the old version (`gcloud secrets versions destroy`); six active versions are free.
- An email or Slack message "StockSense daily job needs attention" means the 05:30 job failed, logged a warning or an error, or could not be started (at most one message an hour). Look at its results first: the job retries once, so it may have succeeded already. If not, read the errors, fix the cause and run it again; running it twice is safe. No message comes when the scheduler is paused.
- Check from outside with `GET /api/v1/ping` and the key. Cloud Run blocks `/healthz` from outside.
- Keep database apps off production when not in use: one left open sends `SELECT 1` every 30 s and Neon never sleeps, and the free plan covers about 400 hours a month.
- Production and local development use the same Alpaca and Finnhub keys, so they share the rate limits.

<details>
<summary>One-time setup of a new project</summary>

Create the six secrets named in the `Makefile` first, then:

```sh
P=$GCP_PROJECT; R=asia-southeast1; SA=stocksense-run@$P.iam.gserviceaccount.com
gcloud services enable run.googleapis.com cloudbuild.googleapis.com artifactregistry.googleapis.com \
  secretmanager.googleapis.com cloudscheduler.googleapis.com monitoring.googleapis.com --project=$P

# images, keeping the newest 5 (0.5 GB is free)
gcloud artifacts repositories create stocksense --repository-format=docker --location=$R --project=$P
echo '[{"name":"keep-5","action":{"type":"Keep"},"mostRecentVersions":{"keepCount":5}},
 {"name":"delete-rest","action":{"type":"Delete"},"condition":{"tagState":"any"}}]' > /tmp/cleanup.json
gcloud artifacts repositories set-cleanup-policies stocksense --policy=/tmp/cleanup.json --location=$R --project=$P

# an account that can read the six secrets and nothing else
gcloud iam service-accounts create stocksense-run --project=$P
for name in API_KEY DATABASE_URL ALPACA_KEY_ID ALPACA_SECRET_KEY FINNHUB_API_KEY GEMINI_API_KEY; do
  gcloud secrets add-iam-policy-binding $name --member=serviceAccount:$SA --role=roles/secretmanager.secretAccessor --project=$P
done

make deploy

# fill the empty database, then run every morning at 05:30 Bangkok
gcloud run jobs execute stocksense-daily --wait --project=$P --region=$R
gcloud run jobs add-iam-policy-binding stocksense-daily --member=serviceAccount:$SA --role=roles/run.invoker --project=$P --region=$R
gcloud scheduler jobs create http stocksense-daily --schedule='30 5 * * *' --time-zone=Asia/Bangkok --location=$R --project=$P \
  --http-method=POST --uri=https://run.googleapis.com/v2/projects/$P/locations/$R/jobs/stocksense-daily:run --oauth-service-account-email=$SA
```

Email when that job has a problem: in the Google Cloud console open Monitoring → Alerting → Edit notification channels → Email → Add new and enter your address (Slack works the same way), then:

```sh
cat > /tmp/alert.json <<'EOF'
{
  "displayName": "StockSense daily job needs attention",
  "documentation": {"mimeType": "text/markdown", "content": "The 05:30 job failed, logged a warning or an error, or could not be started. What to do: README, section Deploy."},
  "combiner": "OR",
  "conditions": [{
    "displayName": "Failed run, warning, error or refused start",
    "conditionMatchedLog": {"filter": "(resource.type=\"cloud_run_job\" AND resource.labels.job_name=\"stocksense-daily\" AND (severity>=ERROR OR jsonPayload.level=(\"WARN\" OR \"ERROR\"))) OR (resource.type=\"cloud_scheduler_job\" AND resource.labels.job_id=\"stocksense-daily\" AND severity>=ERROR)"}
  }],
  "alertStrategy": {"notificationRateLimit": {"period": "3600s"}, "autoClose": "1800s"}
}
EOF
# every channel of the project; prints the IDs, not the addresses
CHANNELS=$(curl -s -H "Authorization: Bearer $(gcloud auth print-access-token)" \
  https://monitoring.googleapis.com/v3/projects/$P/notificationChannels | grep -o 'projects/[^"]*/notificationChannels/[0-9]*' | paste -sd, -); echo $CHANNELS
gcloud monitoring policies create --policy-from-file=/tmp/alert.json --notification-channels=$CHANNELS --project=$P
```

</details>

## Run tests

```sh
make test       # unit tests only, fast, no Docker needed
make test-all   # starts Postgres, then unit + database tests (DB tests use a throwaway schema)
make lint   # go vet + gofmt
```

CI runs `go vet`, `gofmt`, all tests (with a Postgres service, like `make test-all`) and `go build` on every push and pull request.

## 🤝 Contributing

Contributions, issues and feature requests are welcome!<br />The current step and its "done when" check are in [docs/PLAN.md](docs/PLAN.md). Team rules:

- **Never commit `.env` or API keys.** Share keys through a password manager, never in chat.
- New env variable → add it to `.env.example` (empty value) and tell the team.
- Database queries → write SQL in `internal/store/queries/<feature>.sql` and run `make generate` ([sqlc](https://sqlc.dev)); commit the generated `.sql.go` files. Don't hand-edit them.
- Schema change → **a new goose file with the next number** in `internal/store/migrations`. Never edit a migration that has already run. If two people pick the same number, whoever merges second renumbers theirs before merging.
- New or changed route → update `internal/httpapi/openapi.yaml` and the Bruno collection (`StockSense/<group>/` in [bruno-workspace](https://github.com/joeyprint/bruno-workspace), one folder per path segment after `/api/v1/`) in the same PR.
- Specs use [OpenSpec](https://github.com/Fission-AI/OpenSpec) (`npm i -g @fission-ai/openspec`): `openspec/specs/<feature>/spec.md` describes current behavior; each plan step goes through `/openspec-propose` → `/openspec-apply-change` → `/openspec-archive-change`.
- Every response uses the envelope in `internal/httpapi/respond.go`; every provider call goes through `internal/provider` (rate limited).
- One branch per task; `make lint test` must pass before opening a PR, and CI must be green.

## Show your support

Give a ⭐️ if this project helped you!
