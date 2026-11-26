BINARY := bin/netscope-agent

.PHONY: build test fmt clean

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(BINARY) ./cmd/netscope-agent

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal

clean:
	rm -f $(BINARY)
