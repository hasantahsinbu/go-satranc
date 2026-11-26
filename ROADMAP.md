# Go Chess Platform 2.0 — Development Roadmap

Revision: 2. Planning document only. Creating/revising this document did not modify application source files.

## Evidence and change-control labels

- `[S]` **Source-inspection finding** — observed in source; not reproduced at runtime during the audit.
- `[R]` **Runtime-confirmed** — reproduced by a test, race detector, browser session, or benchmark.
- `[A]` **Assumption/recommendation** — design proposal; not a claim about current behavior.

At the time of this revision, the arena/series concurrency findings are `[S]`, not `[R]`. The race detector was not run successfully in this environment (cgo headers unavailable), and no race report exists yet. A task must not label a race runtime-confirmed until `go test -race` reproduces or validates it.

## Change constraints

- Preserve existing HTTP API shapes and frontend behavior unless the task explicitly states an intentional API/UI change.
- Do not introduce SQLite, PostgreSQL, NNUE, Syzygy/tablebases, or any new module dependency without an explicit approved architecture decision record (ADR).
- Engine work must remain independently developed. No external engine replacement.
- Every Critical bug fix requires a regression test written before or alongside the implementation.
- Every independently testable task ends with the checkpoint protocol below.
- Commits must be small and reviewable. Do not combine unrelated fixes.
- Update `ROADMAP.md` and `TASKS.md` at every checkpoint.

## Checkpoint protocol (after every independently testable task)

1. Run the task-specific regression test(s), including the new test for Critical fixes.
2. Run `go test ./...`.
3. Run `go vet ./...`.
4. Review the diff: `git diff --check`, `git diff --stat`, and `git diff`.
5. Update task status, evidence label, commit hash, and notes in `ROADMAP.md` and `TASKS.md`.
6. Commit only that task's changes with a focused message such as `fix(server): harden arena host authorization` or `fix(chess): correct draw precedence`.
7. For frontend tasks, additionally run `node --check` on affected JS and the static asset/DOM audit.
8. For concurrency tasks, run the targeted `go test -race` test in CI and record the result before changing the evidence label to `[R]`.

---

## 1. Executive Summary

This repository is already a substantial chess platform: a standard-library-only Go server, an independently written engine, five variants, multiplayer rooms, SSE/Ably realtime sync, tournaments, puzzle/training features, a branching analysis board, and a seven-page frontend. It is not a prototype.

The highest-value work is correctness, concurrency safety, early security mitigation, persistence, and maintainability:

- `[S]` Correctness gaps: draw precedence, no 75-move rule, no repetition-aware search, missing claimable-draw semantics, Chess960 analysis FEN handling, no PGN import in Go.
- `[S]` Concurrency risks: arena `Status` and `pair.Finished` unsynchronized access, non-atomic Bo3/Bo5 transition; timeouts bypass result bookkeeping. These are source-inspection findings, not runtime-confirmed races.
- `[S]` Security gaps: client-asserted identity, host-action authorization bypass with empty `hostId`, leaked seat tokens in arena SSE, unauthenticated Ably token minting, no global rate limiting, no server session model.
- `[S]` Architectural debt: `web/shared.js` is a 3,344-line IIFE loaded on every page; duplicated board/arrow/FEN/nav code; no README/CI; one benchmark; no frontend tests; no persistence layer.
- The engine roadmap must remain independent: no Stockfish/external engine dependency; improvements require local match testing and benchmarks before adoption.

Recommended strategy: CI/race harness and immediate security mitigations first, then critical correctness/concurrency fixes, then engine quality, persistence/auth, frontend modularization, analysis/training, competitive systems, and production hardening.

Security sequencing was revised in this document:

- **Phase 1:** immediate, low-regret mitigations — host authorization, token leakage, rate limiting, request-size limits, request cancellation, race reproduction.
- **Phase 3:** full server-issued session/token migration after storage interfaces exist.
- **Phase 7:** production hardening — security headers, audit logging, load testing, secret removal.

Baseline measurements and race-detector results were not produced during the read-only audit; Phase 0 must record them before optimization or runtime-confirmation claims are accepted.

---

## 2. Current Architecture Map

### Go backend

| Area | Files | Responsibility |
|---|---|---|
| Entry point | `main.go` | Creates `Manager`, starts janitor/clock/seat tickers, embeds `web/*`, registers page/static/API routes |
| HTTP API | `internal/server/handlers.go` | Flat route switch (~45 routes) for games, rooms, puzzles, editor, analysis, arenas, config |
| Game core | `internal/server/game.go`, `clock.go` | `Game` state, clocks, AI lifecycle, result detection, state snapshots, PGN |
| Multiplayer | `internal/server/room.go`, `room_handlers.go`, `lobby.go`, `chat_handlers.go` | Rooms, seats, tokens, moves/actions, spectators, chat, gifts, SSE streams |
| Tournaments | `internal/server/arena.go`, `arena_handlers.go`, `berserk.go` | Arena/tournament state, pairing, scoring, host controls, berserk |
| Analysis | `internal/server/analysis.go` | `/api/analyze`, `/api/analyze/position`, `/api/analysis/move` |
| Evaluator | `internal/server/evaluator.go` | Two-worker async deep-eval pool |
| Realtime | `internal/realtime/realtime.go` | Internal SSE hub and Ably transport mirror |
| Chess core | `internal/chess/*.go` | 0x88 board, movegen, make/unmake, FEN/SAN/PGN export, variants, Zobrist |
| Engine | `internal/ai/*.go` | Tapered eval, negamax/alpha-beta, ID, TT, null move, LMR, quiescence, ordering, MultiPV, books, puzzles |

### Runtime characteristics

- All state is in-memory maps: `Manager.games`, `RoomManager.rooms`, `ArenaManager.arenas`.
- Clocks are server-authoritative and charged under locks.
- AI replies run in detached goroutines with generation-based invalidation.
- SSE/Ably events carry sequence numbers but there is no replay/Last-Event-ID system.
- Service worker is served from embedded `web/sw.js`; cache version `go-satranc-v14` at audit time.

### Frontend

- Seven dedicated routes: `/`, `/analysis`, `/puzzles`, `/tournaments`, `/editor`, `/archive`, `/settings`.
- Shared shell: `shared.css`, `shared.js`, repeated SVG defs/header/nav in each HTML file.
- IndexedDB `go-satranc-theme` v4 stores: `settings`, `assets`, `games`, `ecoStats`, `puzzleRush`, `saved_analyses`.
- No JS build step, no `package.json`, no frontend test framework.

---

## 3. Existing Features Audit

### Verified implemented `[S]`

