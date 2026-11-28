# go-satranc

A standard-library-only Go chess platform with an independently written engine, five variants, realtime multiplayer, tournaments, analysis tools and a dependency-free frontend.

## Features

- **Chess core:** 0x88 board, full legal move generation, make/unmake, FEN/SAN/PGN import and export, Zobrist hashing, perft-tested rules.
- **Variants:** Standard, Chess960 (SP-ID 0–959), Three-Check, King of the Hill and Atomic, each with variant-aware terminal rules.
- **Engine:** iterative deepening alpha-beta with transposition table, PVS, aspiration windows, null-move pruning, LMR, quiescence with SEE, killers/history, MultiPV and tapered evaluation. No external engine dependency.
- **Play:** local games against the AI, public/private rooms with seat tokens, reconnect, spectators, chat, reactions, gifts, best-of-3/5 series and SSE realtime sync (optional Ably transport).
- **Tournaments:** arena and true round-robin scheduling (circle method), leaderboards, streaks, host controls, server-enforced berserk eligibility.
- **Analysis and training:** MultiPV arrows, evaluation graph with ply jump, branching move tree with NAGs and comments, move classification v2, opening explorer, replayable mistakes queue, engine-verified puzzle bank and variant-aware endgame drills.
- **Accounts and ratings:** PBKDF2-HMAC-SHA256 password hashes, server-issued sessions, per-variant Glicko-2 ratings exposed via API and shown in the UI; guest play remains fully supported.
- **Operations:** JSONL append-only storage with atomic snapshots, graceful signal shutdown with durable flush, security headers/CSP, global rate limiting, redacted structured logs, `/healthz` and `/api/metrics`.

## Architecture

| Layer | Location | Responsibility |
|---|---|---|
| Entry point | `main.go` | Storage setup, restore, background workers, HTTP routing, security/metrics middleware, signal shutdown |
| HTTP API | `internal/server/handlers.go` and `*_handlers.go` | Flat route switch for games, rooms, arenas, accounts, ratings, analysis and matchmaking |
| Game core | `internal/server/game.go`, `clock.go` | Authoritative clocks, game state, results, PGN, persistence hooks |
| Multiplayer | `internal/server/room.go`, `lobby.go`, `chat_handlers.go` | Rooms, seats, tokens, SSE streams, chat and gifts |
| Tournaments | `internal/server/arena.go`, `berserk.go` | Pairing, round-robin schedule, scoring, eligibility checks |
| Analysis | `internal/server/analysis*.go`, `mistakes.go` | Engine analysis, classifications, opening stats, mistakes queue |
| Accounts | `internal/server/accounts.go`, `session.go`, `ratings.go` | Registration/login, sessions, per-variant ratings |
| Matchmaking | `internal/matchmaking/queue.go` | Rating-aware queue with wait-dependent range expansion |
| Storage | `internal/storage/` | Repository interfaces and stdlib JSONL + snapshot implementation (`ADR-STORAGE-001`) |
| Engine/ratings | `internal/ai/`, `internal/rating/` | Search, evaluation, books, puzzles, Glicko-2 |
| Frontend | `web/` | Embedded HTML/CSS/JS modules, shared `window.GS` facade, service worker |

All state is in memory during runtime; durable state is written through `internal/storage`. The binary embeds `web/*`, so no separate asset server is needed.

## Build

Requirements: Go 1.22+ and Node.js (only for syntax checks). No Go module dependencies are used.

```sh
CGO_ENABLED=0 go build -ldflags="-s -w" -o satranc .
```

Or: `make build`. The compiled `./satranc` is ignored by Git but kept locally for execution.

## Test

```sh
make check          # go test, go vet, node --check, build
make ci             # check + race + benchmarks (race needs cgo headers)
CGO_ENABLED=0 go test ./...
go vet ./...
node --check web/shared.js   # or any other JS file
```

Benchmarks and recorded capacity metrics live in `docs/BENCHMARKS.md`. The Go stdlib static audit (`make static-audit`) checks asset references and DOM IDs across `web/*.html`, `web/**/*.js` and `scripts/*.js`; no Python runtime is required.

## Run

```sh
./satranc                      # listens on :8080 by default
ADDR=127.0.0.1:9000 ./satranc  # custom address
```

Environment variables:

| Variable | Purpose |
|---|---|
| `ADDR` | HTTP listen address (default `:8080`) |
| `GO_SATRANC_DATA_DIR` | Persistent storage directory (default `./data`) |
| `TRANSPORT_MODE` | `internal` (default) or `ably` realtime transport |
| `ABLY_API_KEY` | Optional server-side Ably key for the transport mirror |

Pages: `/` (play), `/analysis`, `/puzzles`, `/tournaments`, `/editor`, `/archive`, `/settings`, `/endgame`.

Operations endpoints:

- `GET /healthz` — liveness and uptime.
- `GET /api/metrics` — uptime, active games/rooms/arenas and request/status counters.
- `GET /assets-manifest.json` — hash of embedded assets used for service-worker versioning.

SIGINT/SIGTERM triggers an orderly drain: HTTP requests finish, background tickers and evaluator workers stop, and all live games and tournaments are flushed to storage before exit.
