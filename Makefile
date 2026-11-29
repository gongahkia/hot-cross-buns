.PHONY: build setup runtime run web-check harness-check check fmt test vet help

VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
GO_TEST_PARALLELISM ?= 2
WEB_TEST_CONCURRENCY ?= 2
export VERSION COMMIT BUILD_DATE

build: setup runtime
	@node --check web/main.mjs

setup: app-host/node_modules/.package-lock.json web/node_modules/.package-lock.json

app-host/node_modules/.package-lock.json: app-host/package.json app-host/package-lock.json
	npm ci --prefix app-host
	@touch $@

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	npm ci --prefix web
	@touch $@

runtime:
	node scripts/build-runtime.mjs

run: build
	node web/main.mjs

web-check: build
	node --test --test-concurrency=$(WEB_TEST_CONCURRENCY) web/tests/*.test.mjs

harness-check: build
	GOGC=$${GOGC:-30} GOMEMLIMIT=$${GOMEMLIMIT:-512MiB} go test -race -p 1 ./internal/agent ./internal/orchestrator ./internal/actionlog ./internal/workapp ./internal/workrun ./internal/mcp ./internal/sandbox ./internal/terminal ./internal/memorysynthesis ./internal/model/openai ./internal/model/providerhttp
	node --test --test-concurrency=$(WEB_TEST_CONCURRENCY) web/tests/harness-recovery.test.mjs web/tests/work-journeys.test.mjs web/tests/steering.test.mjs web/tests/continuity.test.mjs web/tests/review-queue-server.test.mjs web/tests/filesystem-access.test.mjs web/tests/memory-synthesis.test.mjs

check: build test vet
	node --test --test-concurrency=$(WEB_TEST_CONCURRENCY) web/tests/*.test.mjs
	HOT_CROSS_BUNS_INDEPENDENCE_BINARY="$(CURDIR)/runtime/hot-cross-buns-runtime$(if $(filter Windows_NT,$(OS)),.exe,)" npm test --prefix app-host
	node --test scripts/google-oauth-build.test.mjs

fmt:
	gofmt -w cmd internal

test:
	go test -p $(GO_TEST_PARALLELISM) ./...

vet:
	go vet -p $(GO_TEST_PARALLELISM) ./...

help:
	@printf '%s\n' \
	  'make run       Start the local browser app' \
	  'make build     Build the Go backend runtime and prepare browser dependencies' \
	  'make web-check Test the browser gateway with the Go runtime' \
	  'make harness-check Run harness race tests and gateway recovery scenarios' \
	  'make check     Build, test and vet the backend, host and browser app'
