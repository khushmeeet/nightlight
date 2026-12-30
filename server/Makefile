DB_URL      ?= postgres://nightlight:nightlight@localhost:5433/nightlight?sslmode=disable
TEST_DB_URL ?= $(DB_URL)

.PHONY: run build test test-short crowd vet db-up db-down db-psql smoke deploy

## run: start the server in dev mode against the compose database
run:
	NIGHTLIGHT_DEV=1 DATABASE_URL='$(DB_URL)' go run ./cmd/nightlight

## build: compile the server binary into bin/
build:
	go build -o bin/nightlight ./cmd/nightlight

## test: run every test, including those that need Postgres
test:
	NIGHTLIGHT_TEST_DATABASE_URL='$(TEST_DB_URL)' go test -race -count=1 ./...

## test-short: run only the tests that need no database
test-short:
	go test -race -count=1 ./...

## crowd: let a crowd loose on a server of its own while things break (CROWD="-people 500 -rush 90")
crowd:
	NIGHTLIGHT_TEST_DATABASE_URL='$(TEST_DB_URL)' go run ./cmd/crowd -faults 15s $(CROWD)

vet:
	go vet ./...

## db-up: start Postgres in Docker and wait until it accepts connections
db-up:
	docker compose up -d --wait postgres

db-down:
	docker compose down

db-psql:
	docker compose exec postgres psql -U nightlight nightlight

## smoke: build the deploy image and check it boots, keeps data and stops cleanly
smoke:
	../deploy/smoke.sh

## deploy: build the image on Fly and roll it out (see ../deploy/README.md)
deploy:
	fly deploy ..
