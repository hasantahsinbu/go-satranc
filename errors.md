# Project Errors Report — go-satranc

Generated: 2026-12-07
Scope: `go build/vet`, full Go test suite, coverage gate, static audit, all JS smoke tests, plus focused source-and-probe reviews of the Crazyhouse/PGN paths touched by the working-tree changes.

Summary:

| # | Severity | Status | Area |
|---|----------|--------|------|
| 1 | **High** | ✅ Resolved (verified MINIPRO-10) | Crazyhouse PGN export does not write the starting FEN, so drop PGNs can't be replayed |
| 2 | **Medium** | ✅ Resolved (verified MINIPRO-10) | `/api/state` reports `lastMove.from` as an off-board square (`h0`) for pocket drops |
| 3 | Low | ✅ Resolved (MINIPRO-2) | `chess.FromFEN` accepts FENs that `chess.ValidateFEN` rejects |
| 4 | Low | ⚠️ Stale docs (pre-existing) | `docs/ROADMAP.md` "open defects" table is largely already fixed |
| 5 | Info | ⚠️ Environment only | `go test -race` cannot run under Termux (ThreadSanitizer VMA limitation) |
| 6 | **High** | ✅ Resolved (MINIPRO-2) | PGN annotation retention loops forever on a stray `)`/`}` (hostile PGN hangs the parser) |
| 7 | Low | ✅ Resolved (MINIPRO-2) | `ttParseMove` panics on UCI strings shorter than 4 bytes |
| 8 | Medium | ✅ Resolved (MINIPRO-3) | Flagged moves reported success by room/HTTP/simul move paths |
| 9 | Low | ✅ Resolved (MINIPRO-3) | Takeback left `moveTimes` samples and cleared a valid repetition claim |
| 10 | Low | ✅ Resolved (MINIPRO-3) | Draw offers allowed before start, spammable, and acceptable after flag fall |
| 11 | Low | ✅ Resolved (MINIPRO-3) | Clock increment credit could wrap past `time.Duration` max |
| 12 | **High** | ✅ Resolved (MINIPRO-4) | Arena snapshot aliasing live maps → concurrent map iteration/write crash during persistence |
| 13 | Medium | ✅ Resolved (MINIPRO-4) | TT resize raced unsynchronised `ttStore`/`ttEntryMask` reads → index-out-of-range panic |
| 14 | Medium | ✅ Resolved (MINIPRO-4) | Cluster master pending jobs leaked forever on timeout/cancel |
| 15 | Medium | ✅ Resolved (MINIPRO-4) | Ably REST mirror goroutine could never stop (one leak per transport) |
| 16 | Medium | ✅ Resolved (MINIPRO-4) | `reviewJob` status/review/err read without synchronisation |
| 17 | Medium | ✅ Resolved (MINIPRO-4) | SSE streams ignored server shutdown context → `http.Server.Shutdown` always waited out its timeout |
| 18 | Low | ✅ Resolved (MINIPRO-4) | Unlocked field reads: simul seat resolution, `authorizeGame` owner, difficulty persona, `HostIDForSession`, hook `hostColor` |
| 19 | Medium | ✅ Resolved (MINIPRO-5) | Room moves carried no ply/idempotency token: duplicates rejected only incidentally by turn/legality, no stale/future distinction |
| 20 | Medium | ✅ Resolved (MINIPRO-5) | Hub silently dropped events for a stalled subscriber while its SSE stream stayed open (missed events indefinitely) |
| 21 | Low | ✅ Resolved (MINIPRO-5) | SSE Subscribe-then-Replay seam could deliver one event twice (live channel + replay slice) |
| 22 | Medium | ✅ Resolved (MINIPRO-6) | `RecordRoomResult` was neither idempotent nor pair-atomic: duplicate submissions compounded ratings, a failed second write left a half-applied pair, and a self-pairing (same user both seats) was rated |
| 23 | Low | ✅ Resolved (MINIPRO-6) | Glicko-2 `Update` propagated NaN/Inf, kept σ=0 forever, accepted out-of-range scores, and the Illinois iteration had no div-zero guard or iteration cap |
| 24 | Low | ✅ Resolved (MINIPRO-6) | Matchmaking range capped at 1500: pairs with a larger rating gap starved forever (then expired silently) |
| 25 | Medium | ✅ Resolved (MINIPRO-6) | Matchmaking `poll` used a global `Find`: any identity could drain two strangers into delivered limbo; `join` after delivery expiry stayed rejected until a poll cleaned up |
| 26 | Low | ✅ Resolved (MINIPRO-6) | `/api/analytics` truncated stored ratings to int while `/api/ratings/me` rounded — same rating displayed off by one |
| 27 | Medium | ✅ Resolved (MINIPRO-7) | Username uniqueness lived only in `AccountService`: the store accepted duplicate normalised usernames (index hijack), and the OAuth signup race could mint an orphaned second account |
| 28 | Medium | ✅ Resolved (MINIPRO-7) | Whole-record read-modify-write cycles lost updates: puzzle progress (2/16 concurrent solves landed), SM-2 attempts (1/24), repertoire/analysis version checks were TOCTOU (8/8 same-version saves "won") |
| 29 | Low | ✅ Resolved (MINIPRO-7) | SM-2 interval grew unbounded: after ~17 perfect grades `DueAt` left the marshalable year range and every later `PutReview` failed with a JSON year error |
| 30 | Low | ✅ Resolved (MINIPRO-7) | `snapshot.json` carried no format version (future snapshots would be silently misread); corrupt `session-epochs.json` silently reset revocation epochs to zero |
| 31 | Low | ✅ Resolved (MINIPRO-7) | Rating pair was two separate log lines (crash could persist half a pair — MINIPRO-6 deferral); `GameRecord.Variant` was `""` for standard games; rating writes carried zero `UpdatedAt` |
| 32 | Medium | ✅ Resolved (MINIPRO-8) | Login skipped password verification for unknown users → username enumeration by timing |
| 33 | Medium | ✅ Resolved (MINIPRO-8) | PBKDF2 only 120k iterations with a slow per-iteration HMAC construction |
| 34 | Medium | ✅ Resolved (MINIPRO-8) | Session cookie `Secure` derived from untrusted `X-Forwarded-Proto`; deletion cookie lacked `Secure` |
| 35 | Medium | ✅ Resolved (MINIPRO-8) | Fair-play telemetry writable on public-room games without a seat; arena fair-play report unauthenticated |
| 36 | Low | ✅ Resolved (MINIPRO-8) | `crypto/rand` failure fell back to predictable time values (and a known challenge HMAC key) |
| 37 | Low | ✅ Resolved (MINIPRO-8) | Staff/system usernames (`admin`, `system`, …) were registrable |
| 38 | Low | ✅ Resolved (MINIPRO-8) | Room creation unbounded in count (memory exhaustion below the per-IP rate budget) |
| 39 | Medium | ✅ Resolved (MINIPRO-10 CI pin) | 16 stdlib vulnerabilities reachable under go1.26.8; fixed in go1.26.12 (verified clean via GOTOOLCHAIN; local phone toolchain still 1.26.8) |
| 40 | Low | ✅ Resolved (MINIPRO-8) | Session tokens stored plaintext in the durable log/snapshot |
| 41 | Low | ✅ Resolved (MINIPRO-9) | `BenchmarkAPIHandlerConfig` fails with 429: benchmark loops from one source IP through the 600/min rate limiter |
| 42 | Low | ✅ Resolved (MINIPRO-9) | Hot-path allocation churn: PGN parsing regenerated legal moves + rebuilt a replacer per SAN candidate; FEN parse allocated per piece; hub replay buffer reallocated on every publish past 256 |
| 43 | Info | ⚠️ Open (recommendation) | Load on the target phone plateaus ≈330 moves/s (server+client share one CPU); hub replay retains 256 full state snapshots per room (≈1–2 MB/room live heap) |
| 44 | Low | ✅ Resolved (MINIPRO-10) | Scanner calibration: `boardMean.scale(1 / 64)` integer division zeroed the mean (latent — `robustStd` ignored its mean parameter entirely) |

---

## 1. HIGH — Crazyhouse PGN export omits the starting FEN → round-trip fails

