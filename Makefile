include $(wildcard .env)
export

# sqlc is pinned here and built on first use, so nobody installs it by hand.
SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1

.PHONY: db-up db-down migrate migrate-down dev test test-all lint build generate generate-check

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
