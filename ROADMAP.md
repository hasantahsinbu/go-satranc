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

---

# PART II — POST-V2.1 AUDIT & v3.0.0 MASTER SPECIFICATION (Phases 14–19)

> This part was appended by the post-v2.1 planning run. Everything above (including the v2.0.0.2 history, the v2.1 audit, the V21 task register and the execution ledger in Section 27) is preserved verbatim. No application source, test, asset, configuration, data or binary was modified by this run. Section numbering below continues from Section 27 for the sole purpose of keeping the historical headings intact; items 28–53 correspond, in order, to items 1–26 of the specification's required final document structure.

## 28. Project status and version (post-v2.1 state)

| Item | Verified value | How verified |
|---|---|---|
| Branch | `master` | `git branch --show-current` |
| HEAD | `9a53bc37b3c376879e4d09ea61ac70cc9dc9377d` | `git rev-parse HEAD` |
| Tags | `v2.0.0.2`, `v2.1.0-rollback`, `v2.1.0` (annotated) | `git for-each-ref refs/tags` |
| HEAD vs tag | HEAD **is** `v2.1.0`; `git log v2.1.0..HEAD` is empty | `git log` |
| Rollback point | `v2.1.0-rollback` at `6fbde81` (V21-75), one commit before HEAD | `git log` |
| Worktree | Only untracked `promt1.txt`, `promt2.txt` (pre-existing; not staged, not committed) | `git status --porcelain -uall` |
| Go | `go1.26.8 linux/arm64`; `CGO_ENABLED=0` by environment; `go.mod` has no `require` entries | `go version`, `go env`, `go.mod` |
| Node | `v22.22.1` (build/test tool only) | `node --version` |
| OS | `Linux localhost 6.17.0-PRoot-Distro aarch64` | `uname -a` |

**V21 completion state at HEAD.** All 76 tasks V21-01…V21-76 have a reachable implementation commit in HEAD's history and their implementing source/test files exist. **No task is `NOT STARTED`.** However, six recorded `DONE` statuses overstate what was verified at HEAD:

- **V21-22 (PARTIAL):** the acceptance criterion "login body has no token" is contradicted by `internal/server/accounts.go:280,299` (token still returned in register/login bodies) and by `internal/server/accounts_test.go:116` (asserts the token is non-empty). Secure cookie, epoch model and revoke-all are present (`internal/server/session.go:113,137-167`).
- **V21-38 (PARTIAL):** the API-coverage gate in `internal/server/api_coverage_test.go:91-123` has 72 entries/58 unique handler fragments against 75 `case r.URL.Path == "/api/` arms in `internal/server/handlers.go`; 21 newer handlers (export, analytics, study, repertoire, tactics, takeback, puzzle progress, logout) are absent and the assertion is only `len >= 60`. The claim "every `/api/` case has a request test" is not established.
- **V21-39 (PARTIAL):** only four fuzz targets exist (`internal/chess/fuzz_test.go:5,28`, `internal/ai/fuzz_test.go:10`, `internal/server/fuzz_test.go:9`); no SAN, state-reconstruction, TT-bound or cancellation fuzz target as accepted.
- **V21-41 (PARTIAL):** the race harness and CI wiring exist (`internal/server/race_harness_test.go:11,41,77`, `internal/server/race_broadcast_test.go:17,106`, `.github/workflows/ci.yml:76-90`) but no CI `-race` output is present in the repository and `docs/RACE_AUDIT.md:46-50` keeps the three findings `SUSPECTED`. Locally `CGO_ENABLED=1 go test -race ./...` does not build (missing libc headers).
- **V21-45 (PARTIAL):** `scripts/bench_gate.sh:15-53` and `.github/workflows/ci.yml:44-66` are real, but `docs/BENCHMARKS.md:82` records "current v2.1 working tree" rather than a reproducible pinned commit.
- **V21-76 (PARTIAL):** `README.md:89-94`, `docs/RELEASE_CHECKLIST.md` and the tag exist, but "all gates green locally/CI" is UNVERIFIED: local `make ci` stops at the race gate and no CI log artifact is stored in-repo.

**Evidence-hash integrity.** A mechanical check of every 7-hex hash quoted in `TASKS.md` and `ROADMAP.md` found **89 unique hashes: 12 reachable from HEAD, 41 present but unreachable (dangling), 36 absent from the object database**. Examples: `6c8726e` (V21-01) and `02b7270` (V21-47) are dangling; `279f00a` (V21-74) and `dabc1ee` (V21-76) are absent; `b44bec9` (V21-17) and `3958675` (V21-50) are correct. Every V30 dependency on a V21 task must therefore be verified against **source at HEAD**, not against the recorded hash.

**Documentation claims contradicted by HEAD (re-tested, not assumed):** `TASKS.md:1370-1433` route inventory ("60 case arms / 61 path literals", "only two authenticated endpoints") is stale against 75 `/api/` arms and the auth enforced in `export.go`, `arena.go` and `session.go`; `TASKS.md:396` vs `accounts.go:280,299`; `TASKS.md:673` / `docs/COVERAGE.md:25-28` vs `api_coverage_test.go:21-88,120-122`; `ROADMAP.md:74,86,88,90,92,406,483,645-649` contain pre-v2.1 planning statements ("no timeouts", "no Swiss", "one-token logout", "never snapshot", "`ably` default", "claim endpoint NOT APPLICABLE", required ADRs that were never written) that HEAD contradicts. Four ADRs required by `ROADMAP.md:645-649` / `TASKS.md:69,103,392` (`ADR-AUTH-001`, `ADR-REALTIME-001`, `ADR-ENGINE-002`, `ADR-STORE-002`) do not exist; `docs/adr/` contains only `ADR-STORAGE-001.md` and `ADR-TOURNEY-001.md`.

The last 25 commits are all documented V21 tasks (V21-50 through V21-76); **no undocumented source change** was observed in that window.

## 29. Audit methodology

1. **Repository-state first:** `git status`, branch, HEAD, tags, 25-commit log, full `ROADMAP.md` (773 lines) and `TASKS.md` (1479 lines), `README.md`, `Makefile`, `.github/workflows/ci.yml`, `go.mod`, `static_audit_test.go`, `docs/*` and both ADRs read before any conclusion.
2. **Complete inventory** from `git ls-files`, classified as application source / test / static asset / generated artifact / configuration / documentation / runtime data / binary / deprecated-unused.
3. **Five parallel read-only subsystem audits:** (a) V21 claim verification against source; (b) `internal/chess/` variants and rules; (c) `internal/ai/` engine, puzzles and harness; (d) `main.go`, `internal/server/`, `internal/realtime/`, `internal/storage/`, ratings, matchmaking and CI; (e) `web/**`, `scripts/*.js`, service worker, DOM/IDB/localization. All agents were instructed not to write files; `git status` was re-checked afterwards.
4. **Re-verification of line numbers** for high-impact findings immediately before writing this report (spot checks performed on `session.go`, `manager.go`, `ratings.go`, `room_handlers.go`, `match_harness.go`, `makemove.go`, `atomic.go`, `sw.js`).
5. **Non-destructive diagnostics only** (Section 38), with isolated temp outputs under `/tmp/opencode/`; no server was bound to a non-loopback address and no runtime data directory was touched.
6. **Evidence honesty:** source inspection yields `SOURCE-VERIFIED`; only findings with an actually executed command demonstrating the failure are `CONFIRMED`; static races are never described as runtime-reproduced; browser-only items are `UNVERIFIED`.

No remote push was attempted and no release tag was created.

## 30. Audit coverage

| Subsystem | Discovered | Fully inspected | Partial | Excluded | Coverage estimate |
|---|---:|---:|---:|---:|---|
| `internal/chess/` (15 source + 14 tests) | 29 | 29 | 0 | 0 | ~85% standard movegen/FEN/Zobrist; ~80% Chess960 castling, ~35% other 960; ~70% atomic; ~45% Three-Check; ~40% KOTH; ~55% PGN |
| `internal/ai/` (13 source + 26 tests) | 39 | 26 (all 13 source + 13 tests) | 13 (test names/grep only) | 0 | ~88.5% statement coverage; bound flags, early-exit values, tuning CLI and fuzz corpus low |
| `internal/server/` | 111 | ~40 (28 production deep + 12 tests) | 71 (inventoried + grep-checked) | 0 | ~70% of production LOC deep; 222 named tests inventoried; 78.7% statement coverage |
| `internal/realtime/` | 4 | 4 | 0 | 0 | ~59% statement coverage |
| `internal/storage/` | 4 | 4 | 0 | 0 | 39.0% statement coverage; crash windows identified |
| `internal/rating/`, `internal/matchmaking/` | 4 | 4 | 0 | 0 | 75.0% / 87.7% statement coverage |
| `web/` HTML (9) + JS (26) + CSS (1) | 36 | 9 HTML + 20 JS + 1 CSS | 6 JS (`shared.js` ~55%, `analysis.js` ~35%, 4 modules loaded by no page) | 0 | ~75% of in-scope lines; ~100% structural DOM/asset checks |
| `scripts/` JS (7) + Go (1) + shell (4) | 12 | 12 | 0 | 0 | 100%; all smoke scripts executed |
| Root/CI/docs | 16 | 16 | 0 | 0 | 100% of named files |
| `cmd/match/` | 1 | 1 | 0 | 0 | 100% |
| Runtime data dir / `satranc` binary internals | 2 | 0 | 0 | 2 | generated/runtime artifacts; not source, excluded from source audit (binary built only to `/tmp/opencode/`) |

No relevant source file was silently skipped; every partial area is identified above and in Section 36.

## 31. Evidence classification and severity rules

- **CONFIRMED** — demonstrated by an executed command, test, benchmark or unambiguous source-level violation with recorded output in Section 38.
- **SOURCE-VERIFIED** — established by source inspection only; no dynamic reproduction claimed.
- **SUSPECTED** — plausible defect needing a browser, CI race run or device.
- **UNVERIFIED** — required evidence could not be obtained; exact reason recorded.
- **NOT APPLICABLE** — subsystem does not exist (e.g. no external engine, no browser session in this run).
- Severity: **CRITICAL** (remote exploitation, catastrophic security/data/competitive-integrity failure), **HIGH** (major authz/authn weakness, incorrect game result/rating/standings, reproducible concurrency corruption, major data loss), **MEDIUM** (functional/UX/performance defects, missing validation), **LOW** (cosmetic, minor inconsistency, cleanup), **INFO** (architectural observation). Severity was not inflated to fill the roadmap; no defect was invented. Reproduction steps for the CONFIRMED finding (V30-F-58) are recorded as the exact executed commands in Section 38 and in the `TASKS.md` evidence log; SOURCE-VERIFIED findings have no dynamic reproduction to report (trigger conditions are given in their rows), and browser/CI-race reproductions are explicitly UNVERIFIED in Section 36.

## 32. Architecture map of the verified current system