**Failing test:** `TestAuditCrazyhousePGNKeepsPockets` in `internal/chess/audit_pgn_test.go`

```
--- FAIL: TestAuditCrazyhousePGNKeepsPockets (0.00s)
    audit_pgn_test.go:22: parse: illegal PGN move "N@c3" at ply 1
```

This is the **only** failing test in the whole repository (`go test ./...` and `make cover` both stop on it).

### Root cause
`internal/chess/notation.go` (`ExportPGN`) writes a `[FEN "..."]` tag only when `PGNInfo.FEN != ""`.
It does **not** infer a variant start position on its own. So exporting a Crazyhouse game through
the bare `ExportPGN` contract (without the caller supplying a pocket FEN) produces a PGN whose
move list contains drops (`N@c3`) but whose start position is empty pockets. `ParsePGN` then
starts from `NewCrazyhouseGame()` (empty pockets) and cannot play the first drop.

Note: the server path `(*Game).pgnLocked` (`internal/server/game.go`) happens to avoid this today
because its condition

```go
if variant == string(chess.VariantChess960) || g.initialFEN != standard.FEN() {
    fen = g.initialFEN
}
```

is true for Crazyhouse (`g.initialFEN` carries `[]` pockets, so it differs from the standard FEN
string), and it emits `[FEN "rnbqkbnr/.../RNBQKBNR[] w KQkq - 0 1"]` — verified with a probe. The
bug is therefore that the **library export contract** is unsafe: any other caller of `ExportPGN`
(e.g. the new test, or a future export path) silently loses the setup. The failing unit test
exercises exactly that contract:

```go
pgn := ExportPGN(PGNInfo{Variant: "crazyhouse", Moves: sans, Result: "*"})
parsed, err := ParsePGN(pgn)           // <-- fails here
...
if parsed.StartFEN == "" { t.Fatal("crazyhouse PGN without initial pockets; replay cannot reconstruct them") }
```

### Related defect inside `ExportPGN`
`ExportPGN` only writes `[Variant]` and (optionally) a caller-supplied `[FEN]`. For any variant
whose start position differs from orthodox (Crazyhouse with pockets, Chess960 without an explicit
FEN, etc.) it can emit a PGN that `ParsePGN` cannot replay, because the starting setup is dropped.
`internal/chess/pgn_tree.go` (`ExportPGNTree`) already does it correctly with a `[SetUp "1"]`
+ `[FEN ...]` pair (`pgn_tree.go:92-94`); `ExportPGN` should follow the same pattern.

### Where to fix
- `internal/chess/notation.go` — when `info.Variant == "crazyhouse"` (or any non-standard start),
  emit `[SetUp "1"]` + `[FEN "<variant start FEN with pockets>"]`.
- `internal/server/game.go` `pgnLocked` — supply `FEN: g.initialFEN` for Crazyhouse as well (it
  already does in practice for server-produced games, but the contract must not depend on that).

### Suggested regression test (already present, currently red)
`TestAuditCrazyhousePGNKeepsPockets` — make it pass without weakening its assertions.

---

## 2. MEDIUM — Pocket drops report an off-board `from` square in game state

**Location:** `internal/server/game.go` `(*Game).stateForLocked` (~line 758)

```go
st.LastMove = &MoveJSON{From: squareString(last.From), To: squareString(last.To), SAN: g.san[len(g.san)-1]}
```

A Crazyhouse drop has `Move.From == chess.NoSquare` (`-1`). `squareString` → `chess.SquareName`
→ `squareName` computes `fileOf(-1) = -1 & 7 = 7` and `rankOf(-1) = -1 >> 4 = -1`, producing
`"h0"`, a square that does not exist on the board.

**Verified probe:**

```
lastMove.from="h0" to="f3" san="N@f3"
```

The client renders the last-move highlight from `opts.lastMove.from` (`web/board/render.js:67`):
`last.has(sq)` matches any square whose `sqName` is `"h0"`. Because `h0` is not a rendered
square, **the source highlight of a drop is silently dropped** (only the destination highlights)
and the raw off-board coordinate leaks into any consumer that parses `from` as a square.

The same repository already handles this correctly in the simul path
(`internal/server/simul.go:297-301`):

```go
view.LastMove = &MoveJSON{From: squareString(last.From), To: squareString(last.To), SAN: ...}
if last.IsDrop() {
    view.LastMove.From = ""
    view.LastMove.Drop = chess.PieceLetter(last.Promo)
}
```

### Where to fix
Apply the same `IsDrop()` guard to `(*Game).stateForLocked` (`game.go:~756-760`) and any other
`MoveJSON{From: squareString(...)}` producers (audit `internal/server/analysis.go:433`,
`coach.go:127`, `puzzle_handlers.go:61`).

### Regression test suggestion
`pocket drop → /api/state.lastMove.from == "" && lastMove.drop == "N"`.

---

## 3. LOW — `FromFEN` is more permissive than `ValidateFEN`

**Location:** `internal/chess/position.go` (`FromFEN`, ~line 203) vs `internal/chess/fenvalidate.go` (`ValidateFEN`, line 13)

`ValidateFEN` layers extra checks (≤8 pawns, ≤16 pieces, enemy in check while it is not their
move, etc.) that `FromFEN` does not. Because `positionFromSettings`, PGN parsing, and many API
paths call `FromFEN` directly, an invalid position can enter a game while `ValidateFEN`-gated
endpoints would reject it.

**Verified probe:**

| FEN (deliberately invalid) | `FromFEN` | `ValidateFEN` |
|---|---|---|
| Side not to move is in check | `nil` | `side not to move is in check` |
| 9 pawns for one side | `nil` | `a side cannot have more than 8 pawns` |

### Where to fix
Route every entry point through one structural validator (or have `FromFEN` call the structural
checks). Add a differential test over an invalid-FEN corpus.

**Resolution (MINIPRO-2):** `validateCastlingRights` and `validateEnPassant` were extracted in
`internal/chess/fenvalidate.go` and are now called by both `ValidateFEN` and `FromFEN`
(`internal/chess/position.go`), so castling-rights-without-rook/king and inconsistent en-passant
targets are rejected by both entry points. Covered by `TestMinipro2FENRejectsInvalid` (both parsers
asserted per case) and the `FuzzParseFEN` equivalence invariant. Several pre-existing test fixtures
that encoded the old permissive behaviour (rook-less castling rights, EP target with the pawn still
on its origin square) were corrected to legal equivalents without weakening their assertions.

---

## 4. LOW — `docs/ROADMAP.md` "SOURCE-VERIFIED findings" are stale

The roadmap tables list many "open" defects that are already fixed in the working tree. Verified
examples:

- **CH-03** (Atomic double-king draw) — now handled: `atomic.go` `applyAtomic` returns
  `AtomicDraw` before reporting a winner.
- **CH-08** (same-colour multiple bishops) — `status.go` `InsufficientMaterial` now tracks
  `bishopSquares` and returns live only when bishops cover both colours.
- **CH-12** (PGN backslash escaping) — `ExportPGN` now escapes `\` before `"`.
- **CH-10** (fifty-move claim not wired) — `game.go` now wires `ClaimableFiftyMove` /
  `AutomaticFivefold` into `finish`.
- **AI-S-01/02/03/04** — null-move verification re-search, check extensions, delta + SEE
  pruning, and repetition handling are present in `internal/ai/search.go`.
- **BE-10** (no HTTP timeouts) — `main.go` `newHTTPServer` sets `ReadHeaderTimeout`,
  `ReadTimeout`, `IdleTimeout`, `MaxHeaderBytes`.
- **BE-03** (cookie `Secure` missing) — `accounts.go` / `handlers.go` set `Secure: secure`.
- **BE-09** (unbounded rate-limit map) — `rate_limit.go` now has a fixed-size FIFO ring + janitor.

**Impact:** misleading documentation; reviewers may re-fix already-fixed code or trust stale line
numbers (the cited line numbers no longer match the code). **Fix:** mark fixed rows, or regenerate
the table from current source.

---

## 5. INFO — Race detector unavailable in this environment

```
$ CGO_ENABLED=1 go test -race ./internal/...
FATAL: ThreadSanitizer: unsupported VMA range
FATAL: Found 39 - Supported 48
```