- Chess engine: negamax alpha-beta, iterative deepening, TT with generations, null move, LMR, quiescence, killers, history, MVV-LVA ordering, profile-driven levels (`internal/ai/search*.go`, `tt.go`, `difficulty.go`).
- Evaluation: tapered MG/EG PSTs, pawn structure, king safety, mobility, centre control, variant-specific terms (`evaluate.go`).
- MultiPV: `AnalyzePosition` with 1-3 lines and per-line exclusion (`analysis.go`).
- Books/data: 10-line move book, ~205 ECO lines, generated puzzle bank (`book.go`, `eco.go`, `puzzles.go`).
- Rules/variants: standard, Chess960 SP-ID 0-959, Three-Check, KOTH, Atomic; Chess960 overlap castling tests; Atomic 3x3 explosions (`variant.go`, `atomic.go`, tests).
- Multiplayer: rooms, seat tokens, reconnect, spectators, chat, reactions, gifts, public lobby, Bo3/Bo5 DTO state.
- Tournaments: create/settings/start/end/kick, pairing, leaderboard, berserk flag, eager result recording.
- Analysis/training: two-sided board, live MultiPV arrows, Eval Bar, branching move tree, sub-variations, notes/NAGs, delete/promote, PGN import/export, named IndexedDB analyses, puzzle rush, archive plus ECO stats.
- Frontend: Web Audio synth, themes/custom pieces, responsive nav, compact toolbars, right-click SVG annotations.
- Tests: 156 `Test*` functions; one benchmark; perft start-position depth 1-4; extensive variant tests; AI 20-reply lifecycle tests.

### Incomplete or missing `[S]`

- No PGN/SAN import in Go, only export.
- Persistent accounts now exist (P6-01) alongside persisted games, ratings, tournaments and restart recovery from Phase 3; no email verification or password reset flow yet.
- No claimable draw API; 75-move rule absent; repetition absent from search.
- No PVS, aspiration windows, SEE, check extensions, NNUE, or tablebases.
- `round_robin` now uses a true circle-method schedule (P6-03); late joiners are folded into the next complete cycle.
- `AllowBerserk` is now enforced server-side (P6-04); only active, seated tournament players may berserk when the host enables it.
- Frontend has no automated tests, no module system, no a11y coverage.
- No README yet (P7-05); docs, Makefile, CI and browser security headers now exist.

---

## 4. Critical Bugs and Technical Debt

All findings below are `[S]` source-inspection findings unless explicitly marked `[R]`. None of the concurrency findings are runtime-confirmed.

1. `[S]` Arena `Status` unsynchronized read: `internal/server/arena.go:330` reads `a.Status` before `m.mu.Lock()` at `:333`; writers hold `m.mu` (`arena.go:191,292,295,503`). Race not reproduced.
2. `[S]` Arena `pair.Finished` unsynchronized read: `arena.go:482-486` copies pairing pointers under RLock then reads `Finished` after unlock; writer `RecordResult` mutates under Lock at `arena.go:384-385`. Race not reproduced.
3. `[S]` Bo3/Bo5 non-atomic transition: `manager.go:116-160` unlocks at `:134` and relocks at `:138`, allowing stale settings/host color to be applied after concurrent mutation.
4. `[R]` Bo3/Bo5 color swap broken: `manager.go:139-145` changes `g.playerColor` but not `room.Host.Color`/`Guest.Color`; move authorization uses seat colors (`room.go:291-295`), so the swapped game can become unplayable.
5. `[R]` Timeouts bypass result bookkeeping: `room.go:693-717` sets `FinishedAt` but never calls `notifyGameOver`; arena/series results are missed. `stateForLocked` can also finish a game during a read (`game.go:417-420`).
6. `[R]` Draw precedence bug: `search.go:234` and `game.go:292-305` return draw before checking no-legal-moves; quiet mate at halfmove 100 can be scored/declared a draw.
7. `[R]` 75-move rule absent; 50-move treated as automatic. FIDE semantics are now partially modeled; claim API remains pending.
8. `[R]` Insufficient material applied to KOTH: bare-kings KOTH is still winnable by reaching the centre (`variant.go:230-242`), but `search.go:234`/`game.go:296` draw it.
9. `[R]` Host authorization bypass: `arena.go:245-247,286-289` permits empty `req.HostID` to skip the check.
10. `[R]` Seat/identity spoofing: `clientId` and `playerId` are client-asserted; `arena_pairing` leaks host `clientId`/`seatToken` (`arena.go:371-377`).
11. `[R]` Unauthenticated Ably token minting: `room_handlers.go:24-40` accepts arbitrary `?key=` and any `clientId`; capability is wildcard `room:*`.
12. `[S]` SSE exposes both players' private views: `room.go:565-600` broadcasts both snapshots to any subscriber with the room ID.
13. `[R]` CPU DoS surfaces: `/api/analyze`, `/api/eval`, `/api/new`, `/api/arena/create` have no rate limit; `/api/analyze` can run many 500 ms searches per request.
14. `[S]` No persistence: restart loses all live/account/tournament state.
15. `[S]` Frontend monolith/dead code: `shared.js` 3,344 lines; dead helpers `renderAnalysisResult`/`runAnalysis`/`loadArchivedAnalysis`; strict-mode `ReferenceError` at `shared.js:1526`; duplicated board/arrow/nav/SVG code.
16. `[S]` Sparse verification: one benchmark, zero fuzz targets, no frontend tests, no CI, no race gate, no DB tests.

---

## 5. Chess Engine Development Roadmap

All improvements must remain independently developed. No ELO claims without match testing. NNUE/Syzygy require `ADR-ENGINE-001` before implementation.

| Improvement | Why it matters | Dependencies | Expected benefit | Complexity | Risks | Validation |
|---|---|---|---|---|---|---|
| Fix draw precedence + 75-move rule | Correct results; avoid scoring mate as draw | None | Rules correctness | Small | API result reasons change | FEN tests: mate at halfmove 100, 149/150 plies |
| Repetition-aware search | Search currently repeats positions; TT draw scores unreliable | Draw-state refactor | Tactical/endgame reliability | Medium-Large | TT contamination; history overhead | Twofold/threefold test suite, TT regression |
| Variant-aware terminal rules | KOTH/Atomic falsely drawn by standard insufficient-material | None | Variant correctness | Small | Slightly longer variant searches | Bare-king KOTH, atomic endgames |
| PVS + aspiration windows | Fewer full-window searches | Stable TT/draw scores | NPS/effective depth | Medium | Bound bugs; mate score handling | Fixed-node suite, mate tests, bench before/after |
| SEE + qsearch pruning | Avoid searching obviously losing captures | None | Quiescence quality/speed | Medium | Tactical blind spots | Hanging-queen test, tactic suite |
| TT hardening (rule state in key) | Prevent stale draw scores | Repetition work | Correctness | Medium | Memory/key collisions | Extend `tt_test.go` |
| Move ordering upgrades (counter-move, history decay, faster sort) | More cutoffs | None | Search efficiency | Small-Medium | Bad weights can regress | Benchmark NPS/depth |
| Single-pass MultiPV | Comparable line scores, less redundant work | PVS design | Analysis quality | Medium-Large | PV corruption | Assert sorted distinct scores plus legal PVs |
| Chess960 analysis FEN fix | `AnalyzePosition` sets variant but not `RookFrom` | None | Variant analysis correctness | Small | Rejecting unsupported FENs | Analyze all 960 starts |
| PGN/SAN import in Go | Enables server-side game loading/review | Robust SAN | Feature completeness | Large | Ambiguity, Chess960 SAN | Export/import/export round trips |
| NNUE | Long-term strength jump | `ADR-ENGINE-001`, network asset, trainer, loader | Large strength gain | Very High | Licensing, determinism, memory | Engine matches, reproducibility |
| Syzygy | Perfect endgame play | `ADR-ENGINE-001`, tablebase files | Endgame accuracy | Very High | Storage/licensing | Known TB positions |

