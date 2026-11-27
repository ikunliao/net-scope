.PHONY: build test run fmt vet contract

build:
	go build ./...

test:
	go test ./...

contract:
	go test ./internal/contract
	cd ../frontend && npm run api:check

run:
	go run ./cmd/server

fmt:
	go fmt ./...

vet:
	go vet ./...
