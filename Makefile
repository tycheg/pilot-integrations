GO ?= go
# The framework tools (reasonr, reasonrd: make tools) and the model this
# service is built against: pilot-model at the tag MODEL, checked out by
# make deps into .deps/pilot-model with its modules in the module cache.
# PILOT_MODEL=<a checkout of pilot-model> takes another one.
# reasonr from reasonr-compiler at COMPILER, reasonrd from reasonr-dist at REASONR.
COMPILER ?= v0.2.0
REASONR ?= v0.2.2
MODEL ?= v0.2.1
PILOT_MODEL ?= .deps/pilot-model
export PILOT_MODEL := $(abspath $(PILOT_MODEL))

.PHONY: all check deps tools fmt-check vet lint test test-race

all: check

check: fmt-check vet lint test

deps:
	if [ "$(PILOT_MODEL)" = "$(CURDIR)/.deps/pilot-model" ]; then \
	  rm -rf .deps/pilot-model && git clone -q --depth 1 --branch $(MODEL) https://github.com/tycheg/pilot-model .deps/pilot-model; \
	fi
	cd "$(PILOT_MODEL)" && reasonr mod download

tools:
	$(GO) install github.com/tycheg/reasonr-compiler/cmd/reasonr@$(COMPILER)
	$(GO) install github.com/tycheg/reasonr-dist/cmd/reasonrd@$(REASONR)

fmt-check:
	@out=$$(gofmt -l src); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	cd src && $(GO) vet ./...

lint:
	cd src && staticcheck ./...

# The tests read the model outside this module: -count=1.
test:
	cd src && $(GO) test -count=1 ./...

test-race:
	cd src && $(GO) test -race -count=1 ./...
