# go-satranc

A standard-library-only Go chess platform with an independently written engine, seven variants, realtime multiplayer, tournaments, live TV, analysis tools and a dependency-free frontend.

## Features

- **Chess core:** 0x88 board, full legal move generation, make/unmake, FEN/SAN/PGN import and export, Zobrist hashing, perft-tested rules.
- **Variants:** Seven variants: Standard, Chess960 (SP-ID 0–959), Three-Check, King of the Hill, Atomic, Crazyhouse and Antichess (Yemece). Each has variant-aware terminal rules. Crazyhouse supports pocket capture, promoted-piece reversion, `P@e4` drops, pocket FEN/SAN and search-aware drops. Antichess enforces mandatory captures, allows king captures and wins on material loss or a moveless side to move.
- **Engine:** iterative deepening alpha-beta with transposition table, PVS, aspiration windows, null-move pruning, LMR, quiescence with SEE, killers/history, MultiPV, tapered evaluation, Lazy SMP workers (`1..4`, capped to CPU cores) and a 3–4 piece endgame tablebase with exact three-piece retrograde analysis and cached four-piece DTM proofs. No external engine dependency.
- **UCI engine:** `./go-satranc --uci` is a standalone stdin/stdout UCI engine with Hash, Threads, OwnBook, UCI_Variant and UCI_Chess960 options; it never opens storage or starts the HTTP server.
- **Opening book:** pure-Go Polyglot hashing and a committed embedded `book_default.bin`, external `GO_SATRANC_BOOK` loading, weighted move bars in `/openings` and `/analysis`, and legacy line/ECO fallback.
- **Play:** local games against the AI, public/private rooms with seat tokens, reconnect, spectators, chat, reactions, gifts, best-of-3/5 series and SSE realtime sync (optional Ably transport). Multi-premove queues (up to 3, numbered and colour-coded) make bullet play responsive.
- **Competitive modes:** 3-minute deterministic 1v1 Puzzle Battle with live opponent scores/strikes and a post-match summary; simultaneous exhibitions with 4–8 boards, active-turn alerts and instant board switching.
- **Tournaments:** arena, true round-robin (circle method) and Swiss (ADR-TOURNEY-001) with Sonneborn–Berger/Buchholz tiebreaks, crosstable, byes and forfeits; leaderboards, streaks, host controls, server-enforced berserk eligibility. Arena scoring uses the Fire rule (4/2 points while on a 2+ win streak, reset on draw/loss) plus exactly +1 for a Berserk win.
- **Live TV:** `/tv` and the home-page live card select the strongest ongoing public game, stream featured/tick/reaction frames over SSE, and offer ephemeral, rate-limited spectator reactions without touching player clocks, state or chat.
- **Analysis and training:** MultiPV arrows, evaluation graph with ply jump, branching move tree with NAGs and comments, move classification v2, opening explorer, replayable mistakes queue, engine-verified puzzle bank, automatically generated tactical puzzles from reviewed games, and variant-aware endgame drills.
- **Training and study:** server-persisted opening repertoires with PGN branches, SM-2 rehearsal with gated hints, verified tactical motif tags with Turkish terminology, puzzle rating/streak progression, and a multi-chapter `/studies` notebook with branching variations, NAGs, arrows, comments, playback and read-only share links. `/coordinates` adds a 30-second coordinate speed trainer, and blindfold mode hides piece glyphs while keeping every square and input path usable.
- **Opening rehearsal:** `/openings` teaches the first five moves (10 plies) of 12 curated lines with a 30-second timer and concise Turkish “Ana Fikir” plan cards instead of deep theory trees.
- **Fair play:** post-game and tournament reports combine move-time consistency, top-1 engine agreement, critical evaluation spikes and tab-visibility telemetry into an advisory clean/watch/review verdict. It never auto-bans.
- **PWA / offline:** `web/manifest.json`, 192/512 SVG icons and a hashed service worker cache make the app installable and keep the shell/assets available offline. The header shows online/offline state; API-backed play resumes when the host server is reachable.
- **Bots:** six independently configured personalities (Aggressive Gambiteer, Solid Positional, Tactical Hunter, Endgame Specialist, Fast Blitz, Adaptive Rating-Based) with clock-aware budgets and an always-move fallback.
- **Accounts and ratings:** PBKDF2-HMAC-SHA256 password hashes, server-issued sessions, per-variant Glicko-2 ratings exposed via API and shown in the UI; guest play remains fully supported. Authenticated PGN/repertoire/analysis export and sample-labelled player analytics.
- **Phase 10 pillars:** a TB5 tablebase package/CLI, dimension-aware custom/fairy variants (`/variant-maker`), a framed search cluster (`--worker`, `--master-listen`), zero-config LAN discovery (`/lan`), a deterministic Turkish coach and printable report (`/report`), a board-image scanner and browser voice mode (`/scanner`), weekly leagues/daily quests/puzzle studio (`/leagues`, `/puzzle-studio`), and a 500-player chaos/pprof harness (`--stress`). Every new page is embedded, precached, smoke-tested and rate-limited.
- **Operations:** JSONL append-only storage with atomic snapshots and crash-safe compaction, verified backup/restore, graceful signal shutdown with durable flush, security headers/CSP, global rate limiting, redacted structured logs with a hash-chained audit log, `/healthz` and `/api/metrics`.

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
| Phase 10 tablebase | `internal/ai/tb5/` | Four-slot retrograde WDL/DTM tables, RLE/bitpacked file format, checksummed manifest, bounded probe cache |
| Custom variants | `internal/chess/custom/`, `internal/ai/custom.go` | Separate width/height geometry, fairy movement, FEN/SAN/share code, bounded alpha-beta |
| Cluster | `internal/ai/cluster/` | Length-prefixed JSON frames, HMAC challenge/response, root split, worker/drain lifecycle |
| LAN | `internal/lan/` | Signed UDP beacons, TTL peer map, sanitized `/api/lan/*`; no server-side peer fetch |
| Coach | `internal/coach/` | Deterministic feature extraction and Turkish templates; no LLM/network |
| Scanner/voice | `internal/server/scanner*.go`, `web/core/voice.js` | Bounded stdlib image decode, editable FEN, browser-only speech enhancement |
| Leagues/quests/studio | `internal/server/league*.go`, `quest*.go`, `puzzle_studio*.go` | UTC weekly settlement, deterministic daily quests, proven puzzle publishing |
| Stress | `internal/stress/` | Isolated HTTP chaos campaign, CPU/heap/goroutine profiles, bounded shutdown |
| Frontend | `web/` | Embedded HTML/CSS/JS modules, shared `window.GS` facade, service worker |