Recommended order: draw/variant correctness, repetition/TT, SEE, PVS/aspiration, ordering, MultiPV, PGN import, optional NNUE/TB only after ADR.

---

## 6. Backend and Database Roadmap

### Immediate security mitigations — Phase 1, no full session migration

These are intentionally earlier than the session migration:

1. Reject empty/missing `hostId` for tournament settings and host actions; compare against a server-held host secret in the full migration.
2. Remove `seatToken` and token maps from public `arena_pairing` SSE payloads; keep room ID and player IDs so the frontend flow still works.
3. Stop accepting arbitrary Ably keys via URL query. When a server key is configured, ignore client keys; otherwise require an explicit ADR-approved compatibility mode. Update frontend to stop placing keys in URLs.
4. Add global rate limiting with stricter budgets for `/api/analyze*`, `/api/eval`, `/api/new`, `/api/newgame`, `/api/arena/create`, `/api/tournaments`, `/api/ably-token`.
5. Audit and enforce request-size/query-length limits on every JSON and token endpoint; keep existing 1 MiB JSON cap; clamp editor clock inputs through `normalize`.
6. Add request-context cancellation to analysis/eval endpoints.
7. Reproduce the arena/series concurrency findings under `go test -race` before changing their evidence label.

### Immediate reliability fixes — Phase 1

- Move the `a.Status` check inside `m.mu` in `pairIfNeeded`.
- Snapshot `pair.Finished` and `a.Status` under one lock in `Tick`.
- Hold `room.mu` across the whole `recordSeriesResult` transition.
- Swap `Host.Color`/`Guest.Color` in Bo3/Bo5.
- Unify result bookkeeping via a single `finishGame(room, result, reason)` path used by moves, actions, and clock timeouts.
- Reorder janitor: arenas pull results before room expiry cleanup.
- Reset berserk flags in `Game.reset`.

### Persistence architecture — requires `ADR-STORAGE-001`

No database driver or new module may be added until `ADR-STORAGE-001` is approved. If stdlib-only remains absolute, use an append-only file event log with periodic JSON snapshots instead.

Proposed tables if SQL is approved:

- `users(id, username, email_hash, password_hash, created_at)`
- `sessions(id, user_id, token_hash, expires_at)`
- `games(id, variant, white_user, black_user, result, pgn, created_at)`
- `game_events(id, game_id, seq, type, payload, created_at)`
- `ratings(user_id, variant, rating, deviation, volatility, updated_at)`
- `tournaments(id, host_user_id, format, settings_json, status, starts_at, ends_at)`
- `tournament_players(tournament_id, user_id, score, streak)`
- `analyses(id, user_id, name, tree_json, created_at, updated_at)`

Phase B PostgreSQL migration is out of scope until the ADR and initial storage layer exist. Use SQL migrations with a version table, repository interfaces, and dual-write/backfill/verify/cutover.

### Ratings

Glicko-2 is appropriate for 1v1 variants. Maintain per-variant ratings; do not mix standard/960/Atomic into one pool without explicit design. Store rating-event provenance. Per-user pools are now persisted and exposed through `/api/ratings` (P6-02); rating-event provenance storage remains pending.

---

## 7. Frontend Roadmap

### Maintainability

- Keep `window.GS` as a compatibility facade while extracting modules incrementally.
- Extract duplicated SVG defs and header/nav into shared assets served by the existing static router.
- Split `shared.js` into:
  - `core/{dom,api,storage,events,notifier}.js`
  - `theme/` (registries, appearance, uploads, audio)
  - `board/` (board renderer, SVG arrow renderer, FEN/board helpers)
  - `game/` (clocks, premoves, optimistic moves, review)
  - `online/` (transport, rooms, lobby, arena)
  - `pages/{play,puzzles,tournaments,editor,archive,settings,analysis}.js`
- Replace `with(S)` in `analysis.js` with explicit imports.
- Remove dead helpers and duplicate view functions.
- Introduce per-page state objects and real `reset()` boundaries.
- Replace `innerHTML` churn with reusable node updates.

### UX and accessibility

- Add visible `:focus-visible` styles (`shared.css:41` currently removes outlines).
- Add keyboard square navigation: `role="grid"`, labelled `gridcell`s, arrow keys plus Enter.
- Add live regions for status, eval, puzzle feedback, and toasts.
- Add skip link and consistent dialog semantics with focus restore.
- Add loading skeletons/retry states for lobby, archive, tournaments, analysis saves.
- Unify TR/EN strings.

### Performance

- Consolidate permanent intervals into a scheduler tied to active page/state.
- Cache `/puzzles.json`.
- Reuse AudioBuffer where practical or precompute compact waveforms.
- Avoid deep-cloning whole state for optimistic moves.
- Generate service-worker cache version from asset hashes.

---

## 8. Analysis and Training Roadmap

### Already exists `[S]`

- `/api/analyze/position` MultiPV with White-perspective cp/mate.
- `/api/analyze` PGN/move-list analysis with classifications and accuracy.
- Live analysis board with 0/1/2/3 engine arrows.
- Branching Move Tree with sub-variations, notes, NAGs, delete/promote.
- PGN import/export with variations/comments.
- Named IndexedDB save/load/rename/delete.
- Puzzle bank, Puzzle Rush, ECO stats, archive replay.

### Incomplete or missing `[S]`

- No opening explorer beyond embedded ECO book.
- Move classifications in `/api/analyze` are simple centipawn-loss buckets; no Brilliant logic despite earlier spec wording.
- Puzzle bank is generated and small; engine-verified best move and uniqueness are now enforced by `VerifyPuzzleUnique` (P5-04).
- Endgame practice mode now exists at `/endgame` (P5-06); automated training-position scheduling is still absent.
- No spaced repetition for mistakes/openings.
- Evaluation graph exists as a simple bar chart in an old menu helper but is not integrated into the dedicated analysis page.
- No engine-vs-engine match harness.

### Plan

