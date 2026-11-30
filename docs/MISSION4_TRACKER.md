# Mission 4 — Engineering Task Tracker

Companion to `promt4.txt` (ultra-comprehensive engineering overhaul). This tracker
is authoritative for the current mission; the historical V21/V30/V40 registers in
`docs/TASKS.md` remain untouched.

Statuses: `NOT STARTED`, `IN PROGRESS`, `BLOCKED`, `IMPLEMENTED`, `VERIFIED`, `DEFERRED`.

## Phase 0 — Repository and Git baseline

| ID | Description | Priority | Status | Dependencies | Files | Validation | Result |
|----|-------------|----------|--------|--------------|-------|------------|--------|
| M4-00 | Establish verified baseline: inspect repo/Git/roadmaps, verify gates, commit prior uncommitted v3/v4 implementation | P0 | VERIFIED | none | whole repo | `CGO_ENABLED=0 go test ./...`, `go vet ./...`, `node --check`, `TestStaticAudit`, `git diff --check` | all PASS; baseline commit `b06d1f9` |

Baseline findings (PHASE 0):
- v2.1 (76 tasks), v3.0 (50 tasks) and v4.0 (64 tasks) are recorded DONE in `docs/TASKS.md`.
- No `window.location.reload()` / forced refresh mechanism exists in web assets (23.4 baseline clean).
- Engine profiles are named strings (`easy`, `medium`, `hard`, six personalities); **no ten-level numeric difficulty system** (gap with §4 / 23.2).
- `/api/rooms/{id}/spectate` and spectator SSE subscribe have **no authenticated-user requirement** (gap with §5.1).
- Chat exists for rooms but spectator chat/rate-limit/moderation needs verification (§5.3).
- Difficulty is fixed at game creation; **no live PATCH endpoint** (gap with 23.2).

## Phase 1 — Critical defect elimination

| ID | Description | Priority | Status | Dependencies | Files | Validation | Result |
|----|-------------|----------|--------|--------------|-------|------------|--------|
| M4-01 | Enforce server-side authenticated identity for spectator registration and spectator SSE/Ably subscription | P0 | VERIFIED | M4-00 | `internal/server/lobby_handlers.go`, `room_handlers.go`, `session.go`, tests | `CGO_ENABLED=0 go test ./internal/server -run 'TestSpectat' -count=1 -v`; full suite | PASS; commit `4e0dede` |

## Phase 2 — Chess engine

| ID | Description | Priority | Status | Dependencies | Files | Validation | Result |
|----|-------------|----------|--------|--------------|-------|------------|--------|
| M4-02 | Implement ten numeric difficulty levels with calibrated depth/time/noise/book/selection parameters | P1 | VERIFIED | M4-00 | `internal/ai/difficulty.go`, `search_id.go`, `difficulty_test.go` | `CGO_ENABLED=0 go test ./internal/ai -run 'TestTenLevel\|TestLevelSelection\|TestAllTenLevels' -count=1 -v`; full suite | PASS; commit `cd08dfd` |
| M4-03 | Live difficulty PATCH endpoint with safe cancellation, validation and no state corruption | P1 | VERIFIED | M4-02 | `internal/server/difficulty.go`, `handlers.go`, `dto.go`, `game.go`, tests | `CGO_ENABLED=0 go test ./internal/server -run 'TestDifficulty' -count=1 -v`; full suite | PASS; commit `821e475` |

## Phase 4/5 — Frontend, UI/UX

| ID | Description | Priority | Status | Dependencies | Files | Validation | Result |
|----|-------------|----------|--------|--------------|-------|------------|--------|
| M4-04 | Ten-step Pointer Events difficulty slider (ARIA, keyboard, 44px targets, tap-to-jump, no reload) | P2 | VERIFIED | M4-03 | `web/index.html`, `web/core/difficulty.js`, `web/shared.css`, `web/shared.js`, `internal/server/web.go`, `scripts/difficulty_smoke.js` | `node --check`; `node scripts/difficulty_smoke.js`; `TestStaticAudit`; full suite | PASS; commit `483e32b` |
| M4-05 | Zero-reload enforcement audit + button in-flight locking where needed | P2 | VERIFIED | M4-04 | `web/shared.js`, `scripts/zero_reload_smoke.js`, two flaky Go tests | `node scripts/zero_reload_smoke.js`; full suite | PASS; commit `6705e6d` |

## Phase 6 — Spectating and chat

| ID | Description | Priority | Status | Dependencies | Files | Validation | Result |
|----|-------------|----------|--------|--------------|-------|------------|--------|
| M4-06 | Verify/complete spectator chat auth, ordering, rate limiting and moderation | P1 | VERIFIED | M4-01 | `internal/server/chat_handlers.go`, `spectator_chat_test.go` | `CGO_ENABLED=0 go test ./internal/server -run 'TestSpectator' -count=1 -v`; full suite | PASS; commit `3dc09d8` |

## Phase 3/7/8 — Backend, persistence and performance (baseline review)

| ID | Description | Priority | Status | Notes |
|----|-------------|----------|--------|-------|
| M4-03x | Backend architecture, persistence and performance | P2 | VERIFIED (baseline) | PHASE 0 inspection confirmed committed v3/v4 implementation: segmented append-only storage + snapshots, graceful shutdown, cancellation-safe AI lifecycle, bounded SSE replay, rate limiting and audit log. No new defect found that justified a rewrite in this mission. Benchmarks added for the new ten-level ladder (see `docs/MISSION4_REPORT.md`). |

## Phase 9/10 — Verification and reporting

| ID | Description | Priority | Status | Dependencies | Files | Validation | Result |
|----|-------------|----------|--------|--------------|-------|------------|--------|
| M4-07 | Run five mandatory final commands (23.5) and record exact results | P0 | VERIFIED | all | `docs/MISSION4_REPORT.md` | 5 commands in 23.5 | 4 PASS / 1 environment-limited race build; exact statuses in report §verification table |
| M4-08 | Produce final engineering report (§21) | P1 | VERIFIED | M4-07 | `docs/MISSION4_REPORT.md` | review | PASS; 23 sections + verification table |
