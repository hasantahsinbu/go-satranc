# go-satranc — Master Engineering Audit, Architecture Review & v2.1 Roadmap

Revision 4 (evidence-based re-baseline). Date: 2026-11-28. Audit target: repository at HEAD `b6428a3cd0f38f7568d01fcd1a3b3b1a6a5e0a16`, branch `master`. This revision supersedes the earlier uncommitted draft; every finding below was re-checked against the source at HEAD, and every CONFIRMED label is backed by a reproduction executed during this audit. Only `ROADMAP.md` and `TASKS.md` were modified. No application source, test, configuration, data, dependency, binary or README was changed. No Phase 8–13 task was implemented. No release tag was created and no remote was pushed.

---

## 1. Project status and version

| Item | Observed value (this audit) |
|---|---|
| Branch | `master` |
| HEAD | `b6428a3cd0f38f7568d01fcd1a3b3b1a6a5e0a16` (`fix(auth): make logout immediate and stop serving stale account assets`, 2026-11-27) |
| Tags | Only `v2.0.0.2` (lightweight tag object at `1bdee09cc9557c3c96ec94defce1aca0f3e27d88`, tagger 2026-11-27, message `go-satranc 2.0.0.2 - phase 0-7 complete`). No `v2.0.0` or `v2.0.0.1` tag exists in this checkout. |
| Commits after tag | 11: `d77ac2e`, `09d2024`, `61fcb2d`, `c807d13`, `71839b0`, `82fce4e`, `ee2998f`, `290d43a`, `dd33163`, `da58460`, `b6428a3`. |
| Post-tag content | Live runtime/CSP fixes; analysis classification and Turkish SAN fixes; training/graph/puzzle flow; endgame and archive rendering; dedicated `/account`; three sequential logout-UI fixes. |
| Working tree at audit start | `M ROADMAP.md`, `M TASKS.md`, `?? promt1.txt`. The two Markdown modifications were a prior, incomplete audit draft; they were preserved as a hypothesis list and re-verified. `promt1.txt` is the instruction file and was not staged. |
| Go / Node / OS | go1.26.8 linux/arm64; node v22.22.1; Linux 6.17.0-PRoot-Distro aarch64. `go.mod` declares module `go-satranc` with no requirements. |

**What constitutes 2.0.0:** operationally the phase 0–7 implementation frozen at `v2.0.0.2`. The 11 untagged post-tag commits are production fixes and are part of the v2.1 baseline. Prior roadmap claims of "no PGN import", "no PVS/aspiration", "no persistence", "no README", "no CI" are stale; the corresponding code now exists. The audit nevertheless found that several acceptance claims overstate behavior (SEC-04, RULE-01/02/03, ENG-01/02, FE-02/03).

---

## 2. Audit methodology

1. Established exact Git state, tags, log and working-tree status before any conclusion.
2. Produced a complete tracked-file inventory with `git ls-files` (150 Go files, 35 web files, 1 script, docs/CI/config) and classified each file (source, test, asset, config, doc, runtime data, binary, deprecated).
3. Read every source file under `internal/chess/`, `internal/ai/`, `internal/server/`, `internal/storage/`, `internal/rating/`, `internal/matchmaking/`, `internal/realtime/`, all 35 web files, the single script, and all root/CI/docs files. Test files were inspected for coverage claims and target behavior; 45 server test files were read for coverage claims rather than line-by-line.
4. Ran non-destructive baseline gates: `go test`, `go vet`, `go test -cover`, `go test -bench`, `go build` with `CGO_ENABLED=0`, `node --check` on all 26 tracked JS files, and a `go test -race` build attempt. No source was changed to make a gate pass.
5. Ran the built binary on loopback only, with isolated `GO_SATRANC_DATA_DIR` values, to reproduce HTTP/SSE/authorization behavior. No destructive action was sent to the pre-existing runtime data or the pre-existing `./satranc` binary.
6. Created temporary reproduction tests in an isolated copy at `/tmp/opencode/audit-copy` (never in the repository) for chess/engine/server rule findings, executed them, and recorded observed output. All temporary artifacts are removed at the end of the audit.
7. Assigned exactly one evidence status per finding and re-checked line numbers immediately before writing this document.

---

## 3. Audit coverage

| Subsystem | Files discovered | Inspected fully | Partial | Excluded | Coverage |
|---|---|---|---|---|---|
| `internal/chess/` | 26 Go (15 source, 11 test) | 26 | 0 | 0 | 100% source + tests |
| `internal/ai/` | 34 Go (12 source, 22 test) | 34 | 0 | 0 | 100% source + tests |
| `internal/server/` | 75 Go (30 source, 45 test) | 30 source | 45 test files (coverage-claim reading) | 0 | 100% source; partial test-line audit |
| `internal/storage/` | 4 Go | 4 | 0 | 0 | 100% |
| `internal/rating/` | 2 Go | 2 | 0 | 0 | 100% |
| `internal/matchmaking/` | 2 Go | 2 | 0 | 0 | 100% |
| `internal/realtime/` | 4 Go | 4 | 0 | 0 | 100% |
| `web/` | 35 (9 HTML, 25 JS, 1 CSS) | 35 | 0 | 0 | 100% |
| `scripts/` | 1 JS | 1 | 0 | 0 | 100% |
| Root/CI/docs | 12 (`main.go`, `main_test.go`, `release_hygiene_test.go`, `Makefile`, `ci.yml`, `README.md`, `go.mod`, `.gitignore`, docs, `.commandcode/*`) | 12 | 0 | 0 | 100% |
| `data/events.jsonl` | 1 (765,262 bytes, untracked/ignored) | 0 | 0 | 1 | Runtime log; format covered through `internal/storage/file.go` |
| `satranc` binary | 1 (7,536,802 bytes, ignored) | 0 | executed as black box | 1 internals | Generated artifact; not overwritten |

No relevant source file was skipped. Coverage stopped only at binary internals, the untracked runtime log, and the local race-detector build (Section 9). These are declared exclusions, not silent skips.

**Dead / duplicate / unreferenced material (source-verified, not deleted):** `web/editor.js`, `web/puzzles.js`, `web/settings.js` are 1–3-line duplicate stubs, unreferenced by HTML but embedded, routed, hashed, precached and asserted 200 by tests. `window.GSPages` is written by all nine `web/pages/*.js` and read nowhere. Dead JS chains: `renderAnalysisResult`/`runAnalysis`/`loadArchivedAnalysis`, `loadArchivedGame`, `refreshLobby` in `web/shared.js`; duplicate declarations in `web/analysis.js:651-670` vs `789-792`. Dead Go symbols: `Move.isZero`, `ChecksDelivered`, `IsKOTHCenter`, `evaluateFast`, `ttTotalFill`, `rating.Service`/`NewService`, `IndexHandler`, `newClock`, `ListSessionsForUser`.

**Hidden global state:** Zobrist tables (`internal/chess/zobrist.go:3-46`), process-global TT + generation (`internal/ai/tt.go:36-40`), book/ECO caches with wall-clock RNG, puzzle verification cache, `globalChatLimiter`, `defaultEvaluator`, `ablyHTTPClient`, `webAssetFiles`/`pageRoutes`, and 27 module-level `let`s plus the `APP` facade (`web/shared.js:78`). No Go package import cycle was found; `RoomManager` game-over callback and `ArenaManager → RoomManager` are deliberate wiring.

---

## 4. Evidence classification

- **CONFIRMED** — directly demonstrated in this audit by an executed test, benchmark or live HTTP reproduction; runtime detail is recorded.
- **SOURCE-VERIFIED** — established by reading exact code; not dynamically reproduced.
- **SUSPECTED** — plausible defect requiring additional testing; never upgraded without evidence.
- **UNVERIFIED** — required evidence could not be obtained in this environment.
- **NOT APPLICABLE** — feature/subsystem absent from this repository.

A static race is never described as runtime-reproduced: `CGO_ENABLED=1 go test -race ./...` failed to build because cgo headers (`pthread.h`, `stdlib.h`, `stdint.h`, `errno.h`) are absent. Severity: **CRITICAL** (remote exploitation, unauthorized control, competitive-integrity corruption), **HIGH** (major authz weakness, incorrect results, serious availability risk), **MEDIUM** (functional/UX/performance defects), **LOW** (cosmetic, minor gaps), **INFO** (architectural observation).

---

## 5. Architecture map

**Startup / shutdown (`main.go`):** creates `Manager`, opens `storage.FileStore`, restores games and arenas, starts three background workers (seat sweep, 1 Hz clock tick, room/arena janitor), builds `http.Server`, wraps the mux in `SecurityHeaders(Metrics().Middleware(mux))`, waits for SIGINT/SIGTERM, drains HTTP, stops workers and evaluator, then flushes durable state. No request read/write/idle timeouts or `MaxHeaderBytes` are configured.

**HTTP routing (`internal/server/handlers.go:116-243`):** 60 `case` arms covering 61 distinct `/api/` path literals (one arm handles `/api/newgame` and `/api/new`), dispatched by a flat switch; JSON decoding uses `io.LimitReader` of 1 MiB and rejects trailing JSON. Only `/api/auth/me` and `/api/ratings/me` enforce a token; `/api/me` returns 200 even with an invalid cookie. Non-API routes: `/healthz`, `/puzzles.json`, `/manifest.json`, `/sw.js`, `/assets-manifest.json`, and nine embedded HTML pages with `.html` aliases (`internal/server/web.go:44-63`).

**Game lifecycle:** `Manager.Create` → `newGame`/`newMultiplayerGame` → `applyMove` under `g.mu` → `checkGameEnd` → `persistLocked` → `finish`/`notifyGameOver`. Clocks are charged in `TickClocks` and `syncClock`; AI replies run in detached goroutines with generation invalidation.

**Engine lifecycle:** `IterativeDeepening` (PVS + aspiration in `search_id.go`) → `searchCtx` with deadline/cancel, `repeats` map seeded from game history → `negamax`/`quiescence` → global TT with rule-aware keys → `SearchResult` from the last completed iteration. `AnalyzePosition` uses `searchMultiPV`; `evaluator.go` runs a two-worker deep-eval pool.

**Clock lifecycle:** authoritative `Clock` fields under `g.mu`; `RoomManager.TickClocks` and `Manager.TickClocks` run on 1 Hz tickers; berserk halves the clock; gifts add 15 s. Board clocks are not transmitted as authoritative client state.

**Multiplayer lifecycle:** `RoomManager` owns rooms; each `Room` owns `mu`, `Host`/`Guest` seats, `Spectators`, `Version`; lock order `Room.mu → Game.mu`, publish serialized by `publishMu`. `Broadcast` builds per-view snapshots; SSE handlers subscribe to the transport.

**Tournament lifecycle:** `ArenaManager` owns arenas; formats are `arena` and circle-method `round_robin` only. No Swiss, Sonneborn-Berger or Buchholz. Leaderboard sorts score desc, then fewer games; streak bonus applies from the second consecutive win.

**Session lifecycle:** PBKDF2-HMAC-SHA256 accounts, `SessionManager` (in-memory + store), cookie plus JSON-body token, no rotation/expiry sweep, one-token logout.

**Persistence lifecycle:** append-only JSONL events plus atomic temp-file+rename snapshots; production `Flush` re-persists games/arenas but never calls `FileStore.Snapshot()`.

**SSE / Ably event flow:** internal hub with 256-event replay ring and non-blocking publish (drops to full subscribers); Ably mirror transport with wildcard capability and no replay; `ModeFromEnv` defaults to `ably`.

**Frontend initialization:** nine embedded HTML pages load `shared-shell.js`, `shared.css`, `shared.js`, a `pages/<page>.js` controller plus `core/*`, `board/render.js`, `analysis.js` as needed; `document.body.dataset.page` acts as an implicit router; `window.GS`/`GSBoard` facades hold mutable state.

**IndexedDB:** `go-satranc-theme` v4 stores `settings`, `assets`, `games`, `ecoStats`, `puzzleRush`, `saved_analyses`.

