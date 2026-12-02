MODULE := github.com/krismeister/gongsho-v2
WASM_FIXTURE := dist/fixture.wasm
WASM_FAULT := dist/fault.wasm

.PHONY: build build-local test test-local wasi manifest conformance clean

# Default build: fail-closed (no tags).
build:
	go build ./...

# Local dev build: fixed super-admin + file snapshots.
build-local:
	go build -tags local ./...

test:
	go test ./...

test-local:
	go test -tags local ./...

# Compile the spike guests to WASI Preview 1.
wasi: $(WASM_FIXTURE) $(WASM_FAULT)

$(WASM_FIXTURE):
	mkdir -p dist
	GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 go build -trimpath -o $(WASM_FIXTURE) ./cmd/fixture-api

$(WASM_FAULT):
	mkdir -p dist
	GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 go build -trimpath -o $(WASM_FAULT) ./cmd/fault-guest

# Record actual toolchain versions; never invent numbers.
manifest:
	mkdir -p dist
	@echo "{\"go_version\":\"$$(go version)\",\"wazero\":\"$$(go list -m github.com/tetratelabs/wazero)\",\"sqlite\":\"$$(go list -m modernc.org/sqlite)\",\"commit\":\"$$(git rev-parse --short HEAD)\"}" > dist/build-manifest.json
	@cat dist/build-manifest.json

conformance:
	go test ./tests/conformance/ -v

clean:
	rm -rf dist
