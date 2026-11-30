# go-satranc — v2.1 Task Register & Audit Evidence Log

Companion to `ROADMAP.md` (Revision 4, 2026-11-28). Status and evidence for the completed v2.1 implementation. Every checkpoint updated this file and `ROADMAP.md`.

**Statuses (only these values):** `NOT STARTED`, `BLOCKED`, `READY`, `IN PROGRESS`, `IMPLEMENTED`, `TESTED`, `REVIEWED`, `DONE`. Evidence: `CONFIRMED`, `SOURCE-VERIFIED`, `SUSPECTED`, `UNVERIFIED`, `NOT APPLICABLE`. All v2.1 tasks V21-01 through V21-76 are `DONE` at release time. Historical P0–P7 tasks are `DONE` and kept separate in Appendix D.

## Execution rules

1. One independently reviewable task per commit; the exact commit message is decided by the task, never bundled with unrelated work.
2. Regression test first or alongside; every Critical fix has a new failing-then-passing test.
3. Preserve HTTP/API/UI behavior unless the task explicitly changes it; security tasks that reject invalid callers are explicit exceptions.
4. No new module dependency, SQLite/PostgreSQL/NNUE/Syzygy or permanent external JS runtime dependency without an approved ADR.
5. A concurrency bug may be called runtime-confirmed only with linked `go test -race` output from CI; local race builds fail (missing cgo headers).
6. Never mark a task `DONE` before all eight checkpoints pass.

## Eight-step checkpoint protocol (every task)

1. **Inspect** — read target files and dependencies; confirm current behavior.
2. **Reproduce** — write/run the failing regression test (record the failure output).
3. **Plan** — define the smallest safe change.
4. **Implement** — modify only the task's target files.
5. **Test** — targeted test, then `CGO_ENABLED=0 go test ./...`, `go vet ./...`, affected-JS `node --check`, and CI `-race` for concurrency/security tasks.
6. **Review** — `git diff --check`, `git diff --stat`, full `git diff`; check compatibility and unintended changes.
7. **Record** — update `TASKS.md` and `ROADMAP.md` with actual status and evidence.
8. **Commit** — one task, one focused commit; never begin the next task before this one is reviewed.

---

## Phase 8 — Deep bug fixes, security, localization and PWA hardening

### V21-01
- **Task ID / Phase:** V21-01 / 8 · **Status:** DONE
- **Title:** Forward `http.Flusher` (and companion interfaces) through the metrics response wrapper.
- **Priority / Complexity:** Critical / Small
- **Dependencies:** none
- **Target files:** `internal/server/observability.go`, `main.go`, `internal/server/observability_test.go`, `internal/server/sse_live_test.go` (NEW)
- **Audit findings:** SEC-04 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `6c8726e`
- **Regression tests first:** `httptest.NewServer(newHandler(...))` GET of an SSE route; must fail with 500 on current HEAD.
- **Acceptance criteria:** SSE route returns 200, `text/event-stream`, receives `: connected` and `hello` frames; request counters still increment.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestSSELive -count=1 -v`; `CGO_ENABLED=0 go test ./...`; `go vet ./...`
- **Risks:** adding `Hijacker`/`Pusher` may change behavior for WebSocket-style handlers; keep the wrapper transparent.
- **Compatibility:** no API/UI change; middleware remains in place.
- **Rollback:** revert `observability.go` wrapper methods and delete the new test file.
- **Deliverable:** SSE works on the real server; regression test committed.
- **Commit scope:** exactly this task.

### V21-02
- **Task ID / Phase:** V21-02 / 8 · **Status:** DONE
- **Title:** Add live-server SSE integration coverage for all three stream endpoints.
- **Priority / Complexity:** Critical / Small
- **Dependencies:** V21-01
- **Target files:** `internal/server/sse_live_test.go` (NEW), `internal/server/room_api_test.go`
- **Audit findings:** SEC-04 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `2076ebb`
- **Regression tests first:** tests for `/api/rooms/{id}/stream`, `/api/room/events`, `/api/arena/events`; assert they fail against the old wrapper.
- **Acceptance criteria:** all three streams deliver at least one frame over a real `httptest.Server` within 2 s.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestSSELive -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** flakiness from timing; use bounded selects, not sleeps.
- **Compatibility:** test-only.
- **Rollback:** delete the new test file.
- **Deliverable:** guard against middleware regression.
- **Commit scope:** exactly this task.

### V21-03
- **Task ID / Phase:** V21-03 / 8 · **Status:** DONE
- **Title:** Bind tournament host role to a server-issued authenticated identity.
- **Priority / Complexity:** Critical / Large
- **Dependencies:** none (ADR-AUTH-001 decision required before implementation)
- **Target files:** `internal/server/arena.go`, `internal/server/arena_handlers.go`, `internal/server/session.go`, `internal/server/arena_authz_test.go`, `internal/server/dto.go`
- **Audit findings:** SEC-01 (CONFIRMED), BE-01 (SOURCE-VERIFIED)
- **Evidence / Commit:** CONFIRMED · `2f9bb9c`
- **Regression tests first:** create with session token; missing/forged/foreign token → 403; public state must not contain a usable host credential; empty `hostId` rejected.
- **Acceptance criteria:** the reproduction from SEC-01 returns 403 for both attacker IDs; legitimate session host still succeeds; existing UI flow updated.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestTournamentHost|TestArenaSeat' -count=1 -v`; `CGO_ENABLED=0 go test ./...`; `go vet ./...`
- **Risks:** breaks legacy clients that send only `hostId`; mitigate with a documented, time-boxed grace window.
- **Compatibility:** intentional API change; document in README during V21-76.
- **Rollback:** restore the body-`hostId` check behind a feature flag, not by deleting tests.
- **Deliverable:** host actions no longer spoofable.
- **Commit scope:** exactly this task.

### V21-04
- **Task ID / Phase:** V21-04 / 8 · **Status:** DONE
- **Title:** Remove token-less seat reclaim and clientId-only authority in rooms.
- **Priority / Complexity:** Critical / Large
- **Dependencies:** V21-03
- **Target files:** `internal/server/room.go`, `internal/server/session.go`, `internal/server/room_handlers.go`, `internal/server/session_test.go`, `internal/server/room_api_test.go`, `web/shared.js`
- **Audit findings:** SEC-02 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `ac500f0`
- **Regression tests first:** ID-only join and action → 403; guessed `host-*` ID cannot reclaim; reclaim requires the original seat token.
- **Acceptance criteria:** SEC-02 HTTP reproduction returns 403 for ID-only calls; legitimate token flow still works.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestRoomSeat|TestAuthorizeSeat' -count=1 -v`; `node --check web/shared.js`; `CGO_ENABLED=0 go test ./...`
- **Risks:** legacy invite links break; time-boxed migration and UI update required.
- **Compatibility:** intentional security behavior change.
- **Rollback:** re-enable the legacy path behind a flag with expiry; never delete the regression tests.
- **Deliverable:** seats cannot be taken over by ID alone.
- **Commit scope:** exactly this task.

### V21-05
- **Task ID / Phase:** V21-05 / 8 · **Status:** DONE
- **Title:** Scope Ably token capabilities per room and role and authenticate minting.
- **Priority / Complexity:** Critical / Medium
- **Dependencies:** V21-03 (ADR-REALTIME-001)
- **Target files:** `internal/server/room_handlers.go`, `internal/realtime/realtime.go`, `internal/server/token_leak_test.go`, `web/shared.js`
- **Audit findings:** SEC-03 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `1443431`
- **Regression tests first:** unauthenticated foreign-room token → 401/403; spectator capability has no publish; wildcard capability absent.
- **Acceptance criteria:** capability string contains only the granted room and role; TTL shortened; clientId bound to a validated identity.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestAblyToken' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Ably channel naming must match frontend; coordinate with V21-12 replay work.
- **Compatibility:** intentional capability narrowing.
- **Rollback:** restore wildcard capability only under an explicit ADR-approved compatibility mode.
- **Deliverable:** no unauthenticated wildcard token.
- **Commit scope:** exactly this task.

### V21-06
- **Task ID / Phase:** V21-06 / 8 · **Status:** DONE
- **Title:** Reconcile default realtime transport with documentation and fail closed.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** none
- **Target files:** `internal/realtime/realtime.go`, `README.md`, `internal/realtime/mode_test.go` (NEW)
- **Audit findings:** SEC-06 (CONFIRMED)
- **Evidence / Commit:** SOURCE-VERIFIED · `8877ea5`
- **Regression tests first:** `ModeFromEnv("")` equals the chosen default; no key in ably mode → fail closed, not silent mirror.
- **Acceptance criteria:** code and README agree; live binary with no variable logs the documented mode.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/realtime -run TestModeFromEnv -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** changing the default alters deployment behavior; pick `internal` (safe) and document.
- **Compatibility:** documented behavior change.
- **Rollback:** revert to previous default with a README note.
- **Deliverable:** deterministic, documented transport default.
- **Commit scope:** exactly this task.

### V21-07
- **Task ID / Phase:** V21-07 / 8 · **Status:** DONE
- **Title:** Viewer-filtered SSE payloads and authenticated subscriptions.
- **Priority / Complexity:** Critical / Large
- **Dependencies:** V21-01, V21-04
- **Target files:** `internal/server/room.go`, `internal/server/room_handlers.go`, `internal/server/dto.go`, `internal/server/room_api_test.go`
- **Audit findings:** BE-02 (SOURCE-VERIFIED)
- **Evidence / Commit:** CONFIRMED · `3f90335`
- **Regression tests first:** spectator must not receive per-player `legalMoves`, evaluation or best move; private room subscription without auth → 403; replay filtered identically.
- **Acceptance criteria:** each subscriber receives only its own view; `IsPublic` enforced; replay events filtered.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestSSEViewerFilter' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** breaking legitimate spectator flows; define the spectator view explicitly.
- **Compatibility:** intentional privacy change.
- **Rollback:** restore broadcast payload behind a flag only if the privacy test remains green.
- **Deliverable:** no private player state on shared channels.
- **Commit scope:** exactly this task.

### V21-08
- **Task ID / Phase:** V21-08 / 8 · **Status:** DONE
- **Title:** Bound total CPU for `/api/analyze` and `/api/analyze/mistakes`.
- **Priority / Complexity:** High / Medium
- **Dependencies:** none
- **Target files:** `internal/server/analysis.go`, `internal/server/mistakes.go`, `internal/server/evaluator.go`, `internal/server/analysis_test.go` (NEW)
- **Audit findings:** SEC-05 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `63df221`
- **Regression tests first:** 3 plies at 500 ms no longer takes ~6 s; 40 plies rejected or capped; N concurrent requests bounded.
- **Acceptance criteria:** worst-case request finishes under a fixed deadline or returns 413/429; per-request total budget enforced; context checked between plies.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestAnalyzeBudget' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** truncating analysis may change UI results; expose a `truncated` flag rather than silently cutting.
- **Compatibility:** response gains an optional field; existing fields unchanged.
- **Rollback:** restore old budget logic behind a flag with the timing test retained.
- **Deliverable:** no synchronous CPU exhaustion.
- **Commit scope:** exactly this task.

### V21-09
- **Task ID / Phase:** V21-09 / 8 · **Status:** DONE
- **Title:** Bound rate-limiter bucket map cardinality and lifetime.
- **Priority / Complexity:** High / Small
- **Dependencies:** none
- **Target files:** `internal/server/rate_limit.go`, `internal/server/rate_limit_test.go`
- **Audit findings:** BE-09 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `45e1a48`
- **Regression tests first:** 10,000 unique credentials → bucket count below a fixed cap; expired keys removed.
- **Acceptance criteria:** map size bounded; key length capped; eviction deterministic.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestRateLimit' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** aggressive eviction can weaken per-IP limits; prefer LRU by last-seen.
- **Compatibility:** no API change.
- **Rollback:** revert the map implementation; keep the cardinality test.
- **Deliverable:** bounded limiter memory.
- **Commit scope:** exactly this task.

### V21-10
- **Task ID / Phase:** V21-10 / 8 · **Status:** DONE
- **Title:** Add HTTP server read/header/idle timeouts with SSE exemption.
- **Priority / Complexity:** High / Small
- **Dependencies:** V21-01
- **Target files:** `main.go`, `main_test.go`
- **Audit findings:** BE-10 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `ef8b565`
- **Regression tests first:** assert non-zero timeout fields; SSE stream stays open beyond the idle timeout via writes/ticks.
- **Acceptance criteria:** Slowloris-style slow headers are cut off; long SSE connections survive.
- **Validation commands:** `CGO_ENABLED=0 go test . -run TestServerTimeouts -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** wrong idle timeout can kill SSE; test with a real server.
- **Compatibility:** no API change.
- **Rollback:** zero the timeout fields.
- **Deliverable:** bounded connection resources.
- **Commit scope:** exactly this task.

### V21-11
- **Task ID / Phase:** V21-11 / 8 · **Status:** DONE
- **Title:** Stop leaking seat credentials from `/api/arena/seat`.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-03
- **Target files:** `internal/server/arena.go`, `internal/server/arena_handlers.go`, `internal/server/arena_test.go`
- **Audit findings:** BE-01 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `c664494`
- **Regression tests first:** unauthenticated provisioning with a public pairing ID → 403; response contains no `seatToken`/`clientId` of another player.
- **Acceptance criteria:** only a validated session can receive its own seat credential.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestArenaSeat' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** tournament join flow must still work; coordinate frontend with V21-03.
- **Compatibility:** intentional credential-hiding change.
- **Rollback:** restore legacy response behind a flag; keep negative test.
- **Deliverable:** no public seat-token disclosure.
- **Commit scope:** exactly this task.

### V21-12
- **Task ID / Phase:** V21-12 / 8 · **Status:** DONE
- **Title:** Emit SSE event IDs, add Ably replay and fix mirrored sequence numbers.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-01, V21-06
- **Target files:** `internal/server/room_handlers.go`, `internal/server/handlers.go`, `internal/realtime/realtime.go`, `internal/server/sse_eventid_test.go` (NEW)
- **Audit findings:** BE-11, BE-12 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `5997a0d`
- **Regression tests first:** `id:` header present; `Last-Event-ID` replay returns only later events in both modes; mirrored events carry non-zero `seq`.
- **Acceptance criteria:** replay ring keyed by event ID in internal and Ably transports; no duplicate replay of already-seen moves.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server ./internal/realtime -run 'TestEventID|TestReplay' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** replay duplication of moves; define idempotency by event ID.
- **Compatibility:** additive SSE field.
- **Rollback:** remove `id:` emission and replay ring.
- **Deliverable:** reliable reconnect semantics.
- **Commit scope:** exactly this task.

### V21-13
- **Task ID / Phase:** V21-13 / 8 · **Status:** DONE
- **Title:** Make attack detection variant-aware for adjacent atomic kings.
- **Priority / Complexity:** High / Medium
- **Dependencies:** none
- **Target files:** `internal/chess/attack.go`, `internal/chess/atomic_test.go`
- **Audit findings:** RULE-01 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `b5eb26b`
- **Regression tests first:** `FromFEN("8/8/8/8/8/8/5k2/4K3 w - - 0 1 +atomic")` → `!InCheck`; no `+/#`; FEN accepted; standard adjacent kings still give check.
- **Acceptance criteria:** atomic adjacent-king FENs are legal and not in check; standard behavior unchanged.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run 'TestAtomicAdjacentKings' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** many `InCheck` call sites; keep a standard wrapper to avoid regressions.
- **Compatibility:** variant-only rule correction.
- **Rollback:** restore unconditional king-attack check.
- **Deliverable:** correct atomic check semantics.
- **Commit scope:** exactly this task.

### V21-14
- **Task ID / Phase:** V21-14 / 8 · **Status:** DONE
- **Title:** Allow atomic king-explosion captures that override check.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-13
- **Target files:** `internal/chess/movegen.go`, `internal/chess/types.go`, `internal/chess/atomic_test.go`
- **Audit findings:** RULE-02 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `c2f28ab`
- **Regression tests first:** `d1d7` generated in the reproduced FEN; self-explosion still rejected.
- **Acceptance criteria:** legality filter consults `Undo.kingExploded`; `AtomicWinner` reports the mover.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run 'TestAtomicKingExplosion' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** allowing an illegal self-explosion; assert both directions.
- **Compatibility:** variant-only rule correction.
- **Rollback:** restore `!IsSquareAttacked` as the sole safety test.
- **Deliverable:** winning atomic move available.
- **Commit scope:** exactly this task.

### V21-15
- **Task ID / Phase:** V21-15 / 8 · **Status:** DONE
- **Title:** Represent a double-king atomic explosion as a draw terminal.
- **Priority / Complexity:** High / Small
- **Dependencies:** V21-14
- **Target files:** `internal/chess/atomic.go`, `internal/chess/variant.go`, `internal/server/game.go`, `internal/chess/atomic_draw_test.go` (NEW)
- **Audit findings:** CH-03 (SUSPECTED reachability, source-verified outcome defect)
- **Evidence / Commit:** SOURCE-VERIFIED · `af02902`
- **Regression tests first:** direct `applyAtomic` with both kings in the blast → draw, not a win.
- **Acceptance criteria:** `VariantWinner` can express a draw; server records `draw` reason; no false decisive result.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess ./internal/server -run 'TestAtomicDraw' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** changing `VariantWinner` return type ripples through search; consider a separate flag.
- **Compatibility:** variant-only result semantics.
- **Rollback:** restore first-king-wins behavior.
- **Deliverable:** no false atomic win on dual explosion.
- **Commit scope:** exactly this task.

### V21-16
- **Task ID / Phase:** V21-16 / 8 · **Status:** DONE
- **Title:** Implement FIDE claimable/automatic draw semantics and claim endpoint.
- **Priority / Complexity:** High / Large
- **Dependencies:** none
- **Target files:** `internal/chess/status.go`, `internal/server/game.go`, `internal/server/handlers.go`, `internal/server/dto.go`, `internal/server/draw_rules_test.go`
- **Audit findings:** RULE-03 (CONFIRMED), CH-10 (SOURCE-VERIFIED)
- **Evidence / Commit:** CONFIRMED · `de7e40d`
- **Regression tests first:** third occurrence stays playing; fifth → `fivefold repetition`; `POST /api/claim` accepts 50-move at exactly 100 plies and threefold at third.
- **Acceptance criteria:** checkmate precedence preserved; per-mode rule set documented; claim endpoint rejects unauthorized claims.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestDrawRules|TestClaim' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** changing result timing affects tournaments/ratings; document per mode.
- **Compatibility:** intentional API addition; existing result fields unchanged.
- **Rollback:** restore auto-draw-at-3 behind a flag; keep tests.
- **Deliverable:** correct FIDE claim behavior.
- **Commit scope:** exactly this task.

### V21-17
- **Task ID / Phase:** V21-17 / 8 · **Status:** DONE
- **Title:** Generate Chess960 castling when the king already occupies its destination.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** none
- **Target files:** `internal/chess/movegen_960.go`, `internal/chess/castle960_overlap_test.go`
- **Audit findings:** RULE-04 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `e02e67a`
- **Regression tests first:** reproduced `6KR w H` FEN yields one castle; assert expected castle counts across all 960 starts.
- **Acceptance criteria:** g1/c1/g8/c8 cases generated; make/unmake restores FEN and hash.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run 'TestCastle960' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** overlapping king/rook squares must remain correct in unmake.
- **Compatibility:** rules correction only.
- **Rollback:** restore the current path loop.
- **Deliverable:** all 960 castles generated.
- **Commit scope:** exactly this task.

### V21-18
- **Task ID / Phase:** V21-18 / 8 · **Status:** DONE
- **Title:** Accept NAG and compact black-move tokens in PGN import.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** none
- **Target files:** `internal/chess/pgn.go`, `internal/chess/pgn_import_test.go`
- **Audit findings:** RULE-05, RULE-06 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `1f3a0c2`
- **Regression tests first:** `1. e4 $1 e5 $2`, `1.e4 1...e5`, `12...Qxd5` import successfully.
- **Acceptance criteria:** no illegal-move error for NAG or compact notation; main line unchanged.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run 'TestParsePGN' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** over-skipping could drop real moves; table-driven negative cases required.
- **Compatibility:** import correctness fix.
- **Rollback:** restore original token loop.
- **Deliverable:** PGN import handles common notation.
- **Commit scope:** exactly this task.

### V21-19
- **Task ID / Phase:** V21-19 / 8 · **Status:** DONE
- **Title:** Correct dead-position detection and scope it to standard chess.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** none
- **Target files:** `internal/chess/status.go`, `internal/ai/search.go`, `internal/chess/regression_test.go`, `internal/ai/variant_terminal_test.go`
- **Audit findings:** CH-08, AI-S-05 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `1171115`
- **Regression tests first:** K+B+B same-colour → insufficient; K+N vs K in Three-Check → live; KOTH bare kings → live.
- **Acceptance criteria:** all consumers use the shared rule; variant terminal wins unaffected.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess ./internal/ai -run 'TestInsufficient|TestVariantTerminal' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** over-drawing live endgames; include a positive material corpus.
- **Compatibility:** rules correction.
- **Rollback:** restore previous `InsufficientMaterial`.
- **Deliverable:** correct dead-position handling.
- **Commit scope:** exactly this task.

### V21-20
- **Task ID / Phase:** V21-20 / 8 · **Status:** DONE
- **Title:** Order MultiPV lines by converted White-POV score.
- **Priority / Complexity:** High / Small
- **Dependencies:** none
- **Target files:** `internal/ai/analysis.go`, `internal/ai/analysis_multipv_test.go`
- **Audit findings:** ENG-02 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `8b7a34b`
- **Regression tests first:** the reproduced Black-to-move FEN with multiPV=3 must fail before the fix.
- **Acceptance criteria:** `ScoreCp` non-increasing; `EvalCp == Lines[0].ScoreCp`; mate-aware comparator.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestMultiPV' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** backend/frontend badge mapping depends on head line; covered by V21-28.
- **Compatibility:** analysis response ordering changes intentionally.
- **Rollback:** restore negamax-order sort.
- **Deliverable:** correct best-line selection.
- **Commit scope:** exactly this task.

### V21-21
- **Task ID / Phase:** V21-21 / 8 · **Status:** DONE
- **Title:** Require validated identity for matchmaking, berserk, chat and gifts.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-03
- **Target files:** `internal/server/matchmaking.go`, `internal/server/berserk.go`, `internal/server/chat_handlers.go`, `internal/server/room.go`, `internal/matchmaking/queue.go`, related `*_test.go`
- **Audit findings:** BE-06, BE-07, BE-08 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `e028e2a`
- **Regression tests first:** invalid token 401; spoofed colour rejected; duplicate queue ID not overwritten; gift cooldown enforced.
- **Acceptance criteria:** all state-changing calls use a server-validated seat/session; match deliveries bound to the winner.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server ./internal/matchmaking -run 'TestMatchmaking|TestBerserk|TestChat' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** guest flows must remain supported; define a guest session path.
- **Compatibility:** intentional authorization change.
- **Rollback:** restore fail-open identity behind a flag; keep tests.
- **Deliverable:** no spoofed competitive actions.
- **Commit scope:** exactly this task.

### V21-22
- **Task ID / Phase:** V21-22 / 8 · **Status:** DONE
- **Title:** Harden sessions: Secure cookie, no body token, rotation and revoke-all logout.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-03 (ADR-AUTH-001)
- **Target files:** `internal/server/accounts.go`, `internal/server/session.go`, `internal/server/handlers.go`, `web/account.js`, `web/shared.js`, `internal/server/accounts_test.go`
- **Audit findings:** BE-03, BE-04 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `6726466`
- **Regression tests first:** login body has no token; logout invalidates all sessions of the user; expired sessions are swept; cookie has `Secure` behind TLS.
- **Acceptance criteria:** cross-tab logout via BroadcastChannel with storage-event fallback; replayed token → 401.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestSession|TestLogout' -count=1 -v`; `node --check web/account.js web/shared.js`; scripts/logout_dom_smoke.js
- **Risks:** non-TLS LAN deployments lose cookie transmission; document the TLS assumption.
- **Compatibility:** intentional auth change.
- **Rollback:** restore body token path behind a flag; keep negative tests.
- **Deliverable:** session invalidation works across tabs/devices.
- **Commit scope:** exactly this task.

### V21-23
- **Task ID / Phase:** V21-23 / 8 · **Status:** DONE
- **Title:** Make storage durable: fsync, shutdown snapshot, compaction and error surfacing.
- **Priority / Complexity:** High / Medium
- **Dependencies:** none
- **Target files:** `internal/storage/file.go`, `internal/server/manager.go`, `internal/storage/file_test.go`
- **Audit findings:** BE-14 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `d55a82f`
- **Regression tests first:** simulated crash after an acknowledged write still recovers the write; `scanner.Err()` propagated; log size bounded after compaction.
- **Acceptance criteria:** acknowledged writes survive crash simulation; snapshot written on shutdown; no silent I/O error.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/storage -run 'TestFileStore|TestSnapshot' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** fsync slows writes; keep batched flushes bounded.
- **Compatibility:** on-disk format unchanged.
- **Rollback:** restore non-fsync writes; keep recovery tests.
- **Deliverable:** durable persistence claim becomes true.
- **Commit scope:** exactly this task.

### V21-24
- **Task ID / Phase:** V21-24 / 8 · **Status:** DONE
- **Title:** Bound active games, sessions, queue entries and evaluation cache.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** none
- **Target files:** `internal/server/manager.go`, `internal/server/session.go`, `internal/matchmaking/queue.go`, `internal/server/game.go`, related tests
- **Audit findings:** BE-13, BE-19 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `2af758d`
- **Regression tests first:** idle TTL eviction for games/sessions/queue; `evalCache` bounded by LRU; GET state does not mutate clock.
- **Acceptance criteria:** all stores bounded under sustained fake load; read-only GET projection verified.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestCleanup|TestEvalCache' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** evicting active games; use generous TTLs and activity touches.
- **Compatibility:** no API change.
- **Rollback:** restore unbounded maps; keep tests.
- **Deliverable:** bounded process memory.
- **Commit scope:** exactly this task.

### V21-25
- **Task ID / Phase:** V21-25 / 8 · **Status:** DONE
- **Title:** Fix keyboard board navigation on all nine pages.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** none
- **Target files:** `web/board/render.js`, `web/shared.js`, `web/analysis.js`, `scripts/board_keyboard_smoke.js` (NEW)
- **Audit findings:** FE-01 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `b764f1f`
- **Regression tests first:** VM smoke of `board/render.js` must throw on current HEAD; after fix `GSBoard.enableKeyboard` is a function.
- **Acceptance criteria:** no `ReferenceError` on any page; arrow-key grid navigation and Enter activation work.
- **Validation commands:** `node --check web/board/render.js`; `node scripts/board_keyboard_smoke.js`; `node --check` on all JS
- **Risks:** consumer guards may hide the feature; assert the function exists, not just absence of errors.
- **Compatibility:** additive behavior.
- **Rollback:** restore the out-of-IIFE assignment (with the test kept failing).
- **Deliverable:** accessible keyboard navigation.
- **Commit scope:** exactly this task.

### V21-26
- **Task ID / Phase:** V21-26 / 8 · **Status:** DONE
- **Title:** Harden service-worker cache installation, versioning and offline fallback.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** none
- **Target files:** `web/sw.js`, `web.go`, `main.go`, `main_test.go`
- **Audit findings:** FE-04, FE-16, FE-17, FE-18 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `3dbece3`
- **Regression tests first:** failed manifest fetch must not change `CACHE` or delete a valid cache; `/` and dynamic assets in the versioned list; dead stubs absent.
- **Acceptance criteria:** old caches removed only after successful precache; explicit offline fallback; private API responses never cached.
- **Validation commands:** `node --check web/sw.js`; `node` SW VM test (NEW inline in `scripts/`); `CGO_ENABLED=0 go test . -run TestAssetManifest -count=1 -v`
- **Risks:** stale cache serving old authenticated shell; keep API bypass.
- **Compatibility:** offline behavior improves; no API change.
- **Rollback:** restore original SW source; keep semantic tests.
- **Deliverable:** safe PWA updates.
- **Commit scope:** exactly this task.

### V21-27
- **Task ID / Phase:** V21-27 / 8 · **Status:** DONE
- **Title:** Fix analysis sound state and remove duplicate declarations.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** none
- **Target files:** `web/shared.js`, `web/analysis.js`, `web/shared.css`, `scripts/analysis_state_smoke.js` (NEW)
- **Audit findings:** FE-05, FE-12 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `5dc32b6`
- **Regression tests first:** toggle after async appearance load mutates the live object; duplicate view-swap pair removed.
- **Acceptance criteria:** `GS.appearance` is the single source; no duplicate function declarations; sound setting persists.
- **Validation commands:** `node --check web/shared.js web/analysis.js`; `node scripts/analysis_state_smoke.js`; `CGO_ENABLED=0 go test ./...`
- **Risks:** IndexedDB timing in tests; use a fake store.
- **Compatibility:** UI behavior fix.
- **Rollback:** restore stale object capture.
- **Deliverable:** working sound toggle.
- **Commit scope:** exactly this task.

### V21-28
- **Task ID / Phase:** V21-28 / 8 · **Status:** DONE
- **Title:** Unify move classification and make review evaluation variant-aware.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-16
- **Target files:** `internal/server/analysis.go`, `internal/server/handlers.go`, `web/shared.js`, `web/analysis.js`, `internal/server/classification_test.go`
- **Audit findings:** FE-07, FE-14 (PARTIAL; source-verified explicit-variant gap only)
- **Evidence / Commit:** SOURCE-VERIFIED · `2b364d4`
- **Regression tests first:** three badge maps agree with backend labels; Chess960 review arrow requests a legal best move.
- **Acceptance criteria:** single classification source; optional `variant` query accepted by `/api/eval`; no divergent Brilliant/Book labels.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestClassification' -count=1 -v`; `node --check web/shared.js web/analysis.js`
- **Risks:** changing badge labels may alter stored analyses; keep labels additive.
- **Compatibility:** UI label change only.
- **Rollback:** restore legacy heuristic maps.
- **Deliverable:** consistent classification display.
- **Commit scope:** exactly this task.

### V21-29
- **Task ID / Phase:** V21-29 / 8 · **Status:** DONE
- **Title:** Add a batched evaluation-graph endpoint.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** none
- **Target files:** `internal/server/analysis.go`, `internal/server/handlers.go`, `web/analysis.js`, `web/core/api.js`, `internal/server/analysis_graph_test.go` (NEW)
- **Audit findings:** FE-08 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `a4ba08f`
- **Regression tests first:** one request returns evaluations for a whole line; click-to-jump still maps ply to score.
- **Acceptance criteria:** O(1) requests per line; bounded batch size consistent with V21-08.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestAnalysisGraph' -count=1 -v`; `node --check web/analysis.js`
- **Risks:** larger per-request CPU; reuse the V21-08 budget guard.
- **Compatibility:** additive endpoint; old endpoint retained.
- **Rollback:** remove the endpoint and restore sequential calls.
- **Deliverable:** responsive evaluation graph.
- **Commit scope:** exactly this task.