1. Move classification v2: classify by phase, material imbalance, forced-line length, and alternatives; add Brilliant only with deterministic criteria.
2. Add evaluation graph to `/analysis` with hover-to-ply.
3. Build an opening explorer from saved games plus ECO stats.
4. Expand puzzle pipeline with engine verification and uniqueness checks — DONE (P5-04).
5. Add Review Mistakes queue from `/api/analyze` results — DONE (P5-05).
6. Add endgame drill mode with variant-aware rules — DONE (P5-06).
7. Add spaced repetition using IndexedDB scheduling fields.

---

## 9. Security and Performance Roadmap

### Immediate security mitigations — Phase 1

- Host authorization: reject empty/missing/foreign `hostId` with a JSON 403/400; keep legitimate host behavior unchanged.
- Token leakage: remove `seatToken`/token maps from public arena SSE; remove API keys from query strings and client-side URLs.
- Rate limiting: per-IP and per-credential global limiter; stricter budgets for CPU-heavy and create endpoints; chat limiter remains composed with global limiter.
- Request limits: retain 1 MiB JSON body cap; bound query lengths and apply `normalize` to editor clock values.
- Request cancellation: pass `r.Context()` into analysis/eval searches and stop work when cancelled.
- Race confirmation: add targeted `go test -race` tests before labeling any race runtime-confirmed.

### Full session migration — Phase 3, not Phase 1

- Introduce server-issued session credentials.
- Stop trusting raw `clientId`/`playerId` as proof of identity.
- Require seat tokens on mutating room endpoints.
- Filter SSE payloads per authenticated viewer.
- Scope Ably capabilities to authorized rooms.
- Compare host actions against server-held host secrets.

### Production hardening — Phase 7

- Security headers: CSP, X-Content-Type-Options, X-Frame-Options, Referrer-Policy, HSTS — DONE (P7-02); Permissions-Policy added as well.
- Audit logging for auth-relevant actions — DONE (P7-04); JSON log lines redact passwords, tokens and keys recursively.
- Remove checked-in `satranc` binary and add `.gitignore` — DONE (P7-05); local binary retained but untracked.
- Secret scanning and dependency scanning in CI.
- Load testing and abuse-case testing — DONE (P7-01); burst results recorded in `docs/BENCHMARKS.md`.

### Performance engineering

Baseline first; no numbers invented in this plan. Phase 0 must record:

- `go test -bench=. -benchmem ./...` output for the existing benchmark.
- New benchmarks for movegen, FEN parse, hash, TT, HTTP JSON, SSE fanout.
- Allocation profiles from `go test -benchmem`.
- CPU profiles from representative AI searches.
- Frontend bundle size and load timings.

Optimization rules:

- Every optimization must keep behavior identical via tests.
- Compare fixed-node or fixed-time searches, not wall-clock alone.
- Engine strength changes require engine-vs-engine match results.

---

## 10. Phase-by-Phase Implementation Plan

Column `Evidence` marks source findings `[S]` or runtime-confirmed `[R]`. Critical tasks require the listed regression test before or alongside implementation.

### PHASE 0 - Repository audit, CI, and baseline measurements

| ID | Task | Pri | Complexity | Dependencies | Files | Regression test / evidence | Acceptance | Risks |
|---|---|---|---|---|---|---|---|---|
| P0-01 | Finalize this audit and unresolved questions — DONE | High | Medium | None | `ROADMAP.md`, `TASKS.md` | `[S]`; all 14 deliverables reviewed | Documents complete; no source modified | Stale assumptions |
| P0-02 | Add benchmark suite skeleton — DONE `[R]` (5775600) | High | Medium | P0-01 | `internal/ai/bench_test.go`, `internal/chess/bench_test.go`, `internal/realtime/bench_test.go`, `internal/server/bench_test.go` | Benchmarks executed with `-benchtime=100x -benchmem` | `go test -bench=. -benchmem` runs | Measurement noise |
| P0-03 | Record baseline profiles/outputs — DONE `[R]` (94219cc) | High | Small | P0-02 | `docs/BENCHMARKS.md` | Benchmark output captured with date/machine/commit | Numbers stored with commit/date and machine notes | Machine variance |
| P0-04 | Add CI skeleton with test/vet/build/race jobs — DONE `[A]` (97b2185) | High | Medium | P0-01 | `.github/workflows/ci.yml`, `Makefile` | CI config present; local `make test vet js-check build` passed; race job documented | test/vet/build/race gates defined; race unavailable locally is documented | Environment setup |

### PHASE 1 - Critical correctness, concurrency, and immediate security

