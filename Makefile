GO      ?= go
BINARY  ?= nitpick
BIN_DIR ?= bin
PACKAGE ?= ./cmd/nitpick
ARGS    ?=

BUILD_FLAGS := -trimpath -ldflags '-s -w'

.PHONY: all build check test test-race vet fmt fmt-check tidy install run clean help

all: build ## Build the binary (default).

build: ## Build bin/nitpick.
	@mkdir -p $(BIN_DIR)
	$(GO) build $(BUILD_FLAGS) -o $(BIN_DIR)/$(BINARY) $(PACKAGE)

check: fmt-check vet test ## Check formatting, run vet, and run all tests.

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

install: ## Install nitpick into GOPATH/bin.
	$(GO) install $(BUILD_FLAGS) $(PACKAGE)

run: ## Run from source, e.g. make run ARGS="--dry-run".
	$(GO) run $(PACKAGE) $(ARGS)

clean: ## Remove the bin directory.
	rm -rf $(BIN_DIR)

help: ## Show this help.
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
