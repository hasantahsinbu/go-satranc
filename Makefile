GO ?= go
NODE ?= node

.PHONY: test vet build bench race js-check check ci

test:
	CGO_ENABLED=0 $(GO) test ./...

vet:
	$(GO) vet ./...

build:
	CGO_ENABLED=0 $(GO) build -ldflags="-s -w" -o satranc .

bench:
	CGO_ENABLED=0 $(GO) test -bench=. -benchmem ./...

race:
	CGO_ENABLED=1 $(GO) test -race ./...

js-check:
	$(NODE) --check web/shared.js
	$(NODE) --check web/analysis.js
	$(NODE) --check web/sw.js
	$(NODE) --check web/puzzles.js
	$(NODE) --check web/editor.js
	$(NODE) --check web/settings.js

check: test vet js-check build

ci: check race bench