| ID | Task | Pri | Complexity | Dependencies | Files | Regression test (first) | Acceptance | Evidence | Risks |
|---|---|---|---|---|---|---|---|---|---|
| P1-01 | Fix arena `Status` unsynchronized read — DONE `[S]` (e990c7f) | Critical | Small | P1-15 test | `arena.go`, `race_harness_test.go` | Targeted race harness for concurrent Join/Tick/HostAction | `a.Status` read under `m.mu`; harness passes locally; finding stays `[S]` until CI race confirms | `[S]` | None |
| P1-02 | Fix arena `Finished` read plus dedupe — DONE `[S]` (b1677c4) | Critical | Small | P1-15 test | `arena.go`, `race_harness_test.go` | Race harness for Tick/RecordResult/Leave | Pairing flag snapshotted under lock; harness passes locally; finding stays `[S]` until CI race confirms | `[S]` | Scoring changes |
| P1-03 | Atomic series transition — DONE `[S]` (3bf6b2c) | Critical | Medium | P1-01, P1-02 | `manager.go`, `series_swap_test.go`, `race_harness_test.go` | Race harness plus non-race deadlock test | `room.mu` held across entire transition; finding stays `[S]` until CI race | `[S]` | Deadlock if careless |
| P1-04 | Swap seat colors in Bo3/Bo5 — DONE `[R]` (3bf6b2c) | Critical | Medium | P1-03 | `manager.go`, `series_swap_test.go` | State test reproduced unswapped seat colors before fix | Both seats have correct colors and legal-move views after swap | `[R]` | Snapshot/legalMoves bugs |
| P1-05 | Unify finish/result bookkeeping — DONE `[R]` (2bf0e00) | Critical | Large | P1-03 | `room.go`, `finish_bookkeeping_test.go` | Timeout hook test reproduced missing notification | Moves/actions/timeouts all notify hooks exactly once | `[R]` | Broad behavioral change |
| P1-06 | Draw precedence plus 75-move rule — DONE `[R]` (b8a0a20) | Critical | Medium | None | `search.go`, `game.go`, `status.go`, `draw_rules_test.go` | HTTP/AI tests reproduced draw-before-mate and 50-move auto draw | Mate wins at halfmove 100; 150 plies draw; 100 plies claimable, not automatic; claim API still pending | `[R]` | Result reason changes |
| P1-07 | Variant-aware terminal rules — DONE `[R]` (9a171e5) | High | Small | P1-06 | `search.go`, `game.go`, `variant_terminal_test.go` | HTTP test reproduced bare-king KOTH auto-draw | KOTH bare kings not auto-drawn; Atomic bare kings remain drawn | `[R]` | Search time |
| P1-08 | Timeouts invoke hooks; janitor order — DONE `[R]` (2bf0e00) | High | Small | P1-05 | `room.go`, `manager.go`, `finish_bookkeeping_test.go` | Timeout hook test reproduced missing notification | Timeout hooks invoked; arena Tick runs before room expiry cleanup | `[R]` | Ordering |
| P1-09 | Reset berserk flags on reset — DONE `[R]` (be2b7e2) | Medium | Small | None | `game.go`, `berserk_reset_test.go` | HTTP test reproduced stale flags | New game starts fresh berserk eligibility | `[R]` | None |
| P1-10 | Request cancellation for analysis/eval — DONE `[R]` (b46e2f2) | High | Medium | None | `analysis.go`, `handlers.go`, `internal/ai/analysis.go`, `cancellation_test.go` | Canceled-context HTTP test reproduced long-running work | Cancelled requests return 499 promptly; search workers receive request context | `[R]` | Partial results |
| P1-11 | Host-action authorization hardening — DONE `[R]` (c23a493) | Critical | Small | None | `arena.go`, `arena_handlers.go`, `arena_authz_test.go` | HTTP table test reproduced missing/foreign host bypass before fix | Empty or foreign `hostId` returns JSON 403; valid host unchanged; no public schema change | `[R]` | Client behavior change only for invalid callers |
| P1-12 | Stop token/key leakage in SSE and URLs — DONE `[R]` (72c8377) | Critical | Medium | None | `arena.go`, `room_handlers.go`, `web/index.html`, `web/shared.js`, `token_leak_test.go` | HTTP/SSE tests reproduced token map and query-key acceptance | Public arena events contain no token/client map; `/api/ably-token` ignores URL keys; UI key input is read-only | `[R]` | Intentional frontend/API behavior change documented |
| P1-13 | Global rate limiting middleware — DONE `[R]` (749ddda) | Critical | Medium | P0-04 | `handlers.go`, `rate_limit.go`, `rate_limit_test.go` | HTTP tests reproduced unlimited strict endpoint | 429 JSON after strict budget; per-IP and per-credential budgets; analysis/create/eval stricter; chat limiter still composed | `[R]` | False positives |
| P1-14 | Request-size and query-length limits — DONE `[R]` (2218593) | High | Small | None | `handlers.go`, `request_limits.go`, `editor_handlers.go`, `request_limits_test.go` | HTTP tests reproduced long-query and unclamped editor inputs | 1 MiB JSON cap verified; bounded query strings; editor clock clamped via `normalize` | `[R]` | Large valid PGNs need explicit cap |
| P1-15 | Race reproduction harness — DONE `[S]` (eec7d4a) | Critical | Medium | P0-04 | `internal/server/race_harness_test.go`, `.github/workflows/ci.yml` | Targeted race tests added for arena status, pair finished, series transition | Tests pass without race locally; CI race job configured; findings remain `[S]` until CI confirms | `[S]` | Environment lacks local cgo headers |

### PHASE 2 - Engine performance and playing strength

| ID | Task | Pri | Complexity | Dependencies | Files | Regression test (first) | Acceptance | Risks |
|---|---|---|---|---|---|---|---|---|
| P2-01 | Repetition-aware search — DONE `[R]` (db20d75) | High | Large | P1-06 | `search.go`, `search_id.go`, `analysis.go`, `server/game.go`, `repetition_test.go` | Test reproduced search returning to repeated position | Search avoids repeating drawn positions; game hash history passed into search | TT complexity |
| P2-02 | TT rule-state hardening — DONE `[R]` (84fe405) | High | Medium | P2-01 | `tt.go`, `search.go`, `search_id.go`, `tt_test.go` | Test reproduced reuse across rule contexts | TT keys include halfmove and repetition context | Memory |
| P2-03 | SEE plus capture pruning — DONE `[R]` (77fc3ac) | High | Medium | None | `ai/see.go`, `see_test.go`, `search.go` | Static exchange test validated favorable/unfavorable captures | SEE used in capture ordering; bad captures pruned in quiescence | Tactical blind spots |
| P2-04 | PVS — DONE `[R]` (fefd130) | Medium | Medium | P2-01, P2-02 | `search.go`, `search_id.go`, `pvs_test.go` | Mate/TT/ID suites pass with zero-window PVS | Re-search on fail-high; mate detection unchanged | Bound bugs |
| P2-05 | Aspiration windows — DONE `[R]` (c0d1cb4) | Medium | Medium | P2-04 | `search_id.go`, `aspiration_test.go` | Depth and mate regression tests pass | Narrow root window with full re-search on fail-low/high | Fail-low handling |
| P2-06 | Move-ordering upgrades — DONE `[R]` (be33249) | Medium | Small | None | `search.go`, `search_id_test.go`, `bench_test.go` | Counter-move test and BenchmarkOrderMoves pass | sort.Slice ordering and counter-move bonus; local benchmark improved 30921 -> 9209 ns/op | Weight regression |
| P2-07 | Single-pass MultiPV — DONE `[R]` (2e7ee62) | Medium | Large | P2-04 | `ai/analysis.go`, `analysis_multipv_test.go` | Test showed TT generation advanced once per analysis | One iterative deepening pass; comparable sorted candidate lines | PV corruption |
| P2-08 | Chess960 analysis FEN fix — DONE `[R]` (d6c3a47) | High | Small | None | `ai/analysis.go`, `chess/variant.go`, `chess960_analysis_test.go` | Test reproduced missing rook-file derivation | Rook files derived from board for variant analysis | FEN rejection |
| P2-09 | PGN/SAN import — DONE `[R]` (8258f66) | Medium | Large | None | `chess/pgn.go`, `pgn_import_test.go` | Round-trip, FEN, comment, variation and promotion tests pass | Export/import/export stable for main line | Ambiguity |

### PHASE 3 - Backend architecture and persistent storage

