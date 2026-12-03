GO ?= go
# The framework tools (reasonr, reasonrd: make tools) and the model this
# service is built against: pilot-model at the tag MODEL, checked out by
# make deps into .deps/pilot-model with its modules in the module cache.
# PILOT_MODEL=<a checkout of pilot-model> takes another one.
# reasonr from reasonr-compiler at COMPILER, reasonrd from reasonr-dist at REASONR.
COMPILER ?= v0.3.2
REASONR ?= v0.3.0
MODEL ?= v0.3.0
PILOT_MODEL ?= .deps/pilot-model
export PILOT_MODEL := $(abspath $(PILOT_MODEL))

# The OpenStreetMap extract of the metro area (BBBike) and the OSRM image
# that prepares its routing graph (make map, compose.yaml).
MAP_URL ?= https://download.bbbike.org/osm/bbbike/Austin/Austin.osm.pbf
OSRM ?= ghcr.io/project-osrm/osrm-backend:v5.27.1

.PHONY: all check deps tools fmt-check vet lint test test-race map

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

# The routing graph of the metro area in data/ for compose.yaml.
map:
	mkdir -p data
	curl -fL -o data/austin.osm.pbf $(MAP_URL)
	docker run --rm -v "$(CURDIR)/data:/data" $(OSRM) osrm-extract -p /opt/car.lua /data/austin.osm.pbf
	docker run --rm -v "$(CURDIR)/data:/data" $(OSRM) osrm-partition /data/austin.osrm
	docker run --rm -v "$(CURDIR)/data:/data" $(OSRM) osrm-customize /data/austin.osrm
