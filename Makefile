GO ?= go
NODE ?= node

.PHONY: test vet build bench race js-check static-audit cover sse-live observability check ci

test:
	CGO_ENABLED=0 $(GO) test ./...

vet:
	$(GO) vet ./...

build:
	CGO_ENABLED=0 $(GO) build -ldflags="-s -w" -o satranc .

bench:
	CGO_ENABLED=0 $(GO) test -run '^$$' -bench=. -benchmem -benchtime=100x ./...

race:
	CGO_ENABLED=1 $(GO) test -race ./...

js-check:
	@find web scripts -type f -name '*.js' -print0 | xargs -0 -n1 $(NODE) --check

static-audit:
	CGO_ENABLED=0 $(GO) test . -run TestStaticAudit -count=1

cover:
	bash scripts/cover_gate.sh

sse-live:
	CGO_ENABLED=0 $(GO) test ./internal/server -run TestSSELive -count=1 -v

observability:
	CGO_ENABLED=0 $(GO) test ./internal/server -run 'TestStructuredLogRedactsSecrets|TestMetricsMiddlewareCountsRequests' -count=1

check: test vet js-check static-audit build

# Every mandatory gate is listed here, so `make ci` cannot pass with a gate
# silently removed. CI also runs the race job and benchmark threshold step.
ci: check cover sse-live observability race bench