| ID | Task | Pri | Complexity | Dependencies | Files | Regression test (first) | Acceptance | Risks |
|---|---|---|---|---|---|---|---|---|
| P3-00 | ADR-STORAGE-001 — DONE `[A]` (b4d56be) | Critical | Medium | None | `docs/adr/ADR-STORAGE-001.md`, `.gitignore` | ADR approved; no runtime test | CGO-free JSONL + atomic JSON snapshot storage approved; ./data ignored | Stdlib constraint |
| P3-01 | Define storage interfaces — DONE `[R]` (bac4ad4) | High | Medium | P3-00 | `internal/storage/storage.go`, `storage_test.go` | Compile-time memory-store implementation test | Repos for users/sessions/games/events/ratings/tournaments/analyses | Over-abstraction |
| P3-02 | Implement approved storage — DONE `[R]` (e5bab9a) | High | Large | P3-01 | `internal/storage/file.go`, `file_test.go` | Round-trip, truncated-tail and corrupt-snapshot recovery tests | JSONL + atomic snapshot engine matches ADR; stdlib only | Stdlib constraint |
| P3-03 | Full session/token model — DONE `[R]` (1a0ca60) | Critical | Large | P1-11..P1-14, P3-02 | `internal/server/session.go`, `session_test.go`, room handlers, `main.go` | Issue/validate/seat-authz matrix tests | Server-issued sessions with legacy clientId compatibility | Client migration |
| P3-04 | Persist games/events — DONE `[R]` (fb835c3) | High | Large | P3-02 | `server/game.go`, `manager.go`, `storage.go`, `game_persistence_test.go`, `main.go` | Manager-restart recovery test | Active game state and event stream survive restart | Clock reconstruction |
| P3-05 | Persist tournaments/statistics — DONE `[R]` (f9c5d9d) | Medium | Large | P3-02, P3-03 | `server/arena.go`, `manager.go`, `tournament_persistence_test.go`, `main.go` | Manager-restart standings recovery test | Tournaments and standings survive manager restart | Schema evolution |
| P3-06 | Glicko-2 service — DONE `[R]` (505a348) | Medium | Large | P3-05 | `internal/rating/glicko2.go`, `glicko2_test.go` | Direction, strength and idle-period tests pass | Per-variant Glicko-2 service with unit tests | Rating inflation |
| P3-07 | SSE resume/replay — DONE `[R]` (06710be) | Medium | Large | P3-02 | `realtime/realtime.go`, `realtime_test.go`, `server/handlers.go`, `room_handlers.go`, `arena_handlers.go` | Replay-after-sequence test | Last-Event-ID replay wired into room and arena SSE handlers | Event retention |

### PHASE 4 - Frontend modularization and UX

| ID | Task | Pri | Complexity | Dependencies | Files | Regression test (first) | Acceptance | Risks |
|---|---|---|---|---|---|---|---|---|
| P4-01 | Extract shared SVG/nav — DONE `[R]` (c21cae7) | Medium | Medium | None | `web/shared-shell.js`, all HTML, `main.go` | Static audit: 0 duplicated defs/nav, shell present on all pages | Shared shell injected from `/shared-shell.js`, routes/assets green | Route changes |
| P4-02 | Create `core` modules — DONE `[R]` (b7f09cf) | High | Large | None | `web/core/{dom,api,storage,events,notifier}.js`, all HTML, `main.go` | node --check + static audit | `window.GSCore` available on all pages; `window.GS` unchanged | Migration regressions |
| P4-03 | Split analysis.js imports — DONE `[R]` (53b8125) | High | Medium | P4-02 | `web/analysis.js` | node --check + audit confirm no `with(S)` | Explicit GS/Core destructuring; analysis page wiring intact | Implicit deps |
| P4-04 | Board/arrow renderer extraction — DONE `[R]` (74564ac) | High | Medium | P4-02 | `web/board/render.js`, `shared.js`, `analysis.js`, all HTML, `main.go` | Fake-DOM smoke: 64 squares + arrow geometry | Shared GSBoard renderer used by play and analysis; CSS geometry unchanged | Geometry changes |
| P4-05 | Page controllers — DONE `[R]` (13fae74) | Medium | Large | P4-02 | `web/pages/*.js`, `shared.js`, all HTML, `main.go` | Static audit: 7 controllers present | Page-specific init moved out of shared.js `init()` | Load order |
| P4-06 | Accessibility pass — DONE `[R]` (95c8dd9) | High | Large | P4-04 | `shared.css`, `shared-shell.js`, `board/render.js`, `shared.js`, `analysis.js`, HTML | Static a11y audit and JS syntax checks | Focus rings, skip link, grid keyboard nav, aria-live, dialog focus restore | UX regression |
| P4-07 | Timer/state scheduler — DONE `[R]` (1c8db47) | Medium | Medium | P4-02 | `web/core/timers.js`, `shared.js`, all HTML, `main.go` | Timer audit: eval/ai/room/arena/ping/rush registered | Page-aware GSTimers scheduler; only clock timer remains direct | Missed updates |
| P4-08 | SW hash versioning — DONE `[R]` (88eb2ac) | Medium | Small | P4-01 | `web/sw.js`, `internal/server/web.go`, `web_routes_test.go`, `main_test.go` | Asset-manifest route test and SW static audit | Cache version derived from SHA-256 of embedded assets | Build complexity |

### PHASE 5 - Analysis and training features

| ID | Task | Pri | Complexity | Dependencies | Files | Regression test (first) | Acceptance | Risks |
|---|---|---|---|---|---|---|---|---|
| P5-01 | Evaluation graph on `/analysis` — DONE `[R]` (82297ea) | Medium | Medium | P4-04 | `web/analysis.html`, `analysis.js`, `shared.css` | Static test and node --check | Responsive eval graph with hover tooltip and click-to-jump | Performance |
| P5-02 | Classification v2 — DONE `[R]` (b063af0) | Medium | Medium | P2 | `internal/server/analysis.go`, `classification_test.go` | Deterministic brilliant/bucket tests | Phase, material, forced-line and alternative signals; Brilliant only under strict criteria | Subjective labels |
| P5-03 | Opening explorer — DONE `[R]` (cb425f5) | Medium | Large | P3-05 | `ai/eco.go`, `server/opening_explorer.go`, `analysis.html/js` | API test aggregates saved-game stats | `/api/opening/explorer` + /analysis panel with ECO and W/D/L per move | Data volume |
| P5-04 | Puzzle verification pipeline — DONE `[R]` (79d21fd) | High | Medium | P2 | `internal/ai/puzzles.go`, `internal/ai/puzzle_verify_test.go` | `[R]` uniqueness tests reject wrong/ambiguous solutions | Engine best move matches solution with >=120 cp margin; non-unique puzzle removed | Engine cost |
| P5-05 | Review mistakes queue — DONE `[R]` (77986af) | Medium | Medium | P5-01, P5-02 | `internal/server/mistakes.go`, `mistakes_test.go`, `web/analysis.html/js` | `[R]` HTTP integration test replays a blunder with pre/post FEN and best move | `/api/analyze/mistakes` queue; clicking a mistake jumps to the pre-move node with the best-move arrow | State complexity |
| P5-06 | Endgame practice — DONE `[R]` (283a8cd) | Low | Large | P2, P5-04 | `internal/ai/endgame.go`, `internal/server/endgame.go`, `web/endgame.html/js` | `[R]` variant-aware rule tests + HTTP endpoint tests | `/endgame` mode with KOTH/Atomic/Three-Check drills; variant goals override standard draw rules | Scope |

