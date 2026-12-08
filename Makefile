include $(wildcard .env)
export

.PHONY: db-up db-down migrate migrate-down dev test lint build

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

test:
	go test ./...

lint:
	go vet ./...
	gofmt -l . | (! grep .)

build:
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker
	go build -o bin/migrate ./cmd/migrate