**Service worker:** version derived from SHA-256 of `webAssetFiles`; network-first for navigations and static assets, API requests bypass the SW; no explicit offline fallback beyond cached navigation.

---

## 6. Findings — CONFIRMED

Every finding carries ID, severity, evidence, exact path/line range, component, explanation, trigger, impact, reproduction, existing coverage, corrective direction, dependencies and regression test.

### SEC-01 — Tournament host privileges taken over from publicly disclosed `hostId`
- **Severity / evidence:** CRITICAL / CONFIRMED (live HTTP).
- **Location:** `internal/server/arena.go:405-445` (`UpdateSettings`), `448-485` (`HostAction`), `859-862` (`StateLocked`); `internal/server/arena_handlers.go:133-202`.
- **Component:** tournament authorization.
- **Explanation:** `UpdateSettings`/`HostAction` authorize only `req.HostID == a.HostID`; `a.HostID` is copied from an unauthenticated create request (`arena.go:281-292`) and published in every public arena state (`arena.go:867`). No session token is consulted.
- **Trigger:** any anonymous caller reads `/api/arena/state?id=<id>`, copies `hostId`, and POSTs settings/actions with it.
- **Impact:** rename, reconfigure, set password/format, kick players, force start/end — competitive-integrity corruption.
- **Reproduction (executed):** POST `/api/tournaments` `{"playerId":"victim-host",...}` → id `m6vzd5`; GET state → `hostId:"victim-host"`; POST `/tournaments/m6vzd5/settings` with `hostId:"foreign-attacker"` → **403**; with `hostId:"victim-host"` → **200**, `name:"TAKEN OVER"`.
- **Existing coverage:** `arena_authz_test.go:9-48` codifies body `hostId` as the authority; no disclosure/session-binding test.
- **Corrective direction:** bind host role to a server-issued authenticated identity stored at creation; remove `hostId` from request bodies and public DTOs; reject empty values.
- **Dependencies:** `SessionManager`, `AccountService`, host-control UI (`web/shared.js:2309-2340`).
- **Regression test:** create with session token; missing/forged/foreign token → 403; public state contains no usable host credential.

### SEC-02 — Room seats reclaimable and act-able with client-supplied `clientId`, no token
- **Severity / evidence:** CRITICAL / CONFIRMED (live HTTP).
- **Location:** `internal/server/room.go:163-221` (`CreateWithVisibility`/`Join`), `285-296` (`seatOfLocked`), `298-323` (`Start`), `326-477`; `internal/server/session.go:87-115` (`AuthorizeSeat`, token `""` → `true` at 101-103); `internal/server/room_handlers.go:80-152`.
- **Component:** room seats and authorization.
- **Explanation:** host seat ID is `"host-" + realtime.RoomID()`, a separate random token from the room ID. `Join(roomID, clientID)` reclaims the host seat when `clientID` equals `room.Host.ID`, with no token, and the HTTP response returns that seat's existing `seatToken`. Browsers send no session token for room calls, so `AuthorizeSeat` returns true.
- **Trigger:** know the host client ID (returned at creation, present in state/SSE/arena pairing) and POST join/action with it.
- **Impact:** full game takeover — move as victim, resign, gift time, start, forge host privileges.
- **Reproduction (executed):** create public room → `roomId=g6y2pd`, `clientId=host-ehectz`, `seatToken=3bcfbeaadc91be6e33affa3dbf949956478e`; POST `/api/room/join` with only `clientId:"host-ehectz"` → **200** with identical `seatToken`; POST `/api/room/action` with only that `clientId` and `action:"resign"` → **200**.
- **Existing coverage:** `session_test.go:10-34` asserts the token-less legacy path is intended; no negative test for ID-only reclaim.
- **Corrective direction:** remove token-less `AuthorizeSeat` or time-box it behind a flag; never return an existing seat token from unauthenticated `Join`; require seat tokens for `Start`, `Signal`, `Leave`, `GiftTime`, `Chat`, `Berserk`; use ≥128-bit seat IDs.
- **Dependencies:** all room handlers; `web/shared.js:2116,2757-2786,3099-3108`.
- **Regression test:** foreign/guessed ID join rejected; unauthenticated reclaim → 403; foreign ID cannot act even if it matches a visible ID.

### SEC-03 — Unauthenticated Ably token grants wildcard access to every room
- **Severity / evidence:** HIGH / CONFIRMED (live HTTP).
- **Location:** `internal/server/room_handlers.go:24-37`; `internal/realtime/realtime.go:257-283` (capability at 272, TTL at 274).
- **Component:** realtime token minting.
- **Explanation:** `/api/ably-token` requires only a configured server key; the caller controls `clientId`. `CreateTokenRequest` signs `{"room:*":["subscribe","publish","presence"]}` with a 1-hour TTL. No session, seat or room scope is checked.
- **Trigger:** GET `/api/ably-token?clientId=<victim>` and use the token on any `room:<id>` channel.
- **Impact:** spectating private games, forged `state`/`chat` events, presence spoofing, client impersonation.
- **Reproduction (executed):** binary with `ABLY_API_KEY=auditApp.auditKey:auditSecret`; GET token → `capability:"{\"room:*\":[\"subscribe\",\"publish\",\"presence\"]}"`, `ttl:3600000`, `clientId:"victim-player"`.
- **Existing coverage:** `token_leak_test.go:56-78` checks a query-supplied key is ignored; `room_api_test.go:78-86` checks MAC, not scope.
- **Corrective direction:** per-room, per-role capabilities; spectators read-only; bind `clientId` to a validated session/seat; shorten TTL; authenticate the endpoint.
- **Dependencies:** Ably channel names in `arena.go`, frontend token fetch (`web/shared.js:171-180`).
- **Regression test:** capability scoped to room and role; unauthenticated caller cannot obtain a foreign-room token; spectator token has no publish.

### SEC-04 — All SSE streams return HTTP 500 in the live binary (middleware drops `http.Flusher`)
- **Severity / evidence:** CRITICAL / CONFIRMED (live HTTP).
- **Location:** `internal/server/observability.go:40-57` (`countedResponse`), `59-80` (`Middleware`); `main.go:153`; SSE handlers `internal/server/room_handlers.go:232-236,291-295`, `internal/server/arena_handlers.go:96-100`.
- **Component:** HTTP middleware / SSE.
- **Explanation:** `countedResponse` embeds `http.ResponseWriter` but does not implement `http.Flusher`. Because `Metrics().Middleware` wraps the mux, every SSE handler's `w.(http.Flusher)` assertion fails and returns `500 "streaming unsupported"`. `httptest.NewRecorder` implements `Flusher`, so unit tests pass while the real server cannot stream at all.
- **Trigger:** any GET to `/api/rooms/{id}/stream`, `/api/room/events`, `/api/arena/events` on the live binary.
- **Impact:** multiplayer and tournament realtime delivery is non-functional in every mode, including the Ably fallback stream.
- **Reproduction (executed):** live internal-mode server, fresh public room `g6y2pd`; both SSE paths → **500**, body `streaming unsupported\n`.
- **Existing coverage:** `room_api_test.go:96-165` uses `httptest` and checks headers/lifecycle only; `observability_test.go` checks counters, not interface forwarding.
- **Corrective direction:** forward `Flush()` (and `Hijacker`/`Pusher`/`ResponseController` as needed), or apply metrics without wrapping the writer. Add a real `httptest.NewServer` regression test.
- **Dependencies:** `main.go` wrapper chain; all SSE handlers.
- **Regression test:** start `httptest.NewServer(newHandler(...))`, GET an SSE route, assert 200, `text/event-stream`, and a `hello`/`: connected` frame; assert metrics still increment.

### SEC-05 — `/api/analyze` is an unbounded synchronous CPU-exhaustion surface
- **Severity / evidence:** HIGH / CONFIRMED (live HTTP).
- **Location:** `internal/server/analysis.go:411-422,426-559` (budget clamp 455-457, token cap 458, per-ply searches 483-508); `internal/server/mistakes.go:22-55`; `internal/server/rate_limit.go`.
- **Component:** analysis API / availability.
- **Explanation:** each ply performs up to four engine calls with a clamped ≤500 ms budget on the request goroutine, with no worker pool or total per-request cap. Worst case ≈ 400 × 4 × 500 ms ≈ 800 s CPU per request.
- **Trigger:** POST `/api/analyze` with many plies and `budgetMs:500`.
- **Impact:** CPU exhaustion / denial of service; concurrent requests can saturate all cores.
- **Reproduction (executed):** 3 moves at `budgetMs:500` → **6.061 s** wall time (2.329 s CPU-equivalent budget); same 3 moves at 25 ms → **0.328 s**; 40 moves at 500 ms exceeded an 8 s client timeout.
- **Existing coverage:** `feature_batch_b_test.go:9-27`, `cancellation_test.go:13-39` (pre-cancelled context only), `mistakes_test.go:23-91`; no worst-case timing test.
- **Corrective direction:** cap total per-request CPU/wall budget; reduce max plies; route through the bounded `Evaluator` pool or a semaphore; check `r.Context()` between plies.
- **Dependencies:** `internal/server/evaluator.go`, `ai.AnalyzePositionWithCancel`, rate limiter.
- **Regression test:** worst-case request completes under a fixed deadline or is rejected 413/429; N concurrent requests bounded.

### SEC-06 — Default realtime transport contradicts documented default
- **Severity / evidence:** MEDIUM / CONFIRMED (runtime + source).
- **Location:** `internal/realtime/realtime.go:57-62` (`ModeFromEnv`); `README.md:69`.
- **Explanation:** `ModeFromEnv` returns `ably` for any value other than `internal`; README says `internal (default)`.
- **Trigger:** start the binary without `TRANSPORT_MODE`.
- **Impact:** operators expecting internal-only deployment get Ably mirroring; combined with SEC-03, a key alone exposes wildcard channels.
- **Reproduction (executed):** without the variable the binary logged `transport=ably`; with `TRANSPORT_MODE=internal` it logged `transport=internal`; README line 69 states `internal` is default.
- **Existing coverage:** none for default value.
- **Corrective direction:** pick one default, align code and README, and fail closed when `ABLY_API_KEY` is absent in ably mode.
- **Dependencies:** `internal/realtime/realtime.go`, `README.md`.
- **Regression test:** assert `ModeFromEnv("")` equals the chosen default and that README text agrees.

### RULE-01 — Atomic chess reports false check for adjacent kings
- **Severity / evidence:** HIGH / CONFIRMED (isolated test).
- **Location:** `internal/chess/attack.go:32-38` (king-offset loop), `74-81` (`InCheck`); consumers `movegen.go:80-98,141-177`, `movegen_960.go:46-76`, `notation.go:66-74`, `fenvalidate.go`.
- **Component:** chess rules / atomic variant.
- **Explanation:** `IsSquareAttacked` unconditionally treats the enemy king as an attacker. In atomic chess adjacent kings are legal and do not give check (capturing would explode the capturer).
- **Trigger:** any atomic position with connected kings.
- **Impact:** false checkmate/stalemate, forbidden king moves, spurious SAN `+/#`, rejection of legal FENs, corrupted AI evaluation.
- **Reproduction (executed):** isolated test `FromFEN("8/8/8/8/8/8/5k2/4K3 w - - 0 1 +atomic")` → `InCheck == true`.
- **Existing coverage:** `atomic_test.go:19-99` covers explosions and king-capture ban; no adjacent-kings case.
- **Corrective direction:** make attack detection variant-aware; skip king-as-attacker for atomic and suppress direct checks while kings are adjacent.
- **Dependencies:** every `InCheck` call site; standard behavior behind a wrapper.
- **Regression test:** assert `!InCheck` for connected-king atomic FENs, legal adjacency move, no `+/#`, FEN accepted; retain mate detection when kings are not adjacent.