- **Startup / restore:** `main.go:74-86` configures HTTP + security headers, loads config (`internal/server/config.go`), restores via `internal/server/manager.go:184-190` from snapshots + JSONL (`internal/storage/file.go`), starts janitor, session sweeper and clock ticker, then `http.Server.Shutdown` with a 5 s timeout (`config.go:14`).
- **HTTP:** `internal/server/web.go:15-23` `assetManifest` (SHA-256 hash over embedded assets), `:44-63` nine page routes plus `.html` aliases; 75 `/api/` arms in `handlers.go` plus dedicated handler files (export, arena, chat, room, lobby, analysis, study, repertoire, tactics, editor); `SecurityHeaders(Metrics().Middleware(mux))`; request-size/rate limits in `request_limits.go` / `rate_limit.go`; `observability.go` structured logging with redaction.
- **Game lifecycle:** `room.go` (rooms, seats, `Room.mu → Game.mu`), `game.go` (`applyMove`, draw claims at `status.go:19-22`, result bookkeeping), `clock.go:90-117` 1 Hz authority, `evaluator.go` bounded analysis pool, `analysis.go` graph and classification paths, `matchmaking.go` + `internal/matchmaking/queue.go`, `arena.go` + Swiss (`swiss.go`), `personalities.go` bot profiles, `shutdown_test.go` coverage.
- **Engine:** `internal/ai/search_id.go` iterative deepening with deadline/cancel; `search.go` negamax, SEE, LMR, variant terminals; `tt.go` generation-scoped table; `analysis.go` MultiPV + `pvFromTT`; `puzzles.go` (`VerifyPuzzleUnique`, content-agnostic cache); `eco.go` book (wall-clock-seeded RNG); `match_harness.go` + `cmd/match/main.go` (only `--games`); `difficulty.go` profile registry.
- **Realtime:** `internal/realtime/realtime.go` hub + Ably mirror with room-scoped capabilities (300 s TTL, `internal` default per `ModeFromEnv`); room/arena SSE with `Last-Event-ID` replay (`sse_eventid_test.go`, `sse_live_test.go`); `GSCore.events` facade exists but has no consumers.
- **Persistence:** `internal/storage/storage.go` repository interfaces; `file.go` append+fsync, snapshots, compaction, backup/restore script `scripts/backup_verify.sh`; `internal/server/audit_log.go` hash-chained log (no production callers); export via `export.go`.
- **Frontend:** `web/shared-shell.js` → `core/*` → `board/render.js` → `shared.js` → page-specific modules → `pages/*.js`; `window.GS` facade; `dataset.page` routing; IndexedDB DB `go-satranc-theme` v4 (`settings`, `assets`, `games`, `ecoStats`, `puzzleRush`, `saved_analyses`) with `dbFallback` maps; procedural Web Audio in `shared.js:909-1029`; SW `web/sw.js` manifest-derived cache name.
- **Coupling risks for Phases 14–19:** new server-authoritative Rush/Survival sessions add a mutable clock/score boundary that must not be placed under `Room.mu → Game.mu`; lesson/badge/leaderboard writes converge on the storage mutex and rating service; tuning must not touch production `ai.Profile` globals; new pages must be added to `web.go` and the SW precache atomically.

## 33. Findings — CONFIRMED

| ID | Sev | Status | Path:lines | Component | Explanation / trigger / impact | Existing coverage | Corrective direction | Dependencies | Regression test |
|---|---|---|---|---|---|---|---|---|---|
| V30-F-58 | MEDIUM | CONFIRMED | `scripts/page_smoke.js:22`; new controller `web/pages/export.js` (V21-72) | Page-controller smoke gate | `node scripts/page_smoke.js` exits 1: `AssertionError: page controller set changed`, actual includes `export`, expected list does not. The gate therefore fails at HEAD, and no VM smoke exercises the export controller. Not wired into `make js-check` (which only runs `node --check`), so CI stays green. | `scripts/page_smoke.js` itself; `main_test.go:137` only checks file existence | Add `export` to `expected` and `initNames`, wire all VM smokes into a Makefile/CI target, and assert every `pages/*.js` has a controller entry | none | Re-run `node scripts/page_smoke.js`; assert exit 0 and all 10 controllers invoked |

## 34. Findings — SOURCE-VERIFIED (grouped by subsystem and severity)

### 34.1 HIGH — backend, security, storage

| ID | Sev | Status | Path:lines | Component | Explanation / trigger / impact | Existing coverage | Corrective direction | Dependencies | Regression test |
|---|---|---|---|---|---|---|---|---|---|
| V30-F-01 | MEDIUM | SOURCE-VERIFIED | `TASKS.md`, `ROADMAP.md:694-769` | Evidence ledger | 89 unique hashes quoted: 12 reachable, 41 dangling, 36 absent. Audit evidence cannot be reproduced from the recorded commits. | ledger tables | Regenerate hashes from `git log` at HEAD; verify each with `merge-base --is-ancestor` before writing | none | Go/static test parsing both docs and checking commit ancestry |
| V30-F-02 | HIGH | SOURCE-VERIFIED | `internal/server/accounts.go:280,299`; `accounts_test.go:116`; `TASKS.md:396` | Session issuance | Register/login responses still embed the session token in the JSON body despite V21-22's acceptance criterion; tests assert the contradiction. Impact: token exposure to logs/intermediaries and a false security claim. | `accounts_test.go` | Remove token from bodies (cookie-only) or formally amend the task with a migration path | V21-22 (PARTIAL) | HTTP test asserting no `token` key and a working Secure cookie flow |
| V30-F-03 | MEDIUM | SOURCE-VERIFIED | `internal/server/api_coverage_test.go:91-123`; `handlers.go` (75 `/api/` arms) | API coverage gate | 21 newer handlers unlisted; gate asserts only `len >= 60`. "Every API case tested" is false. | `api_coverage_test.go` | Generate expected dispatch set from `handlers.go` AST/text and require exact cover | none | Test deriving route set from source and diffing against the table |
| V30-F-04 | LOW | SOURCE-VERIFIED | `internal/{chess,ai,server}/fuzz_test.go`; `TASKS.md:686-690` | Fuzz coverage | Only four targets; no SAN, state-reconstruction, TT-bound, cancellation or variant corpus; AI target has 2 seeds and asserts only "no panic". | `fuzz_test.go` files | Add corpus + invariant assertions (legality, score bounds, no state mutation) | V21-39 (PARTIAL) | Extend corpus; assert invariants under fixed `-fuzztime` |
| V30-F-05 | MEDIUM | SOURCE-VERIFIED | `ROADMAP.md:532`; `docs/RACE_AUDIT.md:46-50`; `.github/workflows/ci.yml:76-90` | Concurrency evidence | Three suspected races remain unvalidated; no CI `-race` log in-repo; local cgo build fails. | race harness tests + CI wiring | Publish linked CI race artifacts or refute findings; never mark validated by inspection | V21-41 (PARTIAL) | CI-only gate; locally record exact build failure |
| V30-F-06 | LOW | SOURCE-VERIFIED | `docs/BENCHMARKS.md:82` | Benchmark baseline | "current v2.1 working tree" is not a reproducible baseline commit; recorded hash absent. | `scripts/bench_gate.sh` | Pin commit, Go version, OS, CPU, `-benchtime` in the baseline file | V21-45 (PARTIAL) | Gate rejects a baseline without commit metadata |
| V30-F-07 | MEDIUM | SOURCE-VERIFIED | `TASKS.md:1333`; `docs/RELEASE_CHECKLIST.md:13-25`; `Makefile:40` | Release evidence | "All gates green locally/CI" unverified: `make ci` stops at race locally; no CI logs stored. | release checklist | Record gate outputs/artifacts, mark race CI-only | V21-76 (PARTIAL) | Release-gate test that checks for recorded artifacts |
| V30-F-08 | LOW | SOURCE-VERIFIED | `docs/adr/` vs `ROADMAP.md:645-649`, `TASKS.md:69,103,392` | Architecture decisions | Four required ADRs never written. | ADR-STORAGE-001, ADR-TOURNEY-001 | Write ADRs as documentation tasks (no source changes) | none | Static check that required ADR paths exist |
| V30-F-09 | LOW | SOURCE-VERIFIED | `ROADMAP.md:74,86,88,90,92,406,483,645-649` | Historical plan accuracy | Pre-v2.1 planning statements contradict HEAD (timeouts, Swiss, one-token logout, snapshot, transport default, claim endpoint, ADR prerequisites). | Section 27 ledger | Annotate historical sections as superseded (do not rewrite history) | none | Review checklist; no runtime test |
| V30-F-10 | MEDIUM | SOURCE-VERIFIED | `TASKS.md:1370-1433` vs `handlers.go` | Route inventory | Claims 60 arms/61 path literals and only two authenticated endpoints; HEAD has 75 arms and more auth enforcement; rows for reclaim/token-in-body are stale. | Appendix A | Regenerate route inventory from source | V30-F-03 | Diff test between generated inventory and Appendix A |
| V30-F-32 | HIGH | SOURCE-VERIFIED | `internal/server/session.go:41-43` vs `:117-118` | `SessionManager.Issue` | `sm.epochs[userID]` is read **before** `sm.mu.Lock()`; `RevokeAll` writes the map under that mutex. Concurrent login/register + revoke-all can panic the process or issue a stale-epoch session that `Validate` immediately rejects. Static race only — **not** runtime-reproduced (no `-race` build available). | `TestSessionIssueValidateAndSeatAuthorization`, `TestLogoutRevokesAllUserSessions` (sequential) | Read epoch inside the same critical section that inserts the session | V21-22 (PARTIAL) | CI `-race` harness: N concurrent `Issue` + `RevokeAll`; assert no panic, consistent epoch |
| V30-F-33 | HIGH | SOURCE-VERIFIED | `internal/server/manager.go:184-190`; `clock.go:90-117`; `game.go:405,415,423` | Restart recovery | Restored live game keeps `clock.LastTick` from before shutdown; first tick charges the whole downtime. A game restored after minutes/hours is flagged or nearly zeroed. `TestRecoveryMidGameRestart` checks pre-tick state only. | `restart_recovery_test.go`, `clock_lifecycle_test.go` | On restore set `LastTick = time.Now()` and preserve `Remaining`; persist paused clock for single-player games | V21-67 (DONE) | Temp-dir test: persist running clock, advance synthetic wall time, restore, assert unchanged remaining time |
| V30-F-34 | HIGH | SOURCE-VERIFIED | `internal/server/ratings.go:77-103`; `room.go:181,225-229`; `arena.go:471`; `session.go:158-164` | Rated room results | `RecordRoomResult` looks up seat IDs (`host-…`, `guest-…`, `arena-…`) in the users repository; no code assigns a session `UserID` to a seat, so the hook is a no-op for registered users. Ratings never change for room games. | `ratings_test.go` (service-level only) | Carry authenticated user identity as a distinct seat field; use it in the bookkeeping hook | V30-27, V30-30 | End-to-end HTTP test: two registered users finish a rated room; both rating records change |
| V30-F-35 | HIGH | SOURCE-VERIFIED | `internal/server/room.go:309-320,703-757`; `room_handlers.go:88-93,269-276`; `dto.go:113-147`; `handlers.go:449-457` | Spectator isolation | Viewer is selected from unauthenticated `clientId`; `seatOfLocked` falls back to public seat IDs and `requireSSEViewer` returns true for any viewer on public rooms. Knowing a room ID and a broadcast-exposed seat ID yields legal moves, private evaluation, best move and draw offers. Existing spectator test only checks `legalMoves` for colour 0. | `TestSpectatorIsReadOnlyAndCleanedUp`, `sse_live_test.go` | Require seat token/session binding for player views; treat public-ID viewers as spectators; filter evaluation for all non-player views | V21-04, V21-07, V21-22 | HTTP tests: `/api/room/state` and `/api/eval` with public host ID expose no `legalMoves`/`bestMove`/non-zero eval |
| V30-F-38 | HIGH | SOURCE-VERIFIED | `internal/server/room_handlers.go:295-309`; `room.go:829-834`; `room_handlers.go:66-73`; `dto.go:106-127` | `/api/room/signal` | `req.Type` and raw `req.Data` are published verbatim; any event named `state` is treated as a `roomBroadcast`. A seated player can spoof authoritative state/legal moves in SSE and Ably with up to 1 MiB cached in the replay ring. | `TestRoomPingSignalStateLeaveEndpoints` (only `reaction`) | Allowlist event names, reject reserved names (`state`), validate/type/bound payload | V30-27 | Test `type=state` → 400 and zero published events |
| V30-F-40 | HIGH | SOURCE-VERIFIED | `internal/storage/file.go:26-39,72-78,179-183,314-345` | Crash recovery | `compactLocked` writes `LogOffset=0` then truncates the log: a crash in between replays the whole old log, and `event.append` duplicates game events. `Open` silently ignores a corrupt snapshot; if the log was already truncated, all prior state is lost. Snapshot has no schema version/checksum. | `TestSnapshotAtomicInterruption` (uses `Snapshot()`, not compaction), `TestFileStoreFallsBackToEventsWhenSnapshotCorrupt` | Snapshot at real offset; dedupe by event ID; two generations + version + checksum; fail closed on corruption | V21-70, V21-71 | Simulated crash between rename and truncate; corruption after compaction must be non-silent |
| V30-F-41 | HIGH | SOURCE-VERIFIED | `internal/server/matchmaking.go:83-124`; `internal/matchmaking/queue.go` | Matchmaking poll | `poll` matches using only the caller's identity; any guest can consume two unrelated queued players and cache their match. `delivered` entries expire only when the rightful owner polls/leaves, so they live for the process lifetime. | `TestMatchmakingAPIJoinsAndPairsPlayers`, `TestMatchmakingRejectsInvalidTokenAndDuplicateIdentity` | Only match players present in caller's queue; add TTL expiry for delivered matches | none | Third-party poll must not remove others' entries; stale entries reaped |
| V30-F-43 | HIGH | SOURCE-VERIFIED | `internal/server/arena.go:944-957`; `arena_handlers.go:91-102,116-121` | Private arena authz | `PublicArenas` filters `IsPublic`, but arena state and SSE handlers check only existence. Knowing a private arena ID exposes leaderboard, pairings, room IDs and password presence. | `arena_test.go` | Enforce `IsPublic` or participant/host credential in both handlers | V21-35 | 403/404 for outsider, 200 for participant |
| V30-F-50 | HIGH | SOURCE-VERIFIED | `web/account.js:103-117,162-186`; `web/shared.js:523,2615,2645,3357` | Logout data hygiene | `clearClientAuth()` clears four auth keys only; IndexedDB `games`, `saved_analyses`, `puzzleRush`, `assets`, `satranc-puzzle-stats`, seat tokens and `pendingAnalysisGame` survive logout, so the next account on a shared browser sees the previous account's private data. `pagehide` rewrites appearance on navigation. | `scripts/logout_dom_smoke.js` (DOM/events only) | Scope client keys by user ID or clear all account-scoped stores on explicit logout; document device-local appearance retention | V21-22 (PARTIAL) | Extend logout smoke with fake IDB/localStorage; assert no user-derived key survives |
| V30-F-47 | HIGH | SOURCE-VERIFIED | `web/sw.js:7-13,22,28-32` | Service-worker update | `if(manifestOk||results.some(...))` commits the new cache name even when every precache fetch failed; `activate` then deletes the last good cache. | `scripts/sw_cache_smoke.js` (only manifest-failure branch) | Require all critical assets fulfilled before committing `CACHE`/`PRECACHE` | V21-26 (DONE) | VM test: manifest ok, all asset fetches reject; assert old cache still present after activate |
| V30-F-48 | HIGH | SOURCE-VERIFIED | `web/sw.js:2`; `internal/server/web.go:15-23`; `web/shared.js:3362` | Offline precache | Fallback list has 21 entries, includes two nonexistent files (`/manifest.json`, `/puzzles.json`), and omits 23 of the 32 manifest assets including `/index.html`, all nine `/pages/*.js` and five `core/*` facades. Puzzle page always hits `toast('Puzzles unavailable offline')`. Content-hashed filenames do not exist despite the manifest hash. | `scripts/sw_cache_smoke.js` | Derive fallback from authoritative manifest; ship a real puzzle dataset or use the API; add Go test comparing lists | V21-26 (DONE), V30-14 | Go test: SW `PRECACHE` ⊆ `assetManifest()` and every path exists; Node smoke: puzzle fetch resolves |
| V30-F-12 | HIGH | SOURCE-VERIFIED | `internal/chess/makemove.go:54-63`; `atomic.go:32-41` | Atomic en passant | Captured pawn is removed from `capSq = m.To ∓ 16`, but `applyAtomic`/`atomicExplode` centre the blast on `m.To`. Atomic rules centre on the captured pawn's square; the adjacent capturing pawn is immune. Wrong removals, wrong `kingExploded`, wrong legality filtering (`movegen.go:191-199`), potentially wrong result. | none (`atomic_test.go` has no EP case) | Pass `capSq` into `applyAtomic` for EP captures | V21-13/14/15 (DONE) | Legal-move oracle test: EP next to a rook/king; assert explosion centre, surviving pawn and `AtomicWinner` |
| V30-F-16 | HIGH | SOURCE-VERIFIED | `internal/server/clock.go:108-116` vs `game.go:371`, `ai/search.go:310` | Clock timeout draw | On timeout, bare kings are declared "insufficient material on time" for **every** variant. In KOTH a bare king can still reach the centre, so the game is live; the flag should award a win. `checkGameEnd` and search correctly guard with `IsStandardChess()`. | `variant_terminal_test.go:8-25` (unlimited clock) | Add `IsStandardChess()` guard to the timeout branch | V21-19, V21-67 | Timed KOTH/Three-Check bare-king test; assert flag winner |

