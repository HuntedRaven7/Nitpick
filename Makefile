GO      ?= go
GORELEASER ?= goreleaser
BINARY  ?= nitpick
BIN_DIR ?= bin
PACKAGE ?= ./cmd/nitpick
ARGS    ?=

BUILD_FLAGS := -trimpath -ldflags '-s -w'

.PHONY: all build check test test-race vet fmt fmt-check tidy tidy-check install run release nightly integration e2e-test property simulation model proofs fuzz-smoke test-ladder clean help

all: build ## Build the binary (default).

build: ## Build bin/nitpick.
	@mkdir -p $(BIN_DIR)
	$(GO) build $(BUILD_FLAGS) -o $(BIN_DIR)/$(BINARY) $(PACKAGE)

check: fmt-check tidy-check vet test ## Check formatting, tidy metadata, run vet, and run all tests.

test: ## Run all tests.
	$(GO) test ./...

test-race: ## Run all tests with the race detector.
	$(GO) test -race ./...

vet: ## Run go vet.
	$(GO) vet ./...

fmt: ## Format all Go files.
	$(GO) fmt ./...

fmt-check: ## Fail if any Go file is not formatted.
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Run 'make fmt' for these files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

tidy: ## Tidy go.mod and go.sum.
	$(GO) mod tidy

tidy-check: ## Fail if go.mod and go.sum are not tidy.
	@if ! $(GO) mod tidy -diff; then \
		echo "Run 'make tidy' to update go.mod and go.sum."; \
		exit 1; \
	fi

install: ## Install nitpick into GOPATH/bin.
	$(GO) install $(BUILD_FLAGS) $(PACKAGE)

run: ## Run from source, e.g. make run ARGS="--dry-run".
	$(GO) run $(PACKAGE) $(ARGS)

release: ## Build and publish a stable release from a pushed tag.
	$(GORELEASER) release --clean

nightly: ## Build a local nightly snapshot.
	$(GORELEASER) release --snapshot --clean --skip=homebrew

integration: ## Run cross-package integration tests.
	$(GO) test ./test/integration

e2e-test: ## Run the PTY end-to-end test.
	$(GO) test -tags=e2e ./test/e2e

property: ## Run property/fuzz seed tests.
	$(GO) test ./test/property

simulation: ## Run scripted agent simulations.
	$(GO) test ./test/simulation

model: ## Explore the screen state machine.
	$(GO) test ./test/model

proofs: ## Run bounded invariant proofs.
	$(GO) test ./test/proofs

fuzz-smoke: ## Run a short fuzz smoke test.
	$(GO) test ./test/property -fuzz=FuzzParseNeverPanics -fuzztime=10s

test-ladder: integration property simulation model proofs e2e-test ## Run every testing rung.

clean: ## Remove the bin directory.
	rm -rf $(BIN_DIR)

help: ## Show this help.
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