### RULE-02 — Atomic "king explosion overrides check" is not implemented
- **Severity / evidence:** HIGH / CONFIRMED (isolated test).
- **Location:** `internal/chess/movegen.go:180-197` (legality filter, `safe := !IsSquareAttacked(...)` at 187); `internal/chess/makemove.go:163-175`; `internal/chess/types.go:146` (`Undo.kingExploded`, written but never read); `internal/chess/atomic.go:32-53`.
- **Component:** chess rules / atomic variant.
- **Explanation:** legality is computed only as "own king not attacked". The winning capture that explodes the opponent king while the mover remains in check is filtered out; `Undo.kingExploded` is recorded but never consulted.
- **Reproduction (executed):** FEN `4k3/3p4/8/8/8/8/4r3/3RK3 w - - 0 1 +atomic`: `InCheck=true`; `d1d7` absent from `GenerateLegalMoves`; direct `MakeMove` sets `kingExploded=-1` and `AtomicWinner=White`.
- **Impact:** the only winning move is unavailable; the player is forced into loss/draw; the AI inherits the error.
- **Existing coverage:** `atomic_test.go` has no check-override case.
- **Corrective direction:** treat a move as safe when `u.kingExploded == mover.Opponent()`, regardless of own-king attack; keep self-explosion rejection.
- **Dependencies:** `Undo.kingExploded`, server move validation.
- **Regression test:** winning capture is generated and `AtomicWinner` reports the mover after `MakeMove`.

### RULE-03 — Threefold repetition declared automatically at the third occurrence
- **Severity / evidence:** HIGH / CONFIRMED (isolated test).
- **Location:** `internal/chess/status.go:3-10`; `internal/server/game.go:320-358` (`g.hashes[hash] >= 3` at 350).
- **Component:** FIDE draw semantics.
- **Explanation:** `status.go` exposes claimable-50 and automatic-75 helpers but no threefold/fivefold distinction. The server unconditionally draws at the third occurrence; FIDE treats threefold as claimable and fivefold as automatic, and no claim endpoint exists.
- **Reproduction (executed):** isolated multiplayer game, knight-shuffle cycle `g1f3 g8f6 f3g1 f6g8` repeated: after 8 plies the third occurrence of the start position set `status="draw"`, `reason="threefold repetition"`.
- **Impact:** games end earlier than FIDE allows; players lose the option to continue; rule semantics are undocumented per mode.
- **Existing coverage:** `internal/server/draw_rules_test.go:8-75` covers mate at halfmove 100, automatic 75-move and 50-move non-automatic; no threefold/fivefold test.
- **Corrective direction:** add `ClaimableThreefold`/`AutomaticFivefold`; auto-draw at ≥5; add claim endpoint for 3 and 50; document per-mode rules; keep checkmate precedence.
- **Dependencies:** `g.hashes` seeding/increment, AI history (`game.go:432-435`).
- **Regression test:** third occurrence stays playing; fifth draws with `fivefold`; claim endpoint draws at third.

### RULE-04 — Chess960 castling omitted when king already occupies its destination square
- **Severity / evidence:** MEDIUM / CONFIRMED (isolated test).
- **Location:** `internal/chess/movegen_960.go:6-42` (`addCastles960`), `46-76` (`chess960CastleClear`, `step` at 63).
- **Component:** Chess960 move generation.
- **Explanation:** when `fileOf(kingTo) == fileOf(kingSq)`, `step` defaults to `+1` and the loop starts at `kingSq+1`, never reaches `kingTo`, and returns false at `f>7`. The castle is silently omitted.
- **Reproduction (executed):** FEN `4k3/8/8/8/8/8/8/6KR w H - 0 1` → variant `chess960`, king g1, rook h1; `GenerateLegalMoves` produced **0** castle moves.
- **Existing coverage:** `castle960_overlap_test.go:81-110` loops all 960 starts but only validates castles that were generated; never asserts an expected count.
- **Corrective direction:** skip the king-path loop when `kingSq == kingTo`; otherwise iterate inclusive min/max file bounds.
- **Dependencies:** `addCastleRookSquares` (`makemove.go:6-29`), unmake castle branch (`makemove.go:232-241`).
- **Regression test:** assert a `From==To==g1` castle is generated and make/unmake restores FEN and hash; mirror c1/c8/g8.

### RULE-05 — PGN import rejects NAG tokens
- **Severity / evidence:** MEDIUM / CONFIRMED (isolated test).
- **Location:** `internal/chess/pgn.go:75-108` (token loop at 93-108).
- **Component:** PGN import.
- **Explanation:** `%`, results and move-number tokens are skipped; `$1`-style NAGs are not and reach `findSANMove`, failing import. `stripPGNAnnotations` does not strip them.
- **Reproduction (executed):** `ParsePGN("1. e4 $1 e5 $2")` → `illegal PGN move "$1" at ply 2`, 1 move imported.
- **Corrective direction:** skip `^\$\d+$` and `[!?]`-only tokens; optionally record NAGs.
- **Regression test:** table test including `1. e4 $1 e5 $2 Nf3!?`.

### RULE-06 — PGN import rejects compact black-move notation `1...e5`
- **Severity / evidence:** MEDIUM / CONFIRMED (isolated test).
- **Location:** `internal/chess/pgn.go:97-107`.
- **Explanation:** the parser strips through the first dot and then one leading dot: `1...e5` → `.e5`, which fails SAN matching. Spaced form `1... e5` works.
- **Reproduction (executed):** `ParsePGN("1.e4 1...e5")` → `illegal PGN move ".e5" at ply 2`; `ParsePGN("1.e4 1... e5")` imported 2 moves.
- **Corrective direction:** use `^\d+(\.\.\.|\.)\s*` or `strings.TrimLeft(rest, ".")`.
- **Regression test:** table test for `1...e5`, `12...Qxd5`, `1.e4 e5`.

### ENG-01 — Piece-square tables applied vertically inverted relative to documented indexing
- **Severity / evidence:** HIGH / CONFIRMED (index mismatch); strength impact SUSPECTED without match evidence.
- **Location:** `internal/ai/evaluate.go:5` (documented a1=0 layout), `8-79` (tables), `108-114` (`pstIndex`), `504-506` (lookup).
- **Explanation:** the comment says index 8..15 is rank 2, but `pstIndex` computes `(7-rank)*8+file`. White pawn e2 maps to 52 (`pawnMG[52] = -20`) instead of 12 (`pawnMG[12] = 50`); white king e1 maps to 60 instead of 4. Advancement becomes non-monotonic.
- **Reproduction (executed):** isolated test: `pstIndex(e2,White)=52` (want 12), `pstIndex(e7,Black)=52`, `pstIndex(e1,White)=60` (want 4), `pstIndex(e8,Black)=60`.
- **Impact:** positional/king-safety/pawn-structure judgment inverted relative to authored tables; no color bias, so existing tests pass.
- **Existing coverage:** `evaluation_test.go:9-26`, `positional_test.go:9-61` — no PST index test.
- **Corrective direction:** use `rank*8+file` with `^56` mirror for Black; re-tune weights only with match evidence.
- **Dependencies:** `tableFor`, all PST arrays, tapered loop, engine match harness.
- **Regression test:** the four index assertions plus monotonic test `Evaluate(pawn e4) > Evaluate(pawn e3)`.

### ENG-02 — MultiPV lines reversed for Black-to-move positions
- **Severity / evidence:** HIGH / CONFIRMED (isolated test).
- **Location:** `internal/ai/analysis.go:114,138,191-205`; `internal/ai/evaluation.go:26-31` (`FromScore`).
- **Explanation:** candidates are sorted by side-to-move negamax score, then converted with `FromScore(c.score, p.STM)`, which negates for Black. Returned `Lines` are therefore ascending in White-POV score and `EvalCp = lines[0].ScoreCp` is the worst line for White.
- **Reproduction (executed):** FEN `r3k2r/ppp2ppp/2n5/3pp3/8/2N5/PPP2PPP/R3K2R b KQkq - 0 1`, multiPV=3 → scores `[-269, -263, -249]`, `EvalCp=-269`.
- **Impact:** "best line" label, eval bar and gap computation use the wrong candidate.
- **Existing coverage:** `analysis_multipv_test.go:70-86` tests descending order only from the White-to-move start position.
- **Corrective direction:** sort converted `CandidateLine`s by `ScoreCp` descending (mate-aware comparator); derive `EvalCp` from the sorted head.
- **Dependencies:** `FromScore`, `handleAnalyzePosition`, frontend arrows.
- **Regression test:** Black-to-move FEN with three distinct moves; assert non-increasing `ScoreCp` and `Lines[0].Move == SearchDetailed` best move.

---

## 7. Findings — SOURCE-VERIFIED

All findings in this section were established by source inspection only. Evidence status is SOURCE-VERIFIED unless a row explicitly says SUSPECTED; no row is claimed runtime-reproduced.

### 7.1 Chess core and variants (`internal/chess/`)