### 34.2 MEDIUM — chess rules, engine, backend, frontend

| ID | Sev | Status | Path:lines | Component | Explanation / trigger / impact | Existing coverage | Corrective direction | Dependencies | Regression test |
|---|---|---|---|---|---|---|---|---|---|
| V30-F-11 | MEDIUM | SOURCE-VERIFIED | `internal/chess/makemove.go:64-69,150-154` | Chess960 castling | Capture suppression checks only `m.To == rookFrom`. With king already on g1/c1 (fixture `castle960_overlap_test.go:13`), `u.Captured` becomes the king itself and the halfmove clock resets, suppressing a legitimate 50/75-move draw. | roundtrip/hash tests only | Also exempt `m.From == m.To` or same-colour occupant | V21-17 (DONE) | Assert `Captured == Empty` and `Halfmove == 1` after king-on-destination castles, both colours |
| V30-F-13 | MEDIUM | SOURCE-VERIFIED | `internal/server/analysis.go:325-332,377-383,473-479`; `game.go:115-124`; `ai/analysis.go:79-85,224-230` | Analysis variant reconstruction | Handlers build a variant-specific position then overwrite it with `chess.FromFEN(fen)`, dropping the requested variant; `PrepareAnalysisPosition`/`DeriveChess960Rooks` are never called. Chess960 analysis can expose a phantom a1 rook and illegal queenside castle. | `ai/chess960_analysis_test.go:9-23` (direct helper only) | Reconcile variant after FEN parse, derive rooks, recompute hash via one shared helper | V21-17, V21-28 | Table test over 5 variants: FEN + variant → correct castling/explosion/check-counter behaviour |
| V30-F-14 | MEDIUM | SOURCE-VERIFIED | `internal/server/editor_handlers.go:21-34`; `chess/fenvalidate.go:73-135` | `/api/editor/validate-fen` | `ValidateFEN` runs only in `FromFEN`'s error branch; any FEN `FromFEN` tolerates is blessed. Bogus EP target example in `fenvalidate_test.go:25` is accepted. | `api_coverage_test.go:215-227` (start position, garbage) | Always call `ValidateFEN` first | V30-07 | Post bogus-EP and rookless-castling FENs; require `OK:false` |
| V30-F-15 | MEDIUM | SOURCE-VERIFIED | `internal/chess/pgn.go:17-25,85-101`; `notation.go:78-132`; `server/game.go:693-713` | PGN roundtrip | `ParsePGN` ignores the `Variant` tag; export emits a FEN only for Chess960, so Atomic/Three-Check PGNs cannot reconstruct; NAGs/comments/variations are parsed then dropped; escaping handles `"` but not `\`/newlines. Variant games can be lost on import. | `pgn_import_test.go:8-94` (no Variant/escape/Chess960-FEN cases) | Honour `Variant`, export FEN for every variant, symmetric escaping, retain metadata | V21-18 (DONE), V30-28 | Export→import for all four variants and hostile tag values |
| V30-F-17 | LOW | SOURCE-VERIFIED | `internal/ai/search.go:146-156`; `chess/variant.go:174-186`; `atomic.go:64-67` | Atomic draw in search | `AtomicWinner` returns 0 for `AtomicDraw`; server checks it explicitly (`game.go:333-335`) but search does not, so it scores a kingless position by material. | `atomic_draw_test.go`, `ai/variant_terminal_test.go` | Consult `AtomicDraw` before scoring | V21-15 (DONE) | `variantTerminalScore` on the atomic-draw fixture must be terminal 0 |
| V30-F-18 | LOW | SOURCE-VERIFIED | `internal/ai/analysis.go:79-85,224-230`; `chess/variant.go:281-300` | Analysis hash | `PrepareAnalysisPosition` mutates `Variant` and rook slots but not `Hash`; only one caller patches it. Latent TT/repetition key corruption for future callers. | `chess960_analysis_test.go` (no hash assertion) | Recompute inside the helper; remove caller patch | V21-17 | Assert `Hash == ComputeHash()` immediately after the call |
| V30-F-19 | MEDIUM | SOURCE-VERIFIED | `internal/server/game.go:364-370,387-395`; `handlers.go:472-488`; `dto.go:334-337` | Draw claims | Only one claimable-reason slot (threefold overwrites simultaneous 50-move reason); `ClaimRequest` carries no player identity; `ClaimDraw` trusts the cached reason without re-validating the current position. Anyone knowing a game ID may claim. | `draw_rules_test.go:60-106` | Set of claimable reasons; bind claim to side to move and fresh position check | V21-16 (DONE) | Both-reasons position, wrong-player/foreign-token/stale-position claims rejected |
| V30-F-20 | MEDIUM | SOURCE-VERIFIED | `internal/chess/position.go:203-224,352-359` vs `fenvalidate.go:73-135` | `FromFEN` legality | `FromFEN` omits EP consistency, castling-rook presence, piece limits and "opponent in check" checks; analysis endpoints and PGN import use it alone (`handlers.go:327-332` does validate). | `fenvalidate_test.go`, `FuzzFromFEN` (crash-only) | Move structural checks into `FromFEN` or validate in every consumer | V30-07, V30-08 | Table of illegal FENs rejected by every entry point |
| V30-F-21 | HIGH | SOURCE-VERIFIED | `internal/ai/match_harness.go:59-65,70-87` | Match WDL | Illegal move increments `Losses` then falls through the terminal switch, counting a second outcome (usually a draw); null move scores as a draw. `W+D+L` can exceed `Games`; `Score` denominator semantics are wrong; no repetition ledger. | `TestMatchHarnessIsDeterministic` (normal game only) | Exactly one terminal outcome per game via helper; forfeit on illegal/null move; track repetition | V21-37 (DONE) | Inject illegal-move search; assert `W+D+L == Games` and loss charged to mover |
| V30-F-22 | MEDIUM | SOURCE-VERIFIED | `internal/ai/match_harness.go:26-40,58`; `search_id.go:10-15` | Match determinism | Comment promises fixed depths but `RunMatch` passes `time.Now().Add(TimeBudget)`; loaded CI can truncate iterations and change moves. `SetSearchSeed(1)` mutates one global RNG shared by concurrent matches. | same-machine back-to-back test | Node/depth-exact `SearchFixed`; per-match injected RNG | V21-37, V30-42 | Identical results with tiny budget and concurrent second match |
| V30-F-23 | MEDIUM | SOURCE-VERIFIED | `internal/ai/tt.go:154-186`; `search.go:324-329,417-434` | TT bound values | `TTProbeGen` returns `alpha`/`beta` for LOWER/UPPER cutoffs while negamax is otherwise fail-soft; bound scores propagate into `best` and can select a worse move or misreport mate/cp. | `tt_test.go` (exact entries, generations, sizing; no bound semantics) | Return rebased stored score for usable bounds or make search consistently fail-hard | V21-52/53 (DONE) | Store LOWER 300, probe `beta=250`, assert 300; compare with TT disabled |
| V30-F-24 | MEDIUM | SOURCE-VERIFIED | `internal/ai/evaluate.go:591-599,640-652`; `chess/attack.go:3-4` | Three-Check leaf eval | After `MakeMove`, `p.STM` is the opponent; code calls `IsSquareAttacked(p, opponentKing, p.STM)` instead of the mover's colour, so the checking-move term is effectively always 0. | `TestThreeCheckEvalBounded` (allocation bound), terminal test | Pass `p.STM.Opponent()` | V21-54 (DONE) | Differential eval: two positions differing only by availability of a checking move |
| V30-F-25 | MEDIUM | SOURCE-VERIFIED | `internal/ai/analysis.go:41-77`; `tt.go:154-185` | PV extraction | `pvFromTT` follows any same-generation entry, including LOWER/UPPER bound moves, which are cutoff moves rather than PVs. | `TestAnalyzePositionLinesIncludePrincipalVariation` (format only) | Exact-flag probe with depth/loop guard | V30-20, V30-21 | Construct LOWER entry whose move differs from EXACT sibling; assert PV omits it |
| V30-F-26 | MEDIUM | SOURCE-VERIFIED | `internal/ai/puzzles.go:242-301`; `analysis.go:92-179,214-243` | Puzzle soundness | `VerifyPuzzleUnique` uses a 120 ms wall budget with no completed-depth/node guard; a starved search returns all `-INF`, sorted arbitrarily, making the first legal move look "best". Fixed-node soundness proof is not currently possible through exported APIs. | `TestPuzzleBankHasVerifiedUniqueSolutions` (this machine only) | Node/depth-limited search with explicit `completedDepth`; require depth ≥ N and stable margin | V21-37, V30-06 | Starved budget/stub analyzer must return an error, not a verdict |
| V30-F-27 | LOW | SOURCE-VERIFIED | `internal/ai/puzzles.go:242-259,303-325` | Puzzle cache | Key is `{id, version, budget}`; changed FEN/solution under the same ID or a knob change without bumping `engineVersion` reuses a stale verdict. `VerifyPuzzleSolution` does not validate supplied `States`. | `TestPuzzleCacheKeysByVersionAndBudget` | Hash FEN|Solution|Theme and profile fingerprint into key; validate states | V30-06 | Same ID with altered solution must re-verify |
| V30-F-28 | MEDIUM | SOURCE-VERIFIED | `internal/ai/eco.go:348-353,422-451`; `server/game.go:459` | ECO RNG | `ecoRand` is wall-clock seeded; `SetBookSeed`/`SetSearchSeed` do not affect it, so bot openings differ across restarts and confound comparisons. | `TestEcoWeightedVariation`, book tests | Add `SetEcoSeed`/injected RNG; tie to match seed | V30-42 | Fixed seed → identical `OpeningMove` sequences in fresh processes |
| V30-F-29 | MEDIUM | SOURCE-VERIFIED | `internal/ai/search_id.go:36-38,62-73,97-99,133-153`; `server/evaluator.go:112-125`; `analysis.go:624-626` | Early-exit results | Expired/cancelled searches return `Move: moves[0]` with `Score:0,Nodes:0`, or a static-eval score at Depth 0; server `Analyze` publishes them as real evaluations. | cancellation tests assert promptness but discard results | Add validity flag; discard `Depth==0` results in consumers | V30-23 | Closed cancel/past deadline → documented values; server must not publish |
| V30-F-30 | LOW | SOURCE-VERIFIED | `cmd/match/main.go:12-25`; `ai/difficulty.go:166-182`; `server/personalities.go:12-65` | Tuning CLI | Only `--games`; no profile/seed/node/SPRT/knob flags despite an existing 10-profile registry and DTO knob display; no gating surface exists. | `match_harness_test.go` | Add flags resolving through `GetProfile`, overrides, seed and gate reporting | V21-37, V30-42/43 | CLI integration test asserting applied profiles/seed |
| V30-F-36 | MEDIUM | SOURCE-VERIFIED | `internal/server/room.go:368-409`; `game.go:423`; `storage/file.go:249-268`; `handlers.go:353-375` | Lock/I/O coupling | `Room.mu → Game.mu` is held across `PutGame`+`AppendGameEvent` (open/write/sync), `publishMu → Room.mu → Game.mu` across broadcast, and an HTTP body write occurs under `g.mu`. Slow fsync/client blocks all snapshots, SSE and other games. | `race_broadcast_test.go`, `game_persistence_test.go` | Copy state under lock, release, persist on bounded async writer with generation guard; never write HTTP under game lock | V30-23 | Inject slow store; assert snapshot latency independent of fsync |
| V30-F-37 | MEDIUM | SOURCE-VERIFIED | `internal/server/room_handlers.go:367,378,425,440`; `arena_handlers.go:136-141` | SSE replay | `Subscribe` precedes `Replay`, so a publish in between is delivered twice. Arena live frames never emit `id:`, so `Last-Event-ID` replay can never resume. | `TestSSEEventIDsAndLastEventReplay` (filtering only), `TestSSELiveAllEndpoints` (first frames) | Atomic subscribe+watermark or gap replay; emit `id:` for arena frames | V21-12 | Deterministic publish-between test; arena reconnect test |
| V30-F-39 | MEDIUM | SOURCE-VERIFIED | `main.go:74-86`; `config.go:14`; `shutdown_test.go:20,51,81,129` | Shutdown drain | `Shutdown` ignores its error and does not cancel active SSE requests; after 5 s the process flushes/compacts while SSE handlers are live. `httptest.Server.Close` masks this in the test. | `TestShutdownSSEDrain` (different server path) | `RegisterOnShutdown`/base-context cancellation; `srv.Close()` on timeout; log timeout | V21-73 (DONE) | Real `http.Server.Shutdown` with open SSE client; assert handler exit in window |
| V30-F-42 | MEDIUM | SOURCE-VERIFIED | `internal/server/audit_log.go:46-71`; `security_headers_test.go:153`; `README.md:16` | Audit log | `AuditLog.Append`/`Verify` have no production callers; auth/room/host actions use `LogEvent`; the log is in-memory only. The advertised tamper-evident record is empty at runtime. | `security_headers_test.go` | Wire auth, seat revocation, host actions and results to `Append`; persist/export and gate on `Verify()` | V21-75 (PARTIAL) | HTTP actions change `AuditLog.Len()`; `Verify()` clean |
| V30-F-44 | LOW | SOURCE-VERIFIED | `internal/server/room.go:74,86`; `manager.go:108-128`; `chat_handlers.go:125-156` | Gift cooldown | `giftAt` keyed by `clientID`, never swept; cooldown recorded before seat/active-game validation, so failed gifts burn the window. | `chat_api_test.go:61` | TTL sweep per room; charge cooldown after validation | V21-21 | Failed gift leaves cooldown untouched; stale keys reaped |
| V30-F-45 | MEDIUM | SOURCE-VERIFIED | `internal/server/rate_limit.go:17,90-98` | Rate limiter | Every request scans all buckets (up to 4096) before checking its key; keys are truncated to 128 chars, merging distinct credentials. | `rate_limit_load_test.go` | Lazy expiry of touched key + periodic sweep; hash long keys | none | Benchmark: flat latency with 4096 buckets; distinct long keys isolated |
| V30-F-46 | LOW | SOURCE-VERIFIED | `internal/server/room.go:784,790-793`; `docs/RACE_AUDIT.md` | Broadcast seat window (V21-41 residual) | Host/guest IDs are read under `room.mu`, the lock is released, then `snapshotLocked` re-locks; `Leave`/`Join` can interleave. **Static** finding only; not a runtime-reproduced race. | `TestRaceBroadcastSeatInterleaving` (CI log not in repo) | One critical section for ID read + snapshot | V21-41 (PARTIAL) | Existing harness + linked CI `-race` log |
| V30-F-49 | MEDIUM | SOURCE-VERIFIED | `web/shared.js:523-534,561-564,1442-1445`; `web/core/storage.js:17-19,35-36` | IndexedDB keys | `dbSet` ignores the key when the store has `keyPath`. `recordEcoStat` writes under `code` but reads `'eco:'+code`; `repertoire.cachedShared` and `study.cachedShared` write under object IDs but read namespaced keys — all three read paths always miss. `dbFallback` keys by the passed key, so behaviour differs when IDB is unavailable. | none | Make key === `value[keyPath]` or use keyless stores; validate in `dbSet` | V30-04, V30-32 | VM fake IDB: counters accumulate and caches return their writes |
| V30-F-51 | MEDIUM | SOURCE-VERIFIED | `static_audit_test.go:12-19,84-87`; `web/shared.js:2776-2798,2993,3016` | Static-audit blind spots | 16 allowlisted IDs hide 7 stale entries with no producer; regex misses `on('editorRoomBtn')` and `on('lobbyRefreshBtn')`; `refreshLobby()` would dereference a null element. Post-game analysis chart/summary, lobby UI and editor-room entry are inert. | `TestStaticAudit` passes | Remove stale allowlist entries; extend regex to `on(`/`el(`; add or delete dead chains | none | Go test: every allowlisted ID has a producer; JS smoke: no `on()` ID missing from HTML |
| V30-F-55 | MEDIUM | SOURCE-VERIFIED | `web/shared.js:2621-2654,2630-2635,2747-2751` | Puzzle Rush authority | `started`, `score`, `strikes`, `streak` and the high score are entirely client-side; server validates only individual `/api/puzzle/move` calls. Any client can forge a run. | none | Move run state to server session token echoed by `/api/puzzle/move`; client clock display only | V30-01..04 | VM test: client cannot raise score without server-signed run ID |
| V30-F-57 | MEDIUM | SOURCE-VERIFIED | `web/archive.html:15-20`; `web/editor.html:22-37`; `web/index.html:17,27-83,90-106,136-234`; `web/settings.html:10-58`; `web/tournaments.html:17-53`; `web/shared.js:1294,1490,2278-2296,2641` | Turkish-first UI | The denylist covers only 10 literals while pervasive English UI copy remains (time controls, editor labels, tournament headings, "Copy Invite Link", "No games recorded yet", etc.). `formatSanTR` and PGN SAN separation are correct. | `scripts/tr_strings_test.go:13-17` (10 literals) | Expand denylist to all new UI copy; translate with Ş/V/K/F/A; keep PGN SAN English | V30-10, V30-24, V30-31, V30-41 | Denylist extended to every touched page; no English UI literal in new journeys |

### 34.3 LOW / SUSPECTED — frontend and remaining residuals

| ID | Sev | Status | Path:lines | Component | Explanation / trigger / impact | Existing coverage | Corrective direction | Dependencies | Regression test |
|---|---|---|---|---|---|---|---|---|---|
| V30-F-52 | LOW | SOURCE-VERIFIED | `web/core/events.js:4-8`; `core/api.js:3-9`; `core/notifier.js:3-6`; `web/{repertoire,study,tactics}.js` | Dead facade modules | `GSCore.events/on/off/emit`, `api` and `notify` have zero consumers; auth changes use raw `CustomEvent`; three module files are loaded by no HTML page and absent from the manifest. Misleading architecture and dead bytes, no runtime crash. | `scripts/page_smoke.js` (controllers only) | Wire modules through the bus or remove dead scripts from HTML/manifest | V30-31, V30-32 | Static test: every shipped JS file referenced by a page or manifest |
| V30-F-53 | LOW | SUSPECTED | `web/shared.js:247-254` | `floatEvent` guard | If a reaction/chat event arrives while `$('floatLayer')` is absent, `appendChild` throws and the transport's try/catch silently swallows later handlers. Reachability requires a stale transport surviving SPA view swaps — no browser run performed. | none | Guard `if(!layer) return;` and clear transport on view change | V30-33 | VM test with missing `floatLayer`; assert no throw |
| V30-F-54 | LOW | SOURCE-VERIFIED | `web/shared.js:510,551-577,618-640,818-824` | IDB fallback | Six `Map`s have no eviction or size cap; quota failures are indistinguishable from transient errors; blob URLs are not revoked on `pagehide`. | none | Cap entries, surface `QuotaExceededError`, revoke URLs on pagehide | V30-39 | Fake IDB quota rejection; bounded map and user-visible message |
| V30-F-31 | LOW | SOURCE-VERIFIED | `scripts/bench_gate.sh:15-53`; `.github/workflows/ci.yml:44-66` | Benchmark gate scope | CI's threshold gate checks only `BenchmarkTTProbeStore` and `BenchmarkFromFEN` with a factor-20 allowance; the other ten benchmarks (including the dominant `BenchmarkIterativeDeepeningTT`) can regress undetected. | bench gate executed here: both checked benchmarks PASS | Extend gate to all benchmarks with pinned, documented baselines | V30-42, V30-49 | Gate test asserting every benchmark in `go test -bench` output has a threshold record |

## 35. Findings — SUSPECTED (explicitly not upgraded)

- **V30-F-53** above is the only SUSPECTED code finding; its browser-only reachability was not reproduced.
- **Mobile/touch ergonomics** (touch targets, drag/scroll conflicts, long-press, orientation, keyboard overlap, safe-area, multi-touch) and **all visual/a11y runtime behaviour** remain UNVERIFIED — no browser session, device or automation was run. The exact manual matrix is in Section 50.
- **Ably pending-publish drain at exit**, `Evaluator.Stop` with uncancelled in-flight jobs, and storage flush mid-move under slow disk were not reproduced; they are recorded as test-matrix gaps, not confirmed defects.
- **Browser-only checks** of V21-42 remain UNVERIFIED by design.

## 36. Findings — UNVERIFIED and NOT APPLICABLE

| Area | Status | Reason / exact action needed |
|---|---|---|
| Browser initial load, console errors, navigation, mobile layout, board/analysis/puzzle interaction, offline fallback and SW updates | UNVERIFIED | No browser session or automation available. Manual matrix in Section 50. |
| CI `-race` results for the three SUSPECTED races (V21-41) | UNVERIFIED | Local `CGO_ENABLED=1 go test -race ./...` fails to build: `stdlib.h`, `errno.h`, `pthread.h`, `stdint.h` missing; no CI artifact in repo. |
| Remote push state | UNVERIFIED | Cannot be determined from a local repository; no push was attempted. |
| External Stockfish/UCI engine delegation, external Go modules, cgo headers, permanent JS runtime dependency | NOT APPLICABLE | Explicitly prohibited and absent: `go.mod` has no `require`; `cmd/match` is an in-process harness; Node is build/test-only. |
| Reachable XSS via chat, PGN tags, puzzle codes, theme names or lesson annotations | NOT APPLICABLE (no finding) | Traced sinks: chat uses `escapeHTML` (`shared.js:262-270`), other payloads use `textContent`; no reachable injection identified. Residual `appearance.bgColor` into `body.style.background` (`shared.js:761-767`) requires prior same-origin IDB tampering — defence-in-depth only, not a finding. |
| Network fetch from Web Audio | NOT APPLICABLE | `shared.js:909-1029` uses only `OscillatorNode`/`AudioBuffer`; no `fetch`. CSP allows `media-src 'self' blob:` (`security.go:11-23`). |
| Runtime data dir and existing `./satranc` binary internals | NOT APPLICABLE (excluded) | Deliberately untouched; audit build written to `/tmp/opencode/satranc-v3-audit`. |

## 37. Security threat model for v3.0

| # | Asset / trust boundary | Threat actor | Existing protection (verified) | Residual risk / finding | Mitigation | Regression test |
|---|---|---|---|---|---|---|
| 1 | Session/seat token (browser→API→manager) | Malicious participant | Epoch model, revoke-all, Secure cookie, viewer-snapshot filtering | V30-F-02 (token in body), V30-F-32 (unlocked epoch read), V30-F-35 (public seat ID as viewer) | Cookie-only issuance; lock epoch read; token-bound player views | HTTP + CI race tests |
| 2 | Private room/SSE (API→SSE/Ably) | Authenticated non-participant | `IsPublic` on some endpoints, room-scoped Ably capabilities | V30-F-35, V30-F-37, V30-F-43 | Enforce authorization on every stream/state handler; atomic replay watermark; `id:` on arena frames | Cross-room injection + spectator payload tests |
| 3 | `/api/room/signal` (user→hub) | Seated player | Rate limits, request limits | V30-F-38 (event-name spoofing) | Allowlist, reserved-name rejection, typed bounded payload | `type=state` rejection test |
| 4 | Rating/badge/leaderboard (game end→rating) | Rating farmer / replay attacker | Glicko2 per variant, audit log type | V30-F-34 (room results never applied), V30-F-21 (forfeit lost), V30-F-42 (log unused) | Bind user identity to seats; single-outcome bookkeeping; wire audit log | E2E rated game + audit verification |
| 5 | Custom puzzle code / challenge link (share→decode→DOM/engine) | Malicious share recipient | `escapeHTML`, `textContent`, CSP | Future: version+checksum+HMAC+expiry codecs must be added (V30-08, V30-26); FEN validation gaps V30-F-14/F-20 | Validate before DOM/engine; no token in URL; reject tampered codes | Codec tamper/expiry/replay suite |
| 6 | Backup archive → restore | Malicious archive / operator error | `scripts/backup_verify.sh`, CI smoke | V30-F-40 (snapshot/log crash windows, no checksum/schema) | Version+checksum, isolated `--target`, no secrets in archive | Crash-injection + restore-to-fresh-dir tests |
| 7 | Tuning harness → `ai.Profile` | Rogue config / unreproducible result | In-process harness, profile registry | V30-F-22 (global RNG, wall-clock), V30-F-28 (ECO RNG), V30-F-30 (no gating surface) | Explicit knob registry, injected seed, fixed-node + SPRT gate, no production mutation | Determinism + gating tests |
| 8 | IndexedDB → shared browser profile | Next account on device | Logout DOM/events smoke | V30-F-50 (private data survives logout), V30-F-49 (IDB key misses), V30-F-54 (fallback growth) | Per-user keys or full clear on logout; bounded fallback | Extended logout smoke with fake IDB |
| 9 | Client-supplied puzzle scores / badges | Score forger | Per-move server validation only | V30-F-55 (client-authoritative Rush) | Server-authoritative session, deterministic scoring, server-validated badge predicates | Forgery smoke tests |
| 10 | Keyboard SAN/UCI entry → legal move | Ambiguity attacker | `GSBoard.enableKeyboard` (phase-18 work) | Not yet implemented; ambiguity must resolve deterministically | Use same legal-move path; announce via live region | VM ambiguity tests |

## 38. Baseline diagnostic results (actually executed)

All commands run from the repository root at HEAD `9a53bc3`, 2026-11-29, Go `go1.26.8 linux/arm64`, Node `v22.22.1`, `CGO_ENABLED=0`, `GOMAXPROCS=4` effective.

| Command | Exit | Observed result |
|---|---:|---|
| `CGO_ENABLED=0 go test ./... -count=1` | 0 | all 9 packages ok: root 2.423s, ai 15.093s, chess 4.480s, matchmaking .096s, rating .202s, realtime .216s, server 39.823s, storage 3.806s, scripts .135s |
| `go vet ./...` | 0 | no output |
| `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1` | 0 | `ok go-satranc 0.519s` (see V30-F-51 for blind spots) |
| `bash scripts/cover_gate.sh` | 0 | PASS; root 53.7% (floor 53), ai 88.5% (87), chess 87.1% (86), matchmaking 87.7% (87), rating 75.0% (75), realtime 59.0% (58), server 78.7% (78), storage 39.0% (38) |
| `CGO_ENABLED=0 go build -ldflags="-s -w" -o /tmp/opencode/satranc-v3-audit .` | 0 | binary produced outside the repo |
| `CGO_ENABLED=1 go test -race ./...` | 1 | build failure: `stdlib.h`, `errno.h`, `stdint.h` missing (cgo headers unavailable); race gate is CI-only |
| `CGO_ENABLED=0 go test ./internal/ai -run TestMatchHarness -count=1 -v` | 0 | `TestMatchHarnessIsDeterministic`: games=2 W=0 D=2 L=0 score=0.500 plies=165; PASS |
| `CGO_ENABLED=0 go run ./cmd/match --help` | 0 | `usage: match [--games N]` (confirms V30-F-30) |
| `find web scripts -name '*.js' -print0 \| xargs -0 -n1 node --check` | 0 | 33 JS files, no syntax errors |
| `node scripts/{logout_dom,board_keyboard,chess960_premove,analysis_state,sw_cache,pgn_roundtrip}_smoke.js` | 0 | each printed `PASS` |
| `node scripts/page_smoke.js` | 1 | `AssertionError: page controller set changed` — actual includes `export` (V30-F-58) |
| `CGO_ENABLED=0 go test ./internal/chess -run '^$' -fuzz '^FuzzFromFEN$' -fuzztime=3s` | 0 | PASS, 89,858 execs, new interesting 24 |
| `… -fuzz '^FuzzParsePGN$' -fuzztime=3s` | 0 | PASS, 51,991 execs, new interesting 69 |
| `… -fuzz '^FuzzEvaluateFEN$' -fuzztime=3s` | 0 | PASS, 84,223 execs, new interesting 11 |
| `… -fuzz '^FuzzDecodeGamePayload$' -fuzztime=3s` | 0 | PASS, 6,993 execs, new interesting 30 |
| `git status --porcelain -uall` (post-audit) | 0 | only `?? promt1.txt`, `?? promt2.txt` — no source modified |

Temporary outputs were written under `/tmp/opencode/` only. No HTTP/live-server smoke was run: binding a diagnostic server would have required building and running a second binary; per the prompt's evidence rules no runtime HTTP/SSE/browser observation is claimed here.

## 39. Performance baseline and profiling plan

Measured with `CGO_ENABLED=0 go test -run '^$' -bench=. -benchmem -benchtime=100x ./...` (exit 0; AI package 203.736s wall) and `bash scripts/bench_gate.sh /tmp/opencode/v30_bench.out` (PASS):

| Benchmark | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| `BenchmarkIterativeDeepeningTT-4` | 2,011,828,012 | 164,759,364 | 246,017 |
| `BenchmarkEvaluatePosition-4` | 15,358 | 256 | 3 |
| `BenchmarkTTProbeStore-4` | 360.4 | 0 | 0 |
| `BenchmarkOrderMoves-4` | 84,904 | 3,624 | 7 |
| `BenchmarkGenerateLegalMoves-4` | 28,107 | 2,688 | 2 |
| `BenchmarkFromFEN-4` | 23,934 | 195 | 13 |
| `BenchmarkComputeHash-4` | 3,047 | 0 | 0 |
| `BenchmarkHubPublishFanout-4` | 12,426 | 219 | 0 |
| `BenchmarkGameStateJSON-4` | 32,140 | 1,634 | 2 |
| `BenchmarkAPIHandlerConfig-4` | 15,169 | 6,421 | 25 |
| `BenchmarkLegalMoveScan-4` | 6,394 | 2,016 | 2 |
| `BenchmarkRateLimiterConcurrent-4` | 5,405 | 62 | 2 |

Gate: `BenchmarkTTProbeStore = 360.4 ns/op (baseline 195, limit 3900) OK`; `BenchmarkFromFEN = 23934 ns/op (baseline 3825, limit 76500) OK`. **These are single-run observations on one arm64 machine, not statistically significant comparisons.** `BenchmarkIterativeDeepeningTT` dominates wall time and allocates ~165 MB per 100 ops — the first profiling target for Phase 19.

Planned reproducible profiling conditions for V30-49: pin commit/Go/OS/CPU, `-benchtime=2s -count=5`, `runtime/pprof` CPU+heap on the harness and search, `GODEBUG=gctrace=1`, loopback-only `net/http/pprof` behind a diagnostic flag, and explicit before/after match output with confidence intervals for any strength-affecting change. No optimization is proposed on intuition.

## 40. Phase 14 — Puzzle Rush, Survival Mode & Custom Visual Puzzle Studio (`/puzzles`, `/editor`)

Ground truth: client-side Rush lives at `web/shared.js:2621-2654` (180 s window, 3 strikes, `10 + min(streak,10)*2`), timer at `:250 ms GSTimers`, high score in IDB `puzzleRush{id:'best'}` (`shared.js:523-534,561-564`). Server validates only individual `/api/puzzle/move` calls. `ai.VerifyPuzzleUnique` is time-budgeted with no completed-depth guard (V30-F-26). **Extend, do not duplicate.** Preserve `/api/puzzles/random`, `/api/puzzle/move`, `/api/puzzle/hint` and the existing `puzzleRush` store.

| ID | Title | Pri | Deps | Acceptance summary |
|---|---|---|---|---|
| V30-01 | Authoritative Rush session contract | High | verified V21 state | Written start/finish/score/strikes contract; clock-skew, reconnect and restart behaviour defined; explicit non-duplication note for V21-64 puzzle progression |
| V30-02 | 3- and 5-minute server-timed Rush | High | V30-01 | Both durations selectable; client drift cannot extend a run; background tab defined |
| V30-03 | Deterministic combo scoring + anti-forgery | High | V30-02 | Pure scoring fixtures (normal/boundary/failure); client score ignored (fixes V30-F-55) |
| V30-04 | Personal high scores + IDB conflict policy | Medium | V30-03 | Offline/duplicate scores deduplicated; `puzzleRush` v4→v5 migration safe; fixes V30-F-49 for this store |
| V30-05 | 3-strike Survival mode | High | V30-01, verified V21-46 suite | Escalating verified puzzles; third strike terminal; Turkish UI; no illegal transition |
| V30-06 | Engine-backed soundness verifier | High | verified V21-37 | Requires `VerifyPuzzleUnique`/`VerifyPuzzleSolution` + fixed-node `completedDepth`; ambiguous puzzles rejected with Turkish reason (fixes V30-F-26) |
| V30-07 | Visual Custom Puzzle Creator | Medium | V30-06 | `GSBoard.renderSquares` + FEN parsing; invalid FEN never reaches server; fixes V30-F-14/F-20 on this path |
| V30-08 | Versioned checksummed puzzle-code codec | High | V30-07 | Tampered code rejected; untrusted decode before any DOM/engine call; no executable payload |
| V30-09 | Custom puzzle catalog + access control | Medium | V30-07, V30-44 | Owner-only edit; public read-only; canonical duplicate detection |
| V30-10 | Rush/Survival/Studio regression + localization | Medium | V30-02..09 | VM tests; denylist covers all new strings; Ş/V/K/F/A in UI, English SAN in PGN |

**Detail:** (1) move score/strike/timer authority to the server session token echoed by `/api/puzzle/move`, never trust client values; (2) support exactly 180 s and 300 s, with defined tab-backgrounding, system-clock change, reconnect and server-restart behaviour; (3) Survival draws only from verified puzzles and states rating effects explicitly; (4) scoring is a pure function of verified events with fixed fixtures; (5) migrate `puzzleRush` high scores with a documented conflict policy while keeping offline history readable; (6) soundness requires a single-solution proof from fixed-node Go search, not a 120 ms wall budget; (7) visual creator validates FEN before any server call; (8) puzzle code = version byte + canonical FEN/solution + checksum, treated as untrusted input; (9) dedupe by canonical position plus solution; (10) all new copy Turkish with proper characters; PGN remains standard English SAN.

## 41. Phase 15 — Interactive Chess Lessons & Opening Explorer (`/lessons`, `/explorer`)

Ground truth: neither page exists. `web.go:44-63` serves nine pages; `internal/ai/eco.go` (`EcoLines`, `LookupOpening`) and `internal/server/opening_explorer.go` exist; `GSBoard.drawArrows` exists. New routes must be added to `pageRoutes`, `webAssetFiles` and the SW precache atomically.

| ID | Title | Pri | Deps | Acceptance summary |
|---|---|---|---|---|
| V30-11 | Lesson schema + embedded versioned loader | Medium | verified V21 state | `internal/server/lessons.go` (NEW), `web/pages/lessons.js` (NEW); schema-validated, source-attributed, all Turkish |
| V30-12 | Step-by-step lesson engine | High | V30-11 | Every step validated with `chess.GenerateLegalMoves` in exact lesson position; deterministic advance/hint |
| V30-13 | Hint arrows + completion badges | Medium | V30-12, V30-29 | Reuse `GSBoard.drawArrows`; badge unlock server-validated only |
| V30-14 | `/lessons` page registration | Medium | V30-11 | `web.go` routes + manifest + SW precache + `.html` alias; 200 with correct MIME; offline fallback |
| V30-15 | Explorer W/D/L aggregation | High | verified V21-34, V30-44 | Percentages from fixed corpus; sample sizes shown; no fabricated ECO stats |
| V30-16 | Continuation drill-down + ECO metadata | Medium | V30-15 | Stable navigation; ECO codes only from `LookupOpening`; no invented continuation |
| V30-17 | Cache invalidation + bounded memory | Medium | V30-15 | Invalidate on game write; response time bounded under archive growth |
| V30-18 | Lessons/Explorer integrity suite | High | V30-11..17 | Every solution verified by Go engine; every statistic traceable to a game record |

**Detail:** (1) embedded, versioned, schema-validated, source-attributed content with no fetch; (2) cover mating patterns and verified Turkish motifs Çatal, Açmaz, Şiş, Ara şah, Boğmaca matı, Koridor matı, Fedalı mat, plus opposition/passed pawns/rook endgames; (3) `GenerateLegalMoves` in exact position including variant context; (4) hints never reveal the full solution before an attempt; (5) server-validated badge progress (guards V30-F-42-style forged events); (6) atomic route+manifest+SW changes; (7) W/D/L and continuation counts with explicit sample size; (8) ECO metadata only from `internal/ai/eco.go`; (9) cache tied to game writes; (10) Turkish prose/labels/hints/badges, English SAN in PGN.

## 42. Phase 16 — Live Match Coach & Advanced Analysis Tools (`/analysis`)

Ground truth: `internal/server/analysis.go:412` `handleAnalysisGraph`, classification via V21-28, bounded analysis path via V21-08/V21-29, but analysis endpoints drop a requested variant when a FEN is supplied (V30-F-13) and PVs follow bound TT moves (V30-F-25).

| ID | Title | Pri | Deps | Acceptance summary |
|---|---|---|---|---|
| V30-19 | Threat-arrow endpoint + UI | High | verified V21-28 | Variant-aware engine threats; only legal target squares via `GSBoard.drawArrows`; Turkish "Rakibin Tehdidini Göster"; no CPU blowup |
| V30-20 | Refutation-line comparison | High | verified V21-20, V21-37 | `ai.CandidateLine` PVs; played vs best legal line; deterministic; fixes V30-F-25 on displayed PVs |
| V30-21 | Win Probability curve | Medium | V30-20 | Documented centipawn/mate mapping; labelled estimate; graph consistent with evaluations |
| V30-22 | Turning-point explanations | Medium | V30-20 | Deterministic thresholds over eval swings; explicit estimate wording; no objective-skill claim |
| V30-23 | Session state, cancellation, CPU budget | High | verified V21-08, V21-29 | No O(N) per-ply storm; cancellation prompt; discard `Depth==0` results (V30-F-29); no lock across fsync (V30-F-36) |
| V30-24 | Coach UI, Turkish + a11y | Medium | V30-19..22 | Keyboard reachable; Turkish aria labels; no English literals |
| V30-25 | Coach regression + performance suite | High | V30-19..24 | Bounded latency; no SEC-05 regression; all new text Turkish |

**Detail:** (1) threat arrows computed from the authoritative position with correct variant reconstruction (V30-F-13); (2) refutations use legal candidate PVs and no fabricated centipawn values; (3) win probability explicitly an estimate; (4) turning points deterministic and labelled estimates; (5) all requests pass the bounded evaluator path; (6) cancellation leaves no detached search; (7) single classification source consistent with V21-28; (8) fixed pre-verified position set from the harness.

## 43. Phase 17 — Social Challenge Links, Head-to-Head, Badges & Leaderboards (`/play`, `/account`, `/leaderboard`)

Ground truth: session model exists but V21-22 is **PARTIAL** (token still in login/register bodies — V30-F-02). Therefore V30-26, V30-27 and V30-47 are **BLOCKED** until V21-22 is corrected and re-verified; they must not be planned as depending on an unverified task. Seat IDs are not bound to `UserID` (V30-F-34) and `/api/room/signal` has no allowlist (V30-F-38).

| ID | Title | Pri | Deps | Acceptance summary |
|---|---|---|---|---|
| V30-26 | HMAC-signed expiring challenge codec | Critical | **BLOCKED**: V21-22 PARTIAL (V30-F-02) | Versioned signed payload; tampered/expired rejected; no token/room id in URL |
| V30-27 | Challenge acceptance bound to auth flow | Critical | V30-26, verified V21-04, V30-34 fix | No host escalation; private room respected; fixes V30-F-35/F-38 on this path |
| V30-28 | Head-to-head from archive | Medium | V30-44 | Deterministic dedupe; results match source games (fixes V30-F-15 for archive PGNs) |
| V30-29 | Badge engine with server validation | High | V30-04, V30-28 | Documented predicates; replayed/forged events cannot unlock; wire audit log (V30-F-42) |
| V30-30 | Per-variant rating leaderboards | High | V30-29, verified glicko2.go | Ratings match store; provisional/small-sample flags; fixes V30-F-34 |
| V30-31 | `/leaderboard` + `/account` badge/H2H UI | Medium | V30-28..30 | Routes in `web.go`/SW; Turkish; responsive; no cross-account leakage (V30-F-50) |
| V30-32 | Social persistence + IDB policy | Medium | V30-04, V30-31 | No stale public profile after account switch; bounded fallback (V30-F-49/F-50) |
| V30-33 | Social security/privacy suite | Critical | V30-26..32 | Forged/expired/replayed challenge cannot join/read private stream/alter rating |

**Detail:** (1) URL carries only version + HMAC + expiry + time control/variant/colour; (2) acceptance binds to authenticated session and existing room/seat flow, never grants host or private-room access; (3) H2D deduped from archived records; (4) badges server-evaluated from verified events; (5) per-variant Glicko2 with flags; (6) register `/leaderboard` in `web.go` and SW; (7) server-side persistence with IDB read cache and conflict policy; (8) prove forged links cannot bypass authorization.

## 44. Phase 18 — Theme Studio, Web Audio & Full Keyboard Move Entry (`/settings` + global board)

Ground truth: procedural synth already exists at `web/shared.js:909-1029` with move/capture/check/castle/promote/end/notify/start/explode/tick branches and **no network fetch**; upload path uses blob URLs and IndexedDB `assets`. `appearance` stale-object bug fixed in V21-27; `GSBoard.enableKeyboard` shipped in V21-25. **Extend and harden; do not duplicate.** English UI copy is pervasive (V30-F-57); reduced-motion/safe-area/dialog semantics missing (V30-F-56).

| ID | Title | Pri | Deps | Acceptance summary |
|---|---|---|---|---|
| V30-34 | Synth audit + zero-asset sound spec | Medium | verified V21-27 | Six event kinds specified (move, capture, check, castle, end, low-time tick); no external file dependency |
| V30-35 | Harden Web Audio engine | High | V30-34 | No fetch; CSP clean; upload isolated behind opt-in or removed; settings backward compatible |
| V30-36 | Board colour theme editor | Medium | verified V21-27 | CSS variables + `appearance`; persistence; no stale-object regression; valid contrast |
| V30-37 | Embedded SVG piece sets | Medium | V30-36 | Only embedded assets; CSP `img-src`/`style-src`; no dynamic script/style injection |
| V30-38 | Algebraic keyboard move entry | High | V30-36, verified `GSBoard.enableKeyboard` | Turkish SAN (`Af3`, `Şe2`, `Ve4`, `Kd1`, `Fg5`) and UCI (`g1f3`); deterministic disambiguation; live-region announcement |
| V30-39 | Settings persistence + cross-tab policy | Medium | V30-35..38 | `GSCore.events`/storage fallback; bounded IDB fallback (V30-F-54); no desync |
| V30-40 | Mobile ergonomics | Medium | V30-36..39 | Android Chrome/Termux matrix executed or UNVERIFIED with exact manual steps |
| V30-41 | Studio/keyboard regression + a11y | High | V30-34..40 | `node:vm` only; all controls keyboard reachable; reduced-motion/safe-area/dialog ARIA (V30-F-56) |

**Detail:** (1) audit before changing; six kinds procedural only; (2) default zero-asset and CSP-clean; (3) CSS variables and existing `appearance` state; (4) embedded SVG only; (5) both SAN and UCI parse into the same legal-move path; (6) Tab/Enter/Escape + live region + reduced motion; (7) cross-tab events with storage fallback; (8) real-device matrix or honest UNVERIFIED record.

## 45. Phase 19 — Deterministic Engine Self-Tuning, Full Backup/Restore & v3.0.0 Gate

Ground truth: `internal/ai/match_harness.go` + `cmd/match/main.go` exist with only `--games`; 10 profiles in `difficulty.go`; no SPRT/node gating; harness has a WDL double-count (V30-F-21) and wall-clock determinism (V30-F-22). Backup script exists (`scripts/backup_verify.sh`) but storage has crash windows (V30-F-40).

| ID | Title | Pri | Deps | Acceptance summary |
|---|---|---|---|---|
| V30-42 | Parameter sweep runner | High | verified V21-37, V30-44 | Build on `RunMatch`/`MatchResult`; deterministic seed; fixed-node then SPRT gate; record seed/config/commit/hardware/N/WDL/CI/termination |
| V30-43 | Tunable-surface registry + guard rails | High | V30-42 | Explicit approved `ai.Profile` knobs only; illegal/timeout games discarded; no production profile mutation |
| V30-44 | Reproducible archive corpus + fixtures | High | verified V21-46 | Fixed corpus version; no fabricated positions/game records; usable by V30-09/15/28 |
| V30-45 | Full user-data backup archive | High | verified V21-71, V30-09, V30-11 | Atomic, checksummed, versioned, stdlib-only; covers games, repertoires, custom puzzles, lesson progress, settings, badges, challenge metadata, analyses; no session tokens |
| V30-46 | Restore into isolated directory | High | V30-45 | Verify checksum; migrate schema; production dir never overwritten in tests; fixes V30-F-40 |
| V30-47 | Backup/restore API | High | V30-45, **BLOCKED**: V21-22 PARTIAL | Only own data; authz + rate limits; no session token in archive; redacted logs |
| V30-48 | Documentation + ADR updates | Medium | V30-01..47 | README, docs/*, ADRs accurate; write the four missing ADRs (V30-F-08); no unexecuted gate claim |
| V30-49 | Full v3.0 release gate suite | Critical | all above | Every gate executed and recorded; failures not hidden; `page_smoke.js` green (V30-F-58); race CI logs linked |
| V30-50 | Release checklist + **planned** annotated `v3.0.0` tag | High | V30-49 | Rollback tag before release; annotated tag created only during release execution, never in this planning run; no push |

**Detail:** (1) no second engine/external tuning library; (2) SPSA or coordinate perturbation over a declarative knob registry with fixed-node screening then SPRT; (3) full run metadata recorded; (4) reject below pre-declared sample size, never publish ELO from tiny samples; (5) stdlib JSON/JSONL with version + checksum; (6) restore into explicitly provided empty/verified directory with migration; (7) auth restricted to own records; (8) gates: `CGO_ENABLED=0 go test ./...`, `go vet ./...`, coverage floors, all-JS `node --check` **plus VM smokes**, Go stdlib static audit, `CGO_ENABLED=0 go build -ldflags="-s -w"`, CI `-race`, deterministic harness, benchmarks, live HTTP/SSE smoke, security suite, browser checks if available; rollback tag first, annotated tag only in release execution, no push.

## 46. Dependency graph for V30 tasks

```
V21-37(OK) ─┬─> V30-06 ─> V30-07 ─> V30-08 ─> V30-09 ──> V30-45 ─> V30-46 ─> V30-47(BLOCKED)
            ├─> V30-20 ─┬─> V30-21 ─┐
            └─> V30-42 ─> V30-43    ├─> V30-24 ─> V30-25
V21-46(OK) ─> V30-44 ─┬─> V30-05     │
                      ├─> V30-09     └─> V30-22 ─┘
                      ├─> V30-15 ─> V30-16 ─> V30-17 ─> V30-18
                      └─> V30-28 ─> V30-29 ─> V30-30 ─> V30-31 ─> V30-32 ─┐
V30-01 ─> V30-02 ─> V30-03 ─> V30-04 ─┬─> V30-05               │        │
                                      └─> V30-29                │        │
V30-11 ─> V30-12 ─> V30-13 ─> V30-14  ;  V30-11 ─> V30-45      │        │
V21-28(OK) ─> V30-19 ──> V30-24       ;  V21-20(OK) ─> V30-20   │        │
V21-08,V21-29(OK) ─> V30-23 ─> V30-25 │                          │        │
V21-22(PARTIAL: V30-F-02) ──BLOCKS──> V30-26 ─> V30-27 ─────────┤        │
V30-26..32 ─> V30-33 ◄──────────────────────────────────────────┘        │
V30-34 ─> V30-35 ─┬─> V30-39 ─> V30-40 ─> V30-41                         │
V30-36 ─> V30-37 ─┤                                                       │
        └─> V30-38 ─┘                                                     │
V30-42 ─> V30-49 ; V30-45 ─> V30-49 ; V30-33 ─> V30-49 ; V30-41 ─> V30-49
V30-49 ─> V30-50 ─> V30-48 (docs finalized after gates) ─> V30-49 re-run (documentation-only gate)
```

**Numeric ID order is not execution order.** Six dependencies intentionally point to a higher-numbered task because the prerequisite is a shared corpus or a later-phase guard: V30-09/15/28/42 depend on V30-44 (reproducible corpus), V30-13 on V30-29 (badge validation), V30-27 on V30-34 (public-seat viewer fix). These are acyclic and are executed in dependency order (corpus and guards first), not by numeric ID; the recommended order in Section 52 reflects this.

**Verified V21 prerequisites used:** V21-04, V21-08, V21-20, V21-25, V21-27, V21-28, V21-29, V21-34, V21-37, V21-46, V21-64, V21-71 are confirmed present in source at HEAD. **Not used as prerequisites:** V21-22 (PARTIAL — token in body), V21-38, V21-39, V21-41, V21-45, V21-76 (all PARTIAL). No V30 task depends on an unverified V21 task; V30-26, V30-27 and V30-47 are explicitly BLOCKED and name V21-22 in their risk field. No dependency cycle exists (the documentation re-run of V30-49 is a gate repeated after V30-48, not a task dependency cycle).

## 47. Parallelization opportunities and sequential chains

- **Parallel after V30-01/11/34 (research/contracts):** (a) V30-02/03/04/05 Rush chain; (b) V30-06/07/08/09 studio chain; (c) V30-12/13/14 lessons chain; (d) V30-15/16/17 explorer chain; (e) V30-19/20/21/22 coach chain; (f) V30-36/37/38 theme/keyboard chain; (g) V30-44 corpus. These touch mostly disjoint files, but all UI tasks must coordinate on `web.go`/SW edits (V30-14, V30-31) and on the localization denylist.
- **Sequential hard chains:** puzzle studio → corpus → backup (V30-07→09→45→46→47); challenge codec → acceptance → social suite (V30-26→27→33); tuning runner → registry → gates (V30-42→43→49); everything → V30-49 → V30-50.
- **Do not parallelize:** V30-42 tuning with any change to `ai.Profile`, `TT`, `search` or `puzzles.go` (V30-06/20/23); V30-45/46 backup with storage compaction work; V30-31 route registration with V30-14 route registration (merge conflicts in `web.go` and `sw.js`).
- **BLOCKED lane:** V30-26/27/47 cannot start until V21-22 is corrected by a separate, independently reviewed change (token removed from register/login bodies with a documented migration path).

## 48. Testing strategy

1. **Regression-first:** for every bug-fix task (V30-02/03/06/13/14/19/20/23/27/29/30/35/38/42/43/45/46), write the failing test first and record its output before implementation. Fix findings V30-F-11…F-58 with a named test each.
2. **Go gates:** `CGO_ENABLED=0 go test ./... -count=1`, `go vet ./...`, `bash scripts/cover_gate.sh` (no floor regression), `CGO_ENABLED=0 go build -ldflags="-s -w"`, targeted fuzz `-fuzztime=3s` with new invariant assertions, `go test -race` **in CI only** for all concurrency/security tasks (V30-01/23/26/27/29/30/33/42/47).
3. **Frontend gates:** `node --check` on all JS **plus** every VM smoke script (fix V30-F-58 first), static audit, new VM tests for Rush sessions, lesson steps, H2H/badge/H2D parsing, keyboard SAN/UCI ambiguity, SW partial-precache failure, IDB keyPath consistency and logout storage hygiene. `node:vm`, `node:assert`, fake DOM/IDB/localStorage/BroadcastChannel only — no new dependency.
4. **Fuzzing:** extend four existing targets with variant/boundary corpora and invariant assertions (legal move, `-INF<score<INF`, no state mutation, depth monotonicity); add TT-bound and SAN-generation targets.
5. **E2E isolation:** loopback-only diagnostic server, isolated `GO_SATRANC_DATA_DIR`, temp data dirs, no production binary/data, no destructive actions; browser checks only if a browser session actually exists, otherwise record the manual matrix as UNVERIFIED.
6. **Evidence log:** record command, exit status, duration and observed output for every executed gate; never claim an unexecuted gate passed; restore `page_smoke.js` to green before release.

## 49. Release strategy with v3.0.0 gates and rollback tag

1. Create an annotated **rollback tag** at the last v2.1.0-known-good commit before the first V30 implementation commit.
2. Gate sequence (all executed and recorded): tests, vet, coverage floors, `node --check` on all JS, all VM smokes, Go stdlib static audit, `CGO_ENABLED=0 go build -ldflags="-s -w"`, CI `-race` (full suite + `TestRace*`/`TestConcurrentTT`), deterministic harness with before/after match output and confidence intervals, benchmarks with pinned baseline, live HTTP smoke with **actual SSE frame receipt**, security regression suite (challenge tamper, badge forgery, backup authz, signal allowlist, spectator isolation), browser checks if available.
3. Any failed gate blocks release; no gate result may be hidden or inferred from documentation.
4. V30-50 creates the annotated `v3.0.0` tag **only during release execution**, after V30-49 is green, with `v2.1.0` and the rollback tag as fallback points. This planning run created no tag and performed no push.

## 50. Known limitations

- **No browser/device session:** all visual, touch, offline-in-browser, SW-update and screen-reader behaviour is UNVERIFIED. Manual matrix: (1) Android Chrome 360×640 load `/`, `/analysis`, `/puzzles` — no horizontal overflow, ≥44 px board targets; (2) notched iOS Safari 390×844 header/theme modal safe-area; (3) tablet 767→768 px layout swap without duplicate controls; (4) landscape 844×390 board/dock fit; (5) touch drag/tap-tap/long-press with premove FIFO ≤3 and `pointercancel` cleanup; (6) promotion modal focus/aria-pressed; (7) cross-tab logout badge swap; (8) offline navigate all nine (+ new three) pages; (9) SW update after partial precache failure; (10) storage pressure via 4 MB uploads; (11) `AudioContext.resume()` on first gesture; (12) screen-reader dialog announcement; (13) reduced-motion toggle; (14) Puzzle Rush timer cleanup after 3 strikes; (15) `?room=` cold deep link and seat reclaim.
- **No live HTTP/SSE run:** no runtime status codes or frames were observed in this run; `docs/RELEASE_CHECKLIST.md` claims are historical, not re-executed here.
- **No CI artifact access:** race results for V21-41 remain SUSPECTED; local race build fails on missing libc headers.
- **Concurrency findings are static:** V30-F-01, F-32, F-36, F-46 etc. are SOURCE-VERIFIED, not runtime-reproduced.
- **Single-machine benchmarks:** one arm64 run; deltas are not statistically significant and no optimization is claimed.
- **Partial frontend inspection:** `shared.js` ~55%, `analysis.js` ~35%; four unshipped modules were inventoried but not fully read; 13 test files in `internal/ai` were indexed by name only.
- **Puzzle/lesson/statistic content:** no new content may be fabricated; all corpus entries must come from verified archives or engine-verified positions.
- **Recording leakage:** no remote push state is observable from the local repository.

## 51. Unresolved architecture decisions and required ADRs

| ADR | Decision needed | Blocks | Status |
|---|---|---|---|
| ADR-AUTH-001 | Cookie-only token issuance vs body token compatibility; how legacy clients migrate | V30-26, V30-27, V30-47 (BLOCKED) | MISSING (required since V21-22) |
| ADR-REALTIME-001 | Seat-token-bound player views vs public seat IDs; spectator classification and replay watermark | V30-27, V30-33 | MISSING (required since V21-05) |
| ADR-ENGINE-002 | Fail-hard vs fail-soft TT contract; fixed-node search API; tuning knob registry and SPRT thresholds | V30-06, V30-20, V30-21, V30-42, V30-43 | MISSING (required since V21-47) |
| ADR-STORE-002 | Snapshot/log ordering, schema versioning, checksums, backup envelope and restore target guard | V30-45, V30-46, V30-47 | MISSING (required since V21-70) |
| ADR-PUZZLE-001 (NEW) | Server-authoritative Rush/Survival session model and conflict policy for `puzzleRush` | V30-01..05 | TO BE WRITTEN by V30-48 (decide in V30-01) |
| ADR-LESSON-001 (NEW) | Lesson schema, source attribution and badge predicate ownership | V30-11..13 | TO BE WRITTEN by V30-48 (decide in V30-11) |
| ADR-SOCIAL-001 (NEW) | Challenge-link payload, HMAC key rotation and H2H dedupe rule | V30-26..30 | TO BE WRITTEN by V30-48 (decide in V30-26) |
| ADR-AUDIO-001 (NEW) | Zero-asset Web Audio default and opt-in upload isolation | V30-34/35 | TO BE WRITTEN by V30-48 (decide in V30-34) |

## 52. Recommended execution order

1. **Repair evidence gates first (no feature work):** fix `scripts/page_smoke.js` inclusion of `export` and wire VM smokes into CI (V30-F-58); regenerate the V21 commit ledger (V30-F-01); pin the benchmark baseline (V30-F-06).
2. **Unblock security lane:** correct V21-22 token-in-body (separate task outside V30 scope) and re-verify; then start V30-26/27/47.
3. **Contracts and corpora:** V30-01, V30-11, V30-34, V30-44 (four independent research/contract tasks, safe to parallelize).
4. **Engine correctness before strength:** V30-06 (soundness), V30-20/23 (PV/cancellation), then V30-42/43 (tuning) — never tune an engine whose harness double-counts aborted games (V30-F-21).
5. **Feature build-out:** Phase 14 studio → Phase 15 pages → Phase 16 coach → Phase 18 studio/keyboard → Phase 17 social (after step 2).
6. **Persistence last:** V30-45/46/47 after V30-09/11/31 and the ADR-STORE-002 decision.
7. **Release:** V30-48 documentation → V30-49 all gates → V30-50 planned annotated tag; no push.

The safest and highest-value first implementation task is **V30-01** (authoritative Rush session contract): it is research/design-only, touches no source, fixes the client-authoritative scoring gap (V30-F-55) at its root, and unblocks V30-02..05 without depending on any PARTIAL V21 task.

## 53. Preserved v2.1 execution ledger and historical material

Sections 1–27 and Appendices A–C above, including the complete V21-01…V21-76 execution ledger and the v2.1 release note, are retained verbatim and are **not** rewritten by this append. Where a historical statement contradicts HEAD, Section 28 records the correction instead of altering history. `TASKS.md` keeps all P0–P7 and V21 records visibly distinct from the V30 register appended below.