All state is in memory during runtime; durable state is written through `internal/storage`. The binary embeds `web/*`, so no separate asset server is needed.

## Difficulty and live configuration

Games use ten selectable difficulty levels (`1` easiest … `10` strongest). Each
level is a complete engine profile (search depth, wall-clock cap, opening-book
plies, root-score noise and move-selection policy); the exact targets are in
`docs/MISSION4_REPORT.md`. Legacy names (`easy`, `medium`, `hard`) and the six
bot personalities remain valid difficulty tokens.

Active games accept a live, no-reload configuration change:

```
PATCH /api/game/{id}/difficulty
Content-Type: application/json

{"difficulty":"7"}          # or {"level":7}
```

Success returns `200` with `{ok, gameId, difficulty, name, depth, timeBudgetMs,
targetElo, state}`. Invalid values return `400`; unknown games return `404`.
The board, move history and clocks are untouched; any search already running is
cancelled and invalidated before the new profile takes effect. Spectating the
public-game lobby is restricted to authenticated registered accounts.

## Build

Requirements: Go 1.22+ and Node.js (only for syntax checks). No Go module dependencies are used.

```sh
CGO_ENABLED=0 go build -ldflags="-s -w" -o satranc .
```

Or: `make build`. The compiled `./satranc` is ignored by Git but kept locally for execution.

## Test

