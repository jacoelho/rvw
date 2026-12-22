GO ?= go
GO_FILES := $(shell find . -type f -name '*.go' -not -path './vendor/*' -not -path './.git/*')
BIN := $(CURDIR)/bin
GOLANGCI_LINT_VERSION := v2.15.0
RVW := $(BIN)/rvw
export GOBIN := $(BIN)

.PHONY: check fmt-check lint test test-race vet build dependencies web web-check web-test design

check: fmt-check dependencies web-check lint web-test test test-race vet build

fmt-check:
	@test -z "$$(gofmt -l $(GO_FILES))" || { \
		echo "gofmt required:" >&2; \
		gofmt -l $(GO_FILES) >&2; \
		exit 1; \
	}

lint: $(BIN)/golangci-lint web/node_modules
	$(BIN)/golangci-lint run
	cd web && npm run lint

$(BIN)/golangci-lint: go.mod .golangci.yml Makefile | $(BIN)
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# The tests of cmd/rvw and acceptance build and run rvw themselves, so Go's test cache misses changes to
# it. They run apart from the other tests, some of which hold a time limit.
CACHED_TESTS = $$($(GO) list ./... | grep -v -e '/cmd/rvw$$' -e '/rvw/acceptance/')

test:
	$(GO) test $(CACHED_TESTS)
	$(GO) test -count=1 ./cmd/rvw
	$(GO) test -count=1 ./acceptance/...

test-race:
	$(GO) test -race $(CACHED_TESTS)
	$(GO) test -race -count=1 ./cmd/rvw
	$(GO) test -race -count=1 ./acceptance/...

vet:
	$(GO) vet ./...

dependencies:
	$(GO) mod verify
	$(GO) list -m -mod=readonly all >/dev/null

web-test: web/node_modules
	cd web && npm test

# web/dist is committed and embedded so `go install` needs no Node.
web: web/node_modules
	cd web && npm run build

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci
	@touch $@

web-check: web/node_modules
	cd web && npm run build -- --check
	@test -z "$$(git status --porcelain -- web/dist)" || { echo "web/dist is not committed: run make web and commit it" >&2; git status --short -- web/dist >&2; exit 1; }

design:
	node web/scripts/design.mjs --write

build: $(RVW)

$(RVW): $(GO_FILES) go.mod go.sum $(wildcard web/dist/*) | $(BIN)
	$(GO) build -o $@ ./cmd/rvw

$(BIN):
	mkdir -p $@
