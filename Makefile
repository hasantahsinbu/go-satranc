GO ?= go
NODE ?= node

.PHONY: test test-short test-race test-integration test-e2e test-engine vet lint fuzz build build-go-satranc bench race js-check js-smoke static-audit cover sse-live observability tuning corpus check ci v3-gates

test:
	# Engine evaluations are wall-clock sensitive; serialise packages so a
	# loaded CI runner cannot turn a bounded search into a false negative.
	CGO_ENABLED=0 $(GO) test -p 1 ./...

# MINIPRO-10 quality gates. `test`/`race`/`bench`/`cover` above are the
# pre-existing targets and are kept unchanged; these add the short,
# integration, e2e and engine-binary suites plus lint/fuzz entry points.
test-short:
	CGO_ENABLED=0 $(GO) test -short -count=1 ./...

test-race: race

test-integration:
	CGO_ENABLED=0 $(GO) test -tags=integration -count=1 ./...

test-e2e:
	CGO_ENABLED=0 $(GO) test -tags=e2e -count=1 ./...

test-engine:
	CGO_ENABLED=0 $(GO) test -tags=engine -count=1 -run TestMinipro10EngineBinary .

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	elif command -v staticcheck >/dev/null 2>&1; then \
		$(GO) vet ./... && staticcheck ./...; \
	else \
		echo "lint: golangci-lint/staticcheck not found, falling back to go vet (full lint runs in CI)"; \
		$(GO) vet ./...; \
	fi

FUZZTIME ?= 60s
fuzz:
	@for target in FuzzParseFEN FuzzParseSAN FuzzParsePGN FuzzParseUCI; do \
		echo "=== $$target ($(FUZZTIME)) ==="; \
		$(GO) test -run='^$$' -fuzz=$$target -fuzztime=$(FUZZTIME) -parallel=2 ./internal/chess/ || exit 1; \
	done

vet:
	$(GO) vet ./...

build:
	CGO_ENABLED=0 $(GO) build -ldflags="-s -w" -o satranc .

build-go-satranc:
	CGO_ENABLED=0 $(GO) build -o go-satranc .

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

js-smoke:
	@node scripts/page_smoke.js
	@node scripts/board_keyboard_smoke.js
	@node scripts/chess960_premove_smoke.js
	@node scripts/logout_dom_smoke.js
	@node scripts/pgn_roundtrip.js
	@node scripts/analysis_state_smoke.js
	@node scripts/review_smoke.js
	@node scripts/openings_smoke.js
	@node scripts/sw_cache_smoke.js
	@node scripts/audio_smoke.js
	@node scripts/audio_lifecycle_smoke.js
	@node scripts/theme_smoke.js
	@node scripts/keyboard_studio_smoke.js
	@node scripts/coach_dom_smoke.js
	@node scripts/rush_studio_smoke.js
	@node scripts/studio_mobile_smoke.js
	@node scripts/studio_smoke.js
	@node scripts/chat_smoke.js
	@node scripts/rematch_smoke.js
	@node scripts/archive_filter_smoke.js
	@node scripts/qol_smoke.js
	@node scripts/v40_journey_smoke.js
	@node scripts/difficulty_smoke.js
	@node scripts/persona_smoke.js
	@node scripts/charts_smoke.js
	@node scripts/sharing_smoke.js
	@node scripts/zero_reload_smoke.js
	@node scripts/board_incremental_smoke.js
	@node scripts/audit_ui_regression_smoke.js
	@node scripts/phase8_smoke.js
	@node scripts/blindfold_smoke.js
	@node scripts/coordinates_smoke.js
	@node scripts/polyglot_ui_smoke.js
	@node scripts/puzzles_generated_smoke.js
	@node scripts/studies_smoke.js
	@node scripts/tv_smoke.js
	@node scripts/_p10check.js
	@node scripts/tb5_smoke.js
	@node scripts/cluster_smoke.js
	@node scripts/lan_smoke.js
	@node scripts/coach_report_smoke.js
	@node scripts/scanner_smoke.js
	@node scripts/voice_smoke.js
	@node scripts/variant_maker_smoke.js
	@node scripts/leagues_smoke.js
	@node scripts/quests_smoke.js
	@node scripts/puzzle_studio_smoke.js
	@node scripts/stress_smoke.js

tuning:
	CGO_ENABLED=0 $(GO) run ./cmd/match --games 1 --knobs LMRMinMove=2

corpus:
	CGO_ENABLED=0 $(GO) test ./internal/ai -run 'TestCorpus|TestTuning|TestMatchHarness' -count=1 -v

check: test vet js-check js-smoke static-audit build

# Every mandatory gate is listed here, so `make ci` cannot pass with a gate
# silently removed. CI also runs the race job and benchmark threshold step.
v3-gates: tuning corpus

ci: check v3-gates cover sse-live observability race bench
