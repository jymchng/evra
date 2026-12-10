GO      ?= go
BIN     ?= ./bin/evra
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: all build test lint vet fmt e2e run tidy clean install

all: lint test build

build:
	@mkdir -p ./bin
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/evra

install:
	$(GO) install -trimpath -ldflags '$(LDFLAGS)' ./cmd/evra

test:
	$(GO) test -race -count=1 ./...

e2e:
	$(GO) test -race -count=1 -tags e2e ./test/e2e/...

lint: vet
	@out=$$(gofmt -l . 2>/dev/null | grep -v '^vendor/' || true); \
	if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi
	$(GO) build ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

run:
	$(GO) run ./cmd/evra server

tidy:
	$(GO) mod tidy

clean:
	rm -rf ./bin ./dist
