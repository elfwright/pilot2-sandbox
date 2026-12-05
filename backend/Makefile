.PHONY: build test vet run

build:
	go build -o bin/backend ./cmd/server

test:
	go test ./...

vet:
	go vet ./...

run:
	go run ./cmd/server