```sh
make check          # go test, go vet, node --check, static DOM/asset audit, build
make cover          # full suite + coverage floors from docs/COVERAGE.md
make sse-live       # all three SSE endpoints through the real wrapped server
make observability  # request counters + log redaction
make ci             # all of the above + race + benchmarks
CGO_ENABLED=0 go test ./...
go vet ./...
node --check web/shared.js   # or any other JS file
make js-smoke       # every page/feature VM smoke script, including TV, coordinates, studies and blindfold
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
| `CHESS_THREADS` | Lazy SMP worker count, clamped to `1..min(4,NumCPU)` |
| `CHESS_TT_MB` | Transposition-table memory budget (default 16 MB) |
| `GO_SATRANC_TB_DIR` | Optional tablebase cache directory (defaults under `GO_SATRANC_DATA_DIR`) |
| `GO_SATRANC_BOOK` | Optional external Polyglot `.bin`; corrupt or missing files fall back to the embedded book without crashing |

Pages: `/` (play), `/analysis`, `/puzzles`, `/tournaments`, `/editor`, `/archive`, `/settings`, `/endgame`, `/account`, `/lessons`, `/explorer`, `/leaderboard`, `/studio`, `/articles`, `/openings`, `/battle`, `/simul`, `/tv`, `/coordinates` and `/studies`. The export controller (`web/pages/export.js`) is exposed through the authenticated `/api/export` endpoint.

### UCI engine

```sh
./go-satranc --uci
```

A minimal session:

```
uci
isready
position startpos moves e2e4 e7e5
go depth 8
stop
quit
```

Supported options are `Hash` (MB, 1..1024), `Threads` (1..4, clamped to CPU), `OwnBook` (true/false), `UCI_Variant` (standard, chess960, threecheck, kingofthehill/koth, atomic, crazyhouse, antichess) and `UCI_Chess960`. `go` accepts `depth`, `movetime`, `nodes`, `wtime`/`btime`/`winc`/`binc`, `infinite`, `ponder` and `searchmoves`. Diagnostics go to stderr only; stdout is protocol-only.

### Opening book

A compact Polyglot book is embedded in the binary. Point `GO_SATRANC_BOOK` at a readable `.bin` to override it; malformed, truncated or missing files are ignored with a warning and the embedded book remains active. `OwnBook` in UCI toggles the same process-wide switch. Weighted move probabilities appear in `/openings` and in the `#analysisBook` panel on `/analysis`; API responses add an optional `book` object to `/api/openings/lookup`, `/api/analyze/position`, `/api/analysis/move` and `/api/opening/explorer`.

### Phase 9 features

- **Puzzles from games:** completed reviews can generate owner-scoped, engine-verified puzzles with a motif, estimated difficulty and a “Maçtan üretildi” badge. Filter them in `/puzzles` with the source selector; the same server-side move/hint validation applies to generated and bank puzzles.
- **Arena Fire + Berserk:** a win is 2 points, 4 while the player is on a 2+ win streak; a draw is 1, 2 while on fire. A Berserk win adds exactly +1, and a draw or loss resets the streak.
- **Live TV:** `/api/tv/featured`, `/api/tv/events` (SSE `tv_featured`, `tv_tick`, `tv_reaction`) and `POST /api/tv/reaction` power `/tv` and the home card. Reactions are ephemeral and rate-limited per client.
- **Blindfold:** persisted `blindfoldMode` hides glyphs on the play and analysis boards while keeping squares, coordinates, drag/click input, keyboard entry and the move list usable; Peek has a three-use budget per game.
- **Coordinate trainer:** `/coordinates` runs a 30-second orientation-aware drill with hits, misses, accuracy, average reaction time and per-orientation best scores stored locally.
- **Studies:** `/api/study/get`, `/api/study/share` and `/api/study/shared` complement the existing owner-scoped notebook API. Trees use `internal/chess.TreeNode` with bounded validation and read-only share links.

Additional Phase 8 endpoints: `/api/battle/{create,join,start,answer,state,events}`, `/api/simul/{create,join,start,move,state,events}`, `/api/tablebase/probe`, `/api/openings/drills` (+ `/verify`), `/api/game/{id}/fairplay`, `/api/game/{id}/telemetry` and `/api/arena/{id}/fairplay`. PWA icons are served from `/icons/`.

