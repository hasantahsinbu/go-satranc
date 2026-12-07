# go-satranc — Project Review Summary

_Reviewed: 2026-12-07 · Working tree: `f75e720` plus uncommitted changes_

## What this project is

`go-satranc` is a **standard-library-only Go chess platform** with its own chess
engine and a dependency-free browser frontend. It is a full application, not a
library: the same binary embeds and serves the UI, exposes a large HTTP/JSON API,
runs authoritative clocks and multiplayer rooms, and persists all state to disk.

- **Language/runtime:** Go 1.22+ (tested here with Go 1.26.8), `CGO_ENABLED=0`,
  **no third-party Go modules** (`go.mod` contains only `module go-satranc` /
  `go 1.22`).
- **Frontend:** plain HTML/CSS/JS modules, no build step, no framework.
- **Entry point:** `main.go` → embeds `web/*`, opens storage, restores state,
  starts background workers, serves HTTP, and shuts down gracefully on
  SIGINT/SIGTERM.
- **Scale:** ~118 non-test Go files (~60k LOC across packages), ~191 test files,
  ~64 frontend files (~9.5k LOC of JS/HTML/CSS), plus 30 browser-VM smoke scripts.
  A notable centre of gravity is `internal/server` (~31k LOC).

## Architecture at a glance

| Layer | Location | Responsibility |
|---|---|---|
| Entry / lifecycle | `main.go`, `main_test.go` | Embeds `web/`, storage init/restore, background tickers, HTTP server, signal shutdown |
| HTTP routing/API | `internal/server/handlers.go` + `*_handlers.go` | Large flat `switch` over `/api/...`, auth, limits, security headers |
| Game authority | `internal/server/game.go`, `clock.go`, `manager.go` | Clocks, results, PGN, persistence hooks, AI cancellation |
| Multiplayer | `room.go`, `lobby*.go`, `chat_handlers.go`, `realtime/` | Seats, tokens, reconnect, spectators, chat/gifts, premoves, SSE |
| Tournaments | `arena.go`, `swiss.go`, `berserk.go` | Arena, round-robin, Swiss, pairings, tiebreaks, forfeits |
| Analysis/training | `analysis.go`, `review.go`, `coach.go`, `mistakes.go`, `tactics.go`, `endgame.go`, `openings_lookup.go` | MultiPV analysis, classifications, puzzles, drills, explorer |
| Accounts/social | `accounts.go`, `session.go`, `ratings.go`, `h2h.go`, `badges.go`, `articles.go`, `challenge.go` | PBKDF2 auth, sessions, Glicko-2 ratings, social features |
| Storage | `internal/storage/` | Repository interfaces + stdlib JSONL/snapshot/segmented implementation, backup/restore |
| Engine | `internal/ai/` | Search, evaluation, books, puzzles, tablebases, tuning, personas |
| Rules | `internal/chess/` | 0x88 board, legal movegen, variants, FEN/SAN/PGN, Zobrist |
| Ratings/matchmaking | `internal/rating/`, `internal/matchmaking/` | Glicko-2, rating-aware queue |
| Frontend | `web/` | Pages, shared `window.GS` facade, service worker/PWA, per-page modules |

## Chess core (`internal/chess`)

- 0x88 board representation, packed colored piece encoding, Zobrist hashing.
- Full legal move generation, make/unmake, attack detection, check/checkmate/
  stalemate, repetition, insufficient material, FEN validation.
- Notation: SAN, UCI-style squares, FEN import/export, PGN import/export,
  lossless move-tree codec.
- **Six variants:** Standard, Chess960 (SP-ID 0–959), Three-Check, King of the
  Hill, Atomic and Crazyhouse (pockets, promoted-piece reversion, `P@e4` drops).
- Perft, fuzz, regression and variant-specific test suites; benchmarks.

## Engine (`internal/ai`)

- Iterative-deepening alpha-beta with transposition table, PVS, aspiration
  windows, null-move pruning, LMR, quiescence with SEE, killers/history.
