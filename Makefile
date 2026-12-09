.PHONY: test build build-core build-db run

test:
	go test ./...

build-core:
	go build -o bin/pul ./cmd/pul

# Production profile. Requires vendored/locked database drivers:
#   modernc.org/sqlite and github.com/jackc/pgx/v5/stdlib
build-db:
	go build -tags dbdrivers -o bin/pul ./cmd/pul

build: build-core

run:
	go run ./cmd/pul start