Additional endpoints: `/api/export?format=json|pgn`, `/api/analytics`, `/api/repertoire` (+ `/import`, `/export`, `/delete`, `/review`, `/hint`), `/api/tactics/motifs`, `/api/tactics/puzzles`, `/api/tactics/result`, `/api/tactics/progress`, `/api/study` (+ `/share`, `/shared`, `/delete`), `/api/personalities`, `/api/claim`.

Operations endpoints:

- `GET /healthz` — liveness and uptime.
- `GET /api/metrics` — uptime, active games/rooms/arenas and request/status counters.
- `GET /assets-manifest.json` — hash of embedded assets used for service-worker versioning.

SIGINT/SIGTERM triggers an orderly drain: HTTP requests (including SSE) finish, in-flight engine searches are cancelled, background tickers and evaluator workers stop, and all live games and tournaments are flushed and compacted before exit.

## Phase 10 additions

### Pages and routes

New pages: `/variant-maker`, `/lan`, `/leagues`, `/scanner`, `/report`,
`/puzzle-studio` (also `/puzzles/create`). They are registered in
`pageRoutes`, `webAssetFiles`, the service-worker fallback precache and the
top/mobile navigation. All scripts are `defer`red and all user strings are
rendered with `textContent`.

New API routes (all exact-method, body-limited and rate-limited):

- `GET /api/tablebase/tb5/status`, `POST /api/tablebase/tb5/generate`
  (loopback + local operator token only), extended
  `POST /api/tablebase/probe`.
- `/api/variant/*`, `/api/variants`, `/api/variant-game/*`.
- `GET /api/cluster/status`, `GET /api/cluster/jobs`.
- `GET /api/lan/peers`, `GET /api/lan/status`.
- `POST /api/coach/report`.
- `POST /api/scanner/classify`.
- `/api/leagues/*`, `/api/quests/*`, `/api/puzzle-studio/*`.

### CLI

```
go-satranc --gen-tb5 --tb5-dir /path --tb5-endgames KQvKP,KRvKP   --tb5-threads 2 --tb5-memory-mb 512 --tb5-verify
go-satranc --worker --master 192.168.1.10:9090
go-satranc --master-listen 127.0.0.1:9090 --master-token-file token
go-satranc --stress --stress-players 500 --stress-duration 90s   --stress-cpu /tmp/cpu.pprof --stress-heap /tmp/heap.pprof
```

`--gen-tb5`, `--worker` and `--stress` never open the HTTP server or the
user's data directory. The stress harness creates its own temp store and
loopback server. All profiles are mode 0600 files; no pprof handler is ever
mounted over HTTP.

TB5 files use an explicit 136-byte little-endian header, 2-bit WDL blocks,
uint16 DTM blocks, a SHA-256 checksum and an atomic manifest. The file name is
always one of the five canonical material names inside `GO_SATRANC_TB_DIR`
(fallback `GO_SATRANC_DATA_DIR/tablebase`). A missing or unverified table is
reported as `proven:false`, never as a draw.

**Compute limitation:** KQvKP/KRvKP generation resolves captures through exact
three-piece tables, but pawn promotion leaves the material and requires
additional four-piece retrograde tables. Building those tables exceeds the
Phase 10 Termux campaign budget (the first one did not complete within a
60-minute run), so no incomplete table is published and `--gen-tb5` exits
non-zero for materials that need them. The generator, format, verifier and
probe path are implemented and tested; the full all-material compute milestone
is recorded as an environmental/compute limitation in
`docs/PHASE10_BUG_ANALYSIS.md`.

### Environment

- `GO_SATRANC_TB_DIR` — tablebase directory (fallback data dir/tablebase).
- `GO_SATRANC_LAN=0` — disable LAN advertising; `GO_SATRANC_LAN_SECRET`
  enables signed beacons; `GO_SATRANC_LAN_NAME` sets the advertised device
  name. Peer names/IPs are local-network data, never auto-trusted.
- `GO_SATRANC_CLUSTER_TOKEN` — cluster HMAC secret. A non-loopback
  `--master-listen` without a token refuses to start.
- `GO_SATRANC_TB5_TOKEN` — local operator token for the loopback-only TB5
  generate endpoint (the CLI is preferred).

