build:
	go build -o bin/api ./cmd/api

run:
	go run ./cmd/api

seed:
	go run ./cmd/seed

test:
	go test ./...

test-race:
	go test -race ./...

test-coverage:
	go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

lint:
	golangci-lint run

fmt:
	go fmt ./...

.PHONY: build run seed test test-race test-coverage lint fmt