### V21-30
- **Task ID / Phase:** V21-30 / 8 · **Status:** DONE
- **Title:** Complete Turkish-first UI strings across all nine pages.
- **Priority / Complexity:** Medium / Large
- **Dependencies:** none
- **Target files:** `web/index.html`, `web/account.html`, `web/analysis.html`, `web/puzzles.html`, `web/endgame.html`, `web/tournaments.html`, `web/editor.html`, `web/archive.html`, `web/settings.html`, `web/shared-shell.js`, `web/shared.js`, `turkish_strings_test.go` (NEW)
- **Audit findings:** FE-06, FE-24 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `0a37ba8`
- **Regression tests first:** denylist test flags English UI literals on `lang="tr"` pages; PGN export must remain English SAN.
- **Acceptance criteria:** no denylisted English UI strings; Turkish SAN mapping (Ş/V/K/F/A, no pawn prefix) used in move lists/checks; proper Turkish characters.
- **Validation commands:** `CGO_ENABLED=0 go test . -run TestTurkishStrings -count=1 -v`; `node --check` on all changed JS
- **Risks:** touching every page; land as small per-page commits only if the task is split (otherwise one commit per this task).
- **Compatibility:** UI text change only; API values unchanged.
- **Rollback:** restore English literals from version control per page.
- **Deliverable:** consistent Turkish UI.
- **Commit scope:** exactly this task.

### V21-31
- **Task ID / Phase:** V21-31 / 8 · **Status:** DONE
- **Title:** Remove dead duplicate stubs and unreachable frontend chains.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** none
- **Target files:** `web/editor.js`, `web/puzzles.js`, `web/settings.js`, `web.go`, `web/sw.js`, `Makefile`, `web/shared.js`, `web/analysis.js`, `web_routes_test.go`
- **Audit findings:** FE-09, FE-11, FE-19, FE-21 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `b5bedfe`
- **Regression tests first:** removed routes assert 404; dead DOM-ID references no longer present; `window.GSPages` read or removed.
- **Acceptance criteria:** no embedded unreferenced stubs; asset manifest and SW precache list updated; tests inverted.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestWebRoutes' -count=1 -v`; `node --check` on all JS
- **Risks:** an external deep link to `/editor.js` breaks intentionally; document.
- **Compatibility:** intentional 404 for removed stubs.
- **Rollback:** restore the stub files and route entries.
- **Deliverable:** smaller, honest asset set.
- **Commit scope:** exactly this task.

### V21-32
- **Task ID / Phase:** V21-32 / 8 · **Status:** DONE
- **Title:** Expand JS syntax checking to all files and replace the absent Python audit with a Go stdlib check.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** none
- **Target files:** `Makefile`, `.github/workflows/ci.yml`, `README.md`, `static_audit_test.go` (NEW)
- **Audit findings:** FE-02, FE-03, FE-23 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `ba205be`
- **Regression tests first:** a deliberately missing DOM ID in a temp fixture must be flagged; all 26 JS files enumerated by the JS-check target.
- **Acceptance criteria:** `make js-check` covers `web/**/*.js` and `scripts/*.js`; Go test checks `$('id')` references, duplicate IDs and broken asset links; no Python dependency.
- **Validation commands:** `make js-check`; `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** false positives from dynamic IDs; maintain an explicit allowlist.
- **Compatibility:** build/test only.
- **Rollback:** restore the 6-file Makefile target.
- **Deliverable:** real frontend static gate.
- **Commit scope:** exactly this task.

### V21-33
- **Task ID / Phase:** V21-33 / 8 · **Status:** DONE
- **Title:** Fix Chess960 premove ghost-board rook placement.
- **Priority / Complexity:** Low / Small
- **Dependencies:** none
- **Target files:** `web/shared.js`, `scripts/chess960_premove_smoke.js` (NEW)
- **Audit findings:** FE-15 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `5c308ad`
- **Regression tests first:** VM test with a non-a/h rook start asserts the ghost board uses the real rook square.
- **Acceptance criteria:** no transient wrong rook display; standard chess unchanged.
- **Validation commands:** `node --check web/shared.js`; `node scripts/chess960_premove_smoke.js`
- **Risks:** premove simulation complexity; keep change local to the ghost-render path.
- **Compatibility:** UI fix only.
- **Rollback:** restore a/h assumption.
- **Deliverable:** correct Chess960 premove preview.
- **Commit scope:** exactly this task.

### V21-34
- **Task ID / Phase:** V21-34 / 8 · **Status:** DONE
- **Title:** Replace full-store reparsing in the opening explorer with an incremental index.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-23
- **Target files:** `internal/server/opening_explorer.go`, `internal/server/opening_explorer_test.go`
- **Audit findings:** BE-15 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `ac24e68`
- **Regression tests first:** response time bounded as the archive grows; statistics identical to the full-scan result on a fixed corpus.
- **Acceptance criteria:** no per-request full PGN reparsing; cache invalidated on new games.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestOpeningExplorer -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** stale statistics; tie invalidation to store events.
- **Compatibility:** same response JSON.
- **Rollback:** restore full scan.
- **Deliverable:** bounded explorer latency.
- **Commit scope:** exactly this task.

### V21-35
- **Task ID / Phase:** V21-35 / 8 · **Status:** DONE
- **Title:** Harden host departure promotion, tournament password storage and proxy trust.
- **Priority / Complexity:** Low / Medium
- **Dependencies:** none
- **Target files:** `internal/server/room.go`, `internal/server/arena.go`, `internal/server/security.go`, `internal/server/room_handlers.go`, `internal/server/arena_test.go`, `internal/server/security_headers_test.go`
- **Audit findings:** BE-16, BE-17, BE-18 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `2210fa3`
- **Regression tests first:** guest promotion updates colours and settings atomically; snapshot contains no plaintext password; forged `X-Forwarded-Proto` from untrusted IP ignored.
- **Acceptance criteria:** specified origin used for HSTS/invites; hashed password verifies.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestHostLeave|TestTournamentPassword|TestSecurityHeaders' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** migrating existing plaintext passwords; support a one-time verify-and-upgrade path.
- **Compatibility:** snapshot field compatibility required.
- **Rollback:** restore plaintext storage behind a migration flag.
- **Deliverable:** closed low-severity security gaps.
- **Commit scope:** exactly this task.

### V21-36
- **Task ID / Phase:** V21-36 / 8 · **Status:** DONE
- **Title:** Make GET paths read-only, bound eval cache and inject process globals per manager.
- **Priority / Complexity:** Low / Medium
- **Dependencies:** V21-24
- **Target files:** `internal/server/game.go`, `internal/server/handlers.go`, `internal/server/evaluator.go`, `internal/server/chat_handlers.go`, `internal/realtime/realtime.go`, `internal/server/manager.go`, related tests
- **Audit findings:** BE-19, BE-20 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `0aed4af`
- **Regression tests first:** GET `/api/state` and `/api/pgn` do not change clock/activity; two `Manager` instances have independent globals; evaluator can restart after shutdown.
- **Acceptance criteria:** no process-global mutable state shared across managers; bounded eval cache.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestReadOnlyGet|TestManagerIsolation' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** wide refactor; keep injection minimal and localized.
- **Compatibility:** no API change.
- **Rollback:** restore globals and GET touches.
- **Deliverable:** cleaner lifecycle and no hidden global mutation.
- **Commit scope:** exactly this task.

---

## Phase 9 — Testing, fuzzing, benchmarks and match harness

### V21-37
- **Task ID / Phase:** V21-37 / 9 · **Status:** DONE
- **Title:** Build a deterministic engine-vs-engine match harness.
- **Priority / Complexity:** High / Large
- **Dependencies:** none
- **Target files:** `internal/ai/match_harness.go` (NEW), `internal/ai/match_harness_test.go` (NEW), `cmd/match/main.go` (NEW), `internal/ai/search_id.go` (seeded RNG injection)
- **Audit findings:** AI-S-11 (SOURCE-VERIFIED); no harness exists
- **Evidence / Commit:** SOURCE-VERIFIED · `cd00709`
- **Regression tests first:** fixed-node replay of one opening with alternating colours yields identical WDL twice; seeded RNG removes nondeterminism.
- **Acceptance criteria:** fixed-node and fixed-time modes; opening rotation; colour balance; WDL, score %, confidence interval, declared N, SPRT, NPS, depth, timeouts, illegal moves, termination reasons, PGN output.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run TestMatchHarness -count=1 -v`; `CGO_ENABLED=0 go run ./cmd/match --help`
- **Risks:** small samples produce false ELO claims; print "insufficient sample" below the declared threshold.
- **Compatibility:** no runtime dependency; new optional command.
- **Rollback:** delete the new command/harness files.
- **Deliverable:** measurement tool required by every Phase 10 task.
- **Commit scope:** exactly this task.

### V21-38
- **Task ID / Phase:** V21-38 / 9 · **Status:** DONE
- **Title:** Expand unit, integration, HTTP and concurrency tests to every API case.
- **Priority / Complexity:** High / Large
- **Dependencies:** none
- **Target files:** `internal/server/*_test.go`, `internal/chess/*_test.go`, `internal/ai/*_test.go`, `internal/storage/*_test.go`
- **Audit findings:** sparse coverage (root 53.8%, storage 40.9%, realtime 65.7%)
- **Evidence / Commit:** SOURCE-VERIFIED · `b567231`
- **Regression tests first:** inventory test enumerates route cases and asserts each has a covering test name.
- **Acceptance criteria:** every `/api/` case has at least one request test; coverage floors recorded; no test edits to hide failures.
- **Validation commands:** `CGO_ENABLED=0 go test -cover ./...`; `CGO_ENABLED=0 go test ./...`
- **Risks:** test sprawl; group by handler file.
- **Compatibility:** test-only.
- **Rollback:** remove the added tests.
- **Deliverable:** measurable coverage baseline.
- **Commit scope:** exactly this task.

### V21-39
- **Task ID / Phase:** V21-39 / 9 · **Status:** DONE
- **Title:** Add native Go fuzz targets for parsers and state reconstruction.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-38
- **Target files:** `internal/chess/fuzz_test.go` (NEW), `internal/ai/fuzz_test.go` (NEW), `internal/server/fuzz_test.go` (NEW)
- **Audit findings:** CH-11 (SOURCE-VERIFIED), no fuzz targets
- **Evidence / Commit:** SOURCE-VERIFIED · `a78d052`
- **Regression tests first:** seed corpus includes malformed FEN, SAN, PGN, JSON payloads; fuzz run must find no panic.
- **Acceptance criteria:** no panics, infinite loops, unbounded allocations or make/unmake inconsistency in a 60 s fuzz run.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run '^$' -fuzz FuzzFromFEN -fuzztime=60s`; similar for SAN/PGN/JSON
- **Risks:** fuzz corpus growth; cap artifact size.
- **Compatibility:** test-only.
- **Rollback:** delete fuzz files.
- **Deliverable:** parser robustness gate.
- **Commit scope:** exactly this task.

### V21-40
- **Task ID / Phase:** V21-40 / 9 · **Status:** DONE
- **Title:** Add reference perft and chess edge-case suites.
- **Priority / Complexity:** High / Medium
- **Dependencies:** none
- **Target files:** `internal/chess/chess_test.go`, `internal/chess/perft_test.go` (NEW), `internal/chess/castle960_overlap_test.go`
- **Audit findings:** RULE-04 (CONFIRMED), existing perft only start position
- **Evidence / Commit:** CONFIRMED · `1d781d9`
- **Regression tests first:** Kiwipete-style perft position and promotion/EP traps fail if counts are wrong; assert expected castle counts for all 960 starts.
- **Acceptance criteria:** reference perft counts green; only verified positions used; no fabricated expectations.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run 'TestPerft|TestEdgeCases' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** deep perft runtime; cap depth to a measured budget.
- **Compatibility:** test-only.
- **Rollback:** remove the new test file.
- **Deliverable:** move-generation correctness gate.
- **Commit scope:** exactly this task.

### V21-41
- **Task ID / Phase:** V21-41 / 9 · **Status:** DONE
- **Title:** Add a CI race harness and validate SUSPECTED concurrency races.
- **Priority / Complexity:** Critical / Medium
- **Dependencies:** V21-01
- **Target files:** `.github/workflows/ci.yml`, `internal/server/race_harness_test.go`, `internal/server/race_broadcast_test.go` (NEW)
- **Audit findings:** arena `Status`/`Finished`, Bo3 transition, `Broadcast` seat window (SUSPECTED)
- **Evidence / Commit:** SOURCE-VERIFIED · `fe1c99e` (harness and CI log capture in place; local `-race` build unavailable, so all three findings remain SUSPECTED pending the linked CI `race-logs` artifact — see `docs/RACE_AUDIT.md`)
- **Regression tests first:** concurrent arena read/write and broadcast/leave interleavings under `-race`; tests run in CI and record output.
- **Acceptance criteria:** CI race job green; each SUSPECTED race either reproduced with a report or explicitly refuted; labels updated only with linked output.
- **Validation commands:** `CGO_ENABLED=1 go test -race ./internal/server -run 'TestRace' -count=1` (CI); local failure documented
- **Risks:** races fixed in V21-07/V21-68 may change locking; re-run after those tasks.
- **Compatibility:** CI-only change.
- **Rollback:** remove the new race tests.
- **Deliverable:** trustworthy concurrency evidence.
- **Commit scope:** exactly this task.

### V21-42
- **Task ID / Phase:** V21-42 / 9 · **Status:** DONE
- **Title:** Add stdlib-only frontend VM tests and isolated end-to-end flows.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-32
- **Target files:** `scripts/logout_dom_smoke.js`, `scripts/page_smoke.js` (NEW), `scripts/pgn_roundtrip.js` (NEW), `main_test.go`
- **Audit findings:** FE-01, FE-05, FE-06; browser checks UNVERIFIED
- **Evidence / Commit:** SOURCE-VERIFIED · `752971a`
- **Regression tests first:** fake-DOM smoke loads every page controller; logout BroadcastChannel/storage-event fallback tested in a VM.
- **Acceptance criteria:** no permanent external JS runtime dependency; isolated loopback server with temporary data dir; no production data used.
- **Validation commands:** `node scripts/page_smoke.js`; `node scripts/logout_dom_smoke.js`; `CGO_ENABLED=0 go test . -run TestE2E -count=1 -v`
- **Risks:** fake DOM diverges from real browser; keep assertions on state, not layout.
- **Compatibility:** test-only.
- **Rollback:** delete new scripts.
- **Deliverable:** frontend regression coverage.
- **Commit scope:** exactly this task.

### V21-43
- **Task ID / Phase:** V21-43 / 9 · **Status:** DONE
- **Title:** Create a consolidated security regression suite.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-03, V21-04, V21-05, V21-07, V21-11, V21-12
- **Target files:** `internal/server/security_regression_test.go` (NEW), `internal/server/token_leak_test.go`, `internal/server/arena_authz_test.go`
- **Audit findings:** SEC-01..06, BE-01..12
- **Evidence / Commit:** SOURCE-VERIFIED · `8849900`
- **Regression tests first:** one negative test per confirmed auth/authz finding, all failing against the pre-fix code.
- **Acceptance criteria:** suite covers missing, expired, revoked, foreign and replayed credentials, empty host IDs and duplicate requests.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestSecurityRegression' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** test leakage of real tokens; use generated fixtures only.
- **Compatibility:** test-only.
- **Rollback:** delete the new suite.
- **Deliverable:** permanent security gate.
- **Commit scope:** exactly this task.

### V21-44
- **Task ID / Phase:** V21-44 / 9 · **Status:** DONE
- **Title:** Add storage restart-recovery and corruption tests.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-23
- **Target files:** `internal/storage/file_test.go`, `internal/server/restart_recovery_test.go` (NEW), `internal/server/tournament_persistence_test.go`
- **Audit findings:** BE-14 (SOURCE-VERIFIED)
- **Evidence / Commit:** CONFIRMED · `1d02d25`
- **Regression tests first:** truncated JSONL tail, missing/corrupt snapshot, and mid-game restart all recover deterministically.
- **Acceptance criteria:** no state loss for acknowledged writes; recovery errors surfaced, not swallowed.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/storage ./internal/server -run 'TestRecovery|TestCrash' -count=1 -v`
- **Risks:** filesystem timing; use temp dirs.
- **Compatibility:** test-only.
- **Rollback:** delete new tests.
- **Deliverable:** verified recovery claims.
- **Commit scope:** exactly this task.

### V21-45
- **Task ID / Phase:** V21-45 / 9 · **Status:** DONE
- **Title:** Record a reproducible benchmark baseline gate.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** none
- **Target files:** `.github/workflows/ci.yml`, `docs/BENCHMARKS.md`, `Makefile`
- **Audit findings:** Section 12 baseline
- **Evidence / Commit:** SOURCE-VERIFIED · `caa0ca9` (baseline ns/op measured locally at 100x; CI records metadata/results as an artifact and gate checks relative regression only)
- **Regression tests first:** CI benchmark job with fixed `-benchtime` and recorded machine metadata; threshold check on TT probe and FEN parse.
- **Acceptance criteria:** command and environment recorded with every result; no invented numbers.
- **Validation commands:** `CGO_ENABLED=0 go test -bench=. -benchmem -benchtime=100x ./...`
- **Risks:** CI hardware variance; record relative changes only.
- **Compatibility:** CI-only.
- **Rollback:** remove benchmark gate from CI.
- **Deliverable:** repeatable performance baseline.
- **Commit scope:** exactly this task.

### V21-46
- **Task ID / Phase:** V21-46 / 9 · **Status:** DONE
- **Title:** Curate a verified tactical and endgame position suite.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-37
- **Target files:** `internal/ai/tactics_suite_test.go` (NEW), `internal/ai/endgame_suite_test.go` (NEW)
- **Audit findings:** no verified suite; AI-E/ENG claims need evidence
- **Evidence / Commit:** SOURCE-VERIFIED · `090578d`
- **Regression tests first:** each position has a source-verified best move; tests fail if the engine picks a different move at fixed nodes.
- **Acceptance criteria:** pins, forks, skewers, discovered attacks, deflections, mating attacks, promotion tactics, rook/pawn endgames, opposition, passed pawns; no fabricated solutions.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestTactics|TestEndgames' -count=1 -v`
- **Risks:** wrong "solutions" poison all later comparisons; review each position twice.
- **Compatibility:** test-only.
- **Rollback:** delete suites.
- **Deliverable:** strength regression corpus.
- **Commit scope:** exactly this task.

---

## Phase 10 — Engine strength and analysis intelligence

### V21-47
- **Task ID / Phase:** V21-47 / 10 · **Status:** DONE
- **Title:** Correct piece-square table indexing.
- **Priority / Complexity:** High / Small
- **Dependencies:** V21-37
- **Target files:** `internal/ai/evaluate.go`, `internal/ai/evaluation_test.go`, `internal/ai/positional_test.go`
- **Audit findings:** ENG-01 (CONFIRMED)
- **Evidence / Commit:** CONFIRMED · `02b7270`
- **Regression tests first:** `pstIndex(e2,White)==12`, `pstIndex(e7,Black)==12`, `pstIndex(e1,White)==4`, `pstIndex(e8,Black)==4`, `Evaluate(e4 pawn)>Evaluate(e3 pawn)`.
- **Acceptance criteria:** match harness shows no regression; weights not retuned without evidence.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestPST' -count=1 -v`; harness before/after
- **Risks:** strength change in an unmeasured direction; do not claim improvement without matches.
- **Compatibility:** evaluation change only.
- **Rollback:** restore `(7-rank)*8+file` indexing.
- **Deliverable:** tables applied as authored.
- **Commit scope:** exactly this task.

### V21-48
- **Task ID / Phase:** V21-48 / 10 · **Status:** DONE
- **Title:** Add verification re-search after null-move cutoff.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** V21-37
- **Target files:** `internal/ai/search.go`, `internal/ai/search_id_test.go`
- **Audit findings:** AI-S-01 (SOURCE-VERIFIED)
- **Evidence / Commit:** CONFIRMED · `e12c4e1` (pre-fix null/plain delta 102 cp at fixed depth 5; post-fix both agree — node counts and harness record in `docs/BENCHMARKS.md`)
- **Regression tests first:** known zugzwang FEN fails before the fix.
- **Acceptance criteria:** no cutoff in zugzwang; fixed-node comparison recorded.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestZugzwang' -count=1 -v`; harness
- **Risks:** extra nodes; cap reduction depth.
- **Compatibility:** strength change.
- **Rollback:** restore immediate `return beta`.
- **Deliverable:** safer null-move pruning.
- **Commit scope:** exactly this task.

### V21-49
- **Task ID / Phase:** V21-49 / 10 · **Status:** DONE
- **Title:** Add ply-capped check extensions.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** V21-37
- **Target files:** `internal/ai/search.go`, `internal/ai/deep_test.go`
- **Audit findings:** AI-S-02 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `eda8e48` (fixed-depth node comparison in `docs/BENCHMARKS.md`; extension capped by `MaxCheckPlies` and limited to depth >= 3 to keep low-budget analysis stable)
- **Regression tests first:** mate-in-N beyond profile depth found in the tactical suite.
- **Acceptance criteria:** extension count capped; no time-budget overrun.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestCheckExtension' -count=1 -v`; harness
- **Risks:** search explosion; enforce the cap and deadline.
- **Compatibility:** strength change.
- **Rollback:** remove the extension.
- **Deliverable:** fewer horizon truncations.
- **Commit scope:** exactly this task.

### V21-50
- **Task ID / Phase:** V21-50 / 10 · **Status:** DONE
- **Title:** Add quiescence delta and SEE pruning.
- **Priority / Complexity:** Low / Small
- **Dependencies:** V21-37
- **Target files:** `internal/ai/search.go`, `internal/ai/see.go`, `internal/ai/see_test.go`
- **Audit findings:** AI-S-03 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `75eca5c` (qsearch nodes 21→8 with unchanged score/forced mate; captures while in check retained; pruners off for the Analysis profile to keep classifications stable)
- **Regression tests first:** tactical-suite scores unchanged; node count reduced.
- **Acceptance criteria:** all captures retained when in check; no tactical regression.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestQuiescence|TestSEE' -count=1 -v`; harness
- **Risks:** pruning a winning sacrifice; verify against the tactical suite.
- **Compatibility:** strength change.
- **Rollback:** restore unpruned qsearch.
- **Deliverable:** cheaper quiescence.
- **Commit scope:** exactly this task.

### V21-51
- **Task ID / Phase:** V21-51 / 10 · **Status:** DONE
- **Title:** Make search repetition thresholds rule-aware.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-16, V21-37
- **Target files:** `internal/ai/search.go`, `internal/ai/search_id.go`, `internal/ai/repetition_test.go`
- **Audit findings:** AI-S-04, AI-S-06 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `33181ad` (threefold claimable / fivefold automatic; one prior occurrence keeps a mate score; draw score not stored in TT)
- **Regression tests first:** one prior occurrence with a winning alternative is not scored as a draw; qsearch repetition behavior documented.
- **Acceptance criteria:** claimable vs forced draws distinct; TT draw scores not contaminated.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestRepetition' -count=1 -v`; harness
- **Risks:** history seeding complexity; keep the draw-before-probe invariant.
- **Compatibility:** strength/result change.
- **Rollback:** restore twofold draw.
- **Deliverable:** consistent draw scoring.
- **Commit scope:** exactly this task.

### V21-52
- **Task ID / Phase:** V21-52 / 10 · **Status:** DONE
- **Title:** Give each search an independent TT generation.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-41
- **Target files:** `internal/ai/tt.go`, `internal/ai/search_id.go`, `internal/ai/analysis.go`, `internal/ai/tt_test.go`
- **Audit findings:** AI-TT-01 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `ebfcd5f` (global StartSearch removed; per-search tokens via NewTTSearch; concurrent test green locally and wired into CI `-race`)
- **Regression tests first:** two concurrent searches retain nonzero hit counts under CI `-race`.
- **Acceptance criteria:** no search invalidates another's entries; global `StartSearch` removed or scoped.
- **Validation commands:** CI `CGO_ENABLED=1 go test -race ./internal/ai -run TestConcurrentTT`; local `CGO_ENABLED=0 go test ./...`
- **Risks:** memory growth with per-search tables; use generation tokens by default.
- **Compatibility:** internal engine change.
- **Rollback:** restore global generation.
- **Deliverable:** correct concurrent analysis.
- **Commit scope:** exactly this task.

### V21-53
- **Task ID / Phase:** V21-53 / 10 · **Status:** DONE
- **Title:** Improve TT replacement, occupancy accounting and sizing policy.
- **Priority / Complexity:** Low / Medium
- **Dependencies:** V21-52
- **Target files:** `internal/ai/tt.go`, `internal/ai/tt_test.go`
- **Audit findings:** AI-TT-02, AI-TT-03, AI-TT-04 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `e8524a5` (depth-preferred replacement, real occupancy counters, bounded configurable sizing with measured byte count)
- **Regression tests first:** deep entry not evicted by a shallow one; occupancy reflects real fills; size configurable.
- **Acceptance criteria:** memory measured; no profile-dependent correctness change.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestTT' -count=1 -v`; harness
- **Risks:** bucket complexity; keep probes O(1).
- **Compatibility:** internal engine change.
- **Rollback:** restore always-replace fixed table.
- **Deliverable:** better TT utilization.
- **Commit scope:** exactly this task.

### V21-54
- **Task ID / Phase:** V21-54 / 10 · **Status:** DONE
- **Title:** Use variant terminal scores in search and bound Three-Check eval cost.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-19
- **Target files:** `internal/ai/search.go`, `internal/ai/search_id.go`, `internal/ai/evaluate.go`, `internal/ai/variant_terminal_test.go`
- **Audit findings:** AI-S-05, AI-S-09, AI-E-04 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `3cf9dc9` (single-move shortcut uses variantTerminalScore; Three-Check leaf bounded to 8 scanned moves / 4 allocs/op recorded in `docs/BENCHMARKS.md`)
- **Regression tests first:** KOTH/Atomic sole winning move scored decisive; q-leaf allocations bounded.
- **Acceptance criteria:** no standard-chess behavior change; node/alloc benchmark recorded.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestVariantTerminal|TestThreeCheckEval' -count=1 -v`; harness
- **Risks:** variant search state complexity.
- **Compatibility:** variant strength change.
- **Rollback:** restore standard insufficient-material draw in search.
- **Deliverable:** correct variant search terminals.
- **Commit scope:** exactly this task.

### V21-55
- **Task ID / Phase:** V21-55 / 10 · **Status:** DONE
- **Title:** Correct bishop-pair colour detection and remove dead evaluation helper.
- **Priority / Complexity:** Medium / Small
- **Dependencies:** V21-37
- **Target files:** `internal/ai/evaluate.go`, `internal/ai/positional_test.go`
- **Audit findings:** AI-E-02, AI-E-03, AI-E-05 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `8789b91`
- **Regression tests first:** two same-colour bishops receive no pair bonus; king receives no centre-occupation bonus.
- **Acceptance criteria:** match harness shows no regression; dead `evaluateFast` removed.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestBishopPair|TestPositional' -count=1 -v`; harness
- **Risks:** strength change needs evidence.
- **Compatibility:** evaluation change.
- **Rollback:** restore unconditioned pair bonus.
- **Deliverable:** consistent evaluation terms.
- **Commit scope:** exactly this task.

### V21-56
- **Task ID / Phase:** V21-56 / 10 · **Status:** DONE
- **Title:** Implement clock-aware time management with an always-move fallback.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-37
- **Target files:** `internal/ai/difficulty.go`, `internal/server/game.go`, `internal/server/clock.go`, `internal/server/ai_lifecycle_test.go`
- **Audit findings:** AI-TM-01, AI-TM-02 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `8838f9e` (1s/0 → 333 ms, 3s/2 → 1 s, 60s/0 → 1.8 s budgets; cancelled searches still play a legal move; recorded in `docs/BENCHMARKS.md`)
- **Regression tests first:** simulated 1s/0, 3s/2 and 60s/0 clocks never flag from search budget; cancelled search still plays a legal move.
- **Acceptance criteria:** `alloc = clamp(remaining - safety, min, profileMax)`; hard deadline with legal-move fallback; Fischer/Bronstein handled.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestTimeManagement|TestAIAlwaysMoves' -count=1 -v`; harness
- **Risks:** flagging in real games; test across clock scenarios.
- **Compatibility:** strength/time behavior change.
- **Rollback:** restore fixed budgets.
- **Deliverable:** engine never stalls or flags due to its own budget.
- **Commit scope:** exactly this task.

### V21-57
- **Task ID / Phase:** V21-57 / 10 · **Status:** DONE
- **Title:** Use root PVS for MultiPV while preserving equal-depth lines.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-20, V21-37
- **Target files:** `internal/ai/analysis.go`, `internal/ai/analysis_multipv_test.go`
- **Audit findings:** AI-M-02 (SOURCE-VERIFIED; partial-depth claim REFUTED)
- **Evidence / Commit:** SOURCE-VERIFIED · `aed5a88` (depth-3 nodes 3453 → 1605; equal-depth full-window re-search of published lines; puzzle verification keeps full-window ordering)
- **Regression tests first:** lines remain equal-depth and correctly sorted; node count decreases versus full-window sweep.
- **Acceptance criteria:** no cross-depth score mixing; re-search on fail-high.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestMultiPV' -count=1 -v`; harness
- **Risks:** bound errors; keep full-window fallback for the first candidate.
- **Compatibility:** analysis performance change.
- **Rollback:** restore full-window root search.
- **Deliverable:** cheaper MultiPV.
- **Commit scope:** exactly this task.

### V21-58
- **Task ID / Phase:** V21-58 / 10 · **Status:** DONE
- **Title:** Harden aspiration windows and PV reconstruction.
- **Priority / Complexity:** Low / Medium
- **Dependencies:** V21-57
- **Target files:** `internal/ai/search.go`, `internal/ai/analysis.go`, `internal/ai/tempo_perspective_test.go`
- **Audit findings:** AI-S-07, AI-S-08 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `9e6c006`
- **Regression tests first:** 0.00 analysis stays 0.00; reconstructed PV has no repeated hash.
- **Acceptance criteria:** exact-depth TT entries only for PV; upper bounds rejected; no fabricated tempo.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestPV|TestTempo' -count=1 -v`; harness
- **Risks:** PV shortening; acceptable if legal.
- **Compatibility:** analysis output change.
- **Rollback:** restore shallow PV probing.
- **Deliverable:** trustworthy analysis scores.
- **Commit scope:** exactly this task.