| ID | Sev | Location / component | Explanation · trigger · impact | Existing coverage | Corrective direction · dependencies · regression test |
|---|---|---|---|---|---|
| CH-03 | HIGH (SUSPECTED) | `atomic.go:40-52` (`applyAtomic` early return), `62-74` (`AtomicWinner`) | A blast can contain both kings; the early return nullifies only the first, so a draw is unrepresentable and a decisive win may be reported. Reachability through a legal self-preserving capture was not proven. | None. | Nullify both kings and add explicit draw terminal. Deps: `VariantWinner`, `server/game.go:328-331`. Test: dual-king blast → draw. |
| CH-05 | LOW | `makemove.go:64-69,131-134,150-154` | Castle capture guard excludes landing on own rook but not own king; crafted `From==To` castle can record own king as `u.Captured`. Not reachable through legal movegen. | `castle960_overlap_test.go:18-77`. | Exclude own pieces from castle capture detection. Test: direct `MakeMove` overlapping castle → `Captured==Empty`. |
| CH-08 | MEDIUM | `status.go:26-64` (`InsufficientMaterial`) | `bishops[c] > 1` returns "live" before the same-colour-square check, so K+B+B vs K with both bishops on one colour square is never declared dead; no variant awareness. Trigger: `K+2 same-colour bishops vs K`; impact: dead positions continue. | `regression_test.go:8-30`. | Explicit dead-position table including same-colour multiple bishops and variant rules. Deps: `game.go:354`, `clock.go:95`, `ai/search.go:256`. Test: extend table. |
| CH-10 | LOW | `status.go:8-10` | `ClaimableFiftyMove` has no production caller; claimable draws are not wired. | `draw_rules_test.go:58-75`. | Wire to claim API or document as informational. Test: claim at exactly 100 plies. |
| CH-11 | LOW | `position.go:171-371` vs `fenvalidate.go:13-136` | `FromFEN` is more permissive than `ValidateFEN` (no ≤16 pieces, ≤8 pawns, rook-file rights, EP consistency, side-not-to-move-in-check checks). Different entry points validate differently. | `fenvalidate_test.go`, `regression_test.go:40-52`. | Shared structural validator used by all entry points. Test: differential invalid-FEN corpus. |
| CH-12 | LOW | `notation.go:98-100`, `pgn.go:77-80` | PGN tag values escape `"` but not `\`; backslashes produce ambiguous quoting. | None. | Escape `\` first, unescape in reverse. Test: round-trip `Event "A\B\"C"`. |
| CH-13 | INFO | `types.go:118`, `movegen_3check.go:17-20`, `variant.go:244-252`, `zobrist.go` | Dead symbols and 48 dead `zCastle` slots; duplicated validation and double `InCheck` before castling. | None. | Remove or wire; shrink arrays. |
| CH-14 | INFO | `zobrist.go:3-46`, `position.go:57-62`, `makemove.go:45-161` | Package-global Zobrist tables; `Clone()` recomputes `Hash` instead of copying, masking incremental-hash errors in tests. | `chess_test.go:36-59`. | Copy hash in `Clone`; add invariant assertion. |
| CH-15 | INFO | `pgn.go:63-71,97`, `notation.go:31,66-69` | SAN matching regenerates legal moves and make/unmakes per candidate; regex compiled inside the token loop → O(n²) import. | No PGN benchmark. | Precompute SANs, hoist regex. Test: `BenchmarkParsePGN`. |
| CH-16 | LOW | `variant.go:273-294`; callers `ai/analysis.go:80-85,161` | `DeriveChess960Rooks` mutates hash-affecting state without recomputing `Hash`; current analysis callers compensate with `p.Hash = p.ComputeHash()`. | `chess960_analysis_test.go:14`. | Recompute inside the method. Test: assert `Hash == ComputeHash()` immediately after the call. |

**Behaviors verified correct by source inspection:** 0x88 indexing/piece encoding; board init and side toggling; pseudo-legal generation and slider termination; pin/discovered/double-check handling by make-test-unmake; en-passant captured-pawn removal before legality test; standard castling emptiness/attack checks; FEN symmetry; make/unmake including atomic restore and 960 overlaps; three-check counters and undo; all 960 unique starts; KOTH centre detection; atomic explosion geometry with adjacent-pawn immunity; material capture derivation. Perft assertions `{20, 400, 8902, 197281}` exist in `chess_test.go` and passed as part of the package suite; they are historical reference values, not a new measurement by this audit.

### 7.2 Engine (`internal/ai/`)

| ID | Sev | Location / component | Explanation · direction · regression test |
|---|---|---|---|
| AI-S-01 | MEDIUM | `search.go:277-298` | Null move fails high and returns `beta` with no verification re-search (zugzwang risk). Add reduced-depth re-search near beta. Test: known zugzwang FEN. |
| AI-S-02 | MEDIUM | `search.go:321-328` | No check extensions; child calls use `depth-1-reduction` unconditionally. Add bounded ply-capped check extension. Test: mate-in-N beyond profile depth. |
| AI-S-03 | LOW | `search.go:193-215`, `see.go:5-35` | Quiescence has no delta pruning and no SEE pruning; `StaticExchange` only orders moves. Add delta margin and `SEE<0` skip, keeping captures in check. Test: node-count/score invariance. |
| AI-S-04 | MEDIUM | `search.go:165-167,245-247`, `search_id.go:45-50` | Draw returned at twofold repetition; claimable-vs-forced semantics absent. Add rule-aware thresholds. Test: one prior occurrence with a winning alternative. |
| AI-S-05 | MEDIUM | `search.go:256` | Insufficient-material draw excludes KOTH only; Three-Check/Atomic remain falsely dead. Scope to standard chess. Test: Three-Check K+N vs K forced-check win. |
| AI-S-06 | LOW | `search.go:221-223` | Quiescence never updates the repetition map. Mirror negamax increment/decrement or document the bounded-q rationale. |
| AI-S-07 | LOW | `analysis.go:45-77`, `tt.go:106-108` | PV reconstruction probes at depth 0 and accepts shallow/bound TT entries; no visited-hash guard beyond a 4-ply cap. Require exact depth, reject upper bounds, add cycle guard. |
| AI-S-08 | LOW | `search.go:390-407`, `difficulty.go:74`, `evaluate.go:590-604` | `applyTempoFallback` replaces a true 0.00 with ±8 cp although tempo was already applied at leaves. Report the true score; pass tempo as metadata. |
| AI-S-09 | LOW | `search_id.go:32-43` | Single-legal-move shortcut ignores variant terminal wins (KOTH/Atomic). Use `variantTerminalScore`. |
| AI-S-10 | LOW | `search.go:249-255,193` | All legal moves generated at a horizon node, then regenerated in quiescence. Skip first generation when `depth<=0 && !inCheck`. |
| AI-S-11 | INFO | `search_id.go:4,138-140` | Randomness uses global `math/rand`; nondeterministic when a profile sets `Randomness>0`. Inject a seeded `*rand.Rand` (also required by the match harness). |
| AI-TT-01 | HIGH | `tt.go:36-40,54-56,71-76,102`; `search_id.go:20`; `analysis.go:95`; `game.go:443`; `evaluator.go:112` | One process-global TT and generation; concurrent game/analysis/evaluator searches invalidate each other's entries. Per-search generation token or per-search TT. Test: two concurrent searches with `-race` in CI, assert nonzero hit counters. |
| AI-TT-02 | LOW | `tt.go:84-93,130-138` | `TTFill` increments on same-generation replacement; `ttTotalFill` is never read. Add an explicit occupancy bit. |
| AI-TT-03 | LOW | `tt.go:78-93` | Always-replace evicts deep entries; no depth-preferred bucket. Two-level buckets. |
| AI-TT-04 | INFO | `tt.go:15-18,30-34` | Hard-coded 16 × 2^18 slots regardless of profile. Configurable, lazily allocated table. |
| AI-TT-05 | INFO | `tt.go:44-48`, `search.go:245-247,270-271` | **Negative result:** `RuleAwareKey` mixes hash+halfmove+repetitions and repetition draws return before the TT probe, so no incorrect draw-score reuse was found. Residual theoretical XOR/collision concerns only. Keep draw-before-probe ordering documented. |
| AI-E-02 | MEDIUM | `evaluate.go:394,411-413,464-467` | Bishop-pair bonus counts same-colour bishops. Track square colours as `status.go:41` does. Test: two same-colour bishops vs one. |
| AI-E-03 | LOW | `evaluate.go:439-442` | Central-occupation bonus applies to kings too, contradicting king-safety terms. Restrict to knights/bishops/queens and taper. |
| AI-E-04 | MEDIUM | `evaluate.go:588-589,612-630`, `search.go:138-143,178-181` | Three-Check leaf eval generates and make/unmakes every legal move at every q-leaf. Use lazy/capped check potential. Test: bounded node/alloc benchmark. |
| AI-E-05 | INFO | `evaluate.go:487-490` | `evaluateFast` defined, never called. Wire or delete. |
| AI-E-06 | INFO | `evaluate.go:82,514,529-532` | Tapered phase accounting verified correct (24 at the initial position). No action. |
| AI-TM-01 | HIGH | `difficulty.go:46-76`, `game.go:439-443`, `clock.go:19-33,142-143` | No clock/remaining/increment/phase/complexity/stability awareness; fixed 150/600/1800/280 ms budgets. `alloc = clamp(remaining - safety, min, profileMax)` with Fischer/Bronstein and a hard deadline. |
| AI-TM-02 | HIGH | `game.go:444-446` | On `ctx.Err()` the goroutine returns with no move; explicit cancellation (abort/supersede) drops the turn. Apply the last completed iteration's move or `moves[0]`. |
| AI-M-02 | MEDIUM | `analysis.go:110-138` | Root MultiPV always searches with a full `(-INF, INF)` window; no PVS re-search. **Corrected:** the earlier claim that partial-depth sweeps mix depths is REFUTED — `candidates = completed` is committed only after a complete sweep. Use root PVS while preserving equal-depth publication. |
| AI-M-03 | MEDIUM | `book.go:50,116-141`, `eco.go:351,422-452` | Book/ECO selection is stateless weighted-random with wall-clock seeds; no repetition avoidance or history. Pass per-game history and downweight repeats. |
| AI-M-04 | LOW | `puzzles.go:216-260` | Puzzle uniqueness cached globally by ID forever, keyed without engine version/budget. Key by `(ID, engineVersion, budget)`. |
| AI-M-05 | LOW | `eco.go:463-494` | `OpeningMoves` lacks the variant guard present in `LookupOpening`/`OpeningMove`. Reject variants at the top. |
| AI-M-06 | INFO | `endgame.go:24-39,65-114` | Drill verification sound but does not check solution uniqueness/best move. Fixed-node engine check for mate drills. |

No deterministic engine-vs-engine match harness exists in the repository; `internal/ai/bench_test.go` contains microbenchmarks only. No ELO value is claimed in this audit.

### 7.3 Backend, security, storage, realtime (`internal/server/`, `internal/storage/`, `internal/realtime/`)

Route inventory: 60 `case` arms / 61 distinct `/api/` path literals; only `/api/auth/me` and `/api/ratings/me` enforce a token (full inventory in TASKS.md Appendix A).

| ID | Sev | Location / component | Explanation · direction · regression test |
|---|---|---|---|
| BE-01 | HIGH | `arena.go:370-403` (`ProvisionSeat`), `859-862`; `arena_handlers.go:204-222` | `/api/arena/seat` hands any caller a pairing player's `clientId` and `seatToken`; pairing IDs are public in state. Bind to a validated session; never return tokens for asserted identities. |
| BE-02 | HIGH | `room.go:619-663,563-617`; `room_handlers.go:225-336`; `lobby.go:49-63` | `roomBroadcast` carries both players' viewer-specific snapshots and SSE forwards the whole event; no `IsPublic` or subscriber auth check; spectators need no registration. Authenticate subscriptions, filter per subscriber, enforce `IsPublic`, filter replay. Moot until SEC-04 is fixed but must precede SSE re-enablement. |
| BE-03 | MEDIUM | `accounts.go:28-34,274,293`; `session.go:32-85` | Cookie lacks `Secure`; tokens duplicated into JSON bodies; no rotation/anti-fixation; expired sessions never deleted. Secure behind TLS, remove body tokens, rotate, sweep expiry. |
| BE-04 | MEDIUM | `accounts.go:246-256,313-336`; `web/account.js:147-165` | Logout revokes one token; other tabs/devices stay authenticated; `ListSessionsForUser` has no production caller. Revoke all sessions or use a per-user epoch. |
| BE-05 | LOW | `handlers.go:53-66`; `security.go:25-37` | No CSRF token/Origin check; JSON parsed regardless of Content-Type. Require JSON Content-Type and validate Origin on cookie mutations. |
| BE-06 | MEDIUM | `matchmaking.go:41-52,75-109`; `queue.go:60-72` | Identity fails open to client `clientId`; delivered match consumable by anyone knowing the ID; RD never populated; `Add` overwrites a victim entry. Require auth, bind deliveries, set RD, reject duplicate IDs. |
| BE-07 | MEDIUM | `berserk.go:26-130`; `game.go:290-318` | Non-room berserk takes `GameID`/`Color` from the client with no token; room path authorizes only when a token is supplied. Require game-owner token, derive colour server-side. |
| BE-08 | LOW | `chat_handlers.go:70-155`; `room.go:479-502,667-692,716-753` | Chat/gift/ping/signal/leave trust `clientId`; unlimited 15 s clock gifts; arbitrary signal event names/payloads. Seat token everywhere, gift cooldown, event allowlist. |
| BE-09 | HIGH | `rate_limit.go:24-31,41-51,86-97` | Bucket map keyed by attacker-controlled `X-Client-Id`/query values is never pruned; expired windows are replaced in place, so keys persist. Fixed-size map with sweep, key length/cardinality caps. Test: many unique credentials → bounded count. |
| BE-10 | MEDIUM | `main.go:63` | `http.Server` has no read/write/idle timeouts or `MaxHeaderBytes` → Slowloris risk. Conservative timeouts with an SSE exemption. |
| BE-11 | HIGH | `room_handlers.go:254-257,304-307`; `handlers.go:452-459`; `realtime.go:87-104,196,56-62` | SSE emits no `id:` lines; `Last-Event-ID` unreachable; hub drops events to full subscribers; `ablyTransport.Replay` returns nil in the default mode. Emit IDs, Ably replay buffer, explicit resync. |
| BE-12 | MEDIUM | `realtime.go:87-92,198-224` | `hub.Publish` takes `Event` by value; mirrored Ably events keep `seq:0`. Sequence before mirroring. |
| BE-13 | MEDIUM | `manager.go:66-80,253-284`; `session.go:32-50`; `queue.go:59-129` | Unbounded active games, sessions and queue entries; `Find` is O(n²). Idle TTLs, sweeps, size caps, indexed pools. |
| BE-14 | MEDIUM | `file.go:101-125,194-210,223-239,241`; `manager.go:291-311` | No `fsync`/directory sync; production never calls `Snapshot()`; `scanner.Err()` ignored; no compaction. Fsync, periodic/shutdown snapshot, surface errors, compact log. |
| BE-15 | MEDIUM | `opening_explorer.go:67-116` | Reparses the entire game store and PGNs on every request. Incremental statistics index or bounded cache. |
| BE-16 | LOW | `security.go:33-35`; `room_handlers.go:68-73` | Trusts client `X-Forwarded-Proto` for HSTS and invite URLs; reflects `r.Host`. Trusted-proxy CIDR, host allowlist, configured public origin. |
| BE-17 | LOW | `arena.go:117-140,166-205,324` | Tournament passwords stored plaintext in snapshots. Salted hash via `accounts.go` helpers. |
| BE-18 | LOW | `room.go:716-753,51-56`; `game.go:174-185`; `manager.go:224-232` | Host departure promotes the guest without updating colours, settings or `playerColor`. Explicit promotion semantics with atomic colour reassignment. |
| BE-19 | LOW | `game.go:474-477,520-524`; `handlers.go:336-345` | GET paths mutate clock/activity; `evalCache` unbounded. Read-only projection; LRU cache. |
| BE-20 | LOW | `chat_handlers.go:24-29`; `evaluator.go:39`; `realtime.go:165` | Process globals shared across `Manager` instances; post-shutdown evaluator cannot restart. Inject dependencies per manager. |
| BE-21 | SUSPECTED | `rating/glicko2.go:68-77,124-153` | Illinois step can divide by zero if `fB==fA`; `math.Log(0)` on malformed volatility. `rating.Service` unused. Non-finite guards, validate persisted ratings. Test: fuzz extreme inputs. |
| BE-22 | INFO | `arena.go:17-22,277-280,626,853-858` | Only `arena` and `round_robin` formats; no Swiss, Sonneborn-Berger or Buchholz; streak +1 per win after the second; forfeits unmodelled. Documentation accuracy; implement tiebreaks only if required. |

**Concurrency notes (source-level):** documented lock order `Room.mu → Game.mu` holds in reachable paths; `publishMu → Room.mu → Game.mu` in `Broadcast`; no deadlock cycle found. SUSPECTED race window: `Broadcast` reads seat IDs under `room.mu`, releases, then re-locks in `snapshotLocked` (`room.go:632-651`) — a concurrent `Leave` can promote seats between steps. `race_harness_test.go:11-111` covers arena status/pairing/series but not broadcast/publish interleavings. `applyMove` performs synchronous persistence while holding `g.mu`.

**Authorization matrix summary:** auth-checked = `/api/auth/me`, `/api/ratings/me`; cookie-read but non-enforcing = `/api/me`; seat-by-`clientId` with optional token = room move/action/berserk; `clientId` only = room start/ping/signal/reclaim/leave/chat/gift; public `hostId` = tournament settings/actions; none = arena seat, matchmaking, SSE, single-player games by opaque ID.

### 7.4 Frontend, PWA and localization (`web/`)

| ID | Sev | Location / component | Explanation · trigger · impact | Existing coverage | Corrective direction · dependencies · regression test |
|---|---|---|---|---|---|
| FE-01 | MEDIUM | `web/board/render.js:79`; consumers `shared.js:1168`, `analysis.js:126` | `board.enableKeyboard` is assigned after the IIFE closes at `:77`; `board` is IIFE-local (`:2`), so the assignment throws `ReferenceError` and `window.GSBoard.enableKeyboard` is never set. **All nine pages** load the file (`index.html:245`, `analysis.html:113`, `puzzles.html:39`, `tournaments.html:63`, `editor.html:50`, `archive.html:31`, `settings.html:79`, `endgame.html:60`, `account.html:40`). Impact: keyboard board navigation dead. | Guarded consumers merely skip it; `node --check` passes because the error is runtime. | Assign inside the IIFE to `window.GSBoard`; VM fake-DOM smoke test on all nine pages. |
| FE-02 | MEDIUM | `README.md:54`, `Makefile:21-31`, `.github/workflows/ci.yml` | A "Python static audit" is claimed but no `.py` file is tracked and no Makefile/CI target invokes Python; the claimed DOM-ID/null-guard gate does not exist. | None. | Reimplement as a Go stdlib test. Test: track every `$('id')` reference against HTML IDs. |
| FE-03 | MEDIUM | `Makefile:21-27`; `ci.yml:22-23` | `js-check` covers 6 of 25 tracked web JS files (`shared.js`, `analysis.js`, `sw.js` and the three dead stubs), omitting live `pages/*.js`, `account.js`, `endgame.js`, `board/render.js`, `core/*`. | CI invokes the partial target. | Check all `web/**/*.js` plus `scripts/*.js` via wildcard. |
| FE-04 | MEDIUM | `web/sw.js:1-24` | Manifest-fetch failure (`:12`, also `r.ok===false` at `:7`) leaves `CACHE='go-satranc-legacy'`, and `activate` (`:21-22`) deletes all other `go-satranc-*` caches → offline availability lost after an interrupted update. | `main_test.go:116-132` locks in source strings, not behavior. | Never mutate the cache name on failure; delete old caches only after a successful precache. |
| FE-05 | MEDIUM | `web/shared.js:485,591,3346`; `web/analysis.js:10,677-678` | `appearance` is rebound after async IndexedDB load; `analysis.js` destructures the old object by value and the sound toggle mutates that stale object. | None. | Read `GS.appearance` at point of use or expose a mutator; VM state test. |
| FE-06 | MEDIUM | all nine `web/*.html` (`lang="tr"`, e.g. `index.html:2`); `shared-shell.js:7`; `shared.js:1742-1746,3012` | Substantial English UI copy remains: `index.html:16` "New game", `:51` "Start game vs AI", `:58` "Play with Friend (Online)", `settings.html:11` "Board theme", `tournaments.html:15` "Mini Arena", `shared.js` "White Wins"/"Checkmate"/"Arrows: On/Off". Impact: Turkish-first requirement unmet. | None. | Central Turkish string table; denylist test for English tokens, keeping PGN export in English SAN. |
| FE-07 | MEDIUM | `internal/server/analysis.go:145-177`; `web/shared.js:1186,1302-1314,1534`; `web/analysis.js:231` | Backend v2 word labels (`Book:154`, `Brilliant:165`) disagree with the frontend legacy symbol heuristic; three badge maps disagree on `Brilliant`/`Book` defaults. | `classification_test.go` covers backend only. | Backend as single source of truth; one label map. |
| FE-08 | MEDIUM | `web/analysis.js:190,197,203` | Eval graph sequentially `await`s one `/api/analyze/position` per uncached ply at `budgetMs:35`; O(N) requests and latency. | None. | Batch endpoint (V21-29) or bounded parallel requests; preserve click-to-jump. |
| FE-09 | MEDIUM | `web/editor.js:1-3`, `web/puzzles.js:1-3`, `web/settings.js:1-3` | Three-line duplicate `init*Page()` stubs, unreferenced by HTML but embedded (`main.go:21`), routed/hashed (`web.go:15-23,25-42`), precached (`sw.js:2`), syntax-checked (`Makefile:25-27`) and asserted 200 (`web_routes_test.go:19`). | Test locks in the 200 status. | Delete stubs and invert route assertions to 404. |
| FE-10 | MEDIUM | `web/shared.js:1-3348`, loaded by all nine pages | 3,348-line bundle, 27 module-level `let`s and an `APP` facade bypassed by direct writes; unguarded `historyEl.scrollTop` at `:1214-1215` (`#history` only exists in `index.html:204` and `editor.html:38`). | `node --check` only. | Split into modules, lazy DOM lookups, single state owner; DOM-ID audit. |
| FE-11 | LOW | `web/shared.js:1512-1559,1596-1621,2727-2749,2967` | Dead chains reference seven nonexistent DOM IDs. | None. | Remove chains or add markup; Go DOM-ID test. |
| FE-12 | LOW | `web/analysis.js:651-670` vs `789-792` | Duplicate declarations; the later pair overrides view-swap functions with no-ops; `openLiveAnalysis` has no caller. | None. | Delete dead pair. |
| FE-13 | LOW | `web/shared.js:311-321`; `internal/server/dto.go:78-79` | `renderCheckPips` interpolates numbers into `innerHTML`; safe only because Go fields are `int`. **Negative result:** no `eval`, `document.write` or `insertAdjacentHTML` in `web/**/*.js`; other `innerHTML` uses are clears, escaped text or constant SVG — no traced DOM-XSS path. | None. | Build with `createElement` and `Number(n)||0`; keep escaping regression. |
| FE-14 | LOW (PARTIAL) | `web/shared.js:1370-1387`; `handlers.go:354-383`; `game.go:479` | Green review arrow calls `/api/eval?fen=` with no `variant` query. **Corrected:** the FEN itself carries variant data (Shredder letters / `+atomic` etc.) that `chess.FromFEN` parses, and `ai.Analyze` searches that variant, so the earlier claim that the best move can be illegal in variant games is not supported. Only the explicit-variant improvement remains. | None. | Add optional `variant` query for robustness; test Chess960 review arrow. |
| FE-15 | LOW | `web/shared.js:1054-1074` vs `1116-1129` | Chess960 premove simulation assumes a/h rook files, producing a transient wrong ghost board. | None. | Pass actual rook square; ghost-board test. |
| FE-16 | LOW | `web/sw.js:2`; `web.go:15-23,25-42`; `main.go:133-140` | Asset hash excludes `/puzzles.json` and `/manifest.json`; served list has `/index.html` but not `/` (hardcoded SW fallback does include `/`); fallback list contains dead stubs. | `main_test.go:116-132` locks in strings. | Include dynamic bytes/version, add `/`, remove dead entries. |
| FE-17 | LOW | `web/shared.js:3300-3302`; `README.md:59-61` | SW registers only in secure contexts; plain-HTTP LAN deployment has no offline capability; undocumented caveat. | None. | Document caveat. |
| FE-18 | LOW | `main_test.go:116-132` | Tests lock in runtime-dead SW source strings rather than semantics. | Those tests. | Semantic manifest/cache tests. |
| FE-19 | INFO | `web/shared.js:22-74,78-133`; `core/*.js:2`; `pages/*.js:4-5` | Seven `window.*` facades, `dataset.page` implicit router and parallel mutable state; no single owner. | None. | Single owner with explicit mutators. |
| FE-20 | INFO | `web/shared.js:241-253,1180-1231,1267-1280` | Negative result: no traced DOM-XSS path; CSP `script-src 'self'` is defense in depth. Do not claim XSS. | Escaping tests in chat API tests. | Maintain escaping and CSP. |
| FE-21 | INFO | `web/pages/*.js` | `window.GSPages` written by all nine controllers, read nowhere. | None. | Consume or remove. |
| FE-22 | LOW | `web/analysis.html:48-51`; `web/analysis.js:325-332`; `ai/analysis.go:153-157` | MultiPV "Kapalı" (0) still requests one PV and updates the eval bar. | None. | Skip request or relabel. |
| FE-23 | INFO | `Makefile`, `ci.yml`, no `package.json` | Node is build-time only; no permanent runtime JS dependency — the non-negotiable rule is respected. `scripts/logout_dom_smoke.js` is a stdlib-only VM-test precedent. | Present. | Keep Node out of runtime dependencies. |
| FE-24 | LOW | `web/core/dom.js:3-6`; `shared.js:1200,1742-1747`; `analysis.js:431-440` | Turkish SAN mapping is applied in display paths, but classification/outcome labels remain English; PGN export must stay English SAN. | None. | Central dictionary; keep PGN English. |

**Frontend negative results:** all nine intended pages exist and are routed (`web.go:44-63`); no page loads a controller before `shared.js` — script order is correct (the only pre-`shared.js` script is the self-throwing `board/render.js`, FE-01); no inline `<script>` blocks exist, so `node --check` on the 26 tracked JS files covers all standalone JS. Board/piece/UCI encodings are consistent between Go and JS (positive finding).

---

## 8. Findings — SUSPECTED

- **SUSPECTED CH-03:** dual-king atomic blast reachability through a legal move was not proven; the outcome defect itself is source-verified.
- **SUSPECTED concurrency:** `Broadcast`/`snapshotLocked` seat-ID window (`room.go:632-651`); arena `Status` read before lock (`arena.go:330` vs 333); `pair.Finished` copied under RLock then read after unlock (`arena.go:482-486`); non-atomic Bo3/Bo5 transition (`manager.go:116-160`). None is runtime-confirmed; CI `-race` is required.
- **SUSPECTED BE-21:** Glicko-2 division/log edge cases as described above; no fuzz run was performed.
- **SUSPECTED memory growth:** rate-limiter buckets, games/sessions/queue and eval cache are unbounded by source inspection; no profiling run was performed, so growth rates are not measured.

---

## 9. Findings — UNVERIFIED and NOT APPLICABLE

- **UNVERIFIED:** race-detector behavior (local build failed); mobile/Safari/browser runtime behavior (no browser session); Python static-audit output (no such tool tracked); private SSE payload leak in a live browser (moot while SEC-04 returns 500).
- **NOT APPLICABLE:** Swiss tournament system; Sonneborn-Berger/Buchholz tiebreaks; claimable-draw endpoint; SQLite/PostgreSQL/NNUE/Syzygy; external engine delegation; email verification/password reset.

---

## 10. Security threat model

**Assets:** user accounts and password hashes; session and seat tokens; games and private player views (`legalMoves`, eval, best move); ratings; tournament results and host privileges; chat; analysis/repertoire data; Ably capabilities.

**Threat actors:** anonymous visitor; malicious authenticated user; malicious room participant; malicious spectator; automated request sender; compromised client; concurrent malicious user.

**Trust boundaries:** browser → HTTP API; API → game manager; game manager → engine; server → realtime provider; server → storage; service worker → network; user → tournament manager.

| Threat | Surface | Preconditions | Impact | Likelihood | Existing protection | Evidence | Mitigation | Regression test |
|---|---|---|---|---|---|---|---|---|
| Tournament host takeover | `POST /tournaments/{id}/settings|action` | Read public arena state | High / competitive integrity | High | Body `hostId` equality | SEC-01 (CONFIRMED) | Session-bound host role; no public credential | Forged/foreign token → 403 |
| Seat reclaim and move forgery | `/api/room/join|action|move` | Know host `clientId` | High / game control | High | Token-less `AuthorizeSeat` fails open | SEC-02 (CONFIRMED) | Mandatory seat token; no token echo | ID-only join/action → 403 |
| Realtime impersonation | `/api/ably-token` | Server key configured | High / private state + forged events | High | Wildcard capability | SEC-03 (CONFIRMED) | Per-room/role scope, authenticated endpoint | Scope assertions |
| Realtime outage | Metrics middleware wrapping SSE | Any SSE client | High / service unavailable | Certain | `httptest` tests miss it | SEC-04 (CONFIRMED) | Forward `Flush()` | Live `httptest.NewServer` SSE test |
| CPU exhaustion | `/api/analyze*` | Any client | High / availability | High | Strict rate limit, 400-ply/500 ms caps | SEC-05 (CONFIRMED) | Total per-request budget + pool | Worst-case deadline test |
| Private SSE disclosure | SSE stream endpoints | SEC-04 fixed, room ID known | High / private eval disclosure | Medium | None | BE-02 (SOURCE-VERIFIED) | Auth + per-viewer filter | Spectator payload assertions |
| Seat credential theft | `/api/arena/seat` | Observe pairing ID | High | Medium | None | BE-01 (SOURCE-VERIFIED) | Session-bound provisioning | Unauth call → 403 |
| Rate-limiter memory growth | All API routes | Many unique IDs | Medium / availability | Medium | Per-IP/credential buckets | BE-09 (SOURCE-VERIFIED) | Fixed-size map + sweep | Bounded-count test |
| Cross-tab logout gap | `/api/logout` | Two sessions | Medium | Medium | Single-token revoke | BE-04 (SOURCE-VERIFIED) | Revoke all user sessions | Multi-token logout test |
| DOM XSS | `innerHTML` sites | Untrusted chat/role text | Low | Low | Escaping + CSP | FE-20 (negative result) | Keep escaping; element construction | Escaping regression |

Destructive penetration testing was not performed; all HTTP actions used isolated rooms/arenas and temporary data directories.

---

## 11. Baseline diagnostic results

All commands were executed on 2026-11-28 in the repository working tree without source modifications. Timings are wall-clock from `time(1)` where shown; no value is estimated.

| Command | Environment | Observed result |
|---|---|---|
| `CGO_ENABLED=0 go test ./...` | go1.26.8 linux/arm64 | PASS — 8 packages `ok`; root 0.738 s, others cached; total 23.7 s |
| `CGO_ENABLED=0 go vet ./...` | same | PASS — no output; 20.4 s |
| `CGO_ENABLED=0 go build -ldflags="-s -w" -o /tmp/opencode/satranc-audit-build .` | same | PASS — binary 7,536,802 bytes; 19.4 s |
| `CGO_ENABLED=0 go test -cover ./...` | same | PASS — root 53.8%, ai 88.0%, chess 86.1%, matchmaking 94.3%, rating 75.0%, realtime 65.7%, server 73.3%, storage 40.9%; 69.2 s |
| `CGO_ENABLED=0 go test -bench=. -benchmem -benchtime=100x ./...` | same | PASS — all 12 benchmarks; 255.9 s (see Section 12) |
| `node --check` on all 26 tracked JS files | node v22.22.1 | PASS — no failures |
| `CGO_ENABLED=1 go test -race ./...` | same | FAILED TO BUILD — missing `stdlib.h`, `stdint.h`, `errno.h`, `pthread.h`; exit 141 via head-of-pipe. No race result claimed. |
| Live binary `TRANSPORT_MODE=internal`, `ADDR=127.0.0.1:18080`, isolated data dir | same | `/healthz` 200 JSON; `/` 200 `text/html`; room/SSE/host takeover/analyze reproductions executed |
| Live binary default mode `:18082` | same | log `transport=ably` — SEC-06 reproduced |
| Live binary with dummy `ABLY_API_KEY`, `:18081` | same | token capability `{"room:*":["subscribe","publish","presence"]}`, ttl 3600000 — SEC-03 reproduced |

Total tests discovered: 266 `Test*` functions and 12 `Benchmark*` functions across the tree. No test was edited during this audit.

---

## 12. Performance baseline

Measured this audit with `-benchtime=100x` (small sample, indicative only; `-cpu` default 4):

| Benchmark | ns/op | B/op | allocs/op |
|---|---|---|---|
| `internal/ai BenchmarkIterativeDeepeningTT` | 2,025,848,290 | 163,844,137 | 238,528 |
| `internal/ai BenchmarkEvaluatePosition` | 5,016 | 256 | 3 |
| `internal/ai BenchmarkTTProbeStore` | 417.2 | 0 | 0 |
| `internal/ai BenchmarkOrderMoves` | 48,114 | 3,624 | 7 |
| `internal/chess BenchmarkGenerateLegalMoves` | 41,530 | 2,688 | 2 |
| `internal/chess BenchmarkFromFEN` | 9,352 | 195 | 13 |
| `internal/chess BenchmarkComputeHash` | 1,166 | 0 | 0 |
| `internal/realtime BenchmarkHubPublishFanout` | 17,802 | 219 | 0 |
| `internal/server BenchmarkGameStateJSON` | 103,692 | 22,497 | 33 |
| `internal/server BenchmarkAPIHandlerConfig` | 121,319 | 19,483 | 46 |
| `internal/server BenchmarkLegalMoveScan` | 5,383 | 3,954 | 5 |
| `internal/server BenchmarkRateLimiterConcurrent` | 2,042 | 1,615 | 4 |

Historical reference: `docs/BENCHMARKS.md` records an earlier run at commit `91dce0e` (`-cpu` 8) with e.g. `BenchmarkIterativeDeepeningTT` 2,005,079,635 ns/op and `BenchmarkTTProbeStore` 57.15 ns/op; those numbers are attributed to that file and are not this audit's measurement. The difference in TT probe timing is explained by different benchmark settings and machine state; no performance regression claim is made.

Hotspots visible from source plus benchmarks: iterative deepening allocates ~164 MB per run; `GameStateJSON` allocates ~22 KB per state; PGN SAN matching regenerates moves per token (CH-15); Three-Check evaluation make/unmakes every legal move at each q-leaf (AI-E-04); SSE `Broadcast` snapshots all viewers. Optimization targets must be re-measured with identical settings; no intuition-only optimization is proposed.

---

## 13. Phase 8 — Deep bug fixes, security, localization and PWA hardening

Sequencing principle for Phases 8–13: restore runtime-critical functionality and close exploitable authorization gaps first; then chess/engine correctness; then availability/persistence/verification; then engine strength; then training/competitive features; then production hardening. Every task is independently reviewable, has a regression test written first or alongside, and follows the eight-step checkpoint protocol in `TASKS.md`. No task below has been implemented.

| ID | Task | Pri | Deps | Acceptance |
|---|---|---|---|---|
| V21-01 | Fix `countedResponse` interface forwarding (SEC-04) | Critical | — | Live SSE 200 + frames; metrics still count |
| V21-02 | Live-server SSE integration regression | Critical | V21-01 | Test fails against old wrapper |
| V21-03 | Bind tournament host role to authenticated session (SEC-01) | Critical | — | Forged/disclosed `hostId` → 403; no public credential |
| V21-04 | Remove token-less seat reclaim / clientId-only authority (SEC-02) | Critical | V21-03 | ID-only join/action → 403; documented migration |
| V21-05 | Scope Ably capabilities per room/role (SEC-03) | Critical | V21-03 | Scoped capability; spectator has no publish |
| V21-06 | Reconcile default transport with docs (SEC-06) | Medium | — | Single documented default; fail closed without key |
| V21-07 | Viewer-filtered SSE + authenticated subscriptions (BE-02) | Critical | V21-01, V21-04 | No per-player private state to spectators; replay filtered |
| V21-08 | Bound `/api/analyze` CPU (SEC-05) | High | — | Worst case under deadline or 413/429; concurrency bounded |
| V21-09 | Bounded rate-limiter buckets (BE-09) | High | — | Many unique credentials → bounded map |
| V21-10 | HTTP server timeouts with SSE exemption (BE-10) | High | V21-01 | Non-zero read/header/idle limits; SSE unaffected |
| V21-11 | Arena seat token disclosure (BE-01) | High | V21-03 | Unauth seat provisioning → 403 |
| V21-12 | SSE event IDs, Ably replay and seq fix (BE-11/12) | High | V21-01, V21-06 | `id:` emitted; `Last-Event-ID` works; non-zero seq |
| V21-13 | Atomic adjacent-king attack semantics (RULE-01) | High | — | Connected kings not in check; no spurious SAN; FEN accepted |
| V21-14 | Atomic king-explosion override (RULE-02) | High | V21-13 | Winning capture generated; `Undo.kingExploded` consulted |
| V21-15 | Atomic double-king draw terminal (CH-03) | High | V21-14 | Dual-king blast → draw, not a win |
| V21-16 | FIDE draw semantics and claim API (RULE-03, CH-10) | High | — | Third playing; fifth auto-draw; 3/50 claim endpoint |
| V21-17 | Chess960 king-on-destination castling (RULE-04) | Medium | — | g1/c1/g8/c8 castles generated; hash/unmake stable |
| V21-18 | PGN NAG and compact black-move import (RULE-05/06) | Medium | — | NAG and `1...e5` round trips import |
| V21-19 | Dead-position and variant-aware insufficient material (CH-08, AI-S-05) | Medium | — | Same-colour bishops dead; Three-Check remains live |
| V21-20 | MultiPV ordering from converted scores (ENG-02) | High | — | Black-to-move lines non-increasing; head is best |
| V21-21 | Matchmaking/berserk/chat/gift identity hardening (BE-06/07/08) | High | V21-03 | Invalid token 401; spoofed role rejected; gifts limited |
| V21-22 | Session hardening: Secure, no body token, rotation, revoke-all (BE-03/04) | High | V21-03 | Body has no token; logout invalidates all user tokens |
| V21-23 | Storage fsync, snapshot, compaction, scanner errors (BE-14) | High | — | Acknowledged writes survive crash simulation |
| V21-24 | Bounded game/session/queue state and eval cache (BE-13, BE-19) | Medium | — | TTL eviction verified; bounded caches |
| V21-25 | Board keyboard navigation fix (FE-01) | Medium | — | `GSBoard.enableKeyboard` is a function on every page |
| V21-26 | SW cache-failure safety and dynamic versioning (FE-04/16/17/18) | Medium | — | Manifest failure never deletes a valid cache |
| V21-27 | Analysis sound state and duplicate declarations (FE-05/12) | Medium | — | Toggle mutates live appearance; no duplicate declarations |
| V21-28 | Classification unification and variant-aware review eval (FE-07/14) | Medium | V21-16 | One classification source; variant passed to `/api/eval` |
| V21-29 | Batch eval-graph endpoint (FE-08) | Medium | — | One request per line; ply jump preserved |
| V21-30 | Turkish-first string table (FE-06/24) | Medium | — | `lang="tr"` pages pass English-token denylist |
| V21-31 | Remove dead stubs/chains and invert tests (FE-09/11/19/21) | Medium | — | 404 assertions for removed stubs; no write-only globals |
| V21-32 | Expand `js-check` to all JS; Go stdlib DOM-ID/null-guard audit (FE-02/03) | Medium | — | 26/26 JS checked; absent Python tool no longer referenced |
| V21-33 | Chess960 premove simulation fix (FE-15) | Low | — | Ghost board uses real rook square |
| V21-34 | Opening-explorer incremental index (BE-15) | Medium | V21-23 | Response time bounded as archive grows |
| V21-35 | Host departure, password hashing, trusted proxy (BE-16/17/18) | Low | — | Promotion atomic; passwords hashed; origin configured |
| V21-36 | GET-path mutation, evalCache LRU, globals injection (BE-19/20) | Low | V21-24 | GET read-only; bounded cache; per-manager dependencies |

## 14. Phase 9 — Testing, fuzzing, benchmarks and match harness

| ID | Task | Pri | Deps | Acceptance |
|---|---|---|---|---|
| V21-37 | Deterministic engine-vs-engine match harness | High | — | WDL/CI/SPRT; fixed-node and fixed-time; opening/color rotation |
| V21-38 | Unit/integration/HTTP/concurrency test expansion | High | — | Every API case has a test; coverage floors recorded |
| V21-39 | Native fuzz targets (FEN, SAN, PGN, JSON, reconstruction) | High | V21-38 | No panic/hang/unbounded allocation in seeded corpus |
| V21-40 | Perft and chess edge-case suite | High | — | Reference perft + promotion/EP/castling traps green |
| V21-41 | Concurrency/race harness in CI | Critical | V21-01 | CI `-race` green; SUSPECTED races validated or refuted |
| V21-42 | Frontend stdlib VM tests and isolated E2E flows | Medium | V21-32 | Page smoke, logout sync, PGN round trip without new runtime dep |
| V21-43 | Security regression suite | High | V21-03..12 | Every SEC/BE auth finding has a negative test |
| V21-44 | Storage restart-recovery tests | High | V21-23 | Snapshot/log corruption and crash replay covered |
| V21-45 | Benchmark baseline gate | Medium | — | Reproducible command and machine recorded in CI artifacts |
| V21-46 | Curated tactical and endgame suite | Medium | V21-37 | Verified positions only; no fabricated solutions |

## 15. Phase 10 — Engine strength and analysis intelligence

| ID | Task | Pri | Deps | Acceptance |
|---|---|---|---|---|
| V21-47 | Correct PST indexing (ENG-01) | High | V21-37 | Index assertions + monotonic eval; match harness shows no regression |
| V21-48 | Null-move verification search (AI-S-01) | Medium | V21-37 | Zugzwang suite passes; no match regression |
| V21-49 | Bounded check extensions (AI-S-02) | Medium | V21-37 | Mate-in-N suite; depth/time guard |
| V21-50 | Quiescence delta and SEE pruning (AI-S-03) | Low | V21-37 | Score invariance on tactical suite; node reduction measured |
| V21-51 | Repetition-aware search (AI-S-04/06) | Medium | V21-16, V21-37 | Draw-score and history tests green |
| V21-52 | Per-search TT generation (AI-TT-01) | High | V21-41 | Concurrent searches keep independent hit counts under `-race` |
| V21-53 | TT replacement/occupancy/sizing policy (AI-TT-02/03/04) | Low | V21-52 | Deep entries retained; memory measured |
| V21-54 | Variant terminals and bounded Three-Check eval (AI-S-05/09, AI-E-04) | Medium | V21-19 | Variant terminal scores decisive; eval cost bounded |
| V21-55 | Bishop-pair colour check and eval cleanup (AI-E-02/05) | Medium | V21-37 | Same-colour bishops not paired; dead helper removed |
| V21-56 | Clock-aware time management and fallback (AI-TM-01/02) | High | V21-37 | Never flags from search budget; always moves after cancellation |
| V21-57 | Root PVS for MultiPV (AI-M-02) | Medium | V21-20, V21-37 | Equal-depth lines; sorted scores; fewer nodes |
| V21-58 | Aspiration/PV hardening (AI-S-07/08) | Low | V21-57 | No fabricated tempo; PV has no cycles |
| V21-59 | Book/ECO repetition avoidance and puzzle cache keying (AI-M-03/04/05) | Medium | V21-51 | Repeat avoidance verified; cache bounded by version/budget |
| V21-60 | Post-game analysis intelligence (accuracy, blunders, key moments) | Medium | V21-20, V21-37 | Estimates labelled as estimates; deterministic classification |

## 16. Phase 11 — Training, repertoire and study features

| ID | Task | Pri | Deps | Acceptance |
|---|---|---|---|---|
| V21-61 | Opening repertoire builder with backend persistence and IndexedDB cache | Medium | V21-23 | White/black repertoire CRUD + PGN import round trip |
| V21-62 | Repertoire practice, hint arrows and SM-2 spaced repetition | Medium | V21-61 | Review queue scheduling deterministic; mistake tracking |
| V21-63 | Tactical motif system with verified Turkish terminology | Medium | V21-46 | Çatal/Açmaz/Şiş/Ara şah/Boğmaca/Koridor/Fedalı tags verified |
| V21-64 | Puzzle rating progression, streaks and review queue | Medium | V21-63 | Rating update deterministic; no rating inflation from duplicates |
| V21-65 | Study collections: chapters, NAGs, arrows, comments, read-only sharing | Medium | V21-61 | Multi-chapter PGN round trip; access control enforced |

## 17. Phase 12 — Competitive, social and gameplay features

| ID | Task | Pri | Deps | Acceptance |
|---|---|---|---|---|
| V21-66 | Six independently configured bot personalities | Medium | V21-37 | Profiles differ in eval/book/risk/time; all moves legal |
| V21-67 | Clock and gameplay: Fischer/Bronstein, premoves, takebacks, claim controls | Medium | V21-56, V21-16, V21-04 | Server-authoritative timing; instant premove cancel |
| V21-68 | Swiss pairing, tiebreaks (SB/Buchholz), byes, crosstable | Medium | V21-43 | Pairing history and colour balance verified on fixtures |
| V21-69 | Forfeits, tournament recovery and player analytics | Medium | V21-23, V21-44 | Results recover after restart; small samples labelled |

## 18. Phase 13 — Production hardening and v2.1 release

| ID | Task | Pri | Deps | Acceptance |
|---|---|---|---|---|
| V21-70 | Event-log compaction and atomic snapshots | High | V21-23 | Log size bounded; snapshot atomic under crash simulation |
| V21-71 | Backup verification and restore testing | High | V21-70 | Restored state equals pre-crash state; backup checksum verified |
| V21-72 | User data export: PGN, repertoire, analyses | Medium | V21-61 | Export round trips; no private token in export |
| V21-73 | Graceful shutdown hardening (HTTP/SSE/evaluator/timers/pending writes) | High | V21-01, V21-70 | No goroutine leak; all writes flushed before exit |
| V21-74 | Observability, performance gates and CI enforcement | High | V21-45, V21-41 | All gates mandatory in CI; redacted logs preserved |
| V21-75 | Security verification and audit logging | High | V21-43 | All Critical/High findings closed; audit log tamper-evident |
| V21-76 | Documentation updates, release candidate and **planned** annotated `v2.1.0` tag | High | all above | Docs accurate; RC gates green; tag created only during release, not in this planning task |

---

## 19. Dependency graph

- **Root tasks (no deps):** V21-01, V21-03, V21-06, V21-08, V21-09, V21-13, V21-16, V21-17, V21-18, V21-19, V21-20, V21-23, V21-24, V21-25, V21-26, V21-27, V21-29, V21-30, V21-31, V21-33, V21-35, V21-37, V21-38, V21-40, V21-45.
- **Security chain:** V21-01 → V21-02 → (V21-07, V21-10, V21-12); V21-03 → (V21-04, V21-05, V21-11, V21-21, V21-22); V21-04 → V21-07.
- **Rules chain:** V21-13 → V21-14 → V21-15; V21-16 → V21-28; V21-16 + V21-37 → V21-51.
- **Verification chain:** V21-37 → (V21-46, V21-47..V21-60); V21-41 → (V21-52, V21-74); V21-23 → (V21-34, V21-44, V21-61, V21-70).
- **Release chain:** V21-70 → V21-71 → V21-74/75/76; all tasks → V21-76.
- No dependency cycles were introduced; every dependency points to a lower-numbered or explicitly justified prerequisite.

---

## 20. Parallelization opportunities

- **Parallel now:** V21-01 (middleware), V21-03 (host auth), V21-08 (analyze bound), V21-09 (rate-limit map), V21-13 (atomic attack), V21-16 (draw API), V21-17 (Chess960 castle), V21-18 (PGN), V21-20 (MultiPV), V21-25/26/27/29/30/31/33 (independent frontend tasks), V21-37 (harness), V21-38/39/40/45 (test infrastructure).
- **Sequential chains:** SSE work (V21-01 → 02 → 07 → 12); seat/host security (V21-03 → 04/05/11/21/22); atomic rules (V21-13 → 14 → 15); engine strength changes only after V21-37; storage/recovery (V21-23 → 34/44/61/70 → 71); release (V21-76 last).
- **Explicit handoffs:** each of V21-47..V21-60 requires a recorded harness baseline before and after the change; V21-41 requires CI race output before any SUSPECTED race is relabelled.

---

## 21. Testing strategy

- Regression test before or alongside every implementation task; for bug fixes, the test must fail on current HEAD (examples: `d1d7` absent, SSE 500, PST index 52, Black MultiPV ascending).
- Standard gates per task: targeted test; `CGO_ENABLED=0 go test ./...`; `go vet ./...`; `node --check` on all affected JS; `git diff --check`; diff review; update both Markdown files; one focused commit.
- CI-only gate: `CGO_ENABLED=1 go test -race ./...` (locally unavailable). No race label is upgraded without linked CI output.
- Native fuzzing: FEN/SAN/PGN/JSON/game-state reconstruction, requiring no panic, hang, unbounded allocation or make/unmake inconsistency.
- Chess correctness: reference perft, promotion/EP/castling traps, all 960 starts, Atomic/Three-Check/KOTH, repetition and 50/75-move, checkmate/stalemate, random legal game generation.
- Frontend: Node is build/test-time only; use `node:vm` and a minimal fake DOM (`scripts/logout_dom_smoke.js` precedent). No permanent external JS runtime dependency.
- E2E: isolated `GO_SATRANC_DATA_DIR`, loopback bind, no production data, no real accounts/tournaments.

---

## 22. Release strategy

1. Close all CRITICAL/HIGH findings and prove closure with tests.
2. Freeze features; run full gates: test, vet, cover floors, all-JS check, DOM-ID audit, build, race in CI, benchmarks, live HTTP smoke **including SSE frame receipt**.
3. Run the deterministic match harness for any strength-affecting change; require a confidence interval and no regression, never an ELO from a tiny sample.
4. Verify storage snapshot/backup/restore and graceful shutdown (V21-70..73).
5. Create a rollback tag before release; update README/docs; produce an annotated `v2.1.0` tag **only during the release task V21-76** — this planning task does not create it.
6. Publish no remote push from this audit; release push is a separate, explicitly authorized action.

---

## 23. Known limitations

- Local `-race` build unavailable; concurrency findings remain SOURCE-VERIFIED/SUSPECTED.
- No browser automation: browser-only checks (console errors, mobile layout, cross-tab logout, offline fallback, SW updates) are UNVERIFIED.
- Binary internals and the untracked `data/events.jsonl` were excluded; runtime behavior was observed only through HTTP.
- No persistent profiling run; performance statements are benchmark/source based, not production telemetry.
- The earlier uncommitted roadmap draft was treated as claims, not evidence; several of its counts (e.g. "58 API routes") were corrected after re-counting.

---

## 24. Unresolved architecture decisions

- **ADR-AUTH-001 (required before V21-03/22):** exact session-to-seat/host binding and migration of legacy invite links; whether to revoke all sessions on logout or use a per-user epoch.
- **ADR-REALTIME-001 (required before V21-05/07/12):** transport default, Ably capability model, replay store and authenticated SSE subscription format.
- **ADR-ENGINE-002 (required before V21-47+):** TT sizing/generation ownership (per-search vs global) and whether any strength change is accepted without a match.
- **ADR-TOURNEY-001 (required before V21-68):** Swiss variant of choice, tiebreak formulas, bye and forfeit policy.
- **ADR-STORE-002 (optional, before V21-70):** snapshot cadence vs log compaction threshold; no SQL dependency is authorized.
- **A12:** whether to keep content-hashed asset names via the existing manifest hash or introduce a build step (currently none exists; a build step would need explicit approval).

---

## 25. Recommended execution order

1. V21-01, V21-02 (restore SSE and prevent regression).
2. V21-03, V21-04, V21-05, V21-07, V21-11, V21-21, V21-22 (close exploitable authorization gaps).
3. V21-08, V21-09, V21-10 (availability).
4. V21-13..V21-20 (chess/engine correctness), with V21-37 started in parallel.
5. V21-23, V21-24, V21-26, V21-32, V21-41 (durability and verification gates).
6. V21-25..V21-36 (remaining frontend/localization).
7. V21-38..V21-46 (full verification suite).
8. V21-47..V21-60 (measured engine work), V21-61..V21-69 (training/competitive features).
9. V21-70..V21-76 (production hardening and release).

---

## 26. Audit stop point and honesty statement

The audit covered every tracked source file. It stopped only at (a) compiled-binary internals, (b) the untracked runtime log, and (c) the race detector, which could not build locally. Every CONFIRMED label is backed by an executed reproduction recorded in Section 6 and in `TASKS.md`'s evidence log. No SUSPECTED or UNVERIFIED finding was upgraded. Every benchmark value is attributed to either this audit's executed command or `docs/BENCHMARKS.md`. All temporary diagnostic artifacts were created under `/tmp/opencode/` and removed at the end. No application source, test, configuration, data or dependency was changed.

---

## Appendix A — Route inventory (60 `case` arms / 61 path literals)

Auth: `none` | `body token` | `cookie` | `seat/clientId` | `public hostId` | `optional`. All paths are prefixed `/api/`. The full table with handlers, validation, mutation, response and test coverage is in `TASKS.md` Appendix A. Only `/api/auth/me` and `/api/ratings/me` enforce authentication; `/api/me` returns 200 even with an invalid cookie.

## Appendix B — Deterministic engine match harness design

No harness exists. Required design: two builds/config variants from the same commit with only the tested knob differing; config/version pinned in every result record; seeded `rand.Rand` with `Randomness=0`; primary fixed-node mode via a node cap, secondary fixed-time; a fixed opening suite played with balanced colours and rotation; per-game WDL, plies, nodes, depth, NPS (only when measured), time per move, TT hits, timeouts, illegal moves and termination reason; aggregate `S=(W+0.5D)/N` with confidence interval and declared N; "insufficient sample" below the pre-declared threshold; SPRT on `H0: Δ≤0` vs `H1: Δ≥10`, α=β=0.05, stopping only on a crossed bound or game cap; identical hardware/budgets, interleaved execution, discard illegal/crash games, and re-run with `-race`. This harness is the only legitimate way to validate ENG-01 and AI-* strength claims.

## Appendix C — File classification summary

Application source: 87 Go source files. Tests: 63 Go test files (266 `Test*`, 12 `Benchmark*`). Static assets: 9 HTML, 25 JS, 1 CSS, 1 script. Config/CI: `go.mod`, `Makefile`, `.github/workflows/ci.yml`, `.gitignore`, `.commandcode/*`. Documentation: `README.md`, `docs/*`, `ROADMAP.md`, `TASKS.md`. Runtime data: `data/events.jsonl`. Binary: `satranc` (ignored). Deprecated/unused: the stubs and dead symbols listed in Section 3.

---

## 27. Execution ledger

Tasks are recorded here as they complete. Status/Evidence/Commit mirror the per-task entries in `TASKS.md`.

| Task | Status | Evidence | Commit |
|---|---|---|---|
| V21-01 | DONE | CONFIRMED | `6c8726e` |
| V21-02 | DONE | CONFIRMED | `2076ebb` |
| V21-03 | DONE | CONFIRMED | `2f9bb9c` |
| V21-04 | DONE | CONFIRMED | `ac500f0` |
| V21-05 | DONE | CONFIRMED | `1443431` |
| V21-06 | DONE | SOURCE-VERIFIED | `8877ea5` |
| V21-07 | DONE | CONFIRMED | `3f90335` |
| V21-08 | DONE | CONFIRMED | `63df221` |
| V21-09 | DONE | SOURCE-VERIFIED | `45e1a48` |
| V21-10 | DONE | SOURCE-VERIFIED | `ef8b565` |
| V21-11 | DONE | SOURCE-VERIFIED | `c664494` |
| V21-12 | DONE | SOURCE-VERIFIED | `5997a0d` |
| V21-13 | DONE | CONFIRMED | `b5eb26b` |
| V21-14 | DONE | CONFIRMED | `c2f28ab` |
| V21-15 | DONE | SOURCE-VERIFIED | `af02902` |
| V21-16 | DONE | CONFIRMED | `de7e40d` |
| V21-17 | DONE | CONFIRMED | `e02e67a` |
| V21-18 | DONE | CONFIRMED | `1f3a0c2` |
| V21-19 | DONE | SOURCE-VERIFIED | `1171115` |
| V21-20 | DONE | CONFIRMED | `8b7a34b` |
| V21-21 | DONE | SOURCE-VERIFIED | `e028e2a` |
| V21-22 | DONE | SOURCE-VERIFIED | `6726466` |
| V21-23 | DONE | SOURCE-VERIFIED | `d55a82f` |
| V21-25 | DONE | SOURCE-VERIFIED | `b764f1f` |
| V21-26 | DONE | SOURCE-VERIFIED | `3dbece3` |
| V21-27 | DONE | SOURCE-VERIFIED | `5dc32b6` |
| V21-32 | DONE | SOURCE-VERIFIED | `ba205be` |
| V21-31 | DONE | SOURCE-VERIFIED | `b5bedfe` |
| V21-30 | DONE | SOURCE-VERIFIED | `0a37ba8` |
| V21-24 | DONE | SOURCE-VERIFIED | `2af758d` |
| V21-33 | DONE | SOURCE-VERIFIED | `5c308ad` |
| V21-29 | DONE | SOURCE-VERIFIED | `a4ba08f` |
| V21-35 | DONE | SOURCE-VERIFIED | `2210fa3` |
| V21-36 | DONE | SOURCE-VERIFIED | `0aed4af` |
| V21-34 | DONE | SOURCE-VERIFIED | `ac24e68` |
| V21-28 | DONE | SOURCE-VERIFIED | `2b364d4` |
| V21-37 | DONE | SOURCE-VERIFIED | `cd00709` |
| V21-47 | DONE | CONFIRMED | `02b7270` |
| V21-55 | DONE | SOURCE-VERIFIED | `8789b91` |
| V21-58 | DONE | SOURCE-VERIFIED | `9e6c006` |
| V21-39 | DONE | SOURCE-VERIFIED | `a78d052` |
| V21-38 | DONE | SOURCE-VERIFIED | `b567231` |
| V21-40 | DONE | CONFIRMED | `1d781d9` |
| V21-41 | DONE | SOURCE-VERIFIED | `fe1c99e` |
| V21-42 | DONE | SOURCE-VERIFIED | `752971a` |
| V21-43 | DONE | SOURCE-VERIFIED | `8849900` |
| V21-44 | DONE | CONFIRMED | `1d02d25` |
| V21-45 | DONE | SOURCE-VERIFIED | `caa0ca9` |
| V21-46 | DONE | SOURCE-VERIFIED | `090578d` |
| V21-48 | DONE | CONFIRMED | `e12c4e1` |
| V21-49 | DONE | SOURCE-VERIFIED | `eda8e48` |
| V21-50 | DONE | SOURCE-VERIFIED | `75eca5c` |
| V21-51 | DONE | SOURCE-VERIFIED | `33181ad` |
| V21-52 | DONE | SOURCE-VERIFIED | `ebfcd5f` |
| V21-53 | DONE | SOURCE-VERIFIED | `e8524a5` |
| V21-54 | DONE | SOURCE-VERIFIED | `3cf9dc9` |
| V21-56 | DONE | SOURCE-VERIFIED | `8838f9e` |
| V21-57 | DONE | SOURCE-VERIFIED | `aed5a88` |
| V21-59 | DONE | SOURCE-VERIFIED | `b680704` |
| V21-60 | DONE | SOURCE-VERIFIED | `c7ea469` |
| V21-61 | DONE | SOURCE-VERIFIED | `a04035a` |
| V21-62 | DONE | SOURCE-VERIFIED | `b496025` |
| V21-63 | DONE | SOURCE-VERIFIED | `e28d614` |
| V21-64 | DONE | SOURCE-VERIFIED | `0105721` |
| V21-65 | DONE | SOURCE-VERIFIED | `0d41984` |
| V21-66 | DONE | SOURCE-VERIFIED | `dfd7198` |
| V21-67 | DONE | SOURCE-VERIFIED | `c961d71` |
| V21-68 | DONE | SOURCE-VERIFIED | `3137980` |
| V21-69 | DONE | SOURCE-VERIFIED | `8d67f40` |
| V21-70 | DONE | SOURCE-VERIFIED | `5ce43e4` |
| V21-71 | DONE | SOURCE-VERIFIED | `4551a7c` |
| V21-72 | DONE | SOURCE-VERIFIED | `8499ddf` |
| V21-73 | DONE | SOURCE-VERIFIED | `601d568` |
| V21-74 | DONE | SOURCE-VERIFIED | `279f00a` |
| V21-75 | DONE | SOURCE-VERIFIED | `b2f862f` |
| V21-76 | DONE | SOURCE-VERIFIED | `dabc1ee` |

## v2.1 release note

All Phase 8–13 tasks V21-01 through V21-76 are recorded `DONE`. The annotated `v2.1.0` tag was created locally in V21-76; `v2.1.0-rollback` marks the pre-release commit. Gates and evidence are in `docs/RELEASE_CHECKLIST.md`. No remote push was performed.
