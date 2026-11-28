VERSION ?= 0.1.0-dev
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build run test clean release

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/vigix ./cmd/vigix

run: build
	./bin/vigix --once

test:
	go vet ./...
	go test ./...

release:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/vigix-linux-amd64 ./cmd/vigix
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/vigix-linux-arm64 ./cmd/vigix

clean:
	rm -rf bin
