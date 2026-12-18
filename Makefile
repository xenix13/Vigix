VERSION ?= 0.0.0-dev
VIGIX_PUBLIC_KEY ?=
VIGIX_LICENSE_PUBLIC_KEY ?=
VIGIX_ACCOUNTS_URL ?=
LDFLAGS := -s -w -X main.version=$(VERSION) -X github.com/xenix13/vigix/internal/update.PublicKey=$(VIGIX_PUBLIC_KEY) -X github.com/xenix13/vigix/internal/license.PublicKey=$(VIGIX_LICENSE_PUBLIC_KEY) -X github.com/xenix13/vigix/internal/center.AccountsURL=$(VIGIX_ACCOUNTS_URL)

.PHONY: build run test clean release windows dist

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

# Paquets de release : Linux amd64/arm64 (binaire + install.sh) et Windows.
dist: windows
	for arch in amd64 arm64; do \
		d=dist/vigix-linux-$$arch; mkdir -p $$d/docs; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go build -ldflags "$(LDFLAGS)" -o $$d/vigix ./cmd/vigix; \
		cp install.sh README.md vigix.example.yaml $$d/; cp docs/configuration.md $$d/docs/; \
		tar -C dist -czf dist/vigix-linux-$$arch.tar.gz vigix-linux-$$arch; \
	done