This is a Termux/Android kernel VMA limitation, not a project defect. The race job is expected to
run on the Ubuntu CI runner (see `.github/workflows/ci.yml`). No project action needed.

---

## Complete gate results

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| gofmt | `gofmt -l .` | ✅ clean |
| Tests | `go test ./...` | ❌ **1 failure** (`internal/chess`, #1) |
| Coverage gate | `bash scripts/cover_gate.sh` | ❌ blocked by the same failure; floors otherwise met |
| Static audit | `go test . -run TestStaticAudit` | ✅ pass |
| JS syntax | `node --check web/**/*.js` | ✅ pass |
| JS smoke | all 32 `scripts/*_smoke.js` + `pgn_roundtrip.js` | ✅ pass |
| Manifest/JSON data | `eco_data.json`, `lessons_data.json`, `manifest.json`, snapshots | ✅ valid |
| Race | `go test -race` | ⚠️ environment-limited (#5) |

All other packages pass: `go-satranc` (root), `internal/ai`, `internal/matchmaking`,
`internal/rating`, `internal/realtime`, `internal/server`, `internal/storage`.

---

## MINIPRO-2 addendum (2026-12-11)

### 6. HIGH — `retainPGNAnnotations` infinite loop on stray `)` / `}` — resolved (MINIPRO-2)

**Symptom:** `ParsePGN("1. e4 ) e5 *")` never returns (verified: test binary spun until killed;
a `)` inside a variation comment, e.g. `(1. d4 {yorum ) parantez} c5)`, hung the same way).

**Root cause:** In `internal/chess/pgn.go` the token scanner's default branch stopped at `)`/`}`
immediately, produced a zero-length token and reset the index to the same byte — no progress.

**Fix:** `retainPGNAnnotations` was rewritten as a progress-guaranteed state machine: stray closers
at top level are skipped, comment state takes precedence over variation depth (parens inside
comments no longer affect nesting), `;` line comments are skipped to end-of-line, and a defensive
`j == i` advance was added. `stripPGNAnnotations` got the same comment-precedence semantics.

**Regression tests:** `TestMinipro2PGNMalformedNoHang` (stray `)`/`}`, comment-with-paren,
unclosed comment/variation, 10,000-deep variation) in `internal/chess/minipro2_notasyon_test.go`.

### 7. LOW — `ttParseMove` panics on short UCI strings — resolved (MINIPRO-2)

**Symptom:** `ttParseMove("e2")` panics (`slice bounds out of range [2:4]`) in
`internal/ai/tt_wire.go`. The only production caller validates first
(`ttValidMoveEncoding`), so this was latent, but the helper itself was unsafe.

**Fix:** Length guard (`4..5`) at the top of `ttParseMove`, returning the zero move.

**Regression test:** `TestTTParseMoveShortInputNoPanic` in `internal/ai/tt_wire_test.go`.

### MINIPRO-2 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| Tests (short) | `go test -short -count=1 ./...` | ✅ pass (all packages) |
| Tests (full) | `go test -count=1 ./...` | ✅ pass (all packages) |
| Fuzz | `FuzzParseFEN` / `FuzzParseSAN` / `FuzzParsePGN` / `FuzzParseUCI`, 60s each, `-parallel=2` | ✅ pass, no crashes (no `testdata/fuzz` corpus added) |
| Race | `go test -race` | ⚠️ environment-limited (#5); replaced by `-count=50 -cpu=1,2,4,8` invariant stress on the notation tests, race deferred to CI (MINIPRO-10) |

## MINIPRO-3 addendum (2026-12-11)

### 8. MEDIUM — Flagged moves reported success — resolved (MINIPRO-3)

**Symptom:** A move arriving after the mover's flag fall was correctly rejected by `Game.applyMove`
(clock sync inside `applyMove` declares the timeout first), but all three callers discarded the
`false` return: room `MoveDropWithSession` returned `nil`, single-player `handleMove` answered
`200 {"ok":true}`, and simul `Move` returned `nil`. Clients were told a move they never played
was accepted; only the state showed the timeout.

**Fix:** All three paths now surface the rejection (`game is over` error / HTTP 400 with state);
the room path also finalizes and broadcasts `timeout`. Regression tests:
`TestMinipro3FlaggedMoveReturnsError` (room, HTTP, simul subtests) in
`internal/server/minipro3_lifecycle_test.go`.

### 9. LOW — Takeback did not rewind `moveTimes` and dropped valid claims — resolved (MINIPRO-3)

**Symptom:** `takebackLocked` truncated `history`/`undos`/`san` and rebuilt the hash ledger, but
left the undone plies' thinking-time samples in `moveTimes` (fair-play timing analysis then had
more samples than moves, persisted included), and unconditionally cleared `claimableReason` —
so a takeback landing on a third occurrence forfeited a valid threefold claim until some later
move re-ran `checkGameEnd`.

**Fix:** `moveTimes` is popped per undone ply; `claimableReason` is recomputed for the restored
position with the same precedence as `checkGameEnd` (fifty-move overwrites threefold).
Regression tests: `TestMinipro3TakebackFlow` (both subtests). Note the clock itself is
intentionally **not** refunded on takeback (remaining times stay charged; only `LastTick`/`Active`
rebase) — documented in the MINIPRO-3 report as the current rule.

### 10. LOW — Draw-offer guards missing — resolved (MINIPRO-3)

**Symptom:** `offerDraw` was accepted before the match started, could be spammed repeatedly by
the same player while their offer stood, and `acceptDraw` after the game had ended (including a
flag fall charged while freezing inside `finish`) broadcast `draw_accepted` while the stored
result was the timeout.

**Fix:** Offers require a started match; a second offer by the same player while theirs stands
is rejected (`draw already offered`); `acceptDraw` on a finished game errors, and a flag fall
taking precedence inside `finish` yields the `timeout` note plus an error. Resign broadcasts
likewise use the `timeout` note when freezing pre-empts the resignation reason.
Regression tests: `TestMinipro3DrawOfferRoomFlow`, `TestMinipro3AcceptDrawAfterFlagFall`.

### 11. LOW — Clock credit could wrap `time.Duration` — resolved (MINIPRO-3)

**Symptom (latent):** `switchClockAt` added Fischer increment / Bronstein credit with a bare
`+=`. Near `math.MaxInt64` ns (~292 years) the addition wraps negative. Unreachable in real
games (base ≤ 86400s by handler clamp), but the invariant "remaining never goes negative" should
not depend on input clamps elsewhere.

**Fix:** `creditClock` saturates at `maxClockDuration`; `switchClockAt` also no longer rewinds
`LastTick` on a backward timestamp. Regression tests: `TestMinipro3ClockOverflowSaturates`,
`TestMinipro3BackwardClockStep`.

### MINIPRO-3 clock refactor note

Game-clock reads (`applyMove`, `freezeClocks`, `switchClock`, `resumeClock`, `takebackLocked`,
`stateForLocked`, AI flag recheck) now go through the injectable `ClockSource` interface
(`Game.clockSource`, production = `realClockSource`); `Manager.TickClocks(now)` /
`RoomManager.TickClocks(now)` already took an explicit `now`. The persisted `Clock` struct keeps
its name/type (the interface is `ClockSource` to avoid breaking it). Room-presence timestamps
(`LastSeen`, `Created`, …) remain real wall time — they are not the chess clock. New preset
aliases `5+0`, `15+10`, `30+0` were added to `presetSeconds`.

### MINIPRO-3 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| Tests (short) | `go test -short -count=1 ./...` | ✅ pass (all packages; server 52.7s) |
| Ek doğrulama | `go test ./internal/server/ -run 'TestMinipro3\|…' -count=20` | ✅ pass (3.2s with related legacy clock tests) |
| Race yerine stres | `go test -run 'TestMinipro3(…)' -count=50 -cpu=1,2,4,8` (clock-core subset) | ✅ pass; `MINIPRO_RACE=0`, race deferred to CI (MINIPRO-10) |

## MINIPRO-4 addendum (2026-12-11)

### 12. HIGH — Arena persistence snapshot aliased live maps — resolved (MINIPRO-4)

**Symptom:** `PersistAll` (and `RecordResult`'s post-unlock marshal) crashed under concurrent join/tick/result traffic with a fatal concurrent map iteration/write inside `persistSnapshotLocked`'s `json.Marshal` (reproduced by `TestMinipro4ArenaPersistStress`).

**Root cause:** `snapshotArena` shallow-copied `Players` (map and `*arenaPlayer` values), `Pairings` (slice and elements), `kicked`, `PlayedPairs`, `Byes`, `Rounds`, `Forfeits`. Callers marshal the snapshot **after** releasing `ArenaManager.mu`, so live mutations raced the encoder.

**Fix:** `snapshotArena` now deep-copies every mutable structure. Regression tests: `TestMinipro4ArenaSnapshotIsDeepCopy` (deterministic), `TestMinipro4ArenaPersistStress`.

### 13. MEDIUM — Transposition-table resize raced readers — resolved (MINIPRO-4)

**Symptom:** Concurrent `ConfigureTT` + `TTStoreGen`/`TTProbeGen`/`TTFill` panicked with `index out of range [15] with length 4` in `TTFill` (reproduced by `TestMinipro4TTConfigureRace`).

**Root cause:** `shardFor` read the `ttStore` slice header and `TTStoreGen` read `ttEntryMask` with no synchronisation against `ConfigureTT`'s writes under `ttConfigMu`.

**Fix:** Geometry is published as one immutable `ttTable` via `atomic.Pointer`; every store/probe/fill/clear/hint-export loads a single consistent `(shards, mask, bits)` snapshot. Regression test: `TestMinipro4TTConfigureRace`.

### 14. MEDIUM — Cluster pending-job leak — resolved (MINIPRO-4)

**Symptom:** After searches against a silent worker, `Master.Status().ActiveJobs` stayed at 20 (one per timed-out root move) — reproduced by `TestMinipro4MasterPendingJobsReapedOnTimeout`.

**Root cause:** Job goroutines that hit `JobTimeout`/`ctx.Done()` abandoned their `pending` entry without deleting it; a worker that never answered leaked it forever.

**Fix:** `Master.abandonPending` reaps the entry under `m.mu` (serialised with `deliverResult`); late results become no-ops.

### 15. MEDIUM — Ably mirror goroutine leak — resolved (MINIPRO-4)

**Symptom:** Every `ablyTransport` that ever published with a key leaked its REST goroutine: it ranged over `restQ`, which nothing ever closed.

**Fix:** Added `(*ablyTransport).Close()` (stop channel + WaitGroup, idempotent, joined under the publish mutex); `Manager.CancelAISearches` closes the transport when it implements `Close()`. Publish after Close still delivers locally. Regression test: `TestMinipro4AblyTransportCloseStopsGoroutine`.

### 16. MEDIUM — Review job fields read unlocked — resolved (MINIPRO-4)

**Symptom:** HTTP handlers read `reviewJob.status/review/err` after `currentReviewJob` released `reviewsMu`, racing the worker goroutine's writes (a "complete" response could in principle carry a nil review).

**Fix:** `reviewJob` gained its own mutex with `fail`/`complete`/`snapshot`; all prod reads/writes go through it (lock order `reviewsMu -> job.mu`, worker takes only `job.mu`). Regression test: `TestMinipro4ReviewJobSnapshotConsistency`.

### 17. MEDIUM — SSE streams ignored server shutdown — resolved (MINIPRO-4)

**Symptom:** With an open room SSE stream, `http.Server.Shutdown(5s)` always returned `context deadline exceeded`: stream handlers selected only on the request context and transport events, never on the server context (reproduced by `TestMinipro4GracefulShutdownIntegration`).

**Fix:** `APIHandler` publishes its server context as `Manager.shutdownCtx`; all six streaming handlers (room stream/events, arena, battle, simul, TV) also select on it, and `runServer` cancels the background/server context *before* draining HTTP. Regression test: `TestMinipro4GracefulShutdownIntegration`.

### 18. LOW — Unlocked field reads — resolved (MINIPRO-4)

`SimulManager.Move` resolved seats/boards (`Joined`/`SeatToken`) without `Simul.mu`; `authorizeGame` read `Game.ownerID` unlocked; `handleSetDifficulty` read `Settings.Persona` after unlocking; `Room.HostIDForSession` read `Host` unlocked; the game-over hook read `hostColor(room)` unlocked. All now read under the owning lock. Regression tests: `TestMinipro4SimulConcurrentJoinAndMove`, `TestMinipro4AuthorizeGameConcurrentReset`.

### MINIPRO-4 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| Tests (short) | `go test -short -count=1 ./...` | ✅ pass (all packages) |
| Race yerine stres | `MINIPRO_RACE=0`: invariant stress `-count=50 -cpu=1,2,4,8` on the fast MINIPRO-4 subsets (server/matchmaking/realtime/ai/root) + `-count=20` create/delete stress + `-count=10` cluster pending stress | ✅ pass; race deferred to CI (MINIPRO-10) |

## MINIPRO-5 addendum (2026-12-11)

Architecture note (verified this session): there is **no WebSocket** in this
codebase (`go.mod` has no dependencies; no `Sec-WebSocket-*` handling exists).
The realtime protocol is HTTP POST (authoritative moves/actions) + SSE
(`GET /api/room/events`, `GET /api/rooms/{id}/stream`; arena/battle/simul/TV
have sibling SSE endpoints) + an optional Ably REST mirror where the server
publishes `room:{id}` messages and the browser subscribes with a scoped
token. The full protocol table is in `docs/minipro/raporlar/minipro_5_rapor.md`.

### 19. MEDIUM — Room moves had no ply/idempotency token — resolved (MINIPRO-5)

**Symptom:** `POST /api/room/move` carried only `{roomId, clientId, from, to,
promo, drop}`. An at-least-once redelivery of an applied move was rejected
only incidentally ("not your turn" / "illegal move"), indistinguishable from
a genuinely illegal first attempt, and there was no way to express "this move
was composed against ply N". A client retrying after a timeout could not tell
whether its move had landed.

**Fix:** Optional `ply` (`*int`, nil = legacy) on `RoomRequest`: the expected
pre-move ply count. `RoomManager.MoveDropWithPly` checks it under
`room.mu`+`Game.mu` before legality — below current → `ErrStalePly`, above →
`ErrFuturePly`, both rejected with the current snapshot attached so clients
can resync. Backward compatible: clients that omit `ply` behave exactly as
before. Regression test: `TestMinipro5PlyIdempotency`.

### 20. MEDIUM — Stalled hub subscriber silently lost events on an open stream — resolved (MINIPRO-5)

**Symptom:** `hub.publishSequenced` dropped an event when a subscriber's
128-event channel was full (`select/default`) but kept the subscription and
the SSE stream open. A client that stopped reading (half-open TCP, wedged
tab) could miss an unbounded number of state events with no signal; recovery
depended on the web client's seq-gap heuristic noticing a later event.

**Fix:** A full subscriber queue now disconnects that subscriber: it is
removed from `subs` and its channel closed under `hub.mu` (single-close
guard shared with the unsubscribe path); the SSE handler returns, the
browser's EventSource reconnects and resyncs via replay + hello snapshot.
Publishers and other subscribers never block. This supersedes the MINIPRO-4
"drop for stalled consumer" note under MINIPRO-5 §5. Regression test:
`TestMinipro5HubSlowSubscriberClosed` (batched publishes: a draining
consumer receives every event; the never-reading one is closed at exactly
its 128-event buffer).

### 21. LOW — Subscribe/Replay seam could duplicate one event — resolved (MINIPRO-5)

**Symptom:** Both room SSE handlers did `Subscribe(room)` then
`Replay(room, after)`. An event published between the two calls landed in
both the live channel and the replay slice, so a reconnecting client could
receive the same `seq` twice (state frames are version-deduped by the web
client, but chat/reaction frames are not).

**Fix:** `Transport.SubscribeWithReplay(room, after)` snapshots the replay
buffer and registers the subscription in one `hub.mu` acquisition; the two
room SSE handlers use it (arena/battle/simul/TV handlers still use the old
pair — follow-up). Regression tests:
`TestMinipro5SubscribeWithReplayExactOnceSeam`,
`TestMinipro5HubConcurrentSubscribeReplayInvariant`.

### MINIPRO-5 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| Tests (short) | `go test -short -count=1 ./...` | ✅ pass (all packages; server 57.2s) |
| Kabul | `go test ./internal/server/ ./internal/realtime/ -run TestMinipro5 -count=10` | ✅ pass (server 24.2s) |
| Race yerine stres | `MINIPRO_RACE=0`: realtime `-count=50 -cpu=1,2,4,8`; server ply/delayed/simultaneous/two-tabs `-count=50 -cpu=1,2,4,8` | ✅ pass; race deferred to CI (MINIPRO-10) |

Still open by product decision (MINIPRO-3, unchanged here): a disconnected
seat pauses the clock indefinitely — there is no abandon-forfeit timer and no
auto-result when a player never returns. See the MINIPRO-5 report.

## MINIPRO-6 addendum (2026-12-11)

System found (verified this session): **Glicko-2**, one pool per variant
(7 rated variants in `ratedVariants`), τ=0.5, scale 173.7178, initial
1500/RD350/σ0.06 (`internal/rating/glicko2.go`); the server's
`RatingService` (`internal/server/ratings.go`) persists via
`storage.RatingRepository` and applies room results in `RecordRoomResult`.
There is **no per-time-control rating** — bullet/blitz/rapid share the
variant pool; time control only separates queue pools. `rating.Service`
is dead code (no callers). The queue (`internal/matchmaking/queue.go`)
pairs same variant+time-control with a wait-growing rating range; the
service (`internal/server/matchmaking.go`) adds 15-min queue TTL and
2-min delivery TTL. **No colour assignment exists** in the queue, the
matchmaking API, or the web client (which does not call matchmaking at
all) — see the MINIPRO-6 report.

### 22. MEDIUM — Rating update was not idempotent or pair-atomic — resolved (MINIPRO-6)

**Symptom:** 34 concurrent/duplicate `RecordRoomResult` submissions for one
game compounded the host's rating to 2172.63 instead of the single-application
1662.31; with a store failing on the second write the host kept the new rating
while the guest kept the old (half-applied pair); a room whose two seats
resolved to the same user was rated twice (net 1497.45 written).

**Root cause:** `RecordRoomResult` called `Record` twice (two separate lock
acquisitions and commits, errors ignored), kept no applied-game ledger, and
had no `hostID != guestID` guard. The room layer's `finalizeGame`
exactly-once hook masked this in the normal flow, but the rating update
itself carried no defence.

**Fix:** One `s.mu` critical section computes both updates from a single
snapshot and writes both; a failed second write rolls the first back to the
pre-game record and leaves the game unmarked so a retry applies it exactly
once. A bounded (8192-entry FIFO) applied-game ledger keyed by
room+finish stamp+result+players makes duplicate submissions no-ops;
rematch games get a new finish stamp and rate normally. Self-pairings are
skipped. Regression tests: `TestMinipro6RecordRoomResultIdempotentConcurrent`,
`TestMinipro6RecordRoomResultNextGameAppliesAgain`,
`TestMinipro6RecordRoomResultSkipsUnratedAbortSelfAndGuest`,
`TestMinipro6RecordRoomResultAtomicOnStoreFailure` in
`internal/server/minipro6_rating_matchmaking_test.go`.

### 23. LOW — Glicko-2 `Update` propagated non-finite values — resolved (MINIPRO-6)

**Symptom (probed):** NaN rating/deviation/volatility or opponent rating →
NaN result persisted verbatim; σ=0 stayed 0 forever (idle and played);
scores outside [0,1] were accepted (score 2 ≈ double-win); the Illinois
volatility loop divided by `fB-fA` with no zero guard and no iteration cap.

**Fix:** Field-wise sanitization (non-finite/non-positive RD or σ →
provisional defaults, valid fields kept), score clamping (NaN→draw,
±Inf→win/loss), finite-output post-condition with fallback to the sanitized
starting rating, and iteration/div-zero guards in `updateVolatility`.
Normal-path results are unchanged (Glickman example still
1464.05/151.52/0.059996). Regression tests:
`TestMinipro6UpdateNeverReturnsNonFinite`,
`TestMinipro6VolatilityConvergesExtreme` in
`internal/rating/minipro6_glicko_test.go`.

### 24. LOW — Queue rating range cap starved extreme gaps — resolved (MINIPRO-6)

The 1500-point cap meant a 1600-gap pair could never match however long they
waited, contradicting the documented "long waits eventually find any
opponent" and ending only in silent TTL expiry. `RangeFor` now grows
unbounded (service TTL bounds real waits). Regression test:
`TestMinipro6RangeGrowsBeyondCapNoStarvation`.

### 25. MEDIUM — Third-party poll could drain the matchmaking queue — resolved (MINIPRO-6)

**Symptom:** `poll("ghost-not-queued")` paired two queued strangers into
`delivered` limbo (queue len 2→0) and returned nil; after a delivery expired,
`join` kept failing with "match already found" until a poll cleaned up.

**Fix:** `poll` now uses the new `Queue.FindFor(now, id)` (only pairings
involving the caller); `join` drops an expired delivery (both sides) before
re-queuing. Player entries now also carry the stored deviation (previously
never populated). Regression tests:
`TestMinipro6MatchmakingThirdPartyPollCannotDrainQueue`,
`TestMinipro6MatchmakingJoinAfterDeliveryExpiry`,
`TestMinipro6FindForRestrictsToCaller`.

### 26. LOW — Analytics truncated ratings, ratings DTO rounded — resolved (MINIPRO-6)

1500.6/123.6 displayed as 1500/123 via `/api/analytics` but 1501/124 via
`/api/ratings/me`. The analytics path now uses `math.Round` like every other
rating surface. Regression test:
`TestMinipro6AnalyticsRoundingMatchesRatingsDTO`.

### MINIPRO-6 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| Tests (short) | `go test -short -count=1 ./...` | ✅ pass (all packages; server 62.5s) |
| Kabul | `go test ./internal/server/ ./internal/matchmaking/ ./internal/rating/ -run TestMinipro6 -count=1` | ✅ pass |
| Race yerine stres | `MINIPRO_RACE=0`: rating+matchmaking `TestMinipro6 -count=50 -cpu=1,2,4,8`; server rating/matchmaking `TestMinipro6 -count=50 -cpu=1,2,4,8`; full `TestMinipro6 -count=10` | ✅ pass; race deferred to CI (MINIPRO-10) |

Still open by product decision (MINIPRO-3/5, unchanged here): a disconnected
seat pauses the clock indefinitely, so a never-finishing game never reaches
the rating update. Colour-balanced assignment in matchmaking does not exist
yet (see the MINIPRO-6 report for the simulation statistics).

## MINIPRO-7 addendum (2026-12-11)

System found (verified this session): **no SQL anywhere** — `go.mod` has no
dependencies. Persistence is the stdlib-only `internal/storage.FileStore`:
an append-only, fsync-per-write JSONL log (`events.jsonl`, ~35 event kinds)
plus periodic atomic snapshots (`snapshot.json`, whole-state JSON via
temp→fsync→rename→dir-sync), generation segments, a checksummed portable
backup archive (v3), and a separate atomic epoch file. §2–5 of the task
(SQL/migrations/EXPLAIN/Rows/Tx) are therefore **MEVCUT DEĞİL**; the
file-based section (§6) was applied instead, with the schema/constraint
inventory in the MINIPRO-7 report's extra section.

### 27. MEDIUM — Username uniqueness was not a store constraint — resolved (MINIPRO-7)

**Symptom:** `PutUser` accepted any record; `indexUser` overwrote the
normalised-username index entry, so a second account with username
`alice`/`ALICE` hijacked lookups from the first. Only `AccountService.Register`
(holding `a.mu`) checked first; the OAuth path
(`findOrCreateOAuthUser`) checked then wrote without that lock, so two
concurrent first sign-ins for one external identity could mint two local
accounts, one orphaned from its username.

**Fix:** `FileStore.PutUser` now validates under `diskMu` *before* appending
(new `commitChecked` path): a normalised username owned by a different ID
returns `ErrDuplicateUsername` and never reaches the log. `Register`
translates it to `errAccountConflict`; OAuth resolves the winner's account
instead of failing. Intra-archive duplicates are also rejected in backup
import preparation. Empty ID/username records keep legacy permissive
behaviour. Regression test: `TestMinipro7DuplicateUsernameRejected`.

**Fixture note:** two pre-existing storage tests wrote the same username for
many different IDs (`segments_test.go`, `TestWritesAfterCompactionSurviveCrash`);
their fixture data now uses unique usernames (assertions unchanged in strength).

### 28. MEDIUM — Read-modify-write lost updates + version TOCTOU — resolved (MINIPRO-7)

**Symptom (all reproduced concurrently, then fixed):** 16 concurrent puzzle
results for one guest left only 2 solves in the ledger; 24 concurrent SM-2
submissions left `Attempts=1`; 8 concurrent repertoire saves carrying
`version:1` all returned 200 (version stayed 2, seven lines silently lost).
Root cause: handlers did `Get → modify → Put` with no lock and no CAS;
`FileStore.Put*` is a whole-record overwrite appended per call.

**Fix:** `Manager.writeMu` serialises exactly those cycles
(`handlePuzzleResult`, `handleReviewSubmit`, `saveRepertoire`,
`handleAnalysisSave`) — the same in-process pattern league/quests/ratings
already use. Commits stay single-line fsynced appends. Regression tests:
`TestMinipro7PuzzleProgressConcurrentNoLostUpdate`,
`TestMinipro7ReviewConcurrentSubmitCountsAttempts`,
`TestMinipro7RepertoireConcurrentSaveSingleWinner`,
`TestMinipro7AnalysisConcurrentSaveSingleWinner` (all green at
`-count=50 -cpu=1,2,4,8`; `MINIPRO_RACE=0`, race deferred to CI).

### 29. LOW — SM-2 interval overflow broke review persistence — resolved (MINIPRO-7)

**Symptom:** found by #28's fix: correctly serialised perfect grades grow
the interval ×≈2.5 per step (1, 6, 15, 38, …); around attempt 17–20
`DueAt` exceeds year 9999 and `PutReview` fails forever with
`Time.MarshalJSON: year outside of range [0,9999]` (handler 500). In
production any user grading one card well ~17 times hit this.

**Fix:** `ApplySM2` caps `IntervalDays` at 36500 (100 years, Anki-style).
Regression test: `TestMinipro7SM2IntervalCapped` (200 perfect grades).

### 30. LOW — No snapshot format version; corrupt epochs silently reset — resolved (MINIPRO-7)

**Symptom:** `snapshot.json` had no version field, so nothing distinguished
formats or refused a newer build's file; `GetEpochs` swallowed corrupt JSON
and returned an empty map (revocation epochs silently zero — a later bump
could revive pre-revocation sessions whose epoch agreed again).

**Fix:** snapshots now carry `"version": 1` (written on every snapshot;
legacy unversioned files accepted and upgraded on write; version >1 refused
once the log is a compacted suffix). `GetEpochs` returns an error on corrupt
or future-version files (missing file stays a legitimate empty map).
`appendLine` also directory-syncs when it creates `events.jsonl`.
Regression tests: `TestMinipro7SnapshotVersioning`,
`TestMinipro7EpochsCorruptReturnsError`.

### 31. LOW — Rating-pair crash window and record stamp gaps — resolved (MINIPRO-7)

**Symptom:** `RecordRoomResult` wrote the pair as two log lines — a crash
between them persisted half a pair (the exact MINIPRO-6 deferral). Also
`GameRecord.Variant` was `""` for standard games (zero `Position.Variant`),
and rating writes carried zero `UpdatedAt`.

**Fix:** `FileStore.PutRatingsAtomic` writes both ratings as ONE log line
(`rating.batch`): recovery applies both or neither (torn tail truncated).
`RatingService` uses it when the store supports it and keeps the
MINIPRO-6 two-write+rollback path otherwise (the flaky-repo test fake
exercises that path). `persistLocked` normalises `Variant` via
`chess.NormalizeVariant`; rating records are stamped `UpdatedAt` UTC.
Regression tests: `TestMinipro7RatingBatchAtomic`,
`TestMinipro7GameRecordRoundTripAndReplay` (full Fool's-mate record:
byte-level round-trip, PGN replay to identical FEN, crash recovery with
clock/result intact).

### MINIPRO-7 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` (+ `-tags=integration` storage) | ✅ pass |
| Tests (short) | `go test -short -count=1 ./...` | ✅ pass (all packages; server 51.5s) |
| Kabul | `go test -tags=integration ./internal/storage/ -count=1` | ✅ pass (real-filesystem crash/compact/rotate/backup cycle) |
| Race yerine stres | `MINIPRO_RACE=0`: server+storage `TestMinipro7 -count=50 -cpu=1,2,4,8` | ✅ pass; race deferred to CI (MINIPRO-10) |

Still open (see the MINIPRO-7 report): no inter-process lock on the data
directory (two server processes on one dir is unsupported), `ListGames`
full copies per analytics/social request do not scale, and a single
applied-rating ledger remains process-local (rooms are too; the pair write
itself is now crash-atomic).

## MINIPRO-8 addendum (2026-12-11)

System found (verified this session): **hand-rolled PBKDF2-HMAC-SHA256**
(own implementation in `accounts.go`, per-user 16-byte salt, constant-time
compare); **opaque 192-bit session tokens** (no JWT anywhere), 24h expiry,
epoch-based mass revocation on logout; Ably JWT-style token requests are
properly HMAC-signed and room/role-scoped (SEC-03 fix intact); LAN beacons
HMAC-signed when a secret is configured; cluster workers use an
HMAC challenge-response; there is **no WebSocket** (SSE+HTTP, MINIPRO-5)
and **no password-reset flow** (MEVCUT DEĞİL). Automated scans this
session: `govulncheck` (16 reachable stdlib issues under the installed
go1.26.8 → 0 under go1.26.12, #39), `gosec` (155 → 133 after fixes and
justified `#nosec` annotations; triage in the MINIPRO-8 report), secret
patterns over tracked files (clean; all real secrets come from env vars),
plus the existing `TestReleaseHygieneNoHardcodedSecrets` gate.

### 32. MEDIUM — Login timing leaked account existence — resolved (MINIPRO-8)

**Symptom:** `Login` computed `!found || !verifyPassword(...)`; Go's `||`
short-circuits, so an unknown username returned after a map lookup while a
wrong password burned a full PBKDF2 evaluation. OAuth-only accounts
(marker-tagged hashes) also failed fast. Account existence was decidable
from response timing alone (the error text was already generic).

**Fix:** unknown/unusable-hash logins now verify against a startup-generated
dummy hash at the current iteration count, so every credential failure
costs one full PBKDF2 evaluation. Regression test:
`TestMinipro8LoginTimingEqualized` (median-of-3 timings; absolute floor +
loose ratio, robust to phone thermal variance).

### 33. MEDIUM — PBKDF2 iterations below current guidance, slow loop — resolved (MINIPRO-8)

**Symptom:** 120_000 iterations (OWASP 2023 recommends 600_000 for
PBKDF2-HMAC-SHA256) computed with a fresh `hmac.New` per iteration
(measured ≈202ms on the target phone). The hand-rolled KDF had no test
vectors pinning it to the standard algorithm.

**Fix:** the iteration loop now reuses the HMAC state via `Reset()`
(bit-identical output, ≈3x faster), new hashes use 600_000 iterations
(stored hashes keep their own count, so old passwords still verify), and
RFC 7677 vectors pin `pbkdf2Key` exactly. `go.mod` stays dependency-free
at `go 1.22` (stdlib `crypto/pbkdf2` needs ≥1.24; no `x/crypto` added).
Regression tests: `TestMinipro8PBKDF2Vectors`,
`TestPasswordHashUsesSaltedPBKDF2` (existing).

### 34. MEDIUM — Cookie `Secure` trusted client-supplied X-Forwarded-Proto — resolved (MINIPRO-8)

**Symptom:** `setSessionCookie`/`setGameGuestCookie`/OAuth cookies set
`Secure` from any client's `X-Forwarded-Proto: https` header, while the
HSTS path (`requestIsHTTPS`) correctly required a trusted proxy.
`expireSessionCookie` set no `Secure` at all, so the deletion cookie did
not match the cookie it was meant to clear.

**Fix:** all four sites now use `requestIsHTTPS` (TLS or trusted-proxy
https); the deletion cookie mirrors it and takes the request. The Origin
guard in `SecurityHeaders` (#35 note) is the companion CSRF defence on top
of SameSite=Lax. Regression test: `TestMinipro8CookieSecureTrustedProxyOnly`,
`TestMinipro8OriginGuard`.

### 35. MEDIUM — Fair-play write/read authorization gaps — resolved (MINIPRO-8)

**Symptom:** `authorizeFairPlay` returned `ok || public`, and the telemetry
POST reused it: anyone could append tab-blur/hidden-time counters to a
public room's game (polluting the exact evidence fair-play analysis reads),
repeatedly. `handleArenaFairPlay` had no authorization at all: anyone who
knew an arena id could read every board's timing/engine-agreement report.

**Fix:** telemetry writes require a proven seat (`authorizeFairPlayTelemetry`);
the public report read is unchanged. The arena report now requires the
arena host (validated session identity or server-issued host key) via the
existing `authorizeHostLocked` pattern. Regression tests:
`TestMinipro8FairPlayTelemetryRequiresSeat`,
`TestMinipro8ArenaFairPlayHostOnly`. (Additionally, `SecurityHeaders` now
rejects mutating requests whose `Origin` is cross-origin when present —
`TestMinipro8OriginGuard` — defence in depth over SameSite=Lax; there are
still no CORS headers anywhere, so cross-origin reads stay impossible.)

### 36. LOW — crypto/rand failure degraded to predictable credentials — resolved (MINIPRO-8)

**Symptom:** seven helpers fell back to `time.Now()`-derived values on
`rand.Read` failure: battle ids/host tokens + OAuth state (`randomToken`),
rush session ids, single-player game ids, LAN node ids — and worst,
`realtime.Secret()` (seat reclaim tokens) and the challenge-link HMAC key,
which fell back to the **known constant** `"go-satranc-insecure-fallback-key"`.
Unreachable on a healthy Linux (getrandom), but a silent fail-open pattern
in exactly the wrong place.

**Fix:** every fallback now panics (fail closed). Helpers use
`io.ReadFull(rand.Reader, …)` because Go 1.26's `rand.Read` *throws*
(unrecoverable runtime fatal) on failure instead of returning the error —
verified by the regression test that swaps in a failing reader; with
`rand.Read` the test binary died, with `ReadFull` the panic is caught.
Regression test: `TestMinipro8RandFailureFailsClosed`.

### 37. LOW — Reserved usernames were registrable — resolved (MINIPRO-8)

**Symptom:** the ASCII-only username pattern stopped Unicode look-alikes
but happily registered `admin`, `system`, `root`, `support`, `staff`,
`moderator`, `official`, `guest`, … — ready-made impersonation accounts.
OAuth profiles named e.g. "admin" were sanitized into the same trap.

**Fix:** an exact-match reserved set is rejected at `Register` (before the
expensive hash, with the generic invalid-account error); OAuth username
derivation suffixes reserved names with the provider. Near-misses
(`admin123`) stay available. Regression tests:
`TestMinipro8ReservedUsernamesRejected`, `TestMinipro8UsernameRules`.

### 38. LOW — Room creation had no count bound — resolved (MINIPRO-8)

**Symptom:** `/api/room/create` sat in the normal rate tier (600/min/IP)
with no cap on live rooms; empty rooms live up to `EmptyRoomTTL` (10 min),
so one IP could pin ~6000 game objects in memory inside the TTL window.

**Fix:** the create handler returns 429 past `maxActiveRooms` (2048) live
rooms (package var, test-adjustable) — a global bound independent of
source-IP budgets; the manager API and its stress tests are untouched.
Regression test: `TestMinipro8RoomCreateCap`.

### 39. MEDIUM (environment) — Toolchain stdlib vulnerabilities — upgrade path verified

**Symptom:** `govulncheck ./...` under the installed go1.26.8 reported 16
reachable standard-library vulnerabilities (net/http, mime/multipart,
crypto/x509, crypto/tls; fixed in go1.26.9–go1.26.12), exit 3. The project
itself has zero dependencies (`go.mod` requires nothing), so there is no
module to bump.

**Resolution:** with `GOTOOLCHAIN=go1.26.12` the same scan reports
**0 vulnerabilities affecting this code** (exit 0; one uncalled
module-level entry remains). The `go 1.22` directive was deliberately not
raised and no `toolchain` line was added (that would force a download on
every machine and drop older-Go support). **Operator/CI action:** install
Go ≥1.26.12 (MINIPRO-10's CI should pin `setup-go` to a patched release).
This environment still defaults to 1.26.8; production hosts must not.

### 40. LOW — Session tokens persisted plaintext — resolved (MINIPRO-8)

**Symptom:** `session.put` log lines and `snapshot.json` carried raw
192-bit session tokens as keys/values; anyone with the data directory
(copy/backup) held live credentials until expiry or revocation.

**Fix:** `SessionManager` now stores/looks up/deletes by
`SHA-256(token)` (`sessionStoreKey`); raw tokens exist only in memory and
the HttpOnly cookie. Existing stored sessions become unfindable on upgrade
(users log in again; TTL is 24h) — deliberate fail-closed migration.
Regression test: `TestMinipro8SessionTokenHashedAtRest` (restart
validation, revocation, raw token absent from every durable file).

### MINIPRO-8 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| Tests (short) | `go test -short -count=1 ./...` | ✅ pass (all packages; server ≈68s — 600k PBKDF2 registrations cost noticeably more) |
| Kabul | `go test ./internal/server/ -run TestMinipro8 -count=10` | ✅ pass |
| Race yerine stres | `MINIPRO_RACE=0`: HTTP/logic subset `-count=50 -cpu=1,2,4,8`; full Minipro8 `-count=10` twice | ✅ pass; race deferred to CI (MINIPRO-10) |
| govulncheck | `govulncheck ./...` (go1.26.8) | ⚠️ 16 stdlib (toolchain, #39); `GOTOOLCHAIN=go1.26.12 govulncheck ./...` ✅ 0 affecting |

Still open (see the MINIPRO-8 report): per-account login throttling beyond
the per-IP strict tier (lockout-DoS trade-off), same-IP matchmaking
sockpuppet detection data (move timings are kept; engine detection is out
of scope), the unauthenticated redacted cluster-status projection, and a
password-reset flow (does not exist).

## MINIPRO-9 addendum (2026-12-11)

Performance session on the proot phone (server and load client share one
CPU; see the report for the full before/after bench tables and the
50→100→250→500-player ladder). Baseline and post-optimization benchmark
files: `docs/minipro/raporlar/bench_once.txt` / `bench_sonra.txt`
(`-count=10 -benchtime=200ms`; the literal default-benchtime command took
13+ minutes and failed `BenchmarkAPIHandlerConfig`, so per the protocol's
"single command ≤ ~10 min" rule the benchtime was reduced — ns/op medians
remain comparable).

### 41. LOW — `BenchmarkAPIHandlerConfig` always fails under sustained load — resolved (MINIPRO-9)

**Symptom:** the first full baseline run (`-bench=. -count=10 ./...`) failed
only here: `status 429`. The benchmark hammers `/api/config` from
httptest's single default `RemoteAddr`, so after 600 requests inside the
limiter's 1-minute window every iteration is rate-limited.

**Fix:** the benchmark rotates through 2048 precomputed source addresses
(the 200 assertion is unchanged; prod limiter behaviour and its tests are
untouched). Regression: the same command now passes end-to-end (EXIT=0).

### 42. LOW (perf) — Allocation churn on hot paths — resolved (MINIPRO-9)

Measured before → after (medians, `bench_once.txt` → `bench_sonra.txt`):

- **PGN parsing** regenerated the legal-move list inside every `MoveToSAN`
  candidate comparison, rebuilt a `strings.Replacer` per `normalizeSAN`
  call, and `MoveToSAN` built strings by concatenation plus a full
  `Clone()` (with Zobrist recompute) per call: 101.8ms/op, 61600 allocs/op
  → **16.9ms/op (−83%), 6106 allocs/op (−90%)** for a 240-ply game.
  Regression tests: MINIPRO-2 notation suite (unchanged, incl. the
  `d8=B` promotion round-trip that caught a first-cut equivalence bug).
- **FEN parse/generate**: `fenPiece` allocated `strings.ToLower(string(ch))`
  per board character, `pieceFEN` allocated `strings.ToUpper` per piece,
  and `FromFEN` heap-allocated a `map[rune]bool` per call:
  17 allocs/op → **1**; 8296 → 4319 ns/op (−48%). `FEN()` output:
  21 → 1 allocs/op.
- **Hub replay buffer**: past 256 events the buffer resliced from the
  front, reallocating and copying 256 events on every publish. Now a
  fixed ring: `BenchmarkHubPublishFanout` 131 → 0 B/op.
  Regression test: `TestMinipro9ReplayRingWrapsInOrder`.

Movegen/perft ns/op moved within this device's ±25% run-to-run spread
(allocs identical, counts re-verified by the MINIPRO-1 perft suite); no
movegen regression is claimed or observed beyond noise. `BenchmarkRatingUpdate`
shows −69% with **zero** rating-code changes — a thermal/parallel-package
artifact of the baseline run, explicitly not credited as an optimization.

### 43. INFO — Load plateau and replay-buffer retention on the phone — open recommendation

`cmd/loadtest` ladder (30s rungs, 100ms think time, server+client on one
phone under proot): throughput pins at ≈310–342 moves/s from 100 players
upward; p99 goes 76ms (50) → 117ms (100) → 435ms (250) → 899ms (500).
Errors 0%, no rate limiting (each virtual player dials from its own
loopback source address, so per-player buckets stay honest), no broken
connections, and server goroutines/FDs return exactly to baseline
(15 goroutines, 8 FDs) within seconds of every rung — **no leak**. The
phone target "250 players, move p99 < 150ms" is **missed on this device**
(p99 435ms); the same server on a real Linux host is expected to behave
very differently (ptrace + shared CPU inflate every syscall/RTT).

Heap note: the hub replay ring retains 256 full room-state JSON payloads
per room, ≈1–2 MB live heap per room (591 ladder rooms ≈ 482 MB
HeapAlloc after the run, before the 10-minute empty-room sweep removes
them). Recommendation: byte-cap the replay buffer (e.g. evict by total
payload bytes, keeping the newest N events within a budget) instead of a
count-only cap. Not changed here: replay depth is a MINIPRO-5 protocol
property (reconnect resync), so the cap policy needs a product decision.

### MINIPRO-9 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| Baseline bench | `go test -run=^$ -bench=. -benchmem -count=10 -benchtime=200ms ./... > bench_once.txt` | ✅ EXIT=0, 350 lines (first default-benchtime attempt: 13+ min, EXIT=1 solely from #41) |
| Post bench | same command `> bench_sonra.txt` | ✅ EXIT=0, 350 lines |
| Perft re-verify | `go test ./internal/chess/ -run 'Perft|TestMinipro1' -count=1` | ✅ pass |
| Tests (short) | `go test -short -count=1 ./...` | ✅ pass (session-final run; see report) |
| Load | `cmd/loadtest` 50/100/250/500 players × 30s | ✅ ran; targets in #43 (p99 target missed at 250 on-device) |
| Race yerine stres | `MINIPRO_RACE=0`: realtime/chess suites `-count=20 -cpu=1,2,4,8` subsets | ✅ pass; race deferred to CI (MINIPRO-10) |

## MINIPRO-10 addendum (2026-12-11)

Final integration session: UCI hardening with a scripted fake GUI,
end-to-end user-flow tests, coverage/quality gates, CI wiring for every
item the previous nine sessions deferred ("CI'a devredildi"), and a
lint cleanup that took golangci-lint from 94 findings to 0. Details in
`docs/minipro/raporlar/minipro_10_rapor.md` and `FINAL_RAPOR.md`.

### #1 / #2 — verified already fixed in the working tree

Both entries predate MINIPRO-1 and were fixed in the tree before this
cycle started; they had simply never been re-marked. Verified in this
session: `TestAuditCrazyhousePGNKeepsPockets` passes, and the single
`moveJSONFor` projection (`internal/server/game.go`) emits
`from == ""` plus `drop` for pocket drops. Summary statuses updated;
no code change was needed.

### #39 — CI toolchain pin taken (MINIPRO-10)

`.github/workflows/ci.yml` now pins `setup-go` to go1.26.12 in every
job and runs a govulncheck step in the check job. Verified locally:
16 reachable stdlib vulnerabilities under the phone's go1.26.8, **0
affecting** under `GOTOOLCHAIN=go1.26.12`. The phone toolchain itself
was not upgraded (operator action; CI is the authoritative gate).

### 44. LOW — Scanner board-mean integer division (latent) — resolved (MINIPRO-10)

**Symptom:** staticcheck SA4025 at `internal/server/scanner_image.go`:
`boardMean.scale(1 / 64)` — integer division yields 0, zeroing the
64-square background mean fed to `robustStd` as its `mean` parameter.

**Root cause (verified by probe):** the bug was latent with zero
observable effect. `robustStd` never read its `mean` parameter (it
computes its own trimmed mean), so calibration output was bit-identical
with 1/64 and 1.0/64 on the synthetic-board probe (overall confidence
0.860 both ways). The dead parameter and the dead `boardMean`
accumulation were removed instead of merely fixing the division, so the
bug class cannot return.

**Fix:** `robustStd(values)` trimmed-std only; `boardMean` accumulation
deleted from `classifyBoard`. Regression test:
`TestMinipro10ScannerBoardMeanCalibration` (uniform empty board: all
64 squares empty, confidence ≥ 0.8) plus the existing scanner suite.

### Lint cleanup (94 → 0)

First golangci-lint run (v2 config, 9 linters): 94 issues — unused 24,
staticcheck 21, errcheck 18, contextcheck 16, gosec 10, bodyclose 3,
ineffassign 2. Resolution: dead code deleted (24 items incl. tb5
staging helpers and `bookLoadFailure`); errcheck Close/Remove results
blank-checked (18); gosec production findings fixed in tests (cookies,
ReadHeaderTimeout) and remaining test-only findings `#nosec`-annotated
with reasons; doc-comment forms fixed (21 ST sites); style quickfixes
(QF1001/1002/1003/1006, 14 sites) excluded in config with justification;
contextcheck excluded for the handler layer / main / offline tools with
architectural justification (request ctx is deliberately not threaded
through the Manager API; streams use `shutdownCtx`). Final run:
**0 issues**.

### Deferred-to-CI items now wired

Every "CI'a devredildi" item from MINIPRO-1..9 is now in
`.github/workflows/ci.yml`: full `-race` suite (pre-existing race job),
heavy perft incl. `-tags=heavy` startpos d5 (new `heavy` job),
integration + e2e + engine-binary suites (new `e2e` job), golangci-lint
(new `lint` job), govulncheck on a patched toolchain (check job),
60s-per-target fuzz and a 100-player load smoke (nightly `fuzz`/`load`
jobs, schedule + manual dispatch).

### MINIPRO-10 gate results (this addendum's session)

| Gate | Command | Result |
|------|---------|--------|
| Build | `go build ./...` | ✅ pass |
| Vet | `go vet ./...` | ✅ pass |
| Lint | `golangci-lint run ./...` (v2.16, local install) | ✅ 0 issues (from 94) |
| Tests (full) | `go test -coverprofile=cover10_final.out -count=1 ./...` | ✅ pass, weighted coverage 76.2% |
| Perft | `go test ./internal/chess/ -run Perft -count=1` | ✅ pass |
| Heavy perft | `go test -tags=heavy ./internal/chess/ -run TestPerftHeavy -count=1` | ✅ pass |
| Integration | `go test -tags=integration ./internal/storage/ -count=1` | ✅ pass |
| E2E | `go test -tags=e2e ./internal/server/ -run TestMinipro10E2E -count=1` | ✅ pass (3 scenarios) |
| Engine binary | `go test -tags=engine -run TestMinipro10EngineBinary -count=1 .` | ✅ pass (real subprocess, no zombie) |
| govulncheck | `GOTOOLCHAIN=go1.26.12 govulncheck ./...` | ✅ 0 affecting (16 under local go1.26.8, #39) |
| Race | `MINIPRO_RACE=0` (Termux TSAN) | ⚠️ CI race job is authoritative (unchanged from #5) |
