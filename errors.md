# Project Errors Report — go-satranc

Generated: 2026-12-07
Scope: `go build/vet`, full Go test suite, coverage gate, static audit, all JS smoke tests, plus focused source-and-probe reviews of the Crazyhouse/PGN paths touched by the working-tree changes.

Summary:

| # | Severity | Status | Area |
|---|----------|--------|------|
| 1 | **High** | ❌ Failing test (release blocker) | Crazyhouse PGN export does not write the starting FEN, so drop PGNs can't be replayed |
| 2 | **Medium** | ❌ Bug (verified) | `/api/state` reports `lastMove.from` as an off-board square (`h0`) for pocket drops |
| 3 | Low | ⚠️ Inconsistency (pre-existing) | `chess.FromFEN` accepts FENs that `chess.ValidateFEN` rejects |
| 4 | Low | ⚠️ Stale docs (pre-existing) | `docs/ROADMAP.md` "open defects" table is largely already fixed |
| 5 | Info | ⚠️ Environment only | `go test -race` cannot run under Termux (ThreadSanitizer VMA limitation) |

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