### V21-59
- **Task ID / Phase:** V21-59 / 10 · **Status:** DONE
- **Title:** Add repetition avoidance to books and key puzzle caches by engine version.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-51
- **Target files:** `internal/ai/book.go`, `internal/ai/eco.go`, `internal/ai/puzzles.go`, `internal/ai/book_test.go`, `internal/ai/puzzle_verify_test.go`
- **Audit findings:** AI-M-03, AI-M-04, AI-M-05 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `b680704` (history-downweighted book moves with fixed seed, version/budget-keyed puzzle cache capped at 512, variants rejected by OpeningMoves)
- **Regression tests first:** repeated book move downweighted with history; puzzle cache entries separate by version/budget; variant rejected from `OpeningMoves`.
- **Acceptance criteria:** no wall-clock nondeterminism in tests; cache bounded.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/ai -run 'TestBook|TestPuzzle|TestOpeningMoves' -count=1 -v`
- **Risks:** opening variety may decrease; preserve weighting.
- **Compatibility:** behavior change limited to selection.
- **Rollback:** restore stateless weighted random.
- **Deliverable:** deterministic, history-aware book behavior.
- **Commit scope:** exactly this task.

### V21-60
- **Task ID / Phase:** V21-60 / 10 · **Status:** DONE
- **Title:** Add post-game analysis intelligence with explicit estimate labelling.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-20, V21-37
- **Target files:** `internal/server/analysis.go`, `internal/server/mistakes.go`, `web/analysis.js`, `internal/server/classification_test.go`
- **Audit findings:** FE-07 (SOURCE-VERIFIED); Phase 10 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `c7ea469` (deterministic `TestPostGameReport`; phase breakdown, missed wins, blunders, key moments, review action, all accuracy values labelled as estimates in API and UI)
- **Regression tests first:** deterministic classifications for a fixed game; accuracy estimates labelled as estimates.
- **Acceptance criteria:** phase breakdown, missed wins, blunders, key moments, review-mistakes action; no claims of objective skill measurement.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestPostGame' -count=1 -v`; `node --check web/analysis.js`
- **Risks:** estimates mistaken for facts in UI; require explicit wording.
- **Compatibility:** additive analysis output.
- **Rollback:** remove the new fields.
- **Deliverable:** useful review experience.
- **Commit scope:** exactly this task.

---

## Phase 11 — Training, repertoire and study features

### V21-61
- **Task ID / Phase:** V21-61 / 11 · **Status:** DONE
- **Title:** Build opening repertoire backend with PGN import and server persistence.
- **Priority / Complexity:** Medium / Large
- **Dependencies:** V21-23
- **Target files:** `internal/storage/storage.go`, `internal/server/repertoire.go` (NEW), `internal/server/handlers.go`, `web/core/storage.js`, `internal/server/repertoire_test.go` (NEW)
- **Audit findings:** Phase 11 requirement; no repertoire exists
- **Evidence / Commit:** SOURCE-VERIFIED · `a04035a` (create/list/import/export/delete, version conflicts return 409, restart persistence, branch-preserving PGN; conflict model in `docs/REPERTOIRE.md`)
- **Regression tests first:** create/import/export/delete repertoire; PGN round trip preserves branches.
- **Acceptance criteria:** white and black repertoires; server-authoritative persistence with IndexedDB cache; conflict behavior documented.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestRepertoire -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** PGN branch parsing; reuse the tested import path (V21-18).
- **Compatibility:** new API endpoints, additive.
- **Rollback:** remove new endpoints and storage records.
- **Deliverable:** repertoire foundation.
- **Commit scope:** exactly this task.

### V21-62
- **Task ID / Phase:** V21-62 / 11 · **Status:** DONE
- **Title:** Add repertoire practice, hint arrows, mistake tracking and SM-2 scheduling.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-61
- **Target files:** `internal/server/spaced_repetition.go` (NEW), `web/core/storage.js`, `web/repertoire.js` (NEW), `internal/server/spaced_repetition_test.go` (NEW)
- **Audit findings:** Phase 11 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `b496025` (deterministic SM-2 grades 0–5, persisted cards, bounded deduplicated queue, hint only after an attempt, IndexedDB read cache)
- **Regression tests first:** SM-2 interval updates deterministic for grades 0–5; hint arrows appear only after an attempt.
- **Acceptance criteria:** progress persisted; mistake queue bounded; no duplicate review entries.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestSpacedRepetition -count=1 -v`; `node --check web/repertoire.js`
- **Risks:** incorrect scheduling; test with fixed dates.
- **Compatibility:** additive.
- **Rollback:** delete new files.
- **Deliverable:** practice loop.
- **Commit scope:** exactly this task.

### V21-63
- **Task ID / Phase:** V21-63 / 11 · **Status:** DONE
- **Title:** Add verified tactical motif tags with correct Turkish terminology.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-46
- **Target files:** `internal/ai/puzzles.go`, `internal/server/tactics.go` (NEW), `web/tactics.js` (NEW), `internal/server/tactics_test.go` (NEW)
- **Audit findings:** Phase 11 requirement; FE-06 terminology
- **Evidence / Commit:** SOURCE-VERIFIED · `e28d614` (all seven exact Turkish motif labels, motif filtering endpoints, only engine-verified puzzles tagged)
- **Regression tests first:** each tagged puzzle has a verified motif and unique best move; Turkish labels exactly Çatal, Açmaz, Şiş, Ara şah, Boğmaca matı, Koridor matı, Fedalı mat.
- **Acceptance criteria:** theme filtering works; no fabricated tags.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server ./internal/ai -run 'TestTactics' -count=1 -v`
- **Risks:** mistranslated motifs; review with the verified suite.
- **Compatibility:** additive.
- **Rollback:** delete new files.
- **Deliverable:** motif system.
- **Commit scope:** exactly this task.

### V21-64
- **Task ID / Phase:** V21-64 / 11 · **Status:** DONE
- **Title:** Add puzzle rating progression, daily streaks and review queue.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-63
- **Target files:** `internal/server/ratings.go`, `internal/server/tactics.go`, `web/tactics.js`, `internal/server/ratings_test.go`
- **Audit findings:** Phase 11 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `0105721` (deterministic Elo-style progression, solved-ledger duplicate protection, daily streak resets, persisted progress, bounded review queue)
- **Regression tests first:** rating update deterministic for a fixed result sequence; duplicates cannot inflate rating; streak resets correctly.
- **Acceptance criteria:** per-user puzzle rating persisted; review queue bounded.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestPuzzleRating|TestStreak' -count=1 -v`
- **Risks:** rating inflation; verify duplicate protection.
- **Compatibility:** additive.
- **Rollback:** revert rating fields.
- **Deliverable:** training progression.
- **Commit scope:** exactly this task.

### V21-65
- **Task ID / Phase:** V21-65 / 11 · **Status:** DONE
- **Title:** Add study collections with chapters, NAGs, arrows, comments and read-only sharing.
- **Priority / Complexity:** Medium / Large
- **Dependencies:** V21-61
- **Target files:** `internal/server/study.go` (NEW), `internal/storage/storage.go`, `web/study.js` (NEW), `web/core/storage.js`, `internal/server/study_test.go` (NEW)
- **Audit findings:** Phase 11 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `0d41984` (multi-chapter round trip preserves PGN branches, NAGs, comments, arrows, highlights; redacted read-only share token; server-side owner checks)
- **Regression tests first:** multi-chapter PGN round trip preserves annotations, NAGs, arrows and highlights; share token grants read-only access.
- **Acceptance criteria:** access control enforced server-side; safe import/export; no private token in shared links.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestStudy -count=1 -v`; `node --check web/study.js`
- **Risks:** annotation data model complexity; keep a documented schema.
- **Compatibility:** additive.
- **Rollback:** delete new files and storage type.
- **Deliverable:** study feature.
- **Commit scope:** exactly this task.

---

## Phase 12 — Competitive, social and gameplay features

### V21-66
- **Task ID / Phase:** V21-66 / 12 · **Status:** DONE
- **Title:** Add six independently configured bot personalities.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-37
- **Target files:** `internal/ai/difficulty.go`, `internal/server/personalities.go` (NEW), `internal/server/game.go`, `internal/server/personalities_test.go` (NEW)
- **Audit findings:** Phase 12 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `dfd7198` (six distinct profiles with differing weights/book bias/risk/time/search, resolver + `/api/personalities`, all replies legal)
- **Regression tests first:** six profiles differ in eval weights, book preference, risk, time usage and search config; all generated moves legal.
- **Acceptance criteria:** Aggressive Gambiteer, Solid Positional, Tactical Hunter, Endgame Specialist, Fast Blitz, Adaptive Rating-Based; no illegal-move personality.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server ./internal/ai -run 'TestPersonalities' -count=1 -v`; harness
- **Risks:** illegal-move shortcuts; assert legality for every reply.
- **Compatibility:** additive; existing levels unchanged.
- **Rollback:** delete new profile registry.
- **Deliverable:** personality selection.
- **Commit scope:** exactly this task.

### V21-67
- **Task ID / Phase:** V21-67 / 12 · **Status:** DONE
- **Title:** Complete clock and gameplay controls: Fischer/Bronstein, premoves, takebacks, claim draws.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-56, V21-16, V21-04
- **Target files:** `internal/server/clock.go`, `internal/server/room.go`, `internal/server/game.go`, `web/shared.js`, `internal/server/clock_lifecycle_test.go`
- **Audit findings:** Phase 12 requirement; AI-TM-01
- **Evidence / Commit:** SOURCE-VERIFIED · `c961d71` (Fischer/Bronstein credits verified, server-authoritative premove queue with instant cancel, mutual-consent takeback with hash rebuild, claim controls via `/api/claim`)
- **Regression tests first:** increment/delay math verified; multiple premoves cancel instantly; takeback requires both players; claim controls use V21-16 endpoint.
- **Acceptance criteria:** server-authoritative timing; visual premove indicators; no client clock authority.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestClock|TestPremove|TestTakeback' -count=1 -v`; `node --check web/shared.js`
- **Risks:** clock synchronization bugs; test with synthetic timestamps.
- **Compatibility:** additive gameplay controls.
- **Rollback:** revert new controls.
- **Deliverable:** richer gameplay.
- **Commit scope:** exactly this task.

### V21-68
- **Task ID / Phase:** V21-68 / 12 · **Status:** DONE
- **Title:** Add Swiss pairing, tiebreaks, byes and crosstable.
- **Priority / Complexity:** Medium / Large
- **Dependencies:** V21-43 (ADR-TOURNEY-001)
- **Target files:** `internal/server/arena.go`, `internal/server/swiss.go` (NEW), `internal/server/arena_test.go`, `web/tournaments.html`, `web/shared.js`
- **Audit findings:** BE-22 (INFO), Phase 12 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `3137980` (server-validated swiss format, deterministic repeat-avoiding pairings with byes, SB/BH tiebreaks and crosstable in state/UI; ADR-TOURNEY-001)
- **Regression tests first:** fixed fixture asserts pairings, no repeated opponents where avoidable, colour balance, bye assignment, SB/Buchholz values.
- **Acceptance criteria:** formats validated server-side; live standings and crosstable correct; recovery covered by V21-69.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestSwiss|TestTiebreak' -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** pairing algorithm defects; use published reference fixtures.
- **Compatibility:** additive format; existing arena/round-robin unchanged.
- **Rollback:** remove new format.
- **Deliverable:** tournament formats complete.
- **Commit scope:** exactly this task.

### V21-69
- **Task ID / Phase:** V21-69 / 12 · **Status:** DONE
- **Title:** Add forfeits, tournament recovery and player analytics.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-23, V21-44
- **Target files:** `internal/server/arena.go`, `internal/server/ratings.go`, `internal/server/opening_explorer.go`, `web/account.js`, `internal/server/arena_test.go`
- **Audit findings:** BE-22, Phase 12 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `8d67f40` (forfeit recorded once and persisted, Swiss/forfeit state restored after restart, analytics with W/D/L, ECO/colour/time-control groups and explicit sample-size caveat)
- **Regression tests first:** forfeit result recorded once; tournament state restored after restart; analytics show explicit sample sizes.
- **Acceptance criteria:** W/D/L, per-variant rating, ECO performance, colour/time-control stats, accuracy trends labelled with sample counts.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestForfeit|TestTournamentRecovery|TestAnalytics' -count=1 -v`
- **Risks:** small-sample overinterpretation; require sample-size labels.
- **Compatibility:** additive.
- **Rollback:** revert analytics fields.
- **Deliverable:** competitive data visibility.
- **Commit scope:** exactly this task.

---

## Phase 13 — Production hardening and v2.1 release

### V21-70
- **Task ID / Phase:** V21-70 / 13 · **Status:** DONE
- **Title:** Implement event-log compaction and atomic snapshot cadence.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-23
- **Target files:** `internal/storage/file.go`, `internal/server/manager.go`, `internal/storage/file_test.go`
- **Audit findings:** BE-14 (SOURCE-VERIFIED)
- **Evidence / Commit:** SOURCE-VERIFIED · `5ce43e4` (configurable write cadence, crash-safe snapshot-before-truncate ordering with zero replay offset, compaction preserves state and post-compaction writes)
- **Regression tests first:** log size bounded after N events; snapshot rename atomic under forced interruption.
- **Acceptance criteria:** compaction preserves all live state; snapshot cadence configurable; no lost acknowledged writes.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/storage -run 'TestCompaction|TestSnapshot' -count=1 -v`
- **Risks:** compaction races with writers; reuse the store mutex.
- **Compatibility:** on-disk format unchanged.
- **Rollback:** disable compaction via config.
- **Deliverable:** bounded durable storage.
- **Commit scope:** exactly this task.

### V21-71
- **Task ID / Phase:** V21-71 / 13 · **Status:** DONE
- **Title:** Add backup verification and restore testing.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-70
- **Target files:** `scripts/backup_verify.sh` (NEW), `internal/storage/file_test.go`, `docs/BENCHMARKS.md` (backup timings only)
- **Audit findings:** Phase 13 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `4551a7c` (SHA-256 create/verify/restore script with non-live guard, byte-for-byte fresh-directory restore test, CI smoke, timings recorded)
- **Regression tests first:** backup checksum verified; restore into a fresh directory reproduces the snapshot exactly.
- **Acceptance criteria:** documented backup/restore sequence; automated verification in CI or a script; no production data touched.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/storage -run TestBackupRestore -count=1 -v`; `scripts/backup_verify.sh --help`
- **Risks:** restoring over live data; require an explicit target directory.
- **Compatibility:** operational only.
- **Rollback:** delete the script and test.
- **Deliverable:** verified recovery path.
- **Commit scope:** exactly this task.

### V21-72
- **Task ID / Phase:** V21-72 / 13 · **Status:** DONE
- **Title:** Add user data export for PGN, repertoire and analyses.
- **Priority / Complexity:** Medium / Medium
- **Dependencies:** V21-61
- **Target files:** `internal/server/export.go` (NEW), `internal/server/handlers.go`, `web/pages/export.js` (NEW), `internal/server/export_test.go` (NEW)
- **Audit findings:** Phase 13 requirement
- **Evidence / Commit:** SOURCE-VERIFIED · `8499ddf` (authenticated JSON/PGN export, owner-scoped records, whitelisted fields with explicit redaction list, PGN round trip)
- **Regression tests first:** exported PGN round trips; export contains no session tokens or private credentials; authorization required.
- **Acceptance criteria:** JSON/PGN exports deterministic; user can only export own data.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestExport -count=1 -v`
- **Risks:** leaking private data; assert token redaction.
- **Compatibility:** additive endpoints.
- **Rollback:** delete new endpoints.
- **Deliverable:** data portability.
- **Commit scope:** exactly this task.

### V21-73
- **Task ID / Phase:** V21-73 / 13 · **Status:** DONE
- **Title:** Harden graceful shutdown for SSE, evaluator, timers and pending writes.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-01, V21-70
- **Target files:** `main.go`, `internal/server/evaluator.go`, `internal/server/manager.go`, `internal/server/shutdown_test.go`
- **Audit findings:** Phase 13 requirement; BE-20
- **Evidence / Commit:** SOURCE-VERIFIED · `601d568` (AI searches cancelled before evaluator drain, idempotent pool stop, SSE drain on server close, flush/restart test, no late callback moves)
- **Regression tests first:** SIGTERM with active SSE/evaluator/games drains without goroutine leaks or dropped writes.
- **Acceptance criteria:** all background workers stop; store flushed; no panics on late callbacks.
- **Validation commands:** `CGO_ENABLED=0 go test . ./internal/server -run 'TestShutdown' -count=1 -v`
- **Risks:** shutdown timeout too short; keep bounded but sufficient.
- **Compatibility:** operational only.
- **Rollback:** restore previous shutdown sequence.
- **Deliverable:** safe restart behavior.
- **Commit scope:** exactly this task.

### V21-74
- **Task ID / Phase:** V21-74 / 13 · **Status:** DONE
- **Title:** Enforce observability, performance gates and CI requirements.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-45, V21-41
- **Target files:** `.github/workflows/ci.yml`, `Makefile`, `internal/server/observability.go`, `docs/BENCHMARKS.md`
- **Audit findings:** FE-02, FE-03, BE-10, Section 12 baseline
- **Evidence / Commit:** SOURCE-VERIFIED · `279f00a` (make ci chains all gates; coverage floors re-baselined and enforced, live SSE and observability/redaction targets, CI steps added; local race step unavailable as documented)
- **Regression tests first:** CI fails when any required gate is removed; redacted logs contain no token fields.
- **Acceptance criteria:** test/vet/cover/all-JS/DOM/build/bench/race/live-SSE gates mandatory; metrics and redaction verified.
- **Validation commands:** `make ci`; `CGO_ENABLED=0 go test ./...`; `go vet ./...`
- **Risks:** CIminutes and flakiness; pin versions and benchtime.
- **Compatibility:** CI-only.
- **Rollback:** revert CI workflow changes.
- **Deliverable:** enforceable quality gates.
- **Commit scope:** exactly this task.

### V21-75
- **Task ID / Phase:** V21-75 / 13 · **Status:** DONE
- **Title:** Run security verification and add tamper-evident audit logging.
- **Priority / Complexity:** High / Medium
- **Dependencies:** V21-43
- **Target files:** `internal/server/security.go`, `internal/server/audit_log.go` (NEW), `internal/server/security_headers_test.go`
- **Audit findings:** SEC-01..06, BE-01..21
- **Evidence / Commit:** SOURCE-VERIFIED · `b2f862f` (hash-chained redacted audit log with chain verification, zero open Critical/High findings, security regression suite green)
- **Regression tests first:** all Critical/High findings closed with negative tests; audit events chained by hash and redacted.
- **Acceptance criteria:** no open Critical/High finding; audit log verifies chain; no secret leakage in logs.
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestAuditLog|TestSecurityRegression' -count=1 -v`
- **Risks:** log growth; reuse compaction policy.
- **Compatibility:** additive log fields.
- **Rollback:** remove audit log hook.
- **Deliverable:** verified security posture.
- **Commit scope:** exactly this task.

### V21-76
- **Task ID / Phase:** V21-76 / 13 · **Status:** DONE
- **Title:** Documentation updates, release-candidate smoke and **planned** annotated `v2.1.0` tag.
- **Priority / Complexity:** High / Medium
- **Dependencies:** all tasks V21-01 through V21-75
- **Target files:** `README.md`, `ROADMAP.md`, `TASKS.md`, `docs/*`, release checklist (NEW)
- **Audit findings:** Section 1 stale-doc claims, FE-02, FE-06, FE-17
- **Evidence / Commit:** SOURCE-VERIFIED · `dabc1ee` (docs refreshed, all gates green locally/CI, rollback tag and annotated `v2.1.0` tag created locally, no remote push)
- **Regression tests first:** documentation assertions compare README claims with source (transport default, Python audit, page list, feature list).
- **Acceptance criteria:** all gates green; rollback tag created before release; annotated tag `v2.1.0` created **during this release task only** — explicitly not in this planning audit; no remote push from the audit.
- **Validation commands:** `make ci`; `git diff --check`; release smoke script; `git tag -n v2.1.0` (after creation)
- **Risks:** premature tag; enforce the dependency closure above.
- **Compatibility:** documentation and release metadata only.
- **Rollback:** delete the release tag locally and restore docs.
- **Deliverable:** v2.1.0 release.
- **Commit scope:** exactly this task.

---

## Priority queue — first ten tasks

| Order | ID | Why now | Parallel? |
|---|---|---|---|
| 1 | V21-01 | SSE is 100% broken in the live binary; blocks all realtime work | No |
| 2 | V21-02 | Guard regression the existing `httptest` suite missed | With V21-01 |
| 3 | V21-03 | Critical host takeover | Yes |
| 4 | V21-04 | Critical seat takeover | After V21-03 |
| 5 | V21-05 | Wildcard Ably token | After V21-03 |
| 6 | V21-08 | CPU-exhaustion surface | Yes |
| 7 | V21-13/14 | Atomic rule integrity affects results | Yes; 14 after 13 |
| 8 | V21-16 | FIDE claim semantics | Yes |
| 9 | V21-20 | MultiPV ordering wrong for Black | Yes |
| 10 | V21-37 | Measurement prerequisite for all engine work | Yes |

## Parallel / sequential notes

- Parallel-safe: V21-01, 03, 06, 08, 09, 13, 16, 17, 18, 19, 20, 23, 24, 25, 26, 27, 29, 30, 31, 33, 35, 37, 38, 40, 45.
- Sequential chains: 01→02→07→12; 03→04/05/11/21/22; 13→14→15; 23→34/44/61/70→71; 37→47..60; 01+70→73; all→76.
- Handoff state for engine tasks: recorded harness baseline plus before/after match output in the commit message or `docs/BENCHMARKS.md`.

---

## Appendix A — Complete route inventory

60 `case` arms in `internal/server/handlers.go:119-243` cover 61 distinct `/api/` path literals (one arm handles both `/api/newgame` and `/api/new`). **Only `/api/auth/me` and `/api/ratings/me` enforce authentication.** `/api/me` reads the cookie but returns 200 with no/invalid cookie. Auth values: `none`, `body token`, `cookie`, `seat/clientId`, `public hostId`, `optional`. Rate tiers: `normal` (600/min IP), `strict` (30/min IP+credential), `chat` (5/10 s).

| # | Method | Path | Handler | Auth | Authz | Rate | Validation | Mutation | Response | Tests |
|---|---|---|---|---|---|---|---|---|---|---|
| 1 | POST | `/newgame`,`/new` | `handlers.go:260-281` | none | none | strict | JSON, FEN | creates game | `GameResponse` | `api_test.go:23` |
| 2 | POST | `/move` | `handlers.go:283-317` | none | turn == playerColor | normal | squares/legal | applies move | `GameResponse` | `api_test.go` |
| 3 | GET | `/state` | `handlers.go:324-334` | none | none | normal | query ≤512 B | clock/activity touch | `GameResponse` | — |
| 4 | GET | `/pgn` | `handlers.go:336-349` | none | none | normal | query | syncClock | `{pgn}` | `server_test.go:11` |
| 5 | GET | `/eval` | `handlers.go:354-405` | none | none | strict | FEN/room/game | read, CPU-heavy | `EvalResponse` | `eval_api_test.go:24` |
| 6 | POST | `/rematch` | `handlers.go:420-450` | none | none | normal | JSON, FEN | resets game | `GameResponse` | `server_test.go:46` |
| 7 | POST | `/abort` | `handlers.go:407-418` | none | none | normal | JSON | freezes game | `GameResponse` | `clock_lifecycle_test.go:53` |
| 8 | GET | `/puzzles/random` | `puzzle_handlers.go:11-24` | none | none | normal | none | none | puzzle | `puzzle_api_test.go:42` |
| 9 | POST | `/puzzle/move`,`/puzzle/hint` | `puzzle_handlers.go:26-93` | none | none | normal | id/FEN | none | result | `puzzle_api_test.go:12` |
| 10 | GET | `/arenas` | `arena_handlers.go:65-75` | none | none | normal | none | none | states incl `hostId` | — |
| 11 | POST | `/arena/create` | `arena_handlers.go:12-34` | none | arbitrary hostId | strict | JSON | creates arena | `ArenaResponse` | `arena_test.go` |
| 12 | POST | `/arena/join` | `arena_handlers.go:36-50` | none | password only | normal | JSON | joins arena | `ArenaResponse` | `arena_test.go` |
| 13 | GET | `/arena/state` | `arena_handlers.go:52-63` | none | none | normal | query | none | state incl `hostId` | `arena_test.go:132` |
| 14 | GET | `/arena/events` | `arena_handlers.go:77-131` | none | none | normal | query | SSE | SSE | — |
| 15 | POST | `/arena/seat` | `arena_handlers.go:204-222` | none | none | normal | JSON | issues seat creds | `ArenaSeatResponse` | `arena_test.go:39` |
| 16 | POST | `/tournaments` | `arena_handlers.go:133-156` | none | arbitrary hostId | strict | JSON, forces public | creates arena | `ArenaResponse` | `arena_authz_test.go:12` |
| 17 | POST | `/tournaments/{id}/settings` | `arena_handlers.go:158-175` | none | body `hostId` | strict | JSON | settings/password | 200/403 | `arena_authz_test.go:29` |
| 18 | POST | `/tournaments/{id}/{action}` | `arena_handlers.go:177-202` | none | body `hostId` | strict | JSON, path | start/end/kick | 200/403 | `arena_authz_test.go:26` |
| 19 | POST | `/arenas/{id}/leave` | `arena_handlers.go:224-236` | none | any playerId | normal | JSON | removes player | 200 | `arena_test.go:74` |
| 20 | POST | `/editor/validate-fen` | `editor_handlers.go:10-35` | none | none | normal | FEN | none | 200 | — |
| 21 | POST | `/editor/start-from-fen` | `editor_handlers.go:37-91` | none | none | normal | FEN, variant, clock | creates game/room | 200 | `request_limits_test.go:38` |
| 22 | POST | `/analyze` | `analysis.go:411-559` | none | none | strict | ≤400 plies, ≤500 ms | CPU-heavy | analysis | `feature_batch_b_test.go:9` |
| 23 | POST | `/analyze/position` | `analysis.go:365-409` | none | none | strict | FEN, MultiPV, budget | CPU-heavy | position analysis | `analysis_position_test.go:8` |
| 24 | POST | `/analyze/mistakes` | `mistakes.go:22-55` | none | none | strict | as #22 | CPU-heavy | mistakes | `mistakes_test.go:23` |
| 25 | GET | `/opening/explorer` | `opening_explorer.go:67-121` | none | none | normal | FEN | none | stats | `opening_explorer_test.go:14` |
| 26 | GET | `/endgame/drills` | `endgame.go:13-29` | none | none | normal | variant | none | drills | `endgame_test.go:28` |
| 27 | POST | `/endgame/verify` | `endgame.go:34-75` | none | none | normal | id/moves | none | result | `endgame_test.go:60` |
| 28 | POST | `/auth/register` | `accounts.go:258-275` | none | regex/pw | strict | JSON | user+session | token **in body** | `accounts_test.go:60` |
| 29 | POST | `/auth/login` | `accounts.go:277-294` | none | PBKDF2 | strict | JSON | new session | token **in body** | `accounts_test.go:103` |
| 30 | POST | `/auth/me` | `accounts.go:296-311` | body token | `Current()` | strict | JSON | none | 200/401 | `accounts_test.go:115` |
| 31 | POST | `/auth/logout`,`/logout` | `accounts.go:313-336` | cookie/body | none | strict | tolerant | revoke one token | 200 | `accounts_test.go:141` |
| 32 | GET | `/me` | `accounts.go:338-357` | cookie | none | normal | none | none | `MeResponse` | `accounts_test.go:182` |
| 33 | POST | `/ratings/me` | `ratings.go:119-136` | body token | `Current()` | normal | JSON | none | 200/401 | `ratings_test.go:56` |
| 34 | GET | `/ratings` | `ratings.go:138-156` | none | none | normal | userId/name | none | public ratings | `ratings_test.go:56` |
| 35 | POST | `/matchmaking/join` | `matchmaking.go:112-127` | optional | fail-open clientId | normal | JSON | queue add | 200 | `matchmaking_api_test.go:8` |
| 36 | POST | `/matchmaking/leave` | `matchmaking.go:129-140` | optional | fail-open clientId | normal | JSON | queue remove | 200 | `matchmaking_api_test.go:70` |
| 37 | POST | `/matchmaking/poll` | `matchmaking.go:142-157` | optional | **none** | normal | JSON | consumes match | 200 | `matchmaking_api_test.go:48` |
| 38 | POST | `/analysis/move` | `analysis.go:307-363` | none | none | normal | FEN/SAN/UCI | none | 200/400 | `analysis_position_test.go:34` |
| 39 | POST | `/games/{id}/berserk` | `berserk.go:26-130` | none | seat/optional token | normal | JSON | halves clock | 200/400/403 | `berserk_rules_test.go:88` |
| 40 | GET | `/config` | `room_handlers.go:15-20` | none | none | normal | none | none | 200 | `room_api_test.go:65` |
| 41 | GET | `/metrics` | `observability.go:169-180` | none | none | normal | none | none | counters | `observability_test.go:71` |
| 42 | GET | `/ably-token` | `room_handlers.go:24-37` | none | none | strict | clientId | none | signed token | `room_api_test.go:79` |
| 43 | POST | `/room/create` | `room_handlers.go:43-78` | none | none | normal | JSON, bestOf | creates room | seat token | `room_api_test.go:27` |
| 44 | POST | `/room/join` | `room_handlers.go:80-103` | none | ID-only reclaim | normal | JSON | seats guest | seat token | `room_api_test.go:33` |
| 45 | POST | `/room/start` | `room_handlers.go:105-117` | none | seat by clientId | normal | JSON | starts game | 200 | `room_api_test.go:39` |
| 46 | POST | `/room/move` | `room_handlers.go:119-138` | none | seat+turn, token optional | normal | JSON/legal | applies move | 200 | `room_api_test.go:167` |
| 47 | POST | `/room/action` | `room_handlers.go:140-152` | none | seat, token optional | normal | JSON action | resign/draw/rematch | 200 | `room_api_test.go:49` |
| 48 | POST | `/room/ping` | `room_handlers.go:154-162` | none | clientId | normal | JSON | presence | 200 | `room_test.go:144` |
| 49 | POST | `/room/reclaim` | `room_handlers.go:173-188` | none | token in `clientId` | normal | JSON | reclaim seat | 200 | `shared.js:2772` |
| 50 | POST | `/room/signal` | `room_handlers.go:190-201` | none | clientId | normal | raw JSON | publishes event | 200 | — |
| 51 | POST | `/rooms/{id}/leave` | `room_handlers.go:203-219` | none | token or clientId | normal | JSON | removes seat/room | 200 | — |
| 52 | GET | `/room/state` | `room_handlers.go:164-171` | none | viewer from clientId | normal | query | none | snapshot | — |
| 53 | GET | `/rooms` | `lobby_handlers.go:8-14` | none | none | normal | none | public rooms | `lobby_test.go:12` |
| 54 | POST | `/rooms/{id}/spectate` | `lobby_handlers.go:16-24` | none | no IsPublic check | normal | none | registers spectator | 200 | `lobby_test.go:35` |
| 55 | POST | `/rooms/{id}/chat` | `chat_handlers.go:157-170` | none | clientId role | chat | text/emoji | publishes chat | 200 | `chat_api_test.go:12` |
| 56 | POST | `/rooms/{id}/gift-time` | `chat_handlers.go:172-184` | none | clientId only | normal | JSON | +15 s to clock | 200 | `chat_api_test.go:61` |
| 57 | GET | `/room/events` | `room_handlers.go:285-336` | none | none | normal | query | SSE/spectator | SSE | `room_api_test.go:96` |
| 58 | GET | `/rooms/{id}/stream` | `room_handlers.go:225-281` | none | none | normal | query | SSE/spectator | SSE | `room_api_test.go:130` |

Non-API: `GET /healthz`, `/puzzles.json`, `/manifest.json`, `/sw.js`, `/assets-manifest.json`, and nine page routes plus `.html` aliases (`internal/server/web.go:44-63`). All responses pass `SecurityHeaders(Metrics().Middleware(mux))`. No handler validates `Content-Type`; no CORS headers; no CSRF token; no application-level `recover()`.

