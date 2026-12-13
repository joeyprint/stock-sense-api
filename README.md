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
| `go run ./cmd/worker update-daily-bars` | top up SIP daily bars for every symbol already stored (charts, % changes); run after the US close |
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

### Shared environments (staging / prod)

- Set `APP_ENV=prod` and a long random `API_KEY`; the API refuses to start without it.
- Set `CORS_ALLOWED_ORIGINS` to the frontend's real origin(s).
- Use separate Alpaca / Finnhub keys for each environment, not personal ones.
- Run `bin/migrate up` before starting `bin/api` on every deploy.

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
