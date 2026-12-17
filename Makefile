include $(wildcard .env)
export

# sqlc is pinned here and built on first use, so nobody installs it by hand.
SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1

.PHONY: db-up db-down migrate migrate-down dev test test-all lint build generate generate-check deploy

db-up:        ## start local Postgres
	docker compose up -d --wait db

db-down:
	docker compose down

migrate:      ## apply migrations
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

dev: db-up migrate  ## run the API locally on :8080
	go run ./cmd/api

test:  ## unit tests only, no Docker needed (-short skips database tests)
	go test -short ./...

test-all: db-up  ## unit + database tests; DB tests use a throwaway schema, never the dev tables
	go test ./...

lint:
	go vet ./...
	gofmt -l . | (! grep .)

build:
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker
	go build -o bin/migrate ./cmd/migrate

generate:  ## regenerate Go code from internal/store/queries/*.sql and the migrations
	$(SQLC) generate

generate-check:  ## fail if generated code is out of date
	$(SQLC) diff

REGION := asia-southeast1
IMAGE = $(REGION)-docker.pkg.dev/$(GCP_PROJECT)/stocksense/backend:$(shell git rev-parse --short HEAD)
# The API and both jobs share the image, account and settings. Secrets are names in Secret Manager, not values.
CLOUD_RUN = --project=$(GCP_PROJECT) --region=$(REGION) --image=$(IMAGE) --quiet \
	--service-account=stocksense-run@$(GCP_PROJECT).iam.gserviceaccount.com \
	--set-env-vars=APP_ENV=prod \
	--set-secrets=API_KEY=API_KEY:latest,DATABASE_URL=DATABASE_URL:latest,ALPACA_KEY_ID=ALPACA_KEY_ID:latest,ALPACA_SECRET_KEY=ALPACA_SECRET_KEY:latest,FINNHUB_API_KEY=FINNHUB_API_KEY:latest,GEMINI_API_KEY=GEMINI_API_KEY:latest

deploy:  ## release the current commit to production: build, migrate, update the daily job, then the API
	@test -n "$(GCP_PROJECT)" || { echo "set GCP_PROJECT in .env"; exit 1; }
	@test -z "$$(git status --porcelain)" || { echo "commit or stash your changes first"; exit 1; }
	gcloud builds submit --project=$(GCP_PROJECT) --tag=$(IMAGE) --quiet .
	gcloud run jobs deploy stocksense-migrate $(CLOUD_RUN) --command=/migrate --args=up --max-retries=0
	gcloud run jobs execute stocksense-migrate --project=$(GCP_PROJECT) --region=$(REGION) --wait
	gcloud run jobs deploy stocksense-daily $(CLOUD_RUN) --command=/worker --args=daily --task-timeout=10m --max-retries=1
	gcloud run deploy stocksense-api $(CLOUD_RUN) --min-instances=0 --max-instances=1 --allow-unauthenticated