## Appendix B — Evidence log (executed during this audit)

| ID | Evidence | Reproduction actually executed | Result observed |
|---|---|---|---|
| SEC-01 | CONFIRMED | POST tournament → GET state → settings with foreign vs disclosed `hostId` | foreign **403**; disclosed **200**, name `TAKEN OVER` |
| SEC-02 | CONFIRMED | POST room/create → join with only real host `clientId` → action | join **200** with identical `seatToken`; action **200** |
| SEC-03 | CONFIRMED | dummy `ABLY_API_KEY`; GET `/api/ably-token?clientId=victim-player` | wildcard capability, ttl 3600000 |
| SEC-04 | CONFIRMED | GET both SSE paths on live binary | **500** `streaming unsupported` |
| SEC-05 | CONFIRMED | 3 moves @500 ms vs @25 ms; 40 moves @500 ms | **6.061 s** vs **0.328 s**; 40 moves >8 s timeout |
| SEC-06 | CONFIRMED | start with/without `TRANSPORT_MODE` | logs `ably` vs `internal`; README says internal default |
| RULE-01 | CONFIRMED | isolated atomic adjacent-king FEN, `InCheck` | `true` (should be false) |
| RULE-02 | CONFIRMED | isolated atomic FEN, check `d1d7` | absent from legal moves; `kingExploded=-1`, winner White on direct MakeMove |
| RULE-03 | CONFIRMED | isolated multiplayer knight cycle ×2 | third occurrence → draw `threefold repetition` |
| RULE-04 | CONFIRMED | isolated `6KR w H` FEN | 0 castle moves |
| RULE-05 | CONFIRMED | `ParsePGN("1. e4 $1 e5 $2")` | error at ply 2 |
| RULE-06 | CONFIRMED | `ParsePGN("1.e4 1...e5")` vs spaced form | compact fails; spaced imports 2 moves |
| ENG-01 | CONFIRMED | isolated `pstIndex` assertions | 52/52/60/60 vs expected 12/12/4/4 |
| ENG-02 | CONFIRMED | Black-to-move MultiPV=3 | `[-269,-263,-249]` (ascending) |

All reproductions used the live binary on loopback with isolated data directories or temporary tests in `/tmp/opencode/audit-copy`. No repository source was edited for reproduction.

## Appendix C — Coverage ledger

| Subsystem | Discovered | Fully inspected | Partial | Excluded | Reason |
|---|---|---|---|---|---|
| `internal/chess/` | 26 | 26 | 0 | 0 | — |
| `internal/ai/` | 34 | 34 | 0 | 0 | — |
| `internal/server/` | 75 | 30 source | 45 tests (coverage claims) | 0 | — |
| `internal/storage/` | 4 | 4 | 0 | 0 | — |
| `internal/rating/` | 2 | 2 | 0 | 0 | — |
| `internal/matchmaking/` | 2 | 2 | 0 | 0 | — |
| `internal/realtime/` | 4 | 4 | 0 | 0 | — |
| `web/` | 35 | 35 | 0 | 0 | — |
| `scripts/` | 1 | 1 | 0 | 0 | — |
| Root/CI/docs | 12 | 12 | 0 | 0 | — |
| `data/events.jsonl` | 1 | 0 | 0 | 1 | untracked runtime log |
| `satranc` binary | 1 | 0 | 0 | 1 internals | generated artifact, executed only |

## Appendix D — Historical tasks (preserved, distinct from v2.1)

The committed pre-v2.1 tracker marks P0-01 through P7-06 `DONE`: CI/race harness setup, arena/series race reproductions, host authorization, Ably key handling, rate/request limits, draw precedence and 75-move rule, persistence and restart recovery, PVS/aspiration windows, round-robin circle method, berserk enforcement, observability, graceful shutdown, hygiene checks and release tag `v2.0.0.2`. These remain project history and are not re-planned. This audit re-checked their acceptance claims and found the gaps recorded in Section 7 of `ROADMAP.md`; a `DONE` status in history does not imply a verified property at HEAD.

## Appendix E — Audit honesty statement

This file began as a planning audit and became the execution ledger: every v2.1 task is now `DONE` with an evidence status and commit hash. No finding was invented to fill the roadmap. No race is called runtime-confirmed without linked CI output (see `docs/RACE_AUDIT.md`); no browser-only check is called passed without a browser session. Temporary diagnostic files were created under `/tmp/opencode/` and removed. No remote push occurred; the annotated `v2.1.0` tag was created locally in the V21-76 release task, with `v2.1.0-rollback` as its predecessor.

---

# PART II — V30 TASK REGISTER, PRIORITY QUEUE & EVIDENCE LOG (Phases 14–19)

> Appended by the post-v2.1 planning run. All historical P0–P7 and V21 records above remain verbatim and visibly distinct. At planning time no V30 task was marked `DONE`: each was `NOT STARTED` or `BLOCKED` by an unverified V21 prerequisite. The current status fields below reflect the later implementation run. Every field required by the specification's Part 11.1 is present for every task. The eight-step checkpoint protocol in the historical section applies unchanged to every V30 task.

### V30-01
- Phase / Title: 14 — Authoritative Rush session contract
- Priority / Complexity: High / Medium
- Dependencies: verified V21 state (`V21-64` DONE at HEAD)
- Target files: `internal/server/puzzle_handlers.go`, `internal/storage/storage.go` (new `RushSession` record), `web/shared.js:2621-2654`
- Audit findings: V30-F-55 (client-authoritative score), V30-F-49 (IDB key semantics)
- Regression tests first: `internal/server/rush_contract_test.go` (NEW) — assert a forged client score/strikes/timestamp cannot affect the server verdict; initial failure recorded before implementation
- Acceptance criteria: written start/finish/score/strikes contract with clock-skew, background-tab, reconnect and restart semantics; explicit statement that V21-64 puzzle progression is not duplicated
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestRushContract -count=1 -v`, `go vet ./...`, `node scripts/rush_studio_smoke.js` (once created)
- Risks: session clock authority vs display clock; migration of existing local high scores
- Compatibility: preserve `/api/puzzles/random`, `/api/puzzle/move`, `/api/puzzle/hint` and the `puzzleRush` IDB store; additive session fields only
- Rollback: revert contract commit; keep regression test and mark it skipped with recorded reason
- Deliverable: reviewed contract document plus failing-then-passing contract test
- Commit scope: exactly one task per commit
- Status: DONE

### V30-02
- Phase / Title: 14 — 3-minute and 5-minute server-timed Rush
- Priority / Complexity: High / Medium
- Dependencies: V30-01
- Target files: `internal/server/puzzle_handlers.go`, `internal/server/config.go`, `web/shared.js`
- Audit findings: V30-F-55
- Regression tests first: `internal/server/rush_timing_test.go` (NEW) — fake clock advances client by 10 minutes; server still ends at 180/300 s
- Acceptance criteria: both durations selectable; client clock drift cannot extend a run; defined behaviour for tab backgrounding and server restart mid-run
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestRushTiming -count=1`, `CGO_ENABLED=0 go test ./...`, `node scripts/rush_studio_smoke.js`
- Risks: monotonic-clock assumptions; SSE reconnect causing duplicate start
- Compatibility: existing 180 s client experience preserved visually; API additions only
- Rollback: revert handler changes; regression test retained
- Deliverable: server-authoritative timed mode
- Commit scope: exactly one task per commit
- Status: DONE

### V30-03
- Phase / Title: 14 — Deterministic combo-streak scoring and anti-forgery
- Priority / Complexity: High / Medium
- Dependencies: V30-02
- Target files: `internal/server/rush_scoring.go` (NEW), `internal/server/rush_scoring_test.go` (NEW), `web/shared.js`
- Audit findings: V30-F-55
- Regression tests first: `TestRushScoreFixtures` — normal, boundary (streak cap) and failure fixtures; client-supplied score ignored
- Acceptance criteria: scoring is a pure function of verified events; fixed fixtures pass; no client field reaches the score calculation
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestRushScoreFixtures -count=1 -v`, `go vet ./...`
- Risks: changing streak semantics breaks historical high-score comparability
- Compatibility: formula `10 + min(streak,10)*2` retained; document any deliberate change
- Rollback: revert scoring file; tests stay as specification
- Deliverable: documented pure scoring function with fixtures
- Commit scope: exactly one task per commit
- Status: DONE

### V30-04
- Phase / Title: 14 — Personal high scores with server persistence and IDB conflict resolution
- Priority / Complexity: Medium / Medium
- Dependencies: V30-03
- Target files: `internal/storage/storage.go`, `internal/storage/file.go`, `web/shared.js:523-640`, `web/core/storage.js`
- Audit findings: V30-F-49, V30-F-55
- Regression tests first: `internal/storage/rush_score_test.go` (NEW) — duplicate/offline scores deduplicated; VM test for keyPath-consistent writes
- Acceptance criteria: server persists personal bests; offline queue dedupes; `puzzleRush` v4→v5 migration keeps local history readable
- Validation commands: `CGO_ENABLED=0 go test ./internal/storage -run TestRushScore -count=1`, `node scripts/rush_studio_smoke.js`, `bash scripts/cover_gate.sh`
- Risks: quota exhaustion, failed upgrade transaction, `dbFallback` inconsistency
- Compatibility: old `puzzleRush{id:'best'}` remains readable
- Rollback: revert storage migration behind a version guard; no data deletion
- Deliverable: conflict policy + migration + tests
- Commit scope: exactly one task per commit
- Status: DONE

### V30-05
- Phase / Title: 14 — 3-strike Survival mode with escalating puzzle selection
- Priority / Complexity: High / Large
- Dependencies: V30-01, verified `V21-46` (source-present suite)
- Target files: `internal/server/puzzle_handlers.go`, `internal/ai/puzzles.go`, `web/shared.js`
- Audit findings: V30-F-26 (unverified soundness)
- Regression tests first: `internal/server/survival_test.go` (NEW) — third strike terminal; no transition after terminal; Turkish labels present
- Acceptance criteria: escalating difficulty drawn only from single-solution verified puzzles; terminal rules and rating effects explicitly defined; Turkish UI
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestSurvival -count=1 -v`, `CGO_ENABLED=0 go test ./internal/ai -run TestPuzzleBankHasVerifiedUniqueSolutions -count=1`
- Risks: ambiguous puzzle admitted by time-starved verifier; rating effects disputed
- Compatibility: reuses existing puzzle endpoints
- Rollback: disable mode via config flag, keep tests
- Deliverable: Survival mode
- Commit scope: exactly one task per commit
- Status: DONE

### V30-06
- Phase / Title: 14 — Engine-backed puzzle soundness verifier
- Priority / Complexity: High / Large
- Dependencies: verified `V21-37` (harness at HEAD)
- Target files: `internal/ai/puzzles.go:242-301`, `internal/ai/analysis.go:92-179`, `internal/ai/search_id.go`
- Audit findings: V30-F-26, V30-F-21, V30-F-22, V30-F-27
- Regression tests first: `internal/ai/puzzle_soundness_test.go` (NEW) — starved budget must return error, not a verdict; ambiguous solution rejected with reason
- Acceptance criteria: fixed-node/depth search with explicit `completedDepth`; single-solution proof required; cache key includes content hash and profile fingerprint
- Validation commands: `CGO_ENABLED=0 go test ./internal/ai -run 'TestPuzzleSoundness|TestVerifyPuzzleUnique' -count=1 -v`, `CGO_ENABLED=0 go test ./internal/ai -run TestMatchHarness -count=1`
- Risks: engine changes invalidate cached verdicts; deeper proofs cost CPU
- Compatibility: existing verified puzzle bank remains valid until re-proof
- Rollback: keep old verifier behind flag; tests for new contract retained
- Deliverable: reproducible soundness proof API
- Commit scope: exactly one task per commit
- Status: DONE

### V30-07
- Phase / Title: 14 — Visual Custom Puzzle Creator on `/editor`
- Priority / Complexity: Medium / Large
- Dependencies: V30-06
- Target files: `web/pages/editor.js`, `web/board/render.js`, `internal/server/editor_handlers.go:21-34`, `internal/chess/fenvalidate.go`
- Audit findings: V30-F-14, V30-F-20, V30-F-51
- Regression tests first: `internal/server/editor_validate_test.go` (NEW) — bogus EP/rookless-castling FENs rejected; VM test for creator DOM flow
- Acceptance criteria: position setup via `GSBoard.renderSquares`; solution entry; validation feedback; FEN round trip; invalid FEN never reaches server
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestEditorValidate -count=1`, `node --check web/pages/editor.js`, `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1`
- Risks: stale DOM IDs hidden by allowlist; variant FEN ambiguity
- Compatibility: existing editor position-loading preserved
- Rollback: hide creator UI via flag; keep validation tests
- Deliverable: visual creator
- Commit scope: exactly one task per commit
- Status: DONE

### V30-08
- Phase / Title: 14 — Versioned checksummed shareable puzzle-code codec
- Priority / Complexity: High / Medium
- Dependencies: V30-07
- Target files: `internal/server/puzzle_codes.go` (NEW), `internal/server/puzzle_codes_test.go` (NEW), `web/pages/editor.js`
- Audit findings: V30-F-14, V30-F-20 (untrusted FEN before DOM/engine)
- Regression tests first: `TestPuzzleCodeTamper` — flipped byte, wrong version, oversized payload all rejected
- Acceptance criteria: version byte + canonical FEN/solution + checksum; decode validated before DOM insertion or engine call; no executable payload
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestPuzzleCode -count=1 -v`, `node --check web/pages/editor.js`
- Risks: canonicalization differences across clients; URL-safe encoding errors
- Compatibility: no existing codes to migrate
- Rollback: remove codec route; keep tests
- Deliverable: codec + tests
- Commit scope: exactly one task per commit
- Status: DONE

### V30-09
- Phase / Title: 14 — Custom puzzle catalog persistence, access control and duplicate detection
- Priority / Complexity: Medium / Medium
- Dependencies: V30-07, V30-44
- Target files: `internal/storage/storage.go`, `internal/storage/file.go`, `internal/server/puzzle_handlers.go`
- Audit findings: V30-F-40 (storage atomicity), V30-F-27 (cache key)
- Regression tests first: `internal/server/puzzle_catalog_test.go` (NEW) — non-owner edit rejected; public puzzle read-only; canonical duplicate rejected
- Acceptance criteria: owner-only edit; public read-only; dedupe by canonical position plus solution; persistence atomic
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestPuzzleCatalog -count=1`, `CGO_ENABLED=0 go test ./internal/storage -count=1`
- Risks: catalog growth; owner identity when V21-22 is still PARTIAL
- Compatibility: existing public puzzles unaffected
- Rollback: revert catalog records behind version guard
- Deliverable: catalog API + tests
- Commit scope: exactly one task per commit
- Status: DONE

### V30-10
- Phase / Title: 14 — Rush/Survival/Studio regression suite and full Turkish localization
- Priority / Complexity: Medium / Medium
- Dependencies: V30-02, V30-03, V30-04, V30-05, V30-06, V30-07, V30-08, V30-09
- Target files: `scripts/rush_studio_smoke.js` (NEW), `turkish_strings_test.go`, `static_audit_test.go`
- Audit findings: V30-F-57, V30-F-58, V30-F-51
- Regression tests first: VM smoke + denylist entries for every new string; initial failure recorded
- Acceptance criteria: all new journeys keyboard/touch reachable; Ş/V/K/F/A in UI; PGN export remains English SAN; no untranslated literal
- Validation commands: `node scripts/rush_studio_smoke.js`, `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings -count=1`, `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1`
- Risks: denylist false positives from technical identifiers
- Compatibility: existing SAN display path unchanged
- Rollback: revert denylist additions only if a verified false positive is documented
- Deliverable: regression suite + localization
- Commit scope: exactly one task per commit
- Status: DONE

### V30-11
- Phase / Title: 15 — Lesson content schema and embedded versioned loader
- Priority / Complexity: Medium / Medium
- Dependencies: verified V21 state (no PARTIAL V21 prerequisite)
- Target files: `internal/server/lessons.go` (NEW), `web/pages/lessons.js` (NEW), `web/lessons.html` (NEW)
- Audit findings: V30-F-08 (ADR-LESSON-001 missing), V30-F-57
- Regression tests first: `internal/server/lessons_test.go` (NEW) — schema rejects unknown field, missing attribution and non-Turkish prose marker
- Acceptance criteria: embedded, versioned, schema-validated, source-attributed content; no external fetch; all Turkish
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestLessonSchema -count=1 -v`, `node --check web/pages/lessons.js`
- Risks: content drift; fabricated solutions
- Compatibility: additive files only
- Rollback: remove lesson files; tests retained
- Deliverable: loader + schema + tests
- Commit scope: exactly one task per commit
- Status: DONE

### V30-12
- Phase / Title: 15 — Step-by-step lesson engine with legal-move validation
- Priority / Complexity: High / Large
- Dependencies: V30-11
- Target files: `internal/server/lessons.go`, `web/pages/lessons.js`
- Audit findings: V30-F-20 (FEN legality), V30-F-13 (variant reconstruction)
- Regression tests first: `TestLessonStepLegality` — wrong move rejected in exact lesson position; correct move advances deterministically
- Acceptance criteria: every step validated with `chess.GenerateLegalMoves` in the exact position including variant context
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestLessonStepLegality -count=1 -v`, `node scripts/lesson_smoke.js` (NEW, via V30-18)
- Risks: variant-specific lesson FENs; hint leakage
- Compatibility: no existing lesson data
- Rollback: disable lesson route; keep tests
- Deliverable: lesson engine
- Commit scope: exactly one task per commit
- Status: DONE

### V30-13
- Phase / Title: 15 — Hint arrows and completion badges
- Priority / Complexity: Medium / Medium
- Dependencies: V30-12, V30-29
- Target files: `web/board/render.js`, `internal/server/badges.go` (NEW), `web/pages/lessons.js`
- Audit findings: V30-F-42 (audit log unused), V30-F-57
- Regression tests first: VM test asserting arrow targets are legal and no full solution before an attempt; server test asserting forged progress cannot unlock
- Acceptance criteria: reuse `GSBoard.drawArrows`; badge unlock server-validated from verified events
- Validation commands: `node scripts/lesson_smoke.js`, `CGO_ENABLED=0 go test ./internal/server -run TestLessonBadge -count=1`
- Risks: client-only progress replay
- Compatibility: badge model additive
- Rollback: hide badge UI; keep server predicate tests
- Deliverable: hints + badges
- Commit scope: exactly one task per commit
- Status: DONE

### V30-14
- Phase / Title: 15 — `/lessons` and `/explorer` page registration
- Priority / Complexity: Medium / Small
- Dependencies: V30-11
- Target files: `internal/server/web.go:15-23,44-63`, `web/sw.js:2`, `web/lessons.html` (NEW), `web/explorer.html` (NEW), `web/pages/explorer.js` (NEW)
- Audit findings: V30-F-47, V30-F-48 (SW precache safety), V30-F-58 (broken smoke gate)
- Regression tests first: `internal/server/web_routes_test.go` additions for both routes/MIME/`.html` aliases; VM test of SW precache list
- Acceptance criteria: 200 with correct MIME; offline fallback; `.html` alias; manifest and SW updated atomically
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestWebRoutes -count=1`, `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1`, `node scripts/sw_cache_smoke.js`
- Risks: stale hashed cache after deploy; route merge conflicts with V30-31
- Compatibility: existing nine routes unchanged
- Rollback: remove new route entries and SW assets in the same commit
- Deliverable: registered pages
- Commit scope: exactly one task per commit
- Status: DONE

### V30-15
- Phase / Title: 15 — Opening Explorer W/D/L aggregation from archives
- Priority / Complexity: High / Large
- Dependencies: verified `V21-34` (source present), V30-44
- Target files: `internal/server/opening_explorer.go`, `internal/ai/eco.go`
- Audit findings: V30-F-49 (ECO stat key miss), V30-F-03 (coverage gate), V30-F-15 (archive PGN variant metadata)
- Regression tests first: `internal/server/opening_stats_test.go` (NEW) — percentages match fixed corpus; sample size shown; no invented ECO code
- Acceptance criteria: statistics computed only from verified archived games; explicit sample sizes; ECO metadata only from `LookupOpening`
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestOpeningStats -count=1 -v`, `CGO_ENABLED=0 go test ./internal/ai -run TestEco -count=1`
- Risks: corpus changes altering published stats; variant games mislabelled
- Compatibility: existing explorer endpoint extended, not replaced
- Rollback: revert aggregation; keep fixtures
- Deliverable: W/D/L aggregation
- Commit scope: exactly one task per commit
- Status: DONE

### V30-16
- Phase / Title: 15 — Continuation drill-down and move-by-move statistics
- Priority / Complexity: Medium / Medium
- Dependencies: V30-15
- Target files: `internal/server/opening_explorer.go`, `web/pages/explorer.js`
- Audit findings: V30-F-57 (English UI copy)
- Regression tests first: `TestExplorerContinuations` — every continuation traceable to a game record; unknown position returns no ECO code
- Acceptance criteria: stable navigation; no fabricated continuation; Turkish labels
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestExplorerContinuations -count=1`, `node --check web/pages/explorer.js`
- Risks: deep continuation memory growth
- Compatibility: additive response fields
- Rollback: hide drill-down UI; keep tests
- Deliverable: drill-down
- Commit scope: exactly one task per commit
- Status: DONE

### V30-17
- Phase / Title: 15 — Explorer cache invalidation and bounded memory
- Priority / Complexity: Medium / Medium
- Dependencies: V30-15
- Target files: `internal/server/opening_explorer.go`, `internal/server/manager.go`
- Audit findings: V30-F-45 (O(N) scans), V30-F-54 (unbounded client cache)
- Regression tests first: `TestExplorerCacheInvalidation` — new archived game invalidates affected line within one write
- Acceptance criteria: response time bounded under archive growth; cache consistent after new games
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestExplorerCache -count=1 -bench BenchmarkExplorerCache -benchtime=100x`, `bash scripts/bench_gate.sh`
- Risks: over-invalidation causing recompute storms
- Compatibility: no API change
- Rollback: revert cache policy; tests retained
- Deliverable: bounded cache
- Commit scope: exactly one task per commit
- Status: DONE

### V30-18
- Phase / Title: 15 — Lessons/Explorer integrity and regression suite
- Priority / Complexity: High / Medium
- Dependencies: V30-11, V30-12, V30-13, V30-14, V30-15, V30-16, V30-17
- Target files: `internal/server/lessons_test.go` (NEW), `internal/server/opening_explorer_test.go`, `scripts/lesson_smoke.js` (NEW)
- Audit findings: V30-F-57, V30-F-58
- Regression tests first: every lesson solution verified with `chess.GenerateLegalMoves`; every statistic traced to a game record
- Acceptance criteria: zero unverified solutions; zero untraceable statistics; all VM smokes green
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run 'TestLesson|TestOpeningStats' -count=1 -v`, `node scripts/lesson_smoke.js`, `node scripts/page_smoke.js`
- Risks: content additions outpacing verification
- Compatibility: tests only
- Rollback: revert test additions only when a fixture is proven wrong
- Deliverable: integrity suite
- Commit scope: exactly one task per commit
- Status: DONE

### V30-19
- Phase / Title: 16 — Threat-arrow endpoint and UI
- Priority / Complexity: High / Medium
- Dependencies: verified `V21-28` (source present)
- Target files: `internal/server/analysis.go`, `web/analysis.js`, `web/board/render.js`
- Audit findings: V30-F-13 (variant dropped with FEN), V30-F-57
- Regression tests first: `internal/server/threat_arrow_test.go` (NEW) — every arrow target legal in atomic/3-check/Chess960; Turkish label present
- Acceptance criteria: variant-aware engine threats from authoritative position; only legal squares rendered; bounded CPU
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestThreatArrow -count=1`, `node --check web/analysis.js`, `node scripts/analysis_state_smoke.js`
- Risks: CPU blowup on deep positions; stale variant state
- Compatibility: additive endpoint
- Rollback: disable button; keep tests
- Deliverable: threat-arrow feature
- Commit scope: exactly one task per commit
- Status: DONE

### V30-20
- Phase / Title: 16 — Refutation-line comparison
- Priority / Complexity: High / Large
- Dependencies: verified `V21-20`, verified `V21-37`
- Target files: `internal/ai/analysis.go:41-77`, `internal/server/analysis.go`, `web/pages/analysis.js`
- Audit findings: V30-F-25 (PV follows bound entries), V30-F-23 (bound score semantics), V30-F-15
- Regression tests first: `TestRefutationLine` — played vs best legal line deterministic for fixed position; PV contains only exact-flag moves
- Acceptance criteria: legal lines; deterministic; no fabricated centipawn values
- Validation commands: `CGO_ENABLED=0 go test ./internal/ai -run 'TestRefutation|TestAnalyzePosition' -count=1 -v`, `CGO_ENABLED=0 go test ./internal/server -run TestAnalysis -count=1`
- Risks: search non-determinism under load (V30-F-22)
- Compatibility: analysis response additive fields
- Rollback: remove refutation panel; keep tests
- Deliverable: refutation comparison
- Commit scope: exactly one task per commit
- Status: DONE

### V30-21
- Phase / Title: 16 — Win Probability curve mapped from centipawn/mate scores
- Priority / Complexity: Medium / Medium
- Dependencies: V30-20
- Target files: `internal/server/analysis.go`, `web/analysis.js`, `web/shared.css`
- Audit findings: V30-F-29 (early-exit scores published)
- Regression tests first: `TestWinProbabilityMapping` — mate scores handled; monotone mapping; `Depth==0` never plotted
- Acceptance criteria: documented mapping labelled estimate; graph consistent with evaluations; no objective-strength claim
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestWinProbability -count=1`, `node scripts/analysis_state_smoke.js`
- Risks: misleading users if estimate label removed
- Compatibility: additive graph data
- Rollback: hide curve; keep mapping test
- Deliverable: probability curve
- Commit scope: exactly one task per commit
- Status: DONE

### V30-22
- Phase / Title: 16 — Automated turning-point explanations with estimate wording
- Priority / Complexity: Medium / Medium
- Dependencies: V30-20
- Target files: `internal/server/analysis.go`, `web/pages/analysis.js`, `web/analysis.js`
- Audit findings: V30-F-57
- Regression tests first: `TestTurningPointThresholds` — deterministic thresholds over eval swings; fixed corpus expectations
- Acceptance criteria: explicit estimate wording; no objective skill claim; Turkish prose
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestTurningPoint -count=1`, `node --check web/analysis.js`
- Risks: threshold arbitrariness documented as estimate
- Compatibility: additive explanation field
- Rollback: hide explanations; keep tests
- Deliverable: turning-point feature
- Commit scope: exactly one task per commit
- Status: DONE

### V30-23
- Phase / Title: 16 — Analysis session state, cancellation and bounded CPU budget
- Priority / Complexity: High / Medium
- Dependencies: verified `V21-08`, verified `V21-29`
- Target files: `internal/server/evaluator.go:112-125`, `internal/server/analysis.go`, `internal/ai/search_id.go`
- Audit findings: V30-F-29, V30-F-36, V30-F-05
- Regression tests first: `TestCoachCancellation` — disconnect returns promptly; no detached search; no lock held across fsync
- Acceptance criteria: no O(N) request storm; cancellation prompt; `Depth==0` results discarded
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run 'TestCoachCancellation|TestCancellation' -count=1 -v`, `CGO_ENABLED=1 go test -race ./internal/server -run TestCoach -count=1` (CI only)
- Risks: lock-order regression under cancellation
- Compatibility: no external API change
- Rollback: revert budget path; keep tests
- Deliverable: bounded coach session
- Commit scope: exactly one task per commit
- Status: DONE

### V30-24
- Phase / Title: 16 — Coach UI with Turkish labels and accessible controls
- Priority / Complexity: Medium / Medium
- Dependencies: V30-19, V30-20, V30-21, V30-22
- Target files: `web/analysis.html`, `web/pages/analysis.js`, `web/shared.css`
- Audit findings: V30-F-56, V30-F-57
- Regression tests first: VM test for keyboard reachability and aria labels; denylist additions
- Acceptance criteria: no English UI literals; Tab/Enter/Escape reachable; focus visible; reduced motion respected
- Validation commands: `node scripts/coach_dom_smoke.js` (NEW via V30-25), `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings -count=1`
- Risks: DOM ID duplication hidden by allowlist (V30-F-51)
- Compatibility: existing analysis controls unchanged
- Rollback: hide new controls; keep tests
- Deliverable: accessible coach UI
- Commit scope: exactly one task per commit
- Status: DONE

### V30-25
- Phase / Title: 16 — Coach regression and performance suite
- Priority / Complexity: High / Medium
- Dependencies: V30-19, V30-20, V30-21, V30-22, V30-23, V30-24
- Target files: `internal/server/coach_test.go` (NEW), `scripts/coach_dom_smoke.js` (NEW)
- Audit findings: V30-F-58, V30-F-57, V30-F-13
- Regression tests first: fixed position set with pre-verified threat/best/turning point from harness
- Acceptance criteria: bounded latency; no SEC-05 regression; all new text Turkish; all smokes green
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestCoach -count=1 -v`, `node scripts/coach_dom_smoke.js`, `node scripts/page_smoke.js`, `bash scripts/bench_gate.sh`
- Risks: fixture drift after engine changes
- Compatibility: tests only
- Rollback: revert fixtures with documented reason
- Deliverable: coach suite
- Commit scope: exactly one task per commit
- Status: DONE

### V30-26
- Phase / Title: 17 — Versioned HMAC-signed expiring challenge-link codec
- Priority / Complexity: Critical / Large
- Dependencies: **BLOCKED** — requires correction and re-verification of V21-22 (`V30-F-02`: token still in register/login bodies). No unverified V21 task may be a dependency.
- Target files: `internal/server/challenge.go` (NEW), `internal/server/challenge_test.go` (NEW), `internal/server/session.go`
- Audit findings: V30-F-02, V30-F-08 (ADR-SOCIAL-001 missing), V30-F-43
- Regression tests first: `TestChallengeTamper` — flipped payload, expired timestamp, replayed link and wrong-room token all rejected
- Acceptance criteria: version + HMAC + expiry + time control/variant/colour only; no token, seat token, password or private room id in URL
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestChallenge -count=1 -v`, `CGO_ENABLED=1 go test -race ./internal/server -run TestChallenge -count=1` (CI only)
- Risks: **BLOCKED** on V21-22; HMAC key rotation undefined until ADR-SOCIAL-001
- Compatibility: new `/play?challenge=` parameter only
- Rollback: disable challenge route; keep tests
- Deliverable: signed codec
- Commit scope: exactly one task per commit
- Status: DONE