Camera/microphone are allowed only for `self` in Permissions-Policy, never
wildcards. The scanner processes one bounded upload in memory and stores
nothing. Voice mode uses the browser's own speech implementation, is opt-in,
and the application itself sends no audio; a vendor-backed browser may process
speech remotely. Camera requires HTTPS or localhost; upload remains the
fallback.

### Verification

```
make js-check js-smoke static-audit
CGO_ENABLED=0 go test -count=1 ./...
go vet ./...
bash scripts/cover_gate.sh
make sse-live observability
```

The new smoke scripts are `tb5_smoke.js`, `cluster_smoke.js`, `lan_smoke.js`,
`coach_report_smoke.js`, `scanner_smoke.js`, `voice_smoke.js`,
`variant_maker_smoke.js`, `leagues_smoke.js`, `quests_smoke.js`,
`puzzle_studio_smoke.js` and `stress_smoke.js`.

## Release 2.1.0

`v2.1.0` is an annotated local tag created in the V21-76 release task after the
dependency closure V21-01…V21-75. See `docs/RELEASE_CHECKLIST.md` for the gate
list, rollback tag and verification evidence. No remote push is performed by
the release task.

## v3.0 / v4.0 implementation record

This working tree implements the V30 and V40 task registers in `docs/TASKS.md`:

- **Phase 14 (Rush/Survival/Studio):** server-authoritative timed sessions,
  pure deterministic scoring, localized custom puzzle creator, versioned
  checksummed share codes and an owner-scoped custom puzzle catalog.
- **Phase 15–16 (Learning/Coach):** embedded versioned lessons, legal-move
  step validation, opening-explorer W/D/L aggregation and drill-down, plus a
  cancellation-aware coach with threat arrows, refutations, win-probability
  estimates and turning-point explanations.
- **Phase 17–18 (Social/Studio UX):** signed expiring challenge links bound
  to authenticated seats, H2H scorecards, deterministic badges, per-variant
  leaderboards, zero-asset Web Audio, CSS-variable themes, Turkish/UCI
  keyboard move entry and cross-tab settings sync.
- **Phase 19–26 (Tuning, backup, studio, articles, chat, rematch, hardening):**
  guarded engine knob registry with deterministic sweeps, versioned checksummed
  backup/restore with isolated targets, lossless PGN tree codec with a
  `/studio` page, structured article platform, profanity-filtered quick chat,
  idempotent server-authoritative rematches with automatic colour reversal,
  segmented checksummed storage with bounded maps, and new fuzz/gate suites.

All routes and behaviours are additive; the existing API/UI facades and
English PGN SAN export are preserved. The annotated `v3.0.0`/`v4.0.0` tags are
planned only — they are not created during planning and no push is performed.
See `docs/RELEASE_CHECKLIST.md`, `docs/A11Y_CHECKLIST.md`, `docs/MEMORY_PROFILE.md`
and `docs/adr/` for the architecture decisions and honest evidence status.

## Phase 8 additions

- **Bullet premoves:** the server keeps a per-seat FIFO of three premoves,
  exposes only the viewer's queue, consumes one move per turn and discards an
  illegal head without dropping the rest. The board colours queue depths 1/2/3.
- **Puzzle Battle & Simul:** dedicated in-memory services with seat tokens,
  deterministic puzzle sequences, SSE projections, per-board authorization and
  post-match summaries.
- **Crazyhouse:** sixth variant with pocket FEN (`[Qnpp]`), SAN drops
  (`N@f3`), promotion reversion, pocket-aware evaluation/search, server moves,
  analysis and UI trays.
- **Search/endgame:** Lazy SMP workers share one TT generation and select the
  deepest completed result deterministically. Three-piece endgames
  (KQvK/KRvK/KPvK) use complete retrograde tables; KBBvK/KBNvK/KQvKR/KRvKP use
  cycle-aware DTM proofs generated in the background and persisted as a
  checksummed cache.
- **Fair play & PWA:** timing/agreement/telemetry reports and installable
  offline shell. See `docs/AUDIT_DEFECTS.md` for the defects found while
  integrating these features.