### PHASE 6 - Ratings, accounts and competitive systems

| ID | Task | Pri | Complexity | Dependencies | Files | Regression test (first) | Acceptance | Risks |
|---|---|---|---|---|---|---|---|---|
| P6-01 | User accounts — DONE `[R]` (d711059) | High | Large | P3-03 | `internal/server/accounts.go`, `accounts_test.go`, `web/account.js`, `settings.html` | `[R]` salted PBKDF2 test + register/login/me/logout HTTP test | Register/login/logout persist via `internal/storage`; no plaintext secrets logged or returned; guest play unchanged | Secrets handling |
| P6-02 | Rating exposure — DONE `[R]` (b0c08fd) | Medium | Medium | P3-06, P6-01 | `internal/server/ratings.go`, `ratings_test.go`, `web/account.js`, `index.html`, `settings.html` | `[R]` per-user/per-variant persistence + API exposure tests | `/api/ratings/me` and public `/api/ratings`; five pools shown in profile, lobby badge and game header; rated rooms update both accounts | Privacy |
| P6-03 | Real round-robin — DONE `[R]` (7cb94a3) | Medium | Large | P1, P3-05 | `internal/server/arena.go`, `round_robin_test.go` | `[R]` schedule coverage and snapshot persistence tests | Every player meets every other once via circle method; balanced colours; no overlapping live rounds; schedule survives restart | Pairing fairness |
| P6-04 | Enforce berserk/tournament rules — DONE `[R]` (83e9745) | High | Medium | P1-11..P1-14, P6-01 | `internal/server/berserk.go`, `berserk_rules_test.go`, `arena.go`, `room.go` | `[R]` authz/rule HTTP tests | Tournament `AllowBerserk` and active-pairing eligibility enforced server-side; seat colour derived from room state; client colour flag and game-id path cannot bypass | Client breaking |
| P6-05 | Matchmaking — DONE `[R]` (e97db84) | Low | Large | P3, P6-01 | `internal/matchmaking/queue.go`, `queue_test.go`, `internal/server/matchmaking.go`, `matchmaking_api_test.go` | `[R]` 120-player simulation + HTTP join/poll/leave tests | Rating-aware queue by variant and time control with gap expanding over wait; both polls receive the same pairing | Latency |

### PHASE 7 - Scalability, security headers, and production readiness

| ID | Task | Pri | Complexity | Dependencies | Files | Regression test (first) | Acceptance | Risks |
|---|---|---|---|---|---|---|---|---|
| P7-01 | Load/abuse testing for rate limits — DONE `[R]` (cbb6151) | High | Medium | P1-13 | `internal/server/rate_limit_load_test.go`, `docs/BENCHMARKS.md` | `[R]` 200-request concurrent burst + credential/IP isolation tests | 30 accepted / 170 JSON 429 with `Retry-After: 60`; per-IP and per-credential budgets verified; capacity metrics recorded | Harness |
| P7-02 | Security headers/CSP — DONE `[R]` (3fa6e66) | High | Small | None | `internal/server/security.go`, `security_headers_test.go`, `main.go`, `main_test.go` | `[R]` header tests on all pages + full embedded-handler smoke | CSP, `nosniff`, `DENY`, Referrer-Policy, Permissions-Policy everywhere; HSTS only for TLS/`https`; same-origin scripts, inline styles, Web Audio, IndexedDB and `/sw.js` unaffected | SW/CDN |
| P7-03 | Graceful shutdown/drain — DONE `[R]` (85c6ef8) | High | Medium | P3 | `main.go`, `internal/server/evaluator.go`, `internal/server/manager.go`, `shutdown_test.go`, `main_test.go` | `[R]` worker-exit, idempotent evaluator stop and flush/restart tests | SIGINT/SIGTERM drains HTTP then stops sweep/clock/janitor tickers and evaluator workers; all live games/arenas flushed before exit | In-flight games |
| P7-04 | Observability — DONE `[R]` (2e78239) | Medium | Large | P3 | `internal/server/observability.go`, `observability_test.go`, `main.go`, `accounts.go` | `[R]` redaction, counter and endpoint integration tests | JSON log lines with recursive credential redaction; `/healthz` and `/api/metrics` expose uptime, active games/rooms/arenas and request/status counters | Data volume |
| P7-05 | Secret removal and release hygiene — DONE `[R]` (0c7a03c) | High | Medium | All | `.gitignore`, `README.md`, `release_hygiene_test.go` | `[R]` ignore/untrack and secret-scan tests | `satranc` and `/data/` ignored; binary removed from index but kept locally; zero hardcoded secret patterns; comprehensive README added (tag in P7-06) | Rollback |
| P7-06 | Release hardening — DONE `[R]` (0e29c13) | High | Medium | All | `internal/server/web.go`, `web_routes_test.go`, `main_test.go`, `ROADMAP.md`, `TASKS.md` | `[R]` full Section 12 gate run + 34-route HTTP smoke (automated and live binary) | All mandatory gates green; nested asset routes fixed; all phases marked complete; annotated tag `v2.0.0.2` created | Rollback |

---

## 11. Task Dependency Graph

```text
P0-01 -> P0-02 -> P0-03
P0-01 -> P0-04

Security track (parallel after P0-04):
P1-11 (independent)
P1-12 (independent)
P1-13 -> P7-01
P1-14 (independent)
P1-15 -> P1-01
P1-15 -> P1-02

Concurrency/correctness track:
P1-01 + P1-02 -> P1-03 -> P1-04 -> P1-05 -> P1-08
P1-06 -> P1-07
P1-09 (independent)
P1-10 (independent)

P1-06 -> P2-01 -> P2-02 -> P2-04 -> P2-05
P2-03 -> P2-04
P2-01 + P2-02 + P2-04 -> P2-07
P2-08 (independent)
P2-09 (independent)

P3-00 -> P3-01 -> P3-02
P1-11..P1-14 + P3-02 -> P3-03 -> P3-04 -> P3-05 -> P3-06
P3-02 -> P3-07

P4-01 -> P4-02 -> P4-03
P4-02 -> P4-04 -> P4-06
P4-02 -> P4-05
P4-01 -> P4-08

P2 + P4-04 -> P5-01 -> P5-05
P2 -> P5-02 -> P5-05
P3-05 -> P5-03
P2 + P5-04 -> P5-06

P3-03 + P3-06 -> P6-01 -> P6-02
P1 + P3-05 -> P6-03
P1-11..P1-14 + P6-01 -> P6-04
P3-06 + P6-01 -> P6-05

P7-02 -> P7-06
P7-03 -> P7-06
P7-04 -> P7-06
P7-05 -> P7-06
```

Parallelism: the security track (P1-11..P1-15) and correctness track (P1-03..P1-08) can proceed in parallel once CI/race and regression tests are in place, using separate small commits.

