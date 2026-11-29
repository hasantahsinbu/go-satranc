GO ?= go
NODE ?= node

.PHONY: test vet build bench race js-check static-audit check ci

test:
	CGO_ENABLED=0 $(GO) test ./...

vet:
	$(GO) vet ./...

build:
	CGO_ENABLED=0 $(GO) build -ldflags="-s -w" -o satranc .

bench:
	CGO_ENABLED=0 $(GO) test -bench=. -benchmem -benchtime=100x ./...

race:
	CGO_ENABLED=1 $(GO) test -race ./...

js-check:
	@find web scripts -type f -name '*.js' -print0 | xargs -0 -n1 $(NODE) --check

static-audit:
	CGO_ENABLED=0 $(GO) test . -run TestStaticAudit -count=1

check: test vet js-check static-audit build

ci: check race bench