- Tapered evaluation, opening book/ECO data, MultiPV analysis, move
  classification support, puzzle bank and soundness verification.
- **Lazy SMP** parallel search (`1..min(4, NumCPU)`), deterministic best-result
  selection.
- **Endgame tablebases:** complete 3-piece retrograde tables plus cached 4-piece
  DTM proofs for selected material.
- Ten calibrated difficulty levels (depth, time budget, book plies, root noise,
  move-selection policy), six bot personas, tuning/corpus/match harnesses.
- Optional Ably realtime transport (external service only, still no Go deps).

## Server and API

- One `net/http` server with a large flat route table covering:
  - game creation/move/state/PGN/eval/abort/rematch and live difficulty changes;
  - rooms, lobby, seats, premoves, takebacks, spectators, SSE and chat/gifts;
  - arenas, round-robin/Swiss tournaments, berserk, settings, leave;
  - puzzles, puzzle rush/survival, custom puzzle codes, Puzzle Battle, Simul;
  - analysis (graph/position/mistakes), review, coach, opening explorer/drills,
    endgame drills, lessons, study/repertoire with spaced repetition;
  - accounts, sessions, ratings, matchmaking, leaderboards, H2H, badges,
    challenges, articles, analytics/export, backup/restore, tablebase probe;
  - operations: `/healthz`, `/api/metrics`, `/assets-manifest.json`.
- Security posture: CSP and security headers, request-size limits, global rate
  limiting, trusted-proxy-aware scheme detection, PBKDF2-HMAC-SHA256 passwords,
  server-issued sessions with revocation epochs, redacted structured logging
  and a hash-chained audit log.
- Authoritative clocks, seat tokens, SSE tickers/keepalives, janitors and stale
  seat sweeping run as bounded background workers.
- Shutdown drains HTTP/SSE, cancels engine searches, stops tickers/evaluator,
  then flushes and compacts durable state.

## Storage (`internal/storage`)

- Repository interfaces (users, sessions, games, game events, ratings,
  tournaments, analyses, and Phase 8/19–26 records).
- Stdlib implementation: JSONL append-only logs, atomic snapshots, crash-safe
  compaction, segmented checksummed storage, bounded maps, revocation epochs.
- Verified backup/restore with isolated targets and checksummed archives.

## Frontend (`web/`)

- Pages: `/` play, `/analysis`, `/puzzles`, `/tournaments`, `/editor`,
  `/archive`, `/settings`, `/endgame`, `/account`, `/lessons`, `/explorer`,
  `/leaderboard`, `/studio`, `/articles`, `/openings`, `/battle`, `/simul`.
- Layered modules under `web/core/` (DOM, API, storage, events, notifier,
  timers, difficulty), `web/board/render.js`, and one controller per page.
- Shared `window.GS` facade; incremental board rendering; keyboard/UCI move
  entry; zero-asset Web Audio; CSS-variable themes; cross-tab settings sync.
- PWA: manifest, SVG icons, hashed service-worker cache that only activates a
  complete snapshot and preserves the last good cache on failed updates.
- UI strings are primarily Turkish, with English PGN SAN export preserved.

## Testing and CI

- `make check`: `go test`, `go vet`, `node --check`, 30 VM-based frontend smoke
  tests, static DOM/asset audit, build.
- `make ci`: all of the above plus coverage floors, live SSE through the real
  middleware, observability/redaction, deterministic tuning/corpus gates,
  race tests and benchmarks.
- `.github/workflows/ci.yml` runs tests, vet, coverage, SSE, observability, JS
  syntax/smoke, static audit, tuning/corpus, backup verification, build and
  benchmarks on Go 1.22 / Node 20.
- Coverage floors are recorded per package in `docs/COVERAGE.md`
  (e.g. AI 87%, chess 86%, server 78%, storage 38%).