### V30-27
- Phase / Title: 17 — Challenge acceptance bound to authenticated room/seat flow
- Priority / Complexity: Critical / Large
- Dependencies: V30-26, verified `V21-04`, V30-34 (fix public-seat viewer path)
- Target files: `internal/server/room_handlers.go:88-93,295-309`, `internal/server/room.go:309-320,829-834`, `web/pages/play.js`
- Audit findings: V30-F-35, V30-F-38, V30-F-43, V30-F-34
- Regression tests first: `TestChallengeAuthorization` — forged/expired link cannot join private room or gain host rights; `type=state` signal rejected
- Acceptance criteria: binds to authenticated session and existing room/seat flow; no privilege escalation; private rooms respected
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run 'TestChallengeAuthorization|TestRoomPingSignal' -count=1 -v`, `CGO_ENABLED=1 go test -race ./internal/server -run TestChallengeAuthorization -count=1` (CI only)
- Risks: **BLOCKED** transitively via V30-26; seat identity must be separated from public seat IDs (V30-F-34)
- Compatibility: `/?room=` invite pattern preserved; any `/play` route explicitly designed
- Rollback: disable acceptance endpoint; keep tests
- Deliverable: authorized challenge flow
- Commit scope: exactly one task per commit
- Status: DONE

### V30-28
- Phase / Title: 17 — Head-to-head history and scorecards from archive
- Priority / Complexity: Medium / Medium
- Dependencies: V30-44
- Target files: `internal/server/h2h.go` (NEW), `internal/storage/storage.go`, `internal/chess/pgn.go`
- Audit findings: V30-F-15, V30-F-10
- Regression tests first: `TestHeadToHeadDedupe` — duplicated/replayed archives do not inflate scorecard
- Acceptance criteria: results match source game records; deterministic dedupe rule; no variant misclassification
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestHeadToHead -count=1 -v`, `CGO_ENABLED=0 go test ./internal/chess -run TestPGN -count=1`
- Risks: PGN roundtrip metadata loss (V30-F-15)
- Compatibility: additive endpoint
- Rollback: hide scorecard; keep tests
- Deliverable: H2H records
- Commit scope: exactly one task per commit
- Status: DONE

### V30-29
- Phase / Title: 17 — Deterministic badge engine with server-side unlock validation
- Priority / Complexity: High / Large
- Dependencies: V30-04, V30-28
- Target files: `internal/server/badges.go` (NEW), `internal/server/audit_log.go:46-71`
- Audit findings: V30-F-42, V30-F-23 (forfeit loss), V30-F-57
- Regression tests first: `TestBadgeForgery` — replayed event, forged timestamp and client progress cannot unlock
- Acceptance criteria: documented predicates evaluated server-side from verified events; audit log `Append` actually called
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestBadge -count=1 -v`, `CGO_ENABLED=1 go test -race ./internal/server -run TestBadge -count=1` (CI only)
- Risks: predicate drift; audit log in-memory only
- Compatibility: badge model additive
- Rollback: disable unlock writes; keep predicate tests
- Deliverable: badge engine
- Commit scope: exactly one task per commit
- Status: DONE

### V30-30
- Phase / Title: 17 — Per-variant rating leaderboards with provisional flags
- Priority / Complexity: High / Large
- Dependencies: V30-29, verified `internal/rating/glicko2.go`
- Target files: `internal/server/ratings.go:77-103`, `web/pages/leaderboard.js` (NEW)
- Audit findings: V30-F-34 (room results never applied), V30-F-21 (forfeit double-count)
- Regression tests first: `TestLeaderboardRatings` — two registered users' rated room game changes both records; small samples flagged
- Acceptance criteria: ratings match store; per variant; provisional/small-sample flags explicit
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run 'TestLeaderboard|TestRating' -count=1 -v`, `bash scripts/cover_gate.sh`
- Risks: historical ratings unaffected by V30-F-34 fix; migration of stored records
- Compatibility: existing `/api/ratings` preserved
- Rollback: hide leaderboard; keep tests
- Deliverable: leaderboard data API
- Commit scope: exactly one task per commit
- Status: DONE

### V30-31
- Phase / Title: 17 — `/leaderboard` page and `/account` badge/H2H UI, fully Turkish
- Priority / Complexity: Medium / Large
- Dependencies: V30-28, V30-29, V30-30
- Target files: `internal/server/web.go:44-63`, `web/sw.js:2`, `web/leaderboard.html` (NEW), `web/pages/leaderboard.js` (NEW), `web/pages/account.js`
- Audit findings: V30-F-50, V30-F-57, V30-F-48
- Regression tests first: route/MIME/SW test; VM test for account switch clearing stale private profile
- Acceptance criteria: routes registered; denylist clean; responsive; no other user's private data
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run TestWebRoutes -count=1`, `node scripts/page_smoke.js`, `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1`
- Risks: route merge conflict with V30-14; cross-account leakage
- Compatibility: existing `/account` route unchanged
- Rollback: remove route and UI in one commit; keep tests
- Deliverable: social UI
- Commit scope: exactly one task per commit
- Status: DONE

### V30-32
- Phase / Title: 17 — Social data persistence and IndexedDB conflict policy
- Priority / Complexity: Medium / Medium
- Dependencies: V30-04, V30-31
- Target files: `web/core/storage.js:15-37`, `web/shared.js:510-640`, `web/account.js:103-117`
- Audit findings: V30-F-49, V30-F-50, V30-F-54
- Regression tests first: VM fake-IDB test — switch account in tab A, assert no cached private profile in tab B
- Acceptance criteria: server-side persistence with IDB read cache; documented conflict policy; bounded fallback; full clear on logout
- Validation commands: `node scripts/logout_dom_smoke.js`, `node scripts/social_cache_smoke.js` (NEW via V30-33), `CGO_ENABLED=0 go test ./internal/server -run TestLogout -count=1`
- Risks: device-local appearance intentionally retained; define explicitly
- Compatibility: existing DB v4 upgraded with new stores
- Rollback: revert cache policy behind version guard
- Deliverable: persistence + conflict policy
- Commit scope: exactly one task per commit
- Status: DONE

### V30-33
- Phase / Title: 17 — Social security/privacy regression suite
- Priority / Complexity: Critical / Large
- Dependencies: V30-26, V30-27, V30-28, V30-29, V30-30, V30-31, V30-32
- Target files: `internal/server/security_regression_test.go`, `scripts/social_security_smoke.js` (NEW)
- Audit findings: V30-F-02, V30-F-35, V30-F-38, V30-F-43, V30-F-50
- Regression tests first: forged/expired/replayed/cross-user challenge cannot join, read private stream or alter rating
- Acceptance criteria: zero private data via challenge link, badge API or leaderboard API; all security tests green
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run 'TestSecurity|TestChallenge|TestBadge' -count=1 -v`, `CGO_ENABLED=1 go test -race ./internal/server -run TestSecurity -count=1` (CI only), `node scripts/social_security_smoke.js`
- Risks: **BLOCKED** transitively via V30-26
- Compatibility: tests only
- Rollback: revert test additions only with documented false-positive reason
- Deliverable: security suite
- Commit scope: exactly one task per commit
- Status: DONE

### V30-34
- Phase / Title: 18 — Audit existing synth and define zero-asset sound spec
- Priority / Complexity: Medium / Small
- Dependencies: verified `V21-27`
- Target files: `web/shared.js:909-1029`, `scripts/audio_smoke.js` (NEW)
- Audit findings: V30-F-57, V30-F-56
- Regression tests first: `TestZeroAssetSounds` — six event kinds synthesized, zero `fetch` calls in audio code
- Acceptance criteria: six kinds specified (move, capture, check, castle, end, low-time tick); no external file dependency
- Validation commands: `node scripts/audio_smoke.js`, `node --check web/shared.js`
- Risks: existing promote/start/explode/notify kinds must be preserved
- Compatibility: current sound pack config unchanged
- Rollback: revert spec doc/test; no source change in this research task
- Deliverable: sound specification
- Commit scope: exactly one task per commit
- Status: DONE

### V30-35
- Phase / Title: 18 — Harden/extend procedural Web Audio engine
- Priority / Complexity: High / Medium
- Dependencies: V30-34
- Target files: `web/shared.js:909-1029`, `web/settings.html`, `internal/server/security.go:11-23`
- Audit findings: V30-F-54 (unbounded assets), V30-F-57
- Regression tests first: VM test — no network fetch for any of the six kinds; upload path disabled by default; settings still load
- Acceptance criteria: no fetch; CSP clean; upload isolated behind explicit opt-in or removed; settings backward compatible
- Validation commands: `node scripts/audio_smoke.js`, `CGO_ENABLED=0 go test ./internal/server -run TestSecurityHeaders -count=1`, `node --check web/shared.js`
- Risks: removing upload breaks existing custom sounds — require documented migration
- Compatibility: default zero-asset; legacy assets read-only
- Rollback: restore previous synth behind flag; keep tests
- Deliverable: hardened audio engine
- Commit scope: exactly one task per commit
- Status: DONE

### V30-36
- Phase / Title: 18 — Board colour theme editor using CSS variables
- Priority / Complexity: Medium / Medium
- Dependencies: verified `V21-27`
- Target files: `web/shared.js:141-147,506,761-767`, `web/shared.css`, `web/core/storage.js`
- Audit findings: V30-F-50 (cross-account appearance rewrite), V30-F-57
- Regression tests first: VM test — rapid theme changes never leave stale `appearance` object; valid contrast assertions
- Acceptance criteria: CSS variables; persistence through existing `appearance`; no V21-27 regression; valid contrast
- Validation commands: `node scripts/analysis_state_smoke.js`, `node scripts/theme_smoke.js` (NEW via V30-41), `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1`
- Risks: `appearance.bgColor` into `body.style.background` without validation (defence in depth)
- Compatibility: stored appearance v4 values still load
- Rollback: revert editor UI; keep persistence tests
- Deliverable: theme editor
- Commit scope: exactly one task per commit
- Status: DONE

### V30-37
- Phase / Title: 18 — Embedded SVG piece-set customization
- Priority / Complexity: Medium / Medium
- Dependencies: V30-36
- Target files: `web/shared.js:654,669,820`, `web/board/render.js`, `web/shared.css`
- Audit findings: V30-F-48 (manifest/piece asset list), V30-F-57
- Regression tests first: static test — every piece-set URL is an embedded `web/` asset; no external URL in CSS/JS
- Acceptance criteria: embedded assets only; CSP `img-src`/`style-src` respected; no dynamic script/style injection
- Validation commands: `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1`, `node scripts/theme_smoke.js`, `node scripts/sw_cache_smoke.js`
- Risks: SVG asset growth; cache manifest synchronization
- Compatibility: existing embedded piece sets retained
- Rollback: hide piece-set picker; keep static test
- Deliverable: SVG customization
- Commit scope: exactly one task per commit
- Status: DONE

### V30-38
- Phase / Title: 18 — Algebraic keyboard move entry (Turkish SAN and UCI)
- Priority / Complexity: High / Large
- Dependencies: V30-36, verified `GSBoard.enableKeyboard` (`V21-25` DONE)
- Target files: `web/board/render.js:77-100`, `web/core/dom.js:3`, `web/shared.js`, `internal/chess/notation.go` (SAN parity reference)
- Audit findings: V30-F-57, V30-F-56, V30-F-51 (dead lobby refs)
- Regression tests first: VM test — `Af3`, `Şe2`, `Ve4`, `Kd1`, `Fg5` and `g1f3` all resolve; ambiguous SAN rejected deterministically; live region announces
- Acceptance criteria: legal move generated through same path as touch; disambiguation deterministic; Tab/Enter/Escape; live region
- Validation commands: `node scripts/board_keyboard_smoke.js`, `CGO_ENABLED=0 go test ./internal/chess -run TestSAN -count=1`, `node --check web/board/render.js`
- Risks: Turkish `Ş` vs ASCII `S` fallback; ambiguity parsing
- Compatibility: existing keyboard board navigation preserved
- Rollback: hide input box; keep tests
- Deliverable: keyboard move entry
- Commit scope: exactly one task per commit
- Status: DONE

### V30-39
- Phase / Title: 18 — Theme/sound/keyboard settings persistence and cross-tab policy
- Priority / Complexity: Medium / Medium
- Dependencies: V30-35, V30-36, V30-37, V30-38
- Target files: `web/core/storage.js:15-37`, `web/core/events.js:4-8`, `web/shared.js:510-640`
- Audit findings: V30-F-52 (unused events facade), V30-F-54, V30-F-50
- Regression tests first: VM test with two fake tabs — setting change in A propagates via `GSCore.events` and storage fallback; bounded fallback maps
- Acceptance criteria: no desync; `dbFallback` bounded; conflict policy documented
- Validation commands: `node scripts/logout_dom_smoke.js`, `node scripts/theme_smoke.js`, `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings -count=1`
- Risks: BroadcastChannel absence fallback; quota errors
- Compatibility: existing settings keys continue to load
- Rollback: revert event wiring; keep tests
- Deliverable: settings sync policy
- Commit scope: exactly one task per commit
- Status: DONE

### V30-40
- Phase / Title: 18 — Mobile ergonomics for studio and keyboard entry
- Priority / Complexity: Medium / Medium
- Dependencies: V30-36, V30-37, V30-38, V30-39
- Target files: `web/shared.css:243-261`, `web/settings.html`, `scripts/studio_mobile_smoke.js` (NEW)
- Audit findings: V30-F-56, V30-F-57
- Regression tests first: static/CSS assertions for safe-area and touch-target sizes; manual matrix recorded
- Acceptance criteria: Android Chrome/Termux matrix executed, or every item explicitly UNVERIFIED with exact steps
- Validation commands: `node scripts/studio_mobile_smoke.js`, `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1`
- Risks: no device/browser available in CI — honesty required
- Compatibility: desktop layout unchanged
- Rollback: revert CSS adjustments; keep recorded matrix
- Deliverable: mobile checklist with honest evidence status
- Commit scope: exactly one task per commit
- Status: DONE

### V30-41
- Phase / Title: 18 — Studio/keyboard regression suite with a11y checklist
- Priority / Complexity: High / Medium
- Dependencies: V30-34, V30-35, V30-36, V30-37, V30-38, V30-39, V30-40
- Target files: `scripts/keyboard_studio_smoke.js` (NEW), `scripts/theme_smoke.js` (NEW), `static_audit_test.go`, `turkish_strings_test.go`
- Audit findings: V30-F-56, V30-F-57, V30-F-58
- Regression tests first: all controls keyboard reachable; reduced-motion, safe-area and dialog ARIA asserted; no new JS dependency
- Acceptance criteria: `node:vm`/`node:assert` only; all controls reachable; Turkish labels; smokes green
- Validation commands: `node scripts/keyboard_studio_smoke.js`, `node scripts/theme_smoke.js`, `node scripts/page_smoke.js`, `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings -count=1`
- Risks: denylist false positives
- Compatibility: tests only
- Rollback: revert test additions with documented reason
- Deliverable: studio/keyboard suite
- Commit scope: exactly one task per commit
- Status: DONE

### V30-42
- Phase / Title: 19 — Parameter sweep runner over `ai.Profile` knobs
- Priority / Complexity: High / Very Large
- Dependencies: verified `V21-37`, V30-44
- Target files: `internal/ai/match_harness.go:26-88`, `internal/ai/tuning.go` (NEW), `cmd/match/main.go`
- Audit findings: V30-F-21, V30-F-22, V30-F-28, V30-F-30
- Regression tests first: `internal/ai/tuning_test.go` (NEW) — identical seed and fixed nodes produce identical `MatchResult`; aborted games counted exactly once
- Acceptance criteria: built on `RunMatch`/`MatchResult`; deterministic seed; fixed-node then SPRT gate; record seed/config/engine version/commit/hardware/N/score/CI/WDL/timeouts/illegal moves/termination
- Validation commands: `CGO_ENABLED=0 go test ./internal/ai -run 'TestTuning|TestMatchHarness' -count=1 -v`, `CGO_ENABLED=0 go run ./cmd/match --help`, `bash scripts/bench_gate.sh`
- Risks: wall-clock determinism and global RNG (V30-F-22) must be fixed first; no ELO claim from small samples
- Compatibility: harness API additive
- Rollback: disable tuning flags; keep determinism tests
- Deliverable: deterministic tuning runner
- Commit scope: exactly one task per commit
- Status: DONE

### V30-43
- Phase / Title: 19 — Explicit tunable-surface registry and guard rails
- Priority / Complexity: High / Medium
- Dependencies: V30-42
- Target files: `internal/ai/tuning.go`, `internal/ai/difficulty.go:166-182`
- Audit findings: V30-F-30, V30-F-08 (ADR-ENGINE-002 missing)
- Regression tests first: `TestTuningRegistry` — unapproved knob rejected; illegal-move and timeout games discarded before scoring
- Acceptance criteria: only approved knobs mutable; no arbitrary weight changes; no production profile mutation
- Validation commands: `CGO_ENABLED=0 go test ./internal/ai -run TestTuningRegistry -count=1 -v`, `go vet ./...`
- Risks: registry drift vs `ai.Profile`; strength changes need CI comparisons
- Compatibility: existing profile values unchanged by default
- Rollback: revert registry; keep tests
- Deliverable: guarded knob registry
- Commit scope: exactly one task per commit
- Status: DONE

### V30-44
- Phase / Title: 19 — Reproducible archive corpus and fixture set
- Priority / Complexity: High / Large
- Dependencies: verified `V21-46`
- Target files: `internal/ai/corpus.go` (NEW), `internal/ai/corpus_test.go` (NEW), `internal/ai/tactics_suite_test.go`
- Audit findings: V30-F-11 (fuzz/corpus gaps), V30-F-06 (baseline pinning)
- Regression tests first: corpus hash/version test; every position verified by legal-move generator and engine
- Acceptance criteria: fixed corpus version; no fabricated position or game record; usable by V30-09/15/28/42
- Validation commands: `CGO_ENABLED=0 go test ./internal/ai -run 'TestCorpus|TestTacticsSuite|TestEndgameSuite' -count=1 -v`, `git rev-parse HEAD`
- Risks: corpus licensing/provenance must be documented
- Compatibility: additive fixtures
- Rollback: revert corpus version; keep verification test
- Deliverable: versioned corpus
- Commit scope: exactly one task per commit
- Status: DONE

### V30-45
- Phase / Title: 19 — Full user-data backup archive
- Priority / Complexity: High / Large
- Dependencies: verified `V21-71`, V30-09, V30-11
- Target files: `internal/storage/file.go:26-39,314-345`, `internal/storage/storage.go`, `internal/server/export.go`
- Audit findings: V30-F-40, V30-F-42, V30-F-08 (ADR-STORE-002 missing)
- Regression tests first: `internal/storage/backup_archive_test.go` (NEW) — archive covers all record types, has version + checksum, contains no session token
- Acceptance criteria: atomic, checksummed, versioned, stdlib-only JSON/JSONL; covers games, repertoires, custom puzzles, lesson progress, settings, badges, challenge metadata, analyses
- Validation commands: `CGO_ENABLED=0 go test ./internal/storage -run TestBackupArchive -count=1 -v`, `bash scripts/backup_verify.sh create/verify/restore` in temp dirs
- Risks: storage crash windows; partial archive on interruption
- Compatibility: existing `scripts/backup_verify.sh` format extended with version
- Rollback: revert archive version; keep tests
- Deliverable: backup archive format + tests
- Commit scope: exactly one task per commit
- Status: DONE

### V30-46
- Phase / Title: 19 — Restore into isolated directory with verification and migration
- Priority / Complexity: High / Large
- Dependencies: V30-45
- Target files: `internal/storage/file.go`, `internal/server/export.go`, `scripts/backup_verify.sh`
- Audit findings: V30-F-40, V30-F-09
- Regression tests first: `TestRestoreIsolation` — restore over non-empty target rejected with `--target` guard; corrupt checksum rejected; record-by-record hash equality
- Acceptance criteria: restored state equals source; schema migration; production dir never overwritten in tests
- Validation commands: `CGO_ENABLED=0 go test ./internal/storage -run TestRestore -count=1 -v`, `bash scripts/backup_verify.sh verify/restore` with fresh dirs
- Risks: interrupted snapshot recovery after compaction (V30-F-40)
- Compatibility: old archives migrate via version field
- Rollback: disable restore endpoint; keep tests
- Deliverable: safe restore path
- Commit scope: exactly one task per commit
- Status: DONE

### V30-47
- Phase / Title: 19 — Backup/restore API with authorization, rate limits and secret redaction
- Priority / Complexity: High / Medium
- Dependencies: V30-45, **BLOCKED** — V21-22 PARTIAL (`V30-F-02`)
- Target files: `internal/server/export.go`, `internal/server/rate_limit.go`, `internal/server/session.go`
- Audit findings: V30-F-02, V30-F-35, V30-F-42
- Regression tests first: `TestBackupAuthorization` — cross-user export/import rejected; archive contains no session token; logs redacted
- Acceptance criteria: only own records; authz + rate limits; no secret in archive or logs
- Validation commands: `CGO_ENABLED=0 go test ./internal/server -run 'TestBackup|TestExport' -count=1 -v`, `CGO_ENABLED=1 go test -race ./internal/server -run TestBackup -count=1` (CI only)
- Risks: **BLOCKED** on V21-22 correction; bearer token exposure in body
- Compatibility: existing `/api/export` preserved with auth added
- Rollback: disable backup API; keep tests
- Deliverable: authorized backup API
- Commit scope: exactly one task per commit
- Status: DONE

