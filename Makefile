GO ?= go
GO_FILES := $(shell find . -type f -name '*.go' -not -path './vendor/*' -not -path './.git/*')
BIN := $(CURDIR)/bin
GOLANGCI_LINT_VERSION := v2.15.0
RVW := $(BIN)/rvw
export GOBIN := $(BIN)

.PHONY: check fmt-check lint test test-race vet build dependencies

check: fmt-check dependencies lint test test-race vet build

fmt-check:
	@test -z "$$(gofmt -l $(GO_FILES))" || { \
		echo "gofmt required:" >&2; \
		gofmt -l $(GO_FILES) >&2; \
		exit 1; \
	}

lint: $(BIN)/golangci-lint
	$(BIN)/golangci-lint run

$(BIN)/golangci-lint: go.mod .golangci.yml Makefile | $(BIN)
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# The tests of cmd/rvw and acceptance build and run rvw themselves, and those of internal/lsp and
# internal/symbols run the installed language servers, so Go's test cache misses changes to these programs. They run apart from the other tests, some of which hold a time limit.
UNCACHED_TESTS = ./cmd/rvw ./internal/lsp ./internal/symbols
CACHED_TESTS = $$($(GO) list ./... | grep -vxF "$$($(GO) list $(UNCACHED_TESTS) ./acceptance/...)")

test:
	$(GO) test $(CACHED_TESTS)
	$(GO) test -count=1 $(UNCACHED_TESTS)
	$(GO) test -count=1 ./acceptance/...

test-race:
	$(GO) test -race $(CACHED_TESTS)
	$(GO) test -race -count=1 $(UNCACHED_TESTS)
	$(GO) test -race -count=1 ./acceptance/...

vet:
	$(GO) vet ./...

dependencies:
	$(GO) mod verify
	$(GO) list -m -mod=readonly all >/dev/null

build: $(RVW)

$(RVW): $(GO_FILES) go.mod go.sum | $(BIN)
	$(GO) build -o $@ ./cmd/rvw

$(BIN):
	mkdir -p $@