- Extensive docs: ADRs, audit reports, benchmarks, release checklists, memory
  profile, accessibility checklist and large roadmap/task registers.

## Current health — important findings

### 1. One failing test (release blocker)

`CGO_ENABLED=0 go test ./...` **fails** in `internal/chess`:

```
--- FAIL: TestAuditCrazyhousePGNKeepsPockets
    audit_pgn_test.go:22: parse: illegal PGN move "N@c3" at ply 1
```

- `ExportPGN` only writes a `[FEN]` tag when the caller supplies one. A bare
  Crazyhouse export therefore emits drops (`N@c3`) against an empty-pocket
  starting position, so `ParsePGN` cannot replay it.
- The server's own `(*Game).pgnLocked` path happens to avoid this today, but the
  **library export contract is unsafe** for any other caller.
- `errors.md` documents this and related issues (drop-move `from` reported as
  `h0` in `/api/state`, `FromFEN` vs `ValidateFEN` inconsistency, stale roadmap
  defects, and `-race` being unsupported under Termux).
- Every other package passes; `internal/server` takes ~50 s.

### 2. Uncommitted work in the tree

Modified: `Makefile`, `internal/chess/movegen.go`, `internal/chess/pgn.go`,
`internal/server/game.go`, `internal/server/rematch.go`, `main_test.go`,
`static_audit_test.go`, `web/shared.js`.
Untracked: `errors.md`, compiled `go-satranc` binary, and audit tests
(`audit_drop_origin_test.go`, `audit_pgn_test.go`,
`audit_variant_reset_test.go`). These should be committed or reverted
deliberately; the binary should stay ignored.

### 3. Strengths

- Genuinely dependency-free and self-hosted; one binary serves API + UI.
- Deep, well-tested chess/rules and search implementation with real variant
  support, perft/fuzz coverage, Lazy SMP and tablebases.
- Broad product surface with consistent persistence, auth, security and
  observability.
- Strong engineering discipline: ADRs, coverage floors, static audits, smoke
  tests, graceful shutdown, crash-safe storage.

### 4. Risks / recommendations

1. **Fix the exporter at the source:** infer the correct start FEN from the
   variant inside `ExportPGN` (and emit `[Variant]`), so every caller produces
   replayable PGN. Then re-run the full suite.
2. **Fix drop `from` reporting** in `/api/state` (use an explicit null/absent
   field rather than `h0`) and align `FromFEN` with `ValidateFEN`.
3. **Route table maintainability:** `handlers.go` is a very large flat switch;
   the route-inventory test helps, but grouping by domain or routing tables
   would reduce merge risk.
4. **`internal/server` size:** ~31k LOC in one package. Extracting services
   (tournaments, analysis, social) would improve cohesion and test times.
5. **Coverage gaps:** root and storage are the lowest-covered packages; the
   documented floors are honest but low.
6. **Working-tree hygiene:** commit the audit tests and fixes, keep artifacts
   (`go-satranc`, `data/`, prompt files) out of the repository.

## Quick start

```sh
make build            # CGO_ENABLED=0 go build -ldflags="-s -w" -o satranc .
./satranc             # http://localhost:8080
make check            # tests, vet, JS checks, smoke tests, static audit, build
make ci               # full gates incl. race, coverage, SSE, benchmarks
```

Environment: `ADDR`, `GO_SATRANC_DATA_DIR`, `TRANSPORT_MODE` (`internal`/`ably`),
`ABLY_API_KEY`, `CHESS_THREADS`, `CHESS_TT_MB`, `GO_SATRANC_TB_DIR`,
`GO_SATRANC_TRUSTED_PROXIES`.

## Bottom line

This is an ambitious, unusually complete single-binary chess platform with a
credible own engine, six variants, multiplayer/tournaments, training and social
features, and a serious test/CI culture. It is **close to green**, but as of
this review one Crazyhouse PGN round-trip test fails and should be fixed before
any release; the surrounding uncommitted audit work should be finalised and
committed alongside it.