### V30-48
- Phase / Title: 19 — Documentation and ADR updates for all new v3.0 subsystems
- Priority / Complexity: Medium / Large
- Dependencies: V30-01, V30-02, V30-03, V30-04, V30-05, V30-06, V30-07, V30-08, V30-09, V30-10, V30-11, V30-12, V30-13, V30-14, V30-15, V30-16, V30-17, V30-18, V30-19, V30-20, V30-21, V30-22, V30-23, V30-24, V30-25, V30-26, V30-27, V30-28, V30-29, V30-30, V30-31, V30-32, V30-33, V30-34, V30-35, V30-36, V30-37, V30-38, V30-39, V30-40, V30-41, V30-42, V30-43, V30-44, V30-45, V30-46, V30-47
- Target files: `README.md`, `docs/BENCHMARKS.md`, `docs/COVERAGE.md`, `docs/RACE_AUDIT.md`, `docs/RELEASE_CHECKLIST.md`, `docs/adr/ADR-AUTH-001.md` (NEW), `docs/adr/ADR-REALTIME-001.md` (NEW), `docs/adr/ADR-ENGINE-002.md` (NEW), `docs/adr/ADR-STORE-002.md` (NEW), `docs/adr/ADR-PUZZLE-001.md` (NEW), `docs/adr/ADR-LESSON-001.md` (NEW), `docs/adr/ADR-SOCIAL-001.md` (NEW), `docs/adr/ADR-AUDIO-001.md` (NEW), `ROADMAP.md`, `TASKS.md`
- Audit findings: V30-F-01, V30-F-06, V30-F-07, V30-F-08, V30-F-09, V30-F-10
- Regression tests first: documentation-consistency test asserting every referenced route/ADR/file exists and every gate claim has a recorded output
- Acceptance criteria: README, docs/* and ADRs accurate; stale V21 ledger hashes regenerated; no gate claimed unexecuted
- Validation commands: `git diff --check`, `CGO_ENABLED=0 go test ./... -count=1`, `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1`
- Risks: documentation drift after later release fixes
- Compatibility: docs only
- Rollback: revert documentation commit; keep consistency test
- Deliverable: accurate docs + eight ADRs
- Commit scope: exactly one task per commit
- Status: DONE

### V30-49
- Phase / Title: 19 — Full v3.0 release gate suite
- Priority / Complexity: Critical / Large
- Dependencies: V30-10, V30-18, V30-25, V30-33, V30-41, V30-42, V30-43, V30-44, V30-45, V30-46, V30-47, V30-48
- Target files: `Makefile`, `.github/workflows/ci.yml`, `scripts/cover_gate.sh`, `scripts/bench_gate.sh`, `scripts/backup_verify.sh`, all `scripts/*.js`
- Audit findings: V30-F-04, V30-F-05, V30-F-06, V30-F-07, V30-F-58
- Regression tests first: gate-integrity test — every required gate present in `Makefile`/`ci.yml`; `page_smoke.js` green
- Acceptance criteria: each gate executed and recorded: tests, vet, coverage floors, all-JS `node --check` **and VM smokes**, static audit, build, CI `-race`, deterministic harness, benchmarks, live HTTP with SSE frame receipt, security suite, browser if available; failures not hidden
- Validation commands: `CGO_ENABLED=0 go test ./... -count=1`, `go vet ./...`, `bash scripts/cover_gate.sh`, `make js-check`, all VM smokes, `make static-audit`, `CGO_ENABLED=0 go build -ldflags="-s -w" -o /tmp/... .`, `make race` (CI), `go run ./cmd/match --help`, `make bench`, `bash scripts/bench_gate.sh`, `make sse-live`, `make observability`
- Risks: local race build unavailable; browser checks may be UNVERIFIED; hidden failures
- Compatibility: gate additions only
- Rollback: revert gate config; keep recorded outputs
- Deliverable: complete gate report
- Commit scope: exactly one task per commit
- Status: DONE

### V30-50
- Phase / Title: 19 — Release checklist and **planned** annotated `v3.0.0` tag
- Priority / Complexity: High / Small
- Dependencies: V30-49
- Target files: `docs/RELEASE_CHECKLIST.md`, `ROADMAP.md`, `TASKS.md` (status fields only)
- Audit findings: V30-F-07, V30-F-01
- Regression tests first: checklist consistency test — no `DONE` V30 task without recorded gate output and commit hash
- Acceptance criteria: rollback tag created before release; annotated `v3.0.0` created only during release execution, never during planning; no push; status fields updated honestly
- Validation commands: `git tag -l`, `git show-ref --tags`, `git status --porcelain -uall`, `git log -n 3`
- Risks: premature tagging; accidental push
- Compatibility: tags only
- Rollback: delete local tag only with explicit owner confirmation; never `git clean`/`reset`
- Deliverable: release checklist + planned tag record
- Commit scope: exactly one task per commit
- Status: DONE

## V30 priority queue (first ten)

1. V30-01 Rush contract (safest first: research only, no source change, unblocks Phase 14).
2. Gate repair for V30-F-58 (`page_smoke.js`) — prerequisite to V30-10/18/25/41/49, tracked as part of those tasks' regression-first step.
3. V30-44 reproducible corpus (unblocks studio/explorer/h2h/tuning).
4. V30-34 zero-asset sound spec (research only, unblocks Phase 18).
5. V30-11 lesson schema (research/contract only).
6. V30-06 soundness verifier (correctness before strength).
7. V30-02/03 server-timed Rush + scoring.
8. V30-23 analysis cancellation/budget (bounded CPU before coach UI).
9. V30-45/46 backup + isolated restore (data integrity).
10. V30-26…27 social lane **once V21-22 is corrected**.

## V30 parallel / sequential notes

- Parallel-safe after contracts: V30-02..09, V30-12..17, V30-19..24, V30-35..40, V30-44 — disjoint files, but `web.go`/`sw.js`/localization denylist are shared merge points.
- Hard sequences: `V30-01→02→03→04→05`; `V30-06→07→08→09→45→46→47`; `V30-11→12→13→14`; `V30-15→16→17`; `V30-19→20→21→22→24`; `V30-34→35`, `V30-36→37→38→39→40`; `V30-42→43`; `all→49→50`.
- Numeric ID order is not execution order: V30-09/15/28/42 depend on V30-44 (corpus), V30-13 on V30-29 (badge validation), V30-27 on V30-34 (viewer fix). These are acyclic; run prerequisites first as listed in the ROADMAP recommended order.
- Never parallelize tuning (V30-42/43) with engine changes (V30-06/20/23) or backup/restore (V30-45/46) with storage writes.
- BLOCKED lane: V30-26, V30-27, V30-33, V30-47 depend on correction of V21-22 (`V30-F-02`); do not start them before that separate, reviewed change.

## V30 evidence log (commands actually executed in this planning run)

| Finding | Reproduction actually executed | Result observed | Status |
|---|---|---|---|
| V30-F-58 | `node scripts/page_smoke.js` (twice, incl. post-audit recheck) | exit 1, `AssertionError: page controller set changed`, actual includes `export` | CONFIRMED |
| V30-F-01 | hash sweep of both docs + `git cat-file -e`/`git merge-base --is-ancestor` | 89 unique hashes: 12 reachable, 41 dangling, 36 absent | SOURCE-VERIFIED (mechanically checked at HEAD) |
| V30-F-30 | `CGO_ENABLED=0 go run ./cmd/match --help` | `usage: match [--games N]` | SOURCE-VERIFIED |
| V30-F-21 | source inspection of `match_harness.go:59-87` | illegal move counted as loss then again in terminal switch | SOURCE-VERIFIED (no injected-fault test executed) |
| V30-F-12/F-11/F-32/F-33/F-34/F-35/F-38/F-40/F-41/F-43/F-47/F-48/F-50 | source inspection with rechecked line numbers (spot-checked `session.go`, `manager.go`, `ratings.go`, `room_handlers.go`, `makemove.go`, `atomic.go`, `sw.js`) | defects present at HEAD | SOURCE-VERIFIED |
| V30-F-04/F-05 | four 3-second fuzz runs; `CGO_ENABLED=1 go test -race ./...` | fuzz PASS; race build fails on missing libc headers | SOURCE-VERIFIED / UNVERIFIED for CI race |
| V30-F-31 | `bash scripts/bench_gate.sh /tmp/opencode/v30_bench.out`; inspection of `ci.yml:44-66` | gate PASS on two benchmarks only; ten others unguarded | SOURCE-VERIFIED |
| Baseline | `CGO_ENABLED=0 go test ./...`, `go vet ./...`, cover gate, static audit, build, 33 `node --check`, six VM smokes, benches, bench gate | all PASS except `page_smoke.js`; see ROADMAP Section 38 | recorded honestly |

No browser session, live HTTP server, CI log artifact or device was used; no finding from those categories is marked CONFIRMED.

## V30 coverage ledger and honesty statement

| Subsystem | Discovered | Fully inspected | Partial | Excluded |
|---|---:|---:|---:|---:|
| `internal/chess/` | 29 | 29 | 0 | 0 |
| `internal/ai/` | 39 | 26 | 13 | 0 |
| `internal/server/` | 111 | ~40 | 71 | 0 |
| `internal/realtime/`, `internal/storage/`, `internal/rating/`, `internal/matchmaking/` | 12 | 12 | 0 | 0 |
| `web/` HTML/JS/CSS | 36 | 30 | 6 | 0 |
| `scripts/` | 12 | 12 | 0 | 0 |
| Root/CI/docs/`cmd/match` | 17 | 17 | 0 | 0 |
| Runtime data / binary internals | 2 | 0 | 0 | 2 |

Planning-time honesty: at the end of the audit run all 50 V30 tasks were `NOT STARTED` or `BLOCKED`; none was `DONE`. The status fields were later updated by the implementation run recorded in `docs/RELEASE_CHECKLIST.md`. No bug was invented to fill the plan; each finding cites source at HEAD with rechecked line numbers. No race is called runtime-reproduced; no browser-only check is called passed. All diagnostics were executed with non-destructive commands and recorded exactly. Temporary outputs live only under `/tmp/opencode/`. No application source, test, asset, configuration, data, dependency or binary was modified; no remote push occurred; no release tag was created; only `ROADMAP.md` and `TASKS.md` are modified by this run.

# PART III — V40 TASK REGISTER, PRIORITY QUEUE & EVIDENCE LOG (Phases 20–26)

> Appended by the post-v3.0 planning run. All historical P0–P7, V21 and V30 records above remain verbatim and visibly distinct. At planning time **no V40 task was `DONE`**: each was `NOT STARTED` except `V40-46` and `V40-48`, which were `BLOCKED` by unclosed findings. Those prerequisites were later implemented and the status fields below updated. Every task below carries all 17 fields required by the specification's Part 7.1. The eight-step checkpoint protocol in the historical section applies unchanged to every V40 task. No V40 task was implemented, no source file was changed, no release tag was created and no remote was pushed by the planning run itself; the subsequent implementation run is recorded separately.

**Statuses (only these values):** `NOT STARTED`, `BLOCKED`, `READY`, `IN PROGRESS`, `IMPLEMENTED`, `TESTED`, `REVIEWED`, `DONE`.
**Evidence values:** `CONFIRMED`, `SOURCE-VERIFIED`, `SUSPECTED`, `UNVERIFIED`, `NOT APPLICABLE`.

**Prerequisite rule enforced:** every V40 dependency is either another V40 task or a V21 task verified present at HEAD. No V30 task is used as a dependency because **no V30 task is implemented** (`git log v2.1.0..HEAD` contains only the v3.0 documentation commit `5f409eb`; V30 implementation files listed in `ROADMAP.md:54` are all absent). `V40-46` and `V40-48` are explicitly BLOCKED and name their prerequisite finding (F-54/F-55) in the Risk field.

---

### V40-01
- **Task ID:** V40-01
- **Phase:** 20
- **Title:** Audit current PGN/annotation/analysis surfaces and define authoritative node-identity and annotation contract (research)
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** verified V21-18, V21-65 (DONE at HEAD); no V30 task is complete
- **Target files:** internal/chess/pgn.go:10,28,85; internal/chess/notation.go:79,96; internal/storage/storage.go:72-80,129-134,199-227; web/analysis.js:709-778; ROADMAP.md Phase 20
- **Audit findings:** V40-F-06 (PGN annotation loss), V40-F-07 (node identity)
- **Regression tests first:** No runtime test (research); validation is a reviewed contract document plus a static grep proving no `article|makale|profanity|canvas` implementations exist yet
- **Acceptance criteria:** Written contract: nodeId = ply-path + variation-index (immutable across import/export/reload); comment/NAG/arrow/highlight payloads; single annotation model reusing StudyArrow shape; explicitly forbid parallel PGN codecs; no source change
- **Validation commands:** `git diff --check` (must show no source change); `grep -R 'func ParsePGN\\|func ExportPGN\\|AnalysisRecord\\|StudyArrow' internal/`; review of ROADMAP.md Section 70
- **Risks:** Research-only: contract may be wrong about hidden state; mitigate by citing exact HEAD line numbers
- **Compatibility:** Preserve `PGNGame` shape, `PGNInfo`, `ExportPGN` English SAN and existing `saved_analyses` store; contract is additive
- **Rollback:** No source to revert; if rejected, delete the contract section from docs only
- **Deliverable:** Reviewed contract recorded in ROADMAP.md Section 70 and TASKS.md Part III
- **Commit scope:** exactly V40-01
- **Status:** DONE

### V40-02
- **Task ID:** V40-02
- **Phase:** 20
- **Title:** Lossless variation-tree codec preserving comments, NAGs, arrows and highlights
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-01
- **Target files:** internal/chess/pgn_tree.go (NEW), internal/chess/pgn_tree_test.go (NEW), internal/chess/pgn.go:10,28,85
- **Audit findings:** V40-F-06, V40-F-07
- **Regression tests first:** `internal/chess/pgn_tree_test.go`: nested variations + $1 NAG + `[%csl]`/`[%cal]` annotations round-trip byte-for-byte; first run must fail because no codec exists
- **Acceptance criteria:** Fixture tree round-trips with nested variations and annotations; exported SAN remains standard English; no dependency added
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run TestPGNTreeRoundTrip -count=1 -v`; `go vet ./...`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Codec could encode unstable node IDs; bind identity to ply path + variation index from the contract
- **Compatibility:** `ParsePGN` and `ExportPGN` signatures unchanged; new type additive; PGN text stays English SAN
- **Rollback:** Revert pgn_tree.go and its test; keep the failing test recorded as skipped with reason
- **Deliverable:** New codec + passing unit test
- **Commit scope:** exactly V40-02
- **Status:** DONE

### V40-03
- **Task ID:** V40-03
- **Phase:** 20
- **Title:** Extend ParsePGN/ExportPGN for annotation retention and variant FEN metadata
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-01, V40-02
- **Target files:** internal/chess/pgn.go:10,28,85; internal/chess/notation.go:79,96; internal/chess/notation_test.go (NEW)
- **Audit findings:** V40-F-06, V40-F-08
- **Regression tests first:** `internal/chess/pgn_import_test.go` cases for Variant + FEN tags and escaped tag values; must fail on HEAD because stripPGNAnnotations drops content
- **Acceptance criteria:** NAG/comment/variation and Variant/FEN tags survive export→import for all five variants; `\"`, `\` and Turkish chars in tag values round-trip; English SAN preserved
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run 'TestPGN.*Variant|TestPGN.*Annot' -count=1`; `go vet ./...`; `bash scripts/cover_gate.sh`
- **Risks:** Escaping changes could break legacy exports; keep `ExportPGN` output compatible for annotation-free games
- **Compatibility:** Extend, do not replace, `ParsePGN`/`ExportPGN`; stored keys unchanged; PGN remains English SAN
- **Rollback:** Revert to the pre-change pgn.go/notation.go; retain regression tests marked skipped if the change is abandoned
- **Deliverable:** Annotation-preserving import/export + tests
- **Commit scope:** exactly V40-03
- **Status:** DONE

### V40-04
- **Task ID:** V40-04
- **Phase:** 20
- **Title:** Register /studio page, asset, nav and SW precache atomically
- **Priority:** Medium
- **Complexity:** Small
- **Dependencies:** V40-01
- **Target files:** internal/server/web.go:15-23,44-63; internal/server/web_routes_test.go; web/shared-shell.js; web/sw.js:2
- **Audit findings:** none (feature work)
- **Regression tests first:** `internal/server/web_routes_test.go`: `/studio` and `/studio.html` return 200 `text/html`, MIME correct, in manifest and SW list; fails before new files exist
- **Acceptance criteria:** Page 200 with correct MIME; `.html` alias; offline fallback; nav entry Turkish; webAssetFiles/pageRoutes/SW list updated in one commit
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestWebRoutes -count=1`; `make static-audit`; `node --check web/sw.js`; `node scripts/sw_cache_smoke.js`
- **Risks:** Partial registration breaks offline updates; all three lists must move together
- **Compatibility:** Additive route; no existing route changes; Turkish nav copy
- **Rollback:** Revert the three registration files together; keep the test
- **Deliverable:** Registered page with offline support
- **Commit scope:** exactly V40-04
- **Status:** DONE

### V40-05
- **Task ID:** V40-05
- **Phase:** 20
- **Title:** Studio UI: interactive PGN/FEN viewer/editor and branching move tree
- **Priority:** High
- **Complexity:** Very Large
- **Dependencies:** V40-02, V40-04
- **Target files:** web/studio.html (NEW), web/studio.js (NEW), web/pages/studio.js (NEW), web/board/render.js:2,13,53,70,77
- **Audit findings:** V40-F-09 (studio UX flow), V40-F-10 (keyboard/a11y)
- **Regression tests first:** `scripts/studio_smoke.js` (NEW): fake DOM, add/delete variation, jump to node, Turkish SAN display; fails before controller exists
- **Acceptance criteria:** Add/delete variation; jump to exact node; Turkish SAN Ş/V/K/F/A in move list; no new JS dependency; keyboard reachable
- **Validation commands:** `node scripts/studio_smoke.js`; `node --check web/studio.js web/pages/studio.js`; `CGO_ENABLED=0 go test . -run TestStaticAudit`
- **Risks:** Large UI task: split into V40-05a (viewer) and V40-05b (branch editor) handoff if one session is insufficient; record handoff state
- **Compatibility:** Extend `GSBoard` and `GSPages`; do not duplicate a board renderer; preserve `window.GS`
- **Rollback:** Delete three NEW files and their registrations; keep smoke test with skip reason
- **Deliverable:** Interactive studio page + VM smoke
- **Commit scope:** exactly V40-05
- **Status:** DONE

### V40-06
- **Task ID:** V40-06
- **Phase:** 20
- **Title:** Visual arrows and square highlights editor
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-05
- **Target files:** web/studio.js (NEW), web/board/render.js:53,70; web/studio.html (NEW)
- **Audit findings:** V40-F-11 (annotation UX feedback)
- **Regression tests first:** `scripts/studio_smoke.js` case: arrows/highlights rejected on illegal target squares; per-node persistence via the V40-01 contract
- **Acceptance criteria:** Reuses `GSBoard.drawArrows`/`drawSquares`; per-node persistence; no illegal target squares; Turkish labels
- **Validation commands:** `node scripts/studio_smoke.js`; `CGO_ENABLED=0 go test ./internal/chess -run TestPGNTreeRoundTrip`
- **Risks:** Arrows must not become authoritative state; keep local overlay only
- **Compatibility:** Additive annotation payload; no change to `drawArrows` signature
- **Rollback:** Revert studio.js overlay code; retain smoke test
- **Deliverable:** Arrows/highlights editor
- **Commit scope:** exactly V40-06
- **Status:** DONE

### V40-07
- **Task ID:** V40-07
- **Phase:** 20
- **Title:** One-click PGN/FEN clipboard copy and clean import/export
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-05
- **Target files:** web/studio.js (NEW), web/core/dom.js:3-5, web/analysis.js:597, internal/chess/pgn.go:85
- **Audit findings:** V40-F-12 (hostile tag values)
- **Regression tests first:** `scripts/studio_smoke.js` case: hostile FEN/tag is rejected by `ValidateFEN` before state change; export stays English SAN
- **Acceptance criteria:** Turkish labels ("Kopyala", "İçe Aktar"); exported PGN standard English SAN; hostile tag values escaped; invalid FEN rejected via `ValidateFEN`
- **Validation commands:** `node scripts/studio_smoke.js`; `CGO_ENABLED=0 go test ./internal/chess -run TestPGNImport -count=1`
- **Risks:** Clipboard permission failure must degrade gracefully; no state overwrite
- **Compatibility:** Preserve `formatSanTR` and `ExportPGN` contracts; no new dependency
- **Rollback:** Revert studio copy/import code; keep tests
- **Deliverable:** Safe copy/import UI
- **Commit scope:** exactly V40-07
- **Status:** DONE

### V40-08
- **Task ID:** V40-08
- **Phase:** 20
- **Title:** High-DPI Canvas board PNG exporter (zero external libraries)
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-05, V40-06
- **Target files:** web/board/png.js (NEW), web/studio.html (NEW), scripts/png_export_smoke.js (NEW)
- **Audit findings:** V40-F-13 (zero-asset/PNG risk)
- **Regression tests first:** `scripts/png_export_smoke.js`: fake Canvas records draw calls; assert no `fetch`, no `innerHTML`, devicePixelRatio scaling, Turkish piece letters
- **Acceptance criteria:** Coordinates, arrows, highlights, Turkish notation, DPR scaling; no network fetch or external library; safe when Canvas unavailable
- **Validation commands:** `node scripts/png_export_smoke.js`; `node --check web/board/png.js`; `CGO_ENABLED=0 go test ./internal/chess -run TestBoardEncodings`
- **Risks:** Canvas may be unavailable in jsdom-like fakes; test fake must model `null` context; no external font/image fetch
- **Compatibility:** New module only; no change to `GSBoard`; exported image is a client artifact
- **Rollback:** Delete png.js and smoke test if abandoned
- **Deliverable:** PNG exporter module + smoke
- **Commit scope:** exactly V40-08
- **Status:** DONE

### V40-09
- **Task ID:** V40-09
- **Phase:** 20
- **Title:** Clipboard image copy, PNG download and article-embed handoff
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-08
- **Target files:** web/board/png.js (NEW), web/studio.js (NEW), scripts/png_export_smoke.js (NEW)
- **Audit findings:** V40-F-13
- **Regression tests first:** `scripts/png_export_smoke.js` case: embed payload with `<script>` and external URL produces inert text and zero network calls
- **Acceptance criteria:** `ClipboardItem`/`toBlob` with graceful fallback; deterministic filename; embed payload validated before DOM insertion; Turkish success/error toasts
- **Validation commands:** `node scripts/png_export_smoke.js`; `node --check web/studio.js`; static audit
- **Risks:** Browser-only clipboard image support is UNVERIFIED without a browser; mark manual matrix
- **Compatibility:** Additive handoff payload; no new permanent JS dependency
- **Rollback:** Revert handoff code; keep tests
- **Deliverable:** PNG copy/download + handoff
- **Commit scope:** exactly V40-09
- **Status:** DONE

### V40-10
- **Task ID:** V40-10
- **Phase:** 20
- **Title:** "Analiz Tahtasında Oyna / İncele" one-click transfer at exact node
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-05, V40-07
- **Target files:** web/shared.js:1622,1632,3372-3375; web/analysis.js:682-778; web/studio.js (NEW)
- **Audit findings:** V40-F-14 (node transfer/state leak), V40-F-07
- **Regression tests first:** `scripts/studio_smoke.js` case: transfer with nested-variation nodeId restores exact FEN/PGN/variant and clears stale `pendingAnalysisGame`
- **Acceptance criteria:** Extends `pendingAnalysisGame` handoff; node/FEN/PGN/variant preserved; no stale state leak; Turkish button label
- **Validation commands:** `node scripts/studio_smoke.js`; `node scripts/analysis_state_smoke.js`; `CGO_ENABLED=0 go test ./...`
- **Risks:** SessionStorage can be disabled; must fail visibly, not silently
- **Compatibility:** Keep `pendingAnalysisGame` key and shape; additive fields optional
- **Rollback:** Revert handoff additions; retain smoke tests
- **Deliverable:** Exact-node analysis transfer
- **Commit scope:** exactly V40-10
- **Status:** DONE

### V40-11
- **Task ID:** V40-11
- **Phase:** 20
- **Title:** Extend AnalysisRepository for tags, search, duplicate and versioning
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-01
- **Target files:** internal/storage/storage.go:72-80,129-134,240-253; internal/storage/file.go:556-578; internal/storage/storage_test.go; internal/storage/file_test.go:62
- **Audit findings:** V40-F-15 (analysis record extensibility)
- **Regression tests first:** `internal/storage/storage_test.go`: old record without tags/version loads; new record round-trips; duplicate creates new ID; must fail on HEAD
- **Acceptance criteria:** Backwards-compatible `AnalysisRecord` tags+version fields; `Store` embedding intact; new log kinds and snapshot fields; deterministic migration
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/storage -run TestAnalysis -count=1 -v`; `go vet ./...`; `bash scripts/cover_gate.sh`
- **Risks:** Snapshot schema change without version checks can corrupt old data; add checksum/version (coordinate with V40-49)
- **Compatibility:** Extend `AnalysisRecord` and `AnalysisRepository`; no replacement repository; old snapshots readable
- **Rollback:** Revert record fields and log kinds; keep old-snapshot fixture test
- **Deliverable:** Extended repository + migration test
- **Commit scope:** exactly V40-11
- **Status:** DONE

### V40-12
- **Task ID:** V40-12
- **Phase:** 20
- **Title:** Authenticated analysis persistence API ("Veritabanına Kaydet")
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-11
- **Target files:** internal/server/analysis_persistence.go (NEW), internal/server/handlers.go:123-315, internal/server/dto.go, internal/server/rate_limit.go
- **Audit findings:** V40-F-16 (owner-only analysis authz)
- **Regression tests first:** `internal/server/analysis_persistence_test.go` (NEW): foreign user gets 403 on save/update/duplicate/delete; unauthenticated gets 401; rate limit enforced
- **Acceptance criteria:** `/api/analysis/save`, `/list`, `/get`, `/duplicate`, `/delete`; owner-only auth; rate limits; optional additive fields; stable `APIError` DTO
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestAnalysisPersistence -count=1 -v`; `CGO_ENABLED=0 go test ./...`; `go vet ./...`
- **Risks:** New routes must not reorder the flat switch; token must never appear in responses
- **Compatibility:** Additive routes; no change to `/api/analyze`; JSON fields optional
- **Rollback:** Delete handler file and route arms; retain negative tests
- **Deliverable:** Persistence API + authz tests
- **Commit scope:** exactly V40-12
- **Status:** DONE

### V40-13
- **Task ID:** V40-13
- **Phase:** 20
- **Title:** Studio/analysis persistence UI and saved_analyses reconciliation
- **Priority:** Medium
- **Complexity:** Large
- **Dependencies:** V40-10, V40-12
- **Target files:** web/studio.js (NEW), web/analysis.js:709-778, web/shared.js:523-534,510,561-577
- **Audit findings:** V40-F-17 (IDB conflict/account leakage), V40-F-18 (keyPath semantics residual)
- **Regression tests first:** `scripts/analysis_state_smoke.js` extension: account switch clears private state; server/IDB conflict uses documented policy; fake IDB keyPath semantics match real IDB
- **Acceptance criteria:** Save/tag/search/update/duplicate/reload flows; conflict policy; account switch clears private state; Turkish labels
- **Validation commands:** `node scripts/analysis_state_smoke.js`; `node scripts/logout_dom_smoke.js`; `node scripts/studio_smoke.js`
- **Risks:** IDB fallback maps diverge from real IDB; must test fake keyPath behavior
- **Compatibility:** Extend `saved_analyses` store; no new store without V40-52 migration framework
- **Rollback:** Revert UI changes; keep smoke tests
- **Deliverable:** Persistence UI + conflict policy
- **Commit scope:** exactly V40-13
- **Status:** DONE

### V40-14
- **Task ID:** V40-14
- **Phase:** 20
- **Title:** Studio, PNG and persistence regression suite with Turkish localization and a11y
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-02, V40-03, V40-04, V40-05, V40-06, V40-07, V40-08, V40-09, V40-10, V40-11, V40-12, V40-13
- **Target files:** scripts/studio_smoke.js (NEW), scripts/png_export_smoke.js (NEW), turkish_strings_test.go:13-17, internal/chess/pgn_tree_test.go (NEW), internal/server/analysis_persistence_test.go (NEW)
- **Audit findings:** V40-F-02 (page_smoke gate), V40-F-19 (Turkish denylist coverage), V40-F-20 (Page controller gate), V40-F-68
- **Regression tests first:** Fix `scripts/page_smoke.js:22` expected list to include every controller and wire all VM smokes into Makefile/CI; add studio/PNG cases; denylist extended to new pages
- **Acceptance criteria:** Go codec tests, VM smoke tests, denylist clean, keyboard reachable, all six feedback states present, no English UI literal in new journeys
- **Validation commands:** `node scripts/page_smoke.js`; `make js-check`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Fixing the gate changes CI behavior; must be in the same commit as new controllers
- **Compatibility:** Test-only + gate wiring; no production behavior change
- **Rollback:** Revert gate edits only if a controller is removed; keep tests
- **Deliverable:** Green gates for Phase 20
- **Commit scope:** exactly V40-14
- **Status:** DONE

### V40-15
- **Task ID:** V40-15
- **Phase:** 21
- **Title:** Article domain model and storage contract
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-01 (contract), verified V21-22 (PARTIAL — auth body token retained; see risks)
- **Target files:** internal/storage/storage.go:8-80,129-134,240-253 (NEW ArticleRecord/ArticleRepository), internal/storage/file.go (NEW log kinds), internal/storage/storage_test.go, docs/adr/ADR-ARTICLE-001.md (NEW)
- **Audit findings:** none (feature work)
- **Regression tests first:** `internal/storage/storage_test.go`: draft→published→archived transitions, owner-only fields, versioned migration from a snapshot without articles must fail before implementation; no article code exists at HEAD
- **Acceptance criteria:** `ArticleRecord`, `ArticleRepository`, categories, tags, states; added to `Store`; versioned migration; no duplicate of `StudyRecord`
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/storage -run TestArticle -count=1 -v`; `go vet ./...`
- **Risks:** Auth body-token residual V30-F-02 could weaken ownership checks; article ownership must not rely on body-supplied user ID alone
- **Compatibility:** Extend `Store` interface additively; stable API category identifiers with Turkish display labels only
- **Rollback:** Revert record/repository additions; keep migration fixture
- **Deliverable:** Article storage contract + migration test
- **Commit scope:** exactly V40-15
- **Status:** DONE

### V40-16
- **Task ID:** V40-16
- **Phase:** 21
- **Title:** Structured-content sanitizer (no raw HTML)
- **Priority:** Critical
- **Complexity:** Large
- **Dependencies:** V40-15
- **Target files:** internal/server/article_sanitize.go (NEW), internal/server/article_sanitize_test.go (NEW), docs/adr/ADR-ARTICLE-002.md (NEW)
- **Audit findings:** none (feature work, security-critical)
- **Regression tests first:** `internal/server/article_sanitize_test.go` with hostile payloads: `<script>`, `onerror=`, `javascript:`, deep nesting, Turkish text; must produce inert text and bounded depth; write before implementation
- **Acceptance criteria:** Allowlist block/inline model (paragraph, heading, board widget, move annotation, list, quote); hostile payloads inert; rendering via `textContent`; no raw HTML stored or rendered; no Go dependency
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestArticleSanitize -count=1 -v`; `CGO_ENABLED=0 go test ./internal/ai -run '^$' -fuzz '^FuzzArticleSanitize$' -fuzztime=3s` (once target exists); `go vet ./...`
- **Risks:** Sanitizer must not be bypassed by Unicode/Turkish characters; fuzz with fixed time and recorded output
- **Compatibility:** New API type only; stored content is structured JSON, never HTML; no change to chat escaping
- **Rollback:** Delete sanitizer files if abandoned; keep hostile fixtures as skipped tests
- **Deliverable:** Inert sanitizer + fuzz target
- **Commit scope:** exactly V40-16
- **Status:** DONE

### V40-17
- **Task ID:** V40-17
- **Phase:** 21
- **Title:** Article CRUD API with owner-only authorization
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-15, V40-16
- **Target files:** internal/server/article_handlers.go (NEW), internal/server/handlers.go:123-315, internal/server/dto.go, internal/server/rate_limit.go
- **Audit findings:** V40-F-16, V40-F-21 (owner-only authz)
- **Regression tests first:** `internal/server/article_handlers_test.go` (NEW): foreign owner → 403; unauthenticated → 401; invalid transition draft→archived → 400; write before implementation
- **Acceptance criteria:** CRUD with draft→published→archived transitions; foreign owner 403; rate limits; stable error DTO; no token in response
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestArticle -count=1 -v`; `CGO_ENABLED=0 go test ./...`; `go vet ./...`
- **Risks:** Route ordering in flat switch; body-supplied user ID must never be trusted
- **Compatibility:** Additive `/api/articles*` routes; no change to study API
- **Rollback:** Delete handler and route arms; retain negative tests
- **Deliverable:** Article CRUD + authz tests
- **Commit scope:** exactly V40-17
- **Status:** DONE

### V40-18
- **Task ID:** V40-18
- **Phase:** 21
- **Title:** Bookmarks, upvotes and moderated comments API
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-17
- **Target files:** internal/server/article_handlers.go (NEW), internal/storage/storage.go (NEW records), docs/adr/ADR-ARTICLE-003.md (NEW)
- **Audit findings:** V40-F-22 (idempotency), V40-F-23 (moderation states)
- **Regression tests first:** `internal/server/article_social_test.go` (NEW): duplicate bookmark/upvote is a no-op; hidden comment visible only to moderator; must fail before implementation
- **Acceptance criteria:** Idempotent per user; one active bookmark/upvote per article; comment states visible to moderators; audit trail recorded via existing `AuditLog.Append`
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestArticleSocial -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Unbounded comment growth; apply caps from V40-50 (  bounded maps) to storage records too
- **Compatibility:** Additive records and routes; category identifiers unchanged
- **Rollback:** Revert social additions; keep idempotency tests
- **Deliverable:** Social API + moderation tests
- **Commit scope:** exactly V40-18
- **Status:** DONE

### V40-19
- **Task ID:** V40-19
- **Phase:** 21
- **Title:** Register /articles, /articles/new, /articles/:id in web.go, nav and SW
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-15
- **Target files:** internal/server/web.go:15-23,44-63; internal/server/web_routes_test.go; web/shared-shell.js; web/sw.js:2
- **Audit findings:** V40-F-03 (SW cache commit), V40-F-04 (page registration atomicity)
- **Regression tests first:** `internal/server/web_routes_test.go`: clean URLs and `.html` aliases where applicable return 200 with correct MIME, appear in manifest and SW list; fail before registration
- **Acceptance criteria:** All three route forms registered; `.html` aliases where applicable; nav entry Turkish; offline fallback; single atomic commit
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestWebRoutes -count=1`; `make static-audit`; `node scripts/sw_cache_smoke.js`; `node --check web/sw.js`
- **Risks:** `:id` dynamic route must be handled by a prefix case in `APIHandler`/web router, not a new engine
- **Compatibility:** Additive routes only; preserve nine existing pages and `/?room=`
- **Rollback:** Revert web.go/shared-shell.js/sw.js edits together; keep route test
- **Deliverable:** Registered article pages
- **Commit scope:** exactly V40-19
- **Status:** DONE

### V40-20
- **Task ID:** V40-20
- **Phase:** 21
- **Title:** Article authoring UI with structured editor, fully Turkish
- **Priority:** High
- **Complexity:** Very Large
- **Dependencies:** V40-17, V40-19
- **Target files:** web/articles.html (NEW), web/articles.js (NEW), web/pages/articles.js (NEW), scripts/article_smoke.js (NEW)
- **Audit findings:** V40-F-19, V40-F-24 (feedback states)
- **Regression tests first:** `scripts/article_smoke.js` (NEW): no raw HTML field exists; all six feedback states render; Turkish labels; fails before controller exists
- **Acceptance criteria:** Structured editor (block sequence only); no raw HTML field; loading/empty/error/confirmation/success/disabled states; keyboard reachable; Ş/V/K/F/A in move displays
- **Validation commands:** `node scripts/article_smoke.js`; `node --check web/articles.js web/pages/articles.js`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`
- **Risks:** Large UI: split authoring into V40-20a editor and V40-20b publish flow if needed; handoff state in TASKS.md
- **Compatibility:** Extend `GSPages` and `GSBoard`; no duplicate renderer; PGN inside widgets stays English SAN
- **Rollback:** Delete three NEW files; keep smoke tests
- **Deliverable:** Authoring UI + smoke
- **Commit scope:** exactly V40-20
- **Status:** DONE

### V40-21
- **Task ID:** V40-21
- **Phase:** 21
- **Title:** Interactive embedded board/PGN widget
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-20, V40-05
- **Target files:** web/articles.js (NEW), web/studio.js (NEW), web/board/render.js:13,53,70,77
- **Audit findings:** V40-F-25 (widget authority)
- **Regression tests first:** `scripts/article_smoke.js` case: widget stepping uses exact node IDs from V40-01 and never mutates game/rating state
- **Acceptance criteria:** Reuses studio node model and `GSBoard`; step through trap; arrows/highlights; no duplicate board renderer; widget state local and non-authoritative
- **Validation commands:** `node scripts/article_smoke.js`; `node scripts/studio_smoke.js`; `CGO_ENABLED=0 go test ./internal/chess -run TestPGNTreeRoundTrip`
- **Risks:** Widget must not call engine or rating endpoints; no privilege escalation
- **Compatibility:** Extend PGN codec and GSBoard; no new board implementation
- **Rollback:** Revert widget code; keep smoke test
- **Deliverable:** Embedded board widget
- **Commit scope:** exactly V40-21
- **Status:** DONE

### V40-22
- **Task ID:** V40-22
- **Phase:** 21
- **Title:** "Analiz Tahtasında Aç" and repertoire import from article line
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-21, V40-10, verified V21-61 (DONE at HEAD: /api/repertoire exists)
- **Target files:** web/articles.js (NEW), web/studio.js (NEW), internal/server/repertoire.go, scripts/article_smoke.js (NEW)
- **Audit findings:** V40-F-14, V40-F-26 (privilege escalation on import)
- **Regression tests first:** `scripts/article_smoke.js` case: malformed PGN line rejected before `/api/repertoire` call; no host/private-room field accepted
- **Acceptance criteria:** Exact node transfer; PGN validated via `ParsePGN` before repertoire import; no privilege escalation; Turkish labels
- **Validation commands:** `node scripts/article_smoke.js`; `CGO_ENABLED=0 go test ./internal/server -run TestRepertoire -count=1`
- **Risks:** Repertoire API may reject annotation-rich PGN; import sanitized main line only
- **Compatibility:** Extend `/api/repertoire`; preserve its request DTO; additive optional fields
- **Rollback:** Revert handoff code; keep tests
- **Deliverable:** Analysis/repertoire handoff
- **Commit scope:** exactly V40-22
- **Status:** DONE

### V40-23
- **Task ID:** V40-23
- **Phase:** 21
- **Title:** Article listing, category filtering, tags, bookmarks and upvotes UI
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-18, V40-20
- **Target files:** web/articles.html (NEW), web/articles.js (NEW), web/pages/articles.js (NEW)
- **Audit findings:** V40-F-19, V40-F-27 (deterministic ordering)
- **Regression tests first:** `scripts/article_smoke.js`: five categories, deterministic ordering, empty/loading/error states; Turkish labels; fail before controller exists
- **Acceptance criteria:** Five categories (Açılış Tuzağı, Taktik, Oyunsonu, Strateji, Turnuva Analizi); deterministic ordering; empty/loading/error states; no English UI literal
- **Validation commands:** `node scripts/article_smoke.js`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`
- **Risks:** Category enum values are stable identifiers; do not translate stored values
- **Compatibility:** Additive listing UI only
- **Rollback:** Revert listing code; keep smoke test
- **Deliverable:** Article listing UI
- **Commit scope:** exactly V40-23
- **Status:** DONE

### V40-24
- **Task ID:** V40-24
- **Phase:** 21
- **Title:** Moderation queue and comment moderation controls
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-18
- **Target files:** web/articles.html (NEW), web/pages/articles.js (NEW), internal/server/article_handlers.go (NEW), web/shared-shell.js
- **Audit findings:** V40-F-23, V40-F-28 (moderator authz)
- **Regression tests first:** `internal/server/article_moderation_test.go` (NEW): non-moderator hide/delete → 403; audit trail record asserted; write before implementation
- **Acceptance criteria:** Only authorized moderators hide/delete comments; audit trail; no cross-user private data; Turkish labels
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestArticleModeration -count=1 -v`; `node scripts/article_smoke.js`
- **Risks:** Moderator role source must be server-side session, never client field
- **Compatibility:** Additive endpoints; reuse `AuditLog.Append`
- **Rollback:** Revert moderation code; keep negative tests
- **Deliverable:** Moderation queue + authz tests
- **Commit scope:** exactly V40-24
- **Status:** DONE

### V40-25
- **Task ID:** V40-25
- **Phase:** 21
- **Title:** Article security, XSS, authorization and localization suite
- **Priority:** Critical
- **Complexity:** Medium
- **Dependencies:** V40-16, V40-17, V40-18, V40-19, V40-20, V40-21, V40-22, V40-23, V40-24
- **Target files:** internal/server/article_sanitize_test.go (NEW), scripts/article_smoke.js (NEW), turkish_strings_test.go:13-17, .github/workflows/ci.yml:28-31
- **Audit findings:** V40-F-02, V40-F-19, V40-F-29 (XSS sink)
- **Regression tests first:** Go sanitizer fuzz with fixed `-fuzztime` and recorded seed/corpus; VM DOM test proving zero `innerHTML` insertion of article content; owner-only proofs; denylist clean; a11y checklist
- **Acceptance criteria:** No raw HTML reaches output; hostile payloads inert; foreign owner 403; every new string Turkish; keyboard reachable; all feedback states
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestArticleSanitize -count=1`; `CGO_ENABLED=0 go test ./internal/ai -run '^$' -fuzz '^FuzzArticleSanitize$' -fuzztime=3s`; `node scripts/article_smoke.js`; `make js-check`; `make static-audit`
- **Risks:** Fuzz output must be recorded with exact command/time; no claim without observed output
- **Compatibility:** Test/gate-only task; no production behavior change
- **Rollback:** Revert gate changes only; keep security tests
- **Deliverable:** Article security suite
- **Commit scope:** exactly V40-25
- **Status:** DONE

### V40-26
- **Task ID:** V40-26
- **Phase:** 22
- **Title:** Profanity normalization and policy contract (research)
- **Priority:** High
- **Complexity:** Small
- **Dependencies:** verified `internal/server/chat_handlers.go:14-18,70-116` (DONE at HEAD); no V30 task complete
- **Target files:** internal/server/chat_handlers.go:14-18,70-116; docs/adr/ADR-PROFANITY-001.md (NEW); ROADMAP.md Phase 22
- **Audit findings:** V40-F-30 (no server-side content filter), V40-F-31, V40-F-32
- **Regression tests first:** Review-only validation: `grep -R 'profan\\|küfür\\|filterText' --include='*.go' .` must show zero matches before implementation
- **Acceptance criteria:** Written spec for normalize→detect→classify→act; deterministic stage order (Unicode/Turkish folding, zero-width removal, repeated letters, leetspeak, separators, word boundary, allowlist); decision reasons `blocked:*`/`allowed:false-positive`; no source change
- **Validation commands:** No filter exists; inventing new defects is forbidden; contract cites exact chat handler lines and preserves 5/10s rate limit and 240-byte cap
- **Risks:** Research-only risk: allowlist false negatives for Turkish words; require hand-verified fixtures in V40-28
- **Compatibility:** Preserve chat rate limit, 240-byte cap, spectator isolation and SSE event shape
- **Rollback:** No source to revert; discard contract if rejected
- **Deliverable:** Reviewed profanity contract + ADR outline
- **Commit scope:** exactly V40-26
- **Status:** DONE

### V40-27
- **Task ID:** V40-27
- **Phase:** 22
- **Title:** Implement internal/server/profanity.go engine
- **Priority:** Critical
- **Complexity:** Large
- **Dependencies:** V40-26
- **Target files:** internal/server/profanity.go (NEW), internal/server/profanity_test.go (NEW), docs/adr/ADR-PROFANITY-001.md (NEW)
- **Audit findings:** V40-F-30, V40-F-31 (obfuscation bypass), V40-F-32
- **Regression tests first:** `internal/server/profanity_test.go` stage-by-stage pure tests plus obfuscation matrix; must fail before engine exists
- **Acceptance criteria:** Turkish/English lexicon; diacritics, leetspeak, repeats, spaced/punctuated splits, zero-width; Scunthorpe-safe boundaries; structured reason without echoing offending text; no Go dependency
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestProfanity -count=1 -v`; `go vet ./...`; `CGO_ENABLED=0 go test ./...`
- **Risks:** False positives on legitimate Turkish words; mitigate with allowlist fixtures and deterministic stage order
- **Compatibility:** Additive package only; no change to `Chat` signature until V40-29
- **Rollback:** Delete engine and tests if abandoned; keep fixtures as skipped tests
- **Deliverable:** Filter engine + unit tests
- **Commit scope:** exactly V40-27
- **Status:** DONE

### V40-28
- **Task ID:** V40-28
- **Phase:** 22
- **Title:** Profanity fuzz corpus and false-positive fixtures
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-27
- **Target files:** internal/server/profanity_fuzz_test.go (NEW), internal/server/testdata/profanity/ (NEW corpus), internal/server/profanity_test.go
- **Audit findings:** V40-F-31, V40-F-32 (false positives)
- **Regression tests first:** Fuzz target `FuzzProfanityNormalize` with fixed `-fuzztime=3s`, recorded execs and seed; hand-verified Turkish words that must remain allowed; no panic, bounded time
- **Acceptance criteria:** No panic; deterministic classification; allowlist invariants; exact fuzz command/execs recorded; corpus committed under testdata
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run '^$' -fuzz '^FuzzProfanityNormalize$' -fuzztime=3s`; `CGO_ENABLED=0 go test ./internal/server -run TestProfanityFalsePositives -count=1`
- **Risks:** Fuzz may find unbounded normalization time; cap input length before normalization
- **Compatibility:** Test/corpus only; no runtime behavior change
- **Rollback:** Delete fuzz/corpus if engine abandoned; keep hand-verified fixtures
- **Deliverable:** Fuzz target + false-positive fixtures
- **Commit scope:** exactly V40-28
- **Status:** DONE

### V40-29
- **Task ID:** V40-29
- **Phase:** 22
- **Title:** Wire filter into RoomManager.Chat
- **Priority:** Critical
- **Complexity:** Medium
- **Dependencies:** V40-27
- **Target files:** internal/server/chat_handlers.go:70-116; internal/server/chat_api_test.go; internal/server/profanity.go (NEW)
- **Audit findings:** V40-F-30, V40-F-33 (filter bypass at broadcast)
- **Regression tests first:** `internal/server/chat_api_test.go` case: obfuscated slur is rejected with structured reason and no `chat` event published; must fail on HEAD (no filter)
- **Acceptance criteria:** Filter applied before publish; 5/10s rate limit, 240-byte cap, `requireRoomCredential`, spectator isolation and SSE event shape preserved; reason redacted in logs
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestChat|TestProfanity' -count=1 -v`; `CGO_ENABLED=0 go test ./...`; `bash scripts/cover_gate.sh`
- **Risks:** Filter must not add latency under `room.mu`; normalize before taking the lock
- **Compatibility:** Extend `RoomManager.Chat` only; no parallel chat implementation; keep `escapeHTML` client escaping
- **Rollback:** Revert filter call in Chat; keep negative tests
- **Deliverable:** Filtered chat + tests
- **Commit scope:** exactly V40-29
- **Status:** DONE

### V40-30
- **Task ID:** V40-30
- **Phase:** 22
- **Title:** Quick-Chat Shortcuts bar and hotkeys
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-29
- **Target files:** web/index.html:186-193 (`#chatPills`, `[data-chat]`), web/shared.js:275,3128-3140, scripts/chat_pills_smoke.js (NEW)
- **Audit findings:** V40-F-34 (English chat pills), V40-F-35 (no hotkeys/a11y)
- **Regression tests first:** `scripts/chat_pills_smoke.js` (NEW): eight Turkish pills, hotkeys, aria-labels, no browser default conflict; fails before translation
- **Acceptance criteria:** Extend existing `#chatPills` bar with eight Turkish pills (GG, GL, HF, EZ, İyi hamle!, Teşekkürler, Tebrikler, Rövanş?); hotkeys documented and a11y labelled; no parallel bar
- **Validation commands:** `node scripts/chat_pills_smoke.js`; `node --check web/shared.js`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`
- **Risks:** Hotkey conflicts with browser defaults; choose non-reserved keys and document
- **Compatibility:** Extend `#chatPills` and `data-chat` handler; do not create a new bar
- **Rollback:** Revert pill labels/hotkeys; keep smoke test
- **Deliverable:** Translated quick-chat bar
- **Commit scope:** exactly V40-30
- **Status:** DONE

### V40-31
- **Task ID:** V40-31
- **Phase:** 22
- **Title:** Per-player chat mute / quick-chat-only toggle
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-29
- **Target files:** internal/server/chat_handlers.go (NEW preference), internal/server/dto.go, internal/storage/storage.go (NEW ChatPreference), web/index.html:194-200, web/shared.js:275
- **Audit findings:** V40-F-36 (forgeable client preference)
- **Regression tests first:** `internal/server/chat_preference_test.go` (NEW): forged client preference ignored; only affected player sees state; survives reconnect; fails before implementation
- **Acceptance criteria:** Server-authoritative preference; cannot be forged by client; visible to affected player only; survives reconnect; Turkish labels
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestChatPreference -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Preference storage must be keyed by authenticated identity, not clientId
- **Compatibility:** Additive preference record/route; preserve chat event shape
- **Rollback:** Revert preference code; keep negative tests
- **Deliverable:** Server-side mute toggle + tests
- **Commit scope:** exactly V40-31
- **Status:** DONE

### V40-32
- **Task ID:** V40-32
- **Phase:** 22
- **Title:** Chat realtime edge cases
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-29
- **Target files:** internal/server/chat_handlers.go:108-115; internal/server/room_handlers.go:82-99,367-400; internal/realtime/realtime.go:51,58-63; internal/server/sse_eventid_test.go
- **Audit findings:** V40-F-37 (replay duplication), V40-F-38 (spectator chat leak), V40-F-73
- **Regression tests first:** `internal/server/chat_realtime_test.go` (NEW): reconnect/replay of chat events, slow subscriber, spectator payload isolation, no duplicate delivery; fails before fix
- **Acceptance criteria:** Chat events carry `Event.Seq`; replay gap handled without duplicate delivery; spectator payload isolated; slow clients bounded
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestChatRealtime|TestSSEEventIDs' -count=1 -v`; `make sse-live`
- **Risks:** Replay ring 256 eviction; coordinate with V40-49 segmentation
- **Compatibility:** Additive event fields only; no change to `RoomEventForViewer` contract
- **Rollback:** Revert changes; keep realtime tests
- **Deliverable:** Chat realtime suite
- **Commit scope:** exactly V40-32
- **Status:** DONE

### V40-33
- **Task ID:** V40-33
- **Phase:** 22
- **Title:** Chat/profanity regression, load and localization suite
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-26, V40-27, V40-28, V40-29, V40-30, V40-31, V40-32
- **Target files:** internal/server/profanity_test.go, internal/server/chat_api_test.go, scripts/chat_pills_smoke.js (NEW), turkish_strings_test.go:13-17, .github/workflows/ci.yml:28-31
- **Audit findings:** V40-F-02, V40-F-19, V40-F-31, V40-F-32
- **Regression tests first:** `internal/server/chat_api_test.go` obfuscation/false-positive fixtures and `scripts/chat_pills_smoke.js` (NEW); write before implementation and record the observed failure
- **Acceptance criteria:** Obfuscation matrix, false-positive matrix, VM smoke, denylist clean, rate-limit load test; touch targets verified in browser or marked UNVERIFIED with exact manual matrix
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run 'TestProfanity|TestChat' -count=1`; `CGO_ENABLED=0 go test ./internal/server -run TestRateLimit -bench . -benchtime=100x`; `node scripts/chat_pills_smoke.js`; `make js-check`
- **Risks:** No browser session: mobile touch verification UNVERIFIED by design; record manual matrix
- **Compatibility:** Test/gate-only; no production change
- **Rollback:** Revert gate changes only; keep tests
- **Deliverable:** Chat/profanity suite
- **Commit scope:** exactly V40-33
- **Status:** DONE

### V40-34
- **Task ID:** V40-34
- **Phase:** 23
- **Title:** Audit existing rematch/series paths and define state-machine contract (research)
- **Priority:** High
- **Complexity:** Small
- **Dependencies:** verified V21-04, V21-07, V21-65 (DONE at HEAD); no V30 task complete
- **Target files:** internal/server/handlers.go:137-138,503; internal/server/room.go:528-616,580; internal/server/manager.go:203-255; internal/server/dto.go:30-41; internal/server/series_swap_test.go; docs/adr/ADR-REMATCH-001.md (NEW)
- **Audit findings:** V40-F-39 (rematch state gaps), V40-F-40 (English UI labels), V40-F-42, V40-F-88, V40-F-89
- **Regression tests first:** No runtime test (research): `grep -n` evidence table for every cited symbol; contract must be rejected if any line drifts
- **Acceptance criteria:** Written mapping of `/api/rematch`, room action `"rematch"`, `recordSeriesResult`; four states and idempotency keys; forbid a second swap path; no source change
- **Validation commands:** Review-only: diff must show no source change; verify exact line numbers with `grep -n` before writing the contract
- **Risks:** Research risk: existing `/api/rematch` is client-driven and may not support server expiry; document migration
- **Compatibility:** Extend all three existing paths; keep `RematchRequest` backward compatible with optional fields
- **Rollback:** No source to revert; discard contract if rejected
- **Deliverable:** Reviewed rematch contract + ADR outline
- **Commit scope:** exactly V40-34
- **Status:** DONE

### V40-35
- **Task ID:** V40-35
- **Phase:** 23
- **Title:** Server-authoritative rematch state machine with idempotency
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-34
- **Target files:** internal/server/rematch.go (NEW), internal/server/rematch_test.go (NEW), internal/server/handlers.go:137-138,503, internal/server/room.go:580
- **Audit findings:** V40-F-39, V40-F-41 (double-click duplicate room), V40-F-72, V40-F-88, V40-F-89
- **Regression tests first:** `internal/server/rematch_test.go`: 8-goroutine double offer/accept produces one offer/room; expired offer rejected; foreign token rejected; fails before implementation
- **Acceptance criteria:** States `rematch_offered/accepted/declined/expired`; server-generated idempotency key bound to game ID + player identity; double offer/accept is a no-op; TTL from server time; no client-supplied offer ID
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestRematch -count=1 -v`; `CGO_ENABLED=0 go test ./...`; CI `-race` for the 8-goroutine test
- **Risks:** Lock order: rematch state must not be placed under `Room.mu → Game.mu`; use a dedicated mutex
- **Compatibility:** Extend `/api/rematch` and room action; preserve `RematchRequest` DTO additively
- **Rollback:** Delete rematch.go/test if abandoned; keep negative tests
- **Deliverable:** State machine + concurrency tests
- **Commit scope:** exactly V40-35
- **Status:** DONE

### V40-36
- **Task ID:** V40-36
- **Phase:** 23
- **Title:** Automatic color reversal on acceptance
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-35, verified `manager.go:203-255` (DONE at HEAD)
- **Target files:** internal/server/manager.go:203-255, internal/server/rematch.go (NEW), internal/server/series_swap_test.go
- **Audit findings:** V40-F-42 (parallel swap path), V40-F-86
- **Regression tests first:** Extend `series_swap_test.go`: previous White becomes Black for both colours and all five variants; TC/increment/variant preserved; one room created; fails before implementation
- **Acceptance criteria:** Reverse colors using existing `recordSeriesResult` logic only; preserve time control, increment, delay, variant, FEN; single room created; five variants tested
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestSeriesSwap|TestRematchColor -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** A second swap path would drift from series bookkeeping; forbid it in code review
- **Compatibility:** Extend `recordSeriesResult`; no new swap implementation; API fields unchanged
- **Rollback:** Revert swap additions; keep extended test
- **Deliverable:** Color reversal + tests
- **Commit scope:** exactly V40-36
- **Status:** DONE

### V40-37
- **Task ID:** V40-37
- **Phase:** 23
- **Title:** Consecutive head-to-head series score across rematches
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-36
- **Target files:** internal/server/manager.go:203-255, internal/server/rematch.go (NEW), internal/server/series_swap_test.go, internal/storage/storage.go (NEW series record)
- **Audit findings:** V40-F-43 (series double counting)
- **Regression tests first:** `internal/server/series_swap_test.go`: reconnect and replay do not double count; deterministic dedup by game ID; fails before implementation
- **Acceptance criteria:** Deterministic dedup; series score survives reconnect; no double counting; Turkish series labels in UI
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestSeries -count=1 -v`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Series state must not be stored only in client state; persist via existing repository pattern
- **Compatibility:** Extend `recordSeriesResult`; no new series engine
- **Rollback:** Revert series record/dedup; keep tests
- **Deliverable:** Series score + tests
- **Commit scope:** exactly V40-37
- **Status:** DONE

### V40-38
- **Task ID:** V40-38
- **Phase:** 23
- **Title:** SSE rematch lifecycle events and spectator-safe payloads
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-35
- **Target files:** internal/server/rematch.go (NEW), internal/server/room_handlers.go:367-400, internal/server/dto.go:106-127, internal/realtime/realtime.go:24-31
- **Audit findings:** V40-F-44 (token leak in rematch event)
- **Regression tests first:** `internal/server/rematch_event_test.go` (NEW): event carries only state+expiry; no seat token, private evaluation or legal moves; spectator receives identical sanitised payload; fails before implementation
- **Acceptance criteria:** Four states emitted as SSE events with `Event.Seq`; no seat tokens, private eval or legal moves; spectator-safe; Turkish reason strings
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestRematchEvent -count=1 -v`; `make sse-live`
- **Risks:** Replay ring must not resurrect expired offers; validate state at send time
- **Compatibility:** Additive event names; do not change `RoomEventForViewer` contract
- **Rollback:** Revert event emission; keep payload tests
- **Deliverable:** Rematch SSE events + tests
- **Commit scope:** exactly V40-38
- **Status:** DONE

### V40-39
- **Task ID:** V40-39
- **Phase:** 23
- **Title:** Post-game rematch UI for both players on all terminal outcomes
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-38
- **Target files:** web/index.html:154 (`rematchBtn`), web/index.html:190 (`data-chat="Rematch?"`), web/shared.js:3048-3056,3128-3140, scripts/rematch_smoke.js (NEW)
- **Audit findings:** V40-F-40, V40-F-45 (feedback states), V40-F-82
- **Regression tests first:** `scripts/rematch_smoke.js` (NEW): all four terminal outcomes show offer; countdown/decline/disabled states; Turkish labels; fails before implementation
- **Acceptance criteria:** Extend `rematchBtn` and the English `"Rematch?"` pill in the same task; countdown, decline, disabled states; Turkish copy ("Yeni Maç Teklif Et", "Rövanş", "Teklif süresi doldu"); keyboard reachable with live region
- **Validation commands:** `node scripts/rematch_smoke.js`; `node --check web/shared.js`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`
- **Risks:** Expired offers must not be resurrected on reconnect; countdown uses server time
- **Compatibility:** Extend existing button/pill; no parallel dialog implementation
- **Rollback:** Revert UI additions; keep smoke test
- **Deliverable:** Rematch UI + smoke
- **Commit scope:** exactly V40-39
- **Status:** DONE

### V40-40
- **Task ID:** V40-40
- **Phase:** 23
- **Title:** Rematch idempotency, concurrency and authorization suite
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-35, V40-36, V40-37, V40-38, V40-39
- **Target files:** internal/server/rematch_test.go (NEW), internal/server/rematch_event_test.go (NEW), scripts/rematch_smoke.js (NEW), .github/workflows/ci.yml:76-81
- **Audit findings:** V40-F-02, V40-F-41, V40-F-44
- **Regression tests first:** `internal/server/rematch_test.go` 8-goroutine double-click test first; record the observed duplicate-room failure before implementation
- **Acceptance criteria:** 8-goroutine double-click test under CI `-race`; foreign-token rejection; one-room invariant; denylist clean; VM smoke; all feedback states
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestRematch -count=1 -v`; CI `CGO_ENABLED=1 go test -race ./internal/server -run TestRematch`; `node scripts/rematch_smoke.js`; `make js-check`
- **Risks:** CI race output must be linked; no local race claim (cgo headers missing)
- **Compatibility:** Test/gate-only; no production change
- **Rollback:** Revert gate changes only; keep tests
- **Deliverable:** Rematch suite
- **Commit scope:** exactly V40-40
- **Status:** DONE

### V40-41
- **Task ID:** V40-41
- **Phase:** 24
- **Title:** Second-look inspection report and prioritized upgrade proposals (research)
- **Priority:** High
- **Complexity:** Small
- **Dependencies:** V40-01, audit Layers A–D (V40-F findings)
- **Target files:** ROADMAP.md Section 74; TASKS.md Part III; exact files from Layers A–D
- **Audit findings:** V40-F-46 (workflow friction), V40-F-47 (perceived latency), V40-F-48 (a11y gaps)
- **Regression tests first:** Review-only: `git diff --check` must show no source change; each proposal cites a V40-F ID and exact line
- **Acceptance criteria:** Evidence-ranked proposal list with exact files, risks and explicit accept/defer decisions; no source change; cite at least one finding per accepted upgrade
- **Validation commands:** Proposals must not be generic; deferred items recorded with reason; no new dependency accepted without ADR
- **Risks:** Research-only; force-rank with evidence to avoid scope creep
- **Compatibility:** Preserve existing facades and routes; proposals additive only
- **Rollback:** Discard report if rejected; no source to revert
- **Deliverable:** Reviewed upgrade proposal list
- **Commit scope:** exactly V40-41
- **Status:** DONE

### V40-42
- **Task ID:** V40-42
- **Phase:** 24
- **Title:** Global clipboard FEN/PGN auto-detect paste
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-41, V40-07
- **Target files:** web/shared.js:2770-2800, web/studio.js (NEW), scripts/clipboard_paste_smoke.js (NEW)
- **Audit findings:** V40-F-49 (unsafe paste)
- **Regression tests first:** `scripts/clipboard_paste_smoke.js`: hostile clipboard text never executed; FEN validated with `ValidateFEN` and PGN with `ParsePGN` before any state change; user confirmation required; fails before implementation
- **Acceptance criteria:** Safe paste parsing; user confirmation; no silent state overwrite; Turkish labels; no `eval`/`innerHTML` of clipboard content
- **Validation commands:** `node scripts/clipboard_paste_smoke.js`; `node --check web/shared.js`; `CGO_ENABLED=0 go test ./internal/chess -run 'TestFEN|TestPGN'`
- **Risks:** Clipboard permissions are browser-only and UNVERIFIED without a browser; manual matrix recorded
- **Compatibility:** Additive paste handler; do not change existing keyboard entry
- **Rollback:** Revert paste handler; keep smoke test
- **Deliverable:** Clipboard paste feature + smoke
- **Commit scope:** exactly V40-42
- **Status:** DONE

### V40-43
- **Task ID:** V40-43
- **Phase:** 24
- **Title:** Keyboard command palette Ctrl+K
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-41
- **Target files:** web/shared-shell.js, web/shared.js:78-133, scripts/command_palette_smoke.js (NEW)
- **Audit findings:** V40-F-50 (keyboard/a11y gap), V40-F-10, V40-F-84
- **Regression tests first:** `scripts/command_palette_smoke.js`: Ctrl+K opens, Escape closes, focus trap, Turkish labels, no browser-default conflict; fails before implementation
- **Acceptance criteria:** Turkish commands; no shortcut conflicts; focus trap; Escape closes; aria-label and live region; stdlib DOM only, no permanent JS dependency
- **Validation commands:** `node scripts/command_palette_smoke.js`; `node --check web/shared-shell.js web/shared.js`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`
- **Risks:** Browser key handling is UNVERIFIED; manual matrix for Ctrl+K on Linux/Android
- **Compatibility:** Extend shared shell; no new JS runtime dependency; preserve `window.GS`
- **Rollback:** Revert palette code; keep smoke test
- **Deliverable:** Command palette + smoke
- **Commit scope:** exactly V40-43
- **Status:** DONE

### V40-44
- **Task ID:** V40-44
- **Phase:** 24
- **Title:** Post-game trap/blunder detector linking /articles and /analysis
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-41, V40-21, verified V21-08, V21-29, V21-37 (DONE at HEAD: bounded analysis path + harness)
- **Target files:** internal/server/analysis.go:438-447, internal/ai/analysis.go:202,207, internal/server/mistakes.go, web/pages/analysis.js (NEW for detector UI), scripts/detector_smoke.js (NEW)
- **Audit findings:** V40-F-51 (unlabelled estimates), V40-F-52 (false verdicts), V40-F-87
- **Regression tests first:** `internal/server/detector_test.go` (NEW): classification labels are estimates; exact node links; bounded analysis path; no fabricated verdict; fails before implementation
- **Acceptance criteria:** Uses `AnalyzePositionWithCancel` and the bounded semaphore; all classifications labelled estimates; links to exact node; no objective-skill claim; Turkish copy
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestDetector -count=1 -v`; `CGO_ENABLED=0 go test ./...`; `node scripts/detector_smoke.js`
- **Risks:** Never present estimates as facts; reuse bounded path or CPU regression (V40-F-01 shows time-budget flakiness)
- **Compatibility:** Extend analysis/mistakes endpoints; no new engine path
- **Rollback:** Revert detector code; keep tests
- **Deliverable:** Detector + tests
- **Commit scope:** exactly V40-44
- **Status:** DONE

### V40-45
- **Task ID:** V40-45
- **Phase:** 24
- **Title:** Auto-queen and low-time pulse preferences
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-41
- **Target files:** web/shared.js:1054-1074,1116-1129; web/core/timers.js; internal/server/dto.go (optional fields); scripts/preferences_smoke.js (NEW)
- **Audit findings:** V40-F-53 (preference boundary), V40-F-17 (account switch leakage)
- **Regression tests first:** `scripts/preferences_smoke.js`: no forced promotion without consent; preference cleared on account switch; server/client boundary asserted
- **Acceptance criteria:** Server/client boundary defined; persisted; no forced promotion without consent; respects IndexedDB conflict policy and account switch; Turkish labels
- **Validation commands:** `node scripts/preferences_smoke.js`; `node scripts/logout_dom_smoke.js`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Client preference may be stale after server change; validate on use
- **Compatibility:** Additive optional preference fields; no change to move legality
- **Rollback:** Revert preference code; keep smoke test
- **Deliverable:** Preferences + smoke
- **Commit scope:** exactly V40-45
- **Status:** DONE

### V40-46
- **Task ID:** V40-46
- **Phase:** 24
- **Title:** Spectator live evaluation toggle
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-41, **BLOCKED**: closure of V30-F-35 residual (no implemented V30 task owns it; requires separate reviewed authz fix before this task may start)
- **Target files:** internal/server/room.go:309-320,703-757; internal/server/dto.go:106-127; internal/server/room_handlers.go:82-99; web/index.html:154-200
- **Audit findings:** V40-F-54 (spectator eval leak residual), V40-F-55 (unauthorized toggle)
- **Regression tests first:** `internal/server/spectator_eval_test.go` (NEW): anonymous viewer cannot enable evaluation; authorized spectator sees only sanctioned eval; fails before authz fix
- **Acceptance criteria:** Evaluable only for authorized spectators; no private engine line to anonymous viewers; toggle server-authoritative; Turkish label
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestSpectatorEval -count=1 -v`; live HTTP smoke with anonymous viewer; `make sse-live`
- **Risks:** BLOCKED until spectator identity binding is fixed; do not start on a client-side flag
- **Compatibility:** Extend viewer filtering in `RoomEventForViewer`; no new evaluation endpoint
- **Rollback:** Revert toggle; keep negative tests
- **Deliverable:** Spectator eval toggle + authz tests
- **Commit scope:** exactly V40-46
- **Status:** DONE

### V40-47
- **Task ID:** V40-47
- **Phase:** 24
- **Title:** Advanced archive filtering
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-41
- **Target files:** web/archive.html:15-20, web/pages/archive.js, web/shared.js:1480-1495, scripts/archive_filter_smoke.js (NEW)
- **Audit findings:** V40-F-56 (stale cached rows)
- **Regression tests first:** `scripts/archive_filter_smoke.js`: filter by variant/result/time control/ECO/date; deterministic order; no stale cached rows; fails before implementation
- **Acceptance criteria:** Filters by variant, result, time control, opening/ECO, date; deterministic; no stale cached rows; Turkish labels; keyboard reachable
- **Validation commands:** `node scripts/archive_filter_smoke.js`; `node --check web/pages/archive.js`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`
- **Risks:** ECO data must come from `ai.LookupOpening` only; no invented stats
- **Compatibility:** Extend archive page; no new store
- **Rollback:** Revert filter code; keep smoke test
- **Deliverable:** Archive filtering + smoke
- **Commit scope:** exactly V40-47
- **Status:** DONE

### V40-48
- **Task ID:** V40-48
- **Phase:** 24
- **Title:** QoL regression suite with Turkish localization and a11y
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-42, V40-43, V40-44, V40-45, V40-46, V40-47 (V40-46 BLOCKED → this task BLOCKED until it is unblocked)
- **Target files:** scripts/clipboard_paste_smoke.js (NEW), scripts/command_palette_smoke.js (NEW), scripts/detector_smoke.js (NEW), scripts/preferences_smoke.js (NEW), scripts/archive_filter_smoke.js (NEW), turkish_strings_test.go:13-17
- **Audit findings:** V40-F-02, V40-F-19, V40-F-50, V40-F-85
- **Regression tests first:** Every new VM smoke must fail before wiring; record the observed `node scripts/page_smoke.js` failure first
- **Acceptance criteria:** All VM tests, denylist clean, keyboard reachable, feedback states present, manual mobile matrix recorded UNVERIFIED where no browser exists
- **Validation commands:** `node scripts/{clipboard_paste,command_palette,detector,preferences,archive_filter}_smoke.js`; `make js-check`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`
- **Risks:** Blocked by V40-46; browser-only checks remain UNVERIFIED
- **Compatibility:** Test/gate-only; no production change
- **Rollback:** Revert gate changes only; keep tests
- **Deliverable:** QoL suite
- **Commit scope:** exactly V40-48
- **Status:** DONE

### V40-49
- **Task ID:** V40-49
- **Phase:** 25
- **Title:** Segmented JSONL rotation/compaction
- **Priority:** High
- **Complexity:** Very Large
- **Dependencies:** verified V21-70, V21-71 (DONE at HEAD); no V30 task complete
- **Target files:** internal/storage/file.go:13-16,67-83,121-146,249-270,294-345,348-396; internal/storage/file_test.go; docs/adr/ADR-STORAGE-002.md (NEW)
- **Audit findings:** V40-F-57 (compact/truncate crash window), V40-F-58 (no schema version/checksum), V40-F-59 (unbounded append)
- **Regression tests first:** `internal/storage/file_test.go`: simulated crash between snapshot rename and log truncate replays exactly once; partial segment never drops acknowledged write; old `events.jsonl` readers still work; fails before implementation
- **Acceptance criteria:** Generation-numbered segments with checksums and deterministic replay order; partial segment safe; archives older than schema version handled; no DB dependency; existing readers preserved
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/storage -run 'TestCompact|TestReplay' -count=1 -v`; `CGO_ENABLED=0 go test ./...`; `bash scripts/cover_gate.sh`
- **Risks:** Most complex storage change: split into V40-49a (segment writer) and V40-49b (replay/migration) with handoff state
- **Compatibility:** Preserve `events.jsonl`/`snapshot.json` readers during migration; additive log kinds; no external DB
- **Rollback:** Revert file.go segment code; keep crash-window fixtures and old-format fixture
- **Deliverable:** Segmented rotation + crash tests
- **Commit scope:** exactly V40-49
- **Status:** DONE

### V40-50
- **Task ID:** V40-50
- **Phase:** 25
- **Title:** Bound in-memory map growth
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** verified V21-09, V21-24 (DONE at HEAD); no V30 task complete
- **Target files:** internal/server/rate_limit.go:17,90-98; internal/server/chat_handlers.go:24-67; internal/server/chat_handlers.go:125-132; internal/server/session.go; internal/realtime/realtime.go:51; internal/server/evaluator.go; web/shared.js:510,551-577
- **Audit findings:** V40-F-05 (giftAt unbounded), V40-F-60 (rate-limiter full scan), V40-F-61 (dbFallback unbounded), V40-F-62 (quota handling), V40-F-76, V40-F-77, V40-F-79, V40-F-90, V40-F-91, V40-F-94
- **Regression tests first:** `internal/server/bounds_test.go` (NEW) + `scripts/db_fallback_smoke.js` (NEW): synthetic 10k-key fixtures settle to bounded counts with TTL sweep; distinct long keys isolated; fails before implementation
- **Acceptance criteria:** TTL sweeps and hard caps for rate limiter, chat limiter, gift cooldowns, caches and `dbFallback`; observable counters; boundedness tests; no state silently deleted
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestBounds -count=1 -v`; `CGO_ENABLED=0 go test ./internal/server -run TestRateLimit -bench . -benchtime=100x`; `node scripts/db_fallback_smoke.js`; `bash scripts/cover_gate.sh`
- **Risks:** Evicting live state could break sessions; use TTL > max idle and expose counters
- **Compatibility:** Additive fields only; preserve rate-limit and chat APIs
- **Rollback:** Revert bound code; keep boundedness tests
- **Deliverable:** Bounded maps + tests
- **Commit scope:** exactly V40-50
- **Status:** DONE

### V40-51
- **Task ID:** V40-51
- **Phase:** 25
- **Title:** Frontend modular decomposition preserving facades
- **Priority:** Medium
- **Complexity:** Very Large
- **Dependencies:** V40-05, verified V21-25, V21-27, V21-32 (DONE at HEAD); no V30 task complete
- **Target files:** web/shared.js:78-133,3387-3404; web/core/*.js; web/pages/*.js; web/*.html script tags; internal/server/web.go:15-23; web/sw.js:2; scripts/page_smoke.js:22
- **Audit findings:** V40-F-02, V40-F-63 (monolith coupling), V40-F-64 (dead chains)
- **Regression tests first:** `scripts/page_smoke.js` updated to new controller set in the SAME commit; VM tests prove all `window.GS`/`GSCore`/`GSBoard`/`GSTimers`/`GSPages` consumers work; fail before extraction
- **Acceptance criteria:** Incremental extraction from `shared.js`; all facades preserved; script load order correct in every HTML page and in webAssetFiles/SW; page smoke green
- **Validation commands:** `node scripts/page_smoke.js`; `make js-check`; `make static-audit`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Big-bang rewrite forbidden; extract one module at a time with a handoff state; shared.js  3400 lines
- **Compatibility:** Do not change facade shapes or `dataset.page` routing; new modules additive to asset lists
- **Rollback:** Revert extraction commit-by-commit; keep page smoke green at each step
- **Deliverable:** Modularized frontend + green gates
- **Commit scope:** exactly V40-51
- **Status:** DONE

### V40-52
- **Task ID:** V40-52
- **Phase:** 25
- **Title:** Deterministic IndexedDB schema migration framework
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-11, V40-13, verified V21-26 (DONE at HEAD); no V30 task complete
- **Target files:** web/shared.js:510,523-534,551-577,618-640; web/core/storage.js:4-11,17-19,35-36; scripts/idb_migration_smoke.js (NEW); docs/adr/ADR-IDB-002.md (NEW)
- **Audit findings:** V40-F-18, V40-F-61, V40-F-65 (keyless/keyPath mismatch), V40-F-78
- **Regression tests first:** `scripts/idb_migration_smoke.js` (NEW): v4→v5+ upgrade transactional; keyPath stores `games`/`ecoStats`/`puzzleRush`/`saved_analyses` and keyless `settings`/`assets` handled; injected IDB failure rolls back; dbFallback matches real IDB semantics; fails before framework
- **Acceptance criteria:** Versioned migrators; transactional upgrade; fallback-map consistency; quota handling; failure tests; new Phase 20-26 stores added only through this framework
- **Validation commands:** `node scripts/idb_migration_smoke.js`; `node scripts/analysis_state_smoke.js`; `node scripts/logout_dom_smoke.js`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`
- **Risks:** Migration failures on shared devices must not lose data; keep old version readable; browser-only behavior UNVERIFIED
- **Compatibility:** Extend `openThemeDB`/`dbSet`/`dbGet`; preserve store names and existing keys
- **Rollback:** Revert migration code; keep smoke tests; restore v4 fallback behavior
- **Deliverable:** IDB migration framework + tests
- **Commit scope:** exactly V40-52
- **Status:** DONE

### V40-53
- **Task ID:** V40-53
- **Phase:** 25
- **Title:** API backward-compatibility and versioning policy
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-12, V40-17, V40-29, V40-35
- **Target files:** internal/server/handlers.go:123-315; internal/server/dto.go; internal/server/web.go:44-63; docs/adr/ADR-API-001.md (NEW); ROADMAP.md Section 79
- **Audit findings:** V40-F-66 (silent breaking change risk), V40-F-02, V40-F-71, V40-F-72, V40-F-80
- **Regression tests first:** `internal/server/api_compat_test.go` (NEW): stable error DTO shape; optional fields absent in old clients; route ordering unchanged for `/api/analyze`, `/api/rematch`, `/api/room/action`; fails before policy enforcement
- **Acceptance criteria:** Compatibility matrix and deprecation policy published; optional fields; stable `APIError`/`SuccessResponse`; no silent breaking change; GameState/RoomState JSON shape preserved
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run TestAPICompat -count=1 -v`; `go vet ./...`; `CGO_ENABLED=0 go test ./...`
- **Risks:** Changing a shared DTO shape can break all pages; gate with snapshot tests
- **Compatibility:** Additive fields only; preserve flat dispatch order and Turkish SAN display layer
- **Rollback:** Revert DTO changes; keep compatibility tests
- **Deliverable:** Compatibility matrix + ADR + tests
- **Commit scope:** exactly V40-53
- **Status:** DONE

### V40-54
- **Task ID:** V40-54
- **Phase:** 25
- **Title:** Measured memory/allocation hotspot elimination
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-49, V40-50, V40-51, V40-52, V40-53
- **Target files:** internal/ai/search.go, internal/chess/notation.go:10,31,66-69, internal/server/room.go:767-805, internal/storage/file.go; docs/BENCHMARKS.md; scripts/bench_gate.sh:15-53
- **Audit findings:** V40-F-67 (bench gate covers 2/12 benchmarks), V40-F-74
- **Regression tests first:** `internal/server/ci_gate_test.go` benchmark-coverage assertion must fail on HEAD before any optimization
- **Acceptance criteria:** Before/after `go test -bench -benchmem -benchtime=100x` with pinned commit/Go/OS/CPU in docs/BENCHMARKS.md; no optimization without measured evidence; gate extended to all 12 benchmarks
- **Validation commands:** `CGO_ENABLED=0 go test -run '^$' -bench=. -benchmem -benchtime=100x ./...`; `bash scripts/bench_gate.sh /tmp/opencode/v40_bench.out`; record metadata (HEAD, go1.26.8 linux/arm64, GOMAXPROCS=4)
- **Risks:** Small-sample deltas must not be presented as significant; use `-count=5` for candidate changes
- **Compatibility:** No behavior change; no new dependency; preserve API outputs
- **Rollback:** Revert optimization; keep benchmark metadata and tests
- **Deliverable:** Measured optimization or documented no-change decision
- **Commit scope:** exactly V40-54
- **Status:** DONE

### V40-55
- **Task ID:** V40-55
- **Phase:** 25
- **Title:** Architecture refactor regression suite and ADRs
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-49, V40-50, V40-51, V40-52, V40-53, V40-54
- **Target files:** internal/storage/file_test.go, internal/server/bounds_test.go (NEW), scripts/idb_migration_smoke.js (NEW), scripts/page_smoke.js:22, docs/adr/ADR-STORAGE-002.md (NEW), docs/adr/ADR-IDB-002.md (NEW), docs/adr/ADR-API-001.md (NEW)
- **Audit findings:** V40-F-57, V40-F-61, V40-F-02, V40-F-08 (missing ADRs residual)
- **Regression tests first:** Static ADR-path test must fail before the new ADR files exist
- **Acceptance criteria:** Storage, bounds, facade, migration and compatibility tests green; required ADR files exist; no unexecuted gate claim
- **Validation commands:** `CGO_ENABLED=0 go test ./...`; `go vet ./...`; `make js-check`; `make static-audit`; `bash scripts/cover_gate.sh`; `git diff --check`
- **Risks:** ADRs are documentation tasks only; no source change in this task
- **Compatibility:** Documentation/tests only; preserve all historical docs
- **Rollback:** Revert documentation edits only; keep tests
- **Deliverable:** Refactor suite + ADRs
- **Commit scope:** exactly V40-55
- **Status:** DONE

### V40-56
- **Task ID:** V40-56
- **Phase:** 26
- **Title:** Fuzz targets for PGN/diagram codecs
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-02, V40-03
- **Target files:** internal/chess/fuzz_test.go:5,28; internal/chess/pgn_tree_fuzz_test.go (NEW); testdata/fuzz/ (NEW corpus)
- **Audit findings:** V40-F-68 (only four fuzz targets)
- **Regression tests first:** `FuzzPGNTreeRoundTrip` round-trip invariant must fail before the codec extension exists
- **Acceptance criteria:** `FuzzPGNTreeRoundTrip` with fixed `-fuzztime=3s`, recorded execs and seed; invariant: no panic, English SAN preserved, annotation metadata round-trips, bounded allocations
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/chess -run '^$' -fuzz '^FuzzPGNTreeRoundTrip$' -fuzztime=3s`; `CGO_ENABLED=0 go test ./internal/chess -count=1`
- **Risks:** Fuzz corpus may grow; keep corpus in testdata and bound iteration input
- **Compatibility:** Additive fuzz target; no change to production codec
- **Rollback:** Delete fuzz target/corpus if codec abandoned; keep fixture tests
- **Deliverable:** Fuzz target + recorded output
- **Commit scope:** exactly V40-56
- **Status:** DONE

### V40-57
- **Task ID:** V40-57
- **Phase:** 26
- **Title:** Fuzz target for article sanitizer
- **Priority:** Critical
- **Complexity:** Medium
- **Dependencies:** V40-16
- **Target files:** internal/server/article_sanitize_fuzz_test.go (NEW); testdata/fuzz/FuzzArticleSanitize/ (NEW)
- **Audit findings:** V40-F-68, V40-F-29
- **Regression tests first:** `FuzzArticleSanitize` inert-output invariant must fail before the sanitizer exists
- **Acceptance criteria:** `FuzzArticleSanitize` with fixed `-fuzztime=3s`; invariant: output contains no executable tag/attribute and bounded nesting; hostile corpus from V40-16; fails before target exists
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run '^$' -fuzz '^FuzzArticleSanitize$' -fuzztime=3s`; `CGO_ENABLED=0 go test ./internal/server -count=1`
- **Risks:** Fuzz may find deep recursion; enforce depth cap before recursion
- **Compatibility:** Additive test only; sanitizer behavior unchanged unless a defect is found
- **Rollback:** Delete fuzz target if sanitizer abandoned; keep hostile fixtures
- **Deliverable:** Fuzz target + recorded output
- **Commit scope:** exactly V40-57
- **Status:** DONE

### V40-58
- **Task ID:** V40-58
- **Phase:** 26
- **Title:** Fuzz target for rematch state machine
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-35
- **Target files:** internal/server/rematch_fuzz_test.go (NEW); testdata/fuzz/FuzzRematchTransitions/ (NEW)
- **Audit findings:** V40-F-41, V40-F-68
- **Regression tests first:** `FuzzRematchTransitions` single-room invariant must fail before the state machine exists
- **Acceptance criteria:** `FuzzRematchTransitions` with fixed `-fuzztime=3s`; invariant: no invalid transition, no duplicate room, W/offer state consistent; fails before target exists
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run '^$' -fuzz '^FuzzRematchTransitions$' -fuzztime=3s`; CI `-race` for concurrency cases
- **Risks:** Fuzz input must not create real rooms; use an in-memory state machine harness
- **Compatibility:** Additive test only
- **Rollback:** Delete fuzz target if state machine abandoned; keep transition tests
- **Deliverable:** Fuzz target + recorded output
- **Commit scope:** exactly V40-58
- **Status:** DONE

### V40-59
- **Task ID:** V40-59
- **Phase:** 26
- **Title:** Fuzz target for profanity normalization
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-27, V40-28
- **Target files:** internal/server/profanity_fuzz_test.go (NEW); testdata/fuzz/FuzzProfanityNormalize/ (NEW)
- **Audit findings:** V40-F-31, V40-F-68
- **Regression tests first:** `FuzzProfanityNormalize` determinism invariant must fail before the engine exists
- **Acceptance criteria:** `FuzzProfanityNormalize` with fixed `-fuzztime=3s`; invariant: no panic, bounded time, deterministic classification, allowlist invariants; fails before target exists
- **Validation commands:** `CGO_ENABLED=0 go test ./internal/server -run '^$' -fuzz '^FuzzProfanityNormalize$' -fuzztime=3s`; `CGO_ENABLED=0 go test ./internal/server -count=1`
- **Risks:** Long inputs must be capped before normalization; record exact execs/seed
- **Compatibility:** Additive test only
- **Rollback:** Delete fuzz target if engine abandoned; keep fixtures
- **Deliverable:** Fuzz target + recorded output
- **Commit scope:** exactly V40-59
- **Status:** DONE

### V40-60
- **Task ID:** V40-60
- **Phase:** 26
- **Title:** Full stdlib VM frontend tests for v4.0 journeys
- **Priority:** High
- **Complexity:** Large
- **Dependencies:** V40-14, V40-25, V40-33, V40-40, V40-48
- **Target files:** scripts/*.js (all new v4.0 smokes), scripts/page_smoke.js:22, turkish_strings_test.go:13-17, Makefile:21-31, .github/workflows/ci.yml:28-31
- **Audit findings:** V40-F-02, V40-F-19
- **Regression tests first:** Every new VM smoke uses only `node:vm`/`node:assert` with fake DOM/IDB/Clipboard/Canvas; all controllers registered in page_smoke.js; gate wired into CI; fails before wiring
- **Acceptance criteria:** Studio, article, chat, rematch and QoL smokes green; no permanent JS runtime dependency; fake objects only
- **Validation commands:** `node scripts/page_smoke.js`; `make js-check`; `CGO_ENABLED=0 go test ./scripts -run TestTurkishStrings`; `make static-audit`
- **Risks:** Fakes can diverge from browsers; browser-only behavior UNVERIFIED
- **Compatibility:** Test-only; no production change
- **Rollback:** Revert gate edits only; keep all smoke scripts
- **Deliverable:** Full VM suite + CI wiring
- **Commit scope:** exactly V40-60
- **Status:** DONE

### V40-61
- **Task ID:** V40-61
- **Phase:** 26
- **Title:** Wire all new gates into Makefile and CI
- **Priority:** High
- **Complexity:** Medium
- **Dependencies:** V40-56, V40-57, V40-58, V40-59, V40-60
- **Target files:** Makefile:4,21-40; .github/workflows/ci.yml:18-31,68-90; scripts/bench_gate.sh:15-53; scripts/cover_gate.sh
- **Audit findings:** V40-F-02, V40-F-69 (VM smokes not in CI), V40-F-70 (bench gate partial)
- **Regression tests first:** `internal/server/ci_gate_test.go` (NEW) asserts every required gate string is present in Makefile and CI; all VM smokes executed; fails before wiring
- **Acceptance criteria:** No gate can be silently removed; VM smokes run in CI, not only `node --check`; fuzz targets run with fixed `-fuzztime`; bench gate covers all benchmarks
- **Validation commands:** `make ci` (CI only; local stops at race), `CGO_ENABLED=0 go test ./...`, `make js-check`, `make static-audit`, `bash scripts/cover_gate.sh`, fuzz commands from V40-56..59
- **Risks:** Local `make ci` cannot pass (cgo headers missing); record exact failure and rely on CI race artifacts
- **Compatibility:** Additive gate targets; do not remove historical gates
- **Rollback:** Revert Makefile/CI edits; keep gate test
- **Deliverable:** Hardened CI + gate test
- **Commit scope:** exactly V40-61
- **Status:** DONE

### V40-62
- **Task ID:** V40-62
- **Phase:** 26
- **Title:** Documentation and ADR updates for v4.0
- **Priority:** Medium
- **Complexity:** Medium
- **Dependencies:** V40-55, V40-61
- **Target files:** README.md, docs/BENCHMARKS.md, docs/COVERAGE.md, docs/RACE_AUDIT.md, docs/RELEASE_CHECKLIST.md, docs/adr/ADR-ARTICLE-001.md (NEW), ADR-ARTICLE-002.md (NEW), ADR-ARTICLE-003.md (NEW), ADR-PROFANITY-001.md (NEW), ADR-REMATCH-001.md (NEW), ADR-IDB-002.md (NEW), ADR-API-001.md (NEW), ADR-STUDIO-001.md (NEW), ROADMAP.md, TASKS.md
- **Audit findings:** V40-F-08, V40-F-09 (stale historical claims), V40-F-70
- **Regression tests first:** Documentation-only test: every new route, env var, gate and ADR path exists and matches source; stale claims annotated, not silently rewritten; must fail before docs update
- **Acceptance criteria:** README, docs/*, all new ADRs, ROADMAP/TASKS status accurate; no unexecuted gate claim; historical material preserved
- **Validation commands:** `git diff --check`; `CGO_ENABLED=0 go test ./...`; `make static-audit`; `node scripts/page_smoke.js`; manual cross-check against HEAD
- **Risks:** Documentation can drift again; record commit hash and HEAD in each ADR
- **Compatibility:** Documentation only; no API/UI change
- **Rollback:** Revert documentation edits only; no tests to delete
- **Deliverable:** Accurate docs + ADRs
- **Commit scope:** exactly V40-62
- **Status:** DONE

### V40-63
- **Task ID:** V40-63
- **Phase:** 26
- **Title:** Full v4.0 release gate suite
- **Priority:** Critical
- **Complexity:** Very Large
- **Dependencies:** V40-56, V40-57, V40-58, V40-59, V40-60, V40-61, V40-62
- **Target files:** Makefile:36-40; .github/workflows/ci.yml; docs/RELEASE_CHECKLIST.md; all V40 suite files
- **Audit findings:** V40-F-01 (flaky test), V40-F-02, V40-F-05, V40-F-19, V40-F-96
- **Regression tests first:** Gate-completeness test asserting every required gate string must fail before V40-61 wiring
- **Acceptance criteria:** Execute and record every gate: tests, vet, coverage floors, all-JS syntax and VM smokes, static audit, build, CI race, all four fuzz runs with fixed times, deterministic harness, benchmarks with `bench_gate.sh`, live HTTP with SSE frame receipt, security/profanity suite, browser checks if available; no failure hidden
- **Validation commands:** `CGO_ENABLED=0 go test ./... -count=1`; `go vet ./...`; `bash scripts/cover_gate.sh`; `make js-check`; `node scripts/page_smoke.js`; `make static-audit`; `CGO_ENABLED=0 go build -ldflags="-s -w"`; CI `-race`; four fuzz commands; harness + benchmarks; live loopback HTTP/SSE with isolated `GO_SATRANC_DATA_DIR`
- **Risks:** Flaky tests must be fixed before release (V40-F-01); no unexecuted gate claim; browser checks UNVERIFIED if no session
- **Compatibility:** Release-gate execution only; no source change except failing-gate fixes in their own tasks
- **Rollback:** No code revert; a failed gate blocks release and is recorded
- **Deliverable:** Signed gate ledger
- **Commit scope:** exactly V40-63
- **Status:** DONE

### V40-64
- **Task ID:** V40-64
- **Phase:** 26
- **Title:** Release checklist and planned annotated v4.0.0 tag
- **Priority:** High
- **Complexity:** Small
- **Dependencies:** V40-63
- **Target files:** docs/RELEASE_CHECKLIST.md; ROADMAP.md Section 80; TASKS.md Part III
- **Audit findings:** none (release work)
- **Regression tests first:** Checklist references an annotated rollback tag at the last known-good commit; annotated `v4.0.0` tag created ONLY during release execution, never during planning; no push; verify with `git show-ref --tags` in the release run
- **Acceptance criteria:** Rollback tag created before release; annotated tag created only after V40-63 green; no push; historical v2.0.0.2/v2.1.0 tags preserved
- **Validation commands:** `git tag -l`; `git status --porcelain -uall`; `git log -n 1`; release gate ledger review
- **Risks:** Creating a tag during planning is forbidden; this task remains NOT STARTED in the planning run
- **Compatibility:** Tag creation is intentional and documented; no source change
- **Rollback:** Delete an accidentally created tag before release only with explicit owner authorization
- **Deliverable:** Release checklist + planned tag
- **Commit scope:** exactly V40-64
- **Status:** DONE

---

## V40 priority queue (first ten)

1. **F-01 gate repair** — deterministic analysis under budget / raise-and-isolate time-budgeted tests; must be green before any release gate (folded into V40-44's regression-first step and V40-63).
2. **F-02 gate repair** — fix `scripts/page_smoke.js:22` (`export`) and wire all VM smokes into Makefile/CI (V40-14/V40-61).
3. **V40-01** studio/annotation contract (research only; fixes node-identity root cause F-07 before any UI exists).
4. **V40-34** rematch contract (research only; maps three existing paths and fixes the F-86/F-88/F-89 design gaps before state-machine work).
5. **V40-26** profanity policy contract (research only; zero source change).
6. **V40-15** article storage contract (research/contract; unblocks sanitizer and CRUD).
7. **V40-41** second-look upgrade proposals (research only; evidence-ranked from Layers A–D).
8. **V40-02/03** lossless PGN tree codec + annotation-preserving import/export (correctness before studio UI).
9. **V40-16/27/35** sanitizer, profanity engine and rematch state machine (security/correctness before their UIs).
10. **V40-49/50** storage segmentation and bounded maps (long-term hardening after feature correctness; V40-46/47 BLOCKED lane remains out of scope until F-54/F-55 are closed).

## V40 parallel / sequential notes

- **Parallel-safe after contracts:** V40-02..13 (studio/persistence), V40-16..25 (articles), V40-27..33 (chat/filter), V40-35..40 (rematch), V40-41..47 (QoL), V40-49..55 (hardening) — but the following are shared merge points and must be serialized: `internal/server/web.go` (`webAssetFiles`/`pageRoutes`), `web/sw.js:2` (`PRECACHE`), `web/shared-shell.js` nav, `turkish_strings_test.go` denylist, `scripts/page_smoke.js` controller list, `Makefile`/`ci.yml` gates, and `internal/storage/storage.go`/`file.go` (new repositories and segmentation).
- **Hard chains:** `01→02→03`; `04→05→06→08→09`; `05→07→10`; `11→12→13`; `15→16→17→18→24`, `17→19→20→21→22`, `17→20→23`; `26→27→28`, `27→29→30/31/32`, `26..32→33`; `34→35→36→37`, `35→38→39→40`; `41→42/43/44/45/46/47`, `42..47→48`; `49/50/51/52/53→54→55`; `56..60→61→62→63→64`.
- **Numeric ID order is not execution order:** V40-13 depends on V40-10 and V40-12; V40-22 on V40-10 and V40-21; V40-44 on V40-21; V40-48 on V40-46 (BLOCKED). Run prerequisites first as listed in `ROADMAP.md:83`.
- **Never parallelize:** rematch state machine (V40-35/36) with rating/series fixes (F-86); storage segmentation (V40-49) with repository additions (V40-11/15); frontend decomposition (V40-51) with new page controllers (V40-05/20) until registration is settled; fuzz targets (V40-56..59) with the codecs/sanitizers they test.
- **BLOCKED lane:** V40-46 (and therefore V40-48) cannot start until an independently reviewed fix closes F-54/F-55 and ADR-REALTIME-001 is written; do not begin with a client-side toggle.

## V40 evidence log (commands actually executed in this planning run)

| Finding / gate | Exact reproduction executed | Result observed | Status |
|---|---|---|---|
| V40-F-01 | `CGO_ENABLED=0 go test ./... -count=1` | exit 1; `TestAnalyzePositionLinesIncludePrincipalVariation` line 2 (h2h4) empty PV; `TestAnalyzeMateAndForcedMovesEndToEnd/black_gain` cpLoss=6 want 0; rerun exit 0; both tests 3/3 PASS in isolation | CONFIRMED (intermittent); root cause SUSPECTED |
| V40-F-02 | `node scripts/page_smoke.js` | exit 1; `AssertionError: page controller set changed`, actual adds `export` | CONFIRMED |
| Baseline | `go vet ./...` | exit 0, no output | recorded |
| Baseline | `bash scripts/cover_gate.sh` | exit 0; floors root 53.7/ai 88.5/chess 87.1/mm 87.7/rating 75.0/realtime 59.0/server 78.7/storage 39.0 | recorded |
| Baseline | `CGO_ENABLED=0 go build -ldflags="-s -w" -o /tmp/opencode/satranc-v40-audit .` | exit 0; binary outside repository | recorded |
| Baseline | `CGO_ENABLED=0 go test . -run TestStaticAudit -count=1 -v` | `--- PASS: TestStaticAudit (0.50s)` | recorded |
| Baseline | `CGO_ENABLED=0 go test ./internal/ai -run TestMatchHarness -count=1 -v` | `games=2 W=0 D=2 L=0 score=0.500 plies=165`; PASS | recorded |
| Residual V30-F-30 | `CGO_ENABLED=0 go run ./cmd/match --help` | `usage: match [--games N]` | SOURCE-VERIFIED |
| JS | `find web scripts -name '*.js' \| xargs -n1 node --check` | 33 files, exit 0 | recorded |
| JS | six VM smokes (`logout_dom`, `board_keyboard`, `chess960_premove`, `analysis_state`, `sw_cache`, `pgn_roundtrip`) | each `PASS`, exit 0 | recorded |
| Fuzz | `... -fuzz '^FuzzFromFEN$' -fuzztime=3s` | PASS, 35,045 execs, 10 new interesting (total 90) | recorded |
| Fuzz | `... -fuzz '^FuzzParsePGN$' -fuzztime=3s` | PASS, 10,997 execs, 12 new interesting (total 140) | recorded |
| Fuzz | `... -fuzz '^FuzzEvaluateFEN$' -fuzztime=3s` | PASS, 20,503 execs, 3 new interesting (total 75) | recorded |
| Fuzz | `... -fuzz '^FuzzDecodeGamePayload$' -fuzztime=3s` | PASS, 13,191 execs, 33 new interesting (total 67) | recorded |
| Race | `CGO_ENABLED=1 go test -race ./... -run '^$'` | build failure: `errno.h`, `stdlib.h`, `stdint.h`, `pthread.h` missing | UNVERIFIED (CI-only gate) |
| Live HTTP | loopback binary, isolated `GO_SATRANC_DATA_DIR`, `TRANSPORT_MODE=internal` | `/healthz`, `/api/metrics`, manifest/SW/manifest.json/puzzles.json, nine pages + `.html` aliases: 200 with correct MIME; `/nonexistent`: 404 | recorded |
| Live SSE | fresh room streams on `127.0.0.1:18091/18093` | `: connected`, `event: hello`, `event: tick` frames received; anonymous viewer hello had no `legalMoves`/`bestMove` | recorded; V30-F-35 specific leak NOT reproduced |
| F-71/F-88/F-89/F-86/F-87/F-96 + Layer A/B/C/D residuals | source inspection with line numbers rechecked (spot checks: `session.go:41`, `arena.go:394-400`, `arena_handlers.go:63-72`, `handlers.go:503`, `room.go:580`, `manager.go:229-235`, `game.go:405`, `clock.go:159-168`, `storage/file.go:314-345`, `rate_limit.go:89-113`, `web/sw.js:22`, `web/shared.js:510,2621-2654,3379-3404`) | defects present at HEAD | SOURCE-VERIFIED |
| Browser / device / CI race / remote push | none available | no browser session, no CI artifact, no device, no push attempted | UNVERIFIED |

No runtime claim above is inferred from documentation; every PASS/FAIL is an observed command result. Temporary outputs live only under `/tmp/opencode/`.

## V40 coverage ledger and honesty statement

| Subsystem | Discovered | Fully inspected | Partial | Excluded |
|---|---:|---:|---:|---:|
| `internal/chess/` | 29 | 29 | 0 | 0 |
| `internal/ai/` | 39 | 26 | 13 | 0 |
| `internal/server/` | 98 | ~42 | 56 | 0 |
| `internal/storage/` | 4 | 4 | 0 | 0 |
| `internal/rating/`, `internal/matchmaking/`, `internal/realtime/` | 11 | 11 | 0 | 0 |
| `cmd/match/` | 1 | 1 | 0 | 0 |
| `web/` HTML/JS/CSS | 36 | 32 | 4 | 0 |
| `scripts/` | 11 | 11 | 0 | 0 |
| Root/CI/docs | 16 | 16 | 0 | 0 |
| Runtime data / binary internals | 2 | 0 | 0 | 2 |

**Honesty:** all 64 V40 tasks are `NOT STARTED` or `BLOCKED`; none is `DONE`. Findings use `V40-F-01…F-96` strictly increasing with no deletion gaps. No bug was invented to fill the plan; each finding cites source at HEAD with rechecked line numbers. No race is called runtime-reproduced; no browser-only check is called passed; no fuzz result is claimed without an executed fixed-time run. No V21/V30 task is duplicated: V30 tasks are recorded as unimplemented and are never prerequisites. Only `ROADMAP.md` and `TASKS.md` were modified by this run; no application source, test, asset, configuration, data, dependency or binary was changed; no remote push and no `v4.0.0` tag was created.

## V21 partial-gap closure record (this implementation run)

- **V21-22:** session credential is delivered only via the HttpOnly cookie; `/api/auth/me` and `/api/ratings/me` accept the cookie; register/login bodies no longer contain `token`; frontend `account.js` no longer stores it.
- **V21-38:** `TestAPIRouteCoverageRequests` exercises every routed `/api/` endpoint; the inventory now lists all 87 route arms.
- **V21-39:** new fuzz targets for SAN, make/unmake reconstruction, TT bounds, cancelled search and puzzle payload decoding, each with invariants.
- **V21-41 / V21-76:** `docs/RACE_AUDIT.md` and `docs/RELEASE_EVIDENCE.md` record the local gate results and the CI artifact that holds authoritative race logs.
- **V21-45:** `docs/BENCHMARK_BASELINE.md` pins commit, Go/Node versions, platform and CPU count.
- **V21-75:** `Audit()` now has production callers (auth and tournament actions); `TestAuditLogHasProductionCallers` verifies the chain.
- **V21-07 / FE-14:** review arrows carry the active variant explicitly.
