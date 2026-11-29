VERSION ?= 0.1.0-dev
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build run test clean release windows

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
	rm -rf bin dist

# Paquet Windows : vigix.exe + install.ps1 + documentation, dans dist/vigix-windows-amd64/
windows:
	mkdir -p dist/vigix-windows-amd64/docs
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/vigix-windows-amd64/vigix.exe ./cmd/vigix
	cp install.ps1 README.md vigix.example.yaml dist/vigix-windows-amd64/
	cp docs/configuration.md dist/vigix-windows-amd64/docs/
	cd dist && rm -f vigix-windows-amd64.zip && python3 -m zipfile -c vigix-windows-amd64.zip vigix-windows-amd64