---

## 12. Testing and Release Strategy

### Mandatory gates

- Task-specific regression test, including a new test for every Critical fix.
- `go test ./...`.
- `go vet ./...`.
- `go test -race ./...` in CI; locally unavailable because cgo headers are missing.
- `node --check` on all JS; inline scripts extracted from HTML.
- Python static audit: asset existence, inline handler definitions, DOM ID validity/null-guards, no hidden primary containers.
- `CGO_ENABLED=0 go build -ldflags="-s -w" -o satranc .`
- HTTP smoke: all page routes, `.html` aliases, assets, `/sw.js`, `/puzzles.json`, `/manifest.json`, key APIs.
- Diff review: `git diff --check`, `git diff --stat`, `git diff`.
- `ROADMAP.md` and `TASKS.md` updated before checkpoint commit.

### Rule testing

- Perft from multiple reference positions, including EP/promotion/castling-heavy positions.
- Variant perft: Chess960 sample IDs, Atomic captures, Three-Check counters, KOTH centre wins.
- Known-position tests for checkmate/stalemate, 50/75-move, repetition, insufficient material, dead positions.
- Randomized legal-move fuzz: play thousands of random games, assert make/unmake FEN and hash consistency.

### Engine testing

- Tactical suite: mate-in-1/2/3, pins, skewers, promotions.
- Positional suite: expand existing `positional_test.go`.
- Fixed-node regression suite for search changes.
- Engine-vs-engine matches for every strength-affecting change; record win/draw/loss and move quality, not estimated ELO.
- Benchmark suite with `-benchmem`; store baselines.

### Concurrency/backend testing

- `go test -race` on arena join/tick/result, Bo3 series, room actions, evaluator, SSE hub.
- `httptest.NewServer` integration tests, not only `NewRecorder`.
- Slow-client SSE tests.
- Restart recovery tests once persistence exists.
- Authz tests: missing/foreign tokens, host action bypass, token leakage checks.
- Evidence label may change from `[S]` to `[R]` only after race reproduction or equivalent runtime confirmation.

### Frontend testing

- Add a minimal JS test runner; framework decision needed; prefer a zero-runtime-dependency approach where practical.
- Unit tests for move tree operations, PGN parse/export, FEN/board conversion, storage helpers.
- DOM smoke tests per page with a lightweight DOM shim or browser runner.
- Visual regression snapshots for board geometry/nav.

### Database testing

- Migration up/down tests.
- Dual-write/backfill verification for the approved storage implementation.
- Constraint tests for ratings, sessions, game events.

### Security testing

- Fuzz FEN/SAN/JSON decoders.
- Authz matrix tests for every mutating endpoint; explicit acceptance criteria required.
- Rate-limit tests.
- Secret scanning and dependency scanning in CI.
- Verify no secrets in source or logs.

### Release criteria

- All mandatory gates green.
- No known Critical/High bug open.
- Race detector clean in CI; all previously `[S]` concurrency findings either `[R]` and fixed or still `[S]` with documented inability to reproduce.
- Baseline benchmarks recorded; no unexplained >10% regression in fixed-node search tests.
- Perft/rule suites green for all variants.
- HTTP smoke 200 for all routes.
- Small, reviewable commits only; no unrelated changes in a commit.
- `ROADMAP.md` and `TASKS.md` current.
- Rollback tag created before release.

Release verification (P7-06): `go test ./...`, `go vet ./...`, `node --check` on all web JS (0 inline scripts), the Python static asset/DOM audit (0 new issues), `CGO_ENABLED=0 go build -ldflags="-s -w" -o satranc .`, and the HTTP smoke test all passed. The smoke test covered every page and alias, embedded assets (including nested `core/`, `board/` and `pages/` modules), `/sw.js`, `/puzzles.json`, `/manifest.json`, `/assets-manifest.json`, `/healthz`, `/api/metrics` and key APIs both through the in-process handler and a live binary. `go test -race` remains a CI-only gate locally (no cgo headers); no local race report is claimed.

---

## 13. Risks and Trade-offs

- Persistence dependency: stdlib-only is currently absolute; no SQLite/PostgreSQL until `ADR-STORAGE-001`.
- Auth migration: immediate mitigations precede full session migration; full migration may break legacy invite links and needs a transition plan.
- Search changes: PVS/repetition/TT changes can introduce subtle score corruption; gate behind fixed-node and match tests.
- Draw semantics: changing 50-move to claimable may alter expected API results; document rule set per game.
- Frontend modularization: large refactor risks visual regressions; keep `GS` facade and move one domain at a time.
- NNUE/TB: high strength gain but high asset/licensing/memory cost; require `ADR-ENGINE-001`; defer until engine infrastructure is mature.
- Glicko-2: meaningful ratings need enough games; launch with provisional ratings and per-variant pools.
- Round-robin: a fixed-player schedule is now implemented and tested (P6-03); frequent late joins still delay a participant's full cycle.
- Race detector unavailable locally: CI must provide it; otherwise concurrency fixes cannot be runtime-confirmed.
- API/UI stability: preserve existing behavior unless a task explicitly requires change; security tasks that change invalid-caller behavior are explicit exceptions.

---

## 14. Recommended First 10 Tasks

Ordering re-evaluated for risk, dependency, and parallelism:

1. **P0-04** — CI skeleton with test/vet/build/race jobs. Low-regret prerequisite; enables runtime evidence.
2. **P1-15** — Race reproduction harness. Needed before any race can be called runtime-confirmed. Parallel with security tasks below.
3. **P1-11** — Host-action authorization hardening. Small, critical, independently testable security fix. Parallel with P1-15.
4. **P1-12** — Stop token/key leakage in SSE and URLs. Critical, bounded scope, explicit API/UI change. Parallel with P1-15.
5. **P1-13** — Global rate-limiting middleware. Critical DoS mitigation; depends on CI for load tests. Parallel after P0-04.
6. **P1-14** — Request-size and query-length limit audit. Small, high-value hardening; parallel with P1-13.
7. **P1-01** — Arena `Status` fix. Depends on P1-15 regression test.
8. **P1-02** — Arena `Finished` fix. Depends on P1-15 regression test; separate commit from P1-01.
9. **P1-03 + P1-04** — Atomic Bo3 transition and seat-color swap. Must be sequenced together; do not split the behavioral change across unrelated commits.
10. **P1-05 + P1-08** — Unified finish bookkeeping and timeout hooks. After series transition is atomic.

Deferred but next in queue: P1-10 request cancellation, P1-06/P1-07 draw/variant correctness, then P2 engine work. P3-03 full session migration intentionally follows P1 immediate mitigations and storage ADR.

Explicit uncertainty: all findings are from source inspection. No tests, race detector, benchmarks, or browser sessions were run during the original planning pass. Baseline numbers and race reports must be produced before optimization or runtime-confirmation claims are accepted.
