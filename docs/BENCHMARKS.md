# Baseline Benchmarks

Recorded: 2026-11-26T11:57:56Z

Commit: 91dce0e

Go: go version go1.26.8 linux/arm64

Platform: Linux 6.17.0-PRoot-Distro aarch64

Command: `CGO_ENABLED=0 go test -bench=. -benchmem ./...`

```text
PASS
ok  	go-satranc	0.015s
goos: linux
goarch: arm64
pkg: go-satranc/internal/ai
BenchmarkIterativeDeepeningTT-8   	       1	2005079635 ns/op	395963440 B/op	  845010 allocs/op
BenchmarkEvaluatePosition-8       	  535399	      2395 ns/op	     256 B/op	       3 allocs/op
BenchmarkTTProbeStore-8           	21217402	        57.15 ns/op	       0 B/op	       0 allocs/op
PASS
ok  	go-satranc/internal/ai	5.969s
goos: linux
goarch: arm64
pkg: go-satranc/internal/chess
BenchmarkGenerateLegalMoves-8   	  163719	      7374 ns/op	    2688 B/op	       2 allocs/op
BenchmarkFromFEN-8              	  603811	      1691 ns/op	     194 B/op	      13 allocs/op
BenchmarkComputeHash-8          	 6539292	       171.4 ns/op	       0 B/op	       0 allocs/op
PASS
ok  	go-satranc/internal/chess	3.801s
goos: linux
goarch: arm64
pkg: go-satranc/internal/realtime
BenchmarkHubPublishFanout-8   	 1983813	       597.0 ns/op	       0 B/op	       0 allocs/op
PASS
ok  	go-satranc/internal/realtime	1.890s
goos: linux
goarch: arm64
pkg: go-satranc/internal/server
BenchmarkGameStateJSON-8      	  126696	      8026 ns/op	    3023 B/op	       5 allocs/op
BenchmarkAPIHandlerConfig-8   	  180146	      6556 ns/op	    6150 B/op	      19 allocs/op
BenchmarkLegalMoveScan-8      	  350145	      3800 ns/op	    2016 B/op	       2 allocs/op
PASS
ok  	go-satranc/internal/server	11.083s
```

## Rate-limit capacity and abuse load (P7-01)

Recorded: 2026-11-26T20:49:49Z

Commit at measurement: 8599a95

Go: go version go1.26.8 linux/arm64

Commands:

- `CGO_ENABLED=0 go test ./internal/server/ -run 'TestRateLimitBurst|TestRateLimitStrictAndNormal' -count=1`
- `CGO_ENABLED=0 go test ./internal/server/ -run '^$' -bench BenchmarkRateLimiterConcurrent -benchtime=200x -benchmem -count=1`

```text
--- PASS: TestRateLimitBurstPerIPEnforcesStrictBudget
--- PASS: TestRateLimitBurstIsolatesDistinctIPsAndCredentials
--- PASS: TestRateLimitStrictAndNormalBudgetsDiffer
PASS

goos: linux
goarch: arm64
pkg: go-satranc/internal/server
BenchmarkRateLimiterConcurrent-8   	     200	      1914 ns/op	      64 B/op	       2 allocs/op
```

Interpretation:

- Strict endpoints (`/api/new`, `/api/analyze*`, `/api/auth/*`, `/api/tournaments*`, ...) allow exactly 30 requests per minute per IP and per credential; a 200-request concurrent burst from one IP yielded 30 accepted and 170 HTTP 429 responses with a JSON `{"ok":false,"error":"rate limit exceeded"}` body and `Retry-After: 60`.
- Twenty independent IPs each completed a full 30-request burst without a false positive; a single credential spread across ten IPs was capped at 30 with 10 rejections.
- Normal endpoints accepted 35/35 requests in the same window, confirming the strict/normal budget split.
- Limiter lock cost under 8-way parallel contention: 1914 ns/op, 64 B/op, 2 allocs/op (200 iterations; small sample, indicative only).

## Reproducible gate baseline (V21-45)

Recorded: 2026-11-29 (UTC). Commit: current v2.1 working tree.

Command (identical locally and in CI via `make bench`):

```text
CGO_ENABLED=0 go test -run '^$' -bench=. -benchmem -benchtime=100x ./...
```

Environment recorded with every run:

```text
go: go version go1.26.8 linux/arm64
node: v22.22.1
platform: Linux 6.17.0-PRoot-Distro aarch64
cpus: 4 (local) / GitHub ubuntu-latest (CI; recorded in bench-metadata.txt)
```

The CI job writes `bench-metadata.txt` (date, commit, toolchain, platform, CPU
count, exact command) and `bench-results.log`, uploads both as the
`bench-baseline` artifact, and runs `scripts/bench_gate.sh` on the log. Because
CI hardware differs from the recording machine, the gate checks only for an
order-of-magnitude regression (factor 20) on the two tracked microbenchmarks;
exact numbers below are the *baseline*, not an assertion.

Tracked microbenchmarks (ns/op measured with the command above):

| Benchmark | Package | ns/op | B/op | allocs/op |
|---|---|---:|---:|---:|
| `BenchmarkTTProbeStore-4` | `internal/ai` | 194.8 | 0 | 0 |
| `BenchmarkFromFEN-4` | `internal/chess` | 3825 | 195 | 13 |

These two values were measured at the V21-45 checkpoint with
`-benchtime=100x` with `-run '^$'` so tests cannot compete for CPU on the environment
above; the older 8-CPU numbers in the first table (57.15 ns/op, 1691 ns/op) are
retained as historical context and illustrate why the gate compares only
relative order of magnitude. The script defaults mirror the new values and the
CI threshold is `baseline × 20`.

## Null-move verification comparison (V21-48)

Fixed-depth 5, deterministic seed, 6 s deadline; `TestZugzwangNullVerification`
logs both variants. Scores are from the side to move (Black in all three
positions). The pre-fix run showed null-enabled cutoffs disagreeing with the
null-disabled control; after adding the verification re-search they agree,
at the node counts below.

| Position | Pre-fix null / plain | Post-fix null / plain | Post-fix nodes null / plain |
|---|---:|---:|---:|
| `1nb1qb1r/1pk1B2p/1Np2p1n/rpP5/4P3/8/P2P1PPp/RQ2KBNR b KQ - 2 20` | 385 / 283 | 385 / 385 | 45774 / 55907 |
| `1nq4r/rpk1b2p/1Np1bp1n/1pP5/4P2R/P2P2PN/5P2/1RQ1KB2 b - - 8 32` | -159 / 69 | 69 / 69 | 56457 / 57999 |
| `rnbqkb1r/ppppn2p/5p2/1PP1B3/Q5p1/8/P2PPPPP/RN2KBNR b KQkq - 1 8` | 106 / 155 | 155 / 155 | 17415 / 19488 |

Match harness sanity (post-fix): `go run ./cmd/match --games 2` →
`games=2 W=0 D=2 L=0 score=0.500 plies=320`, with the explicit
"insufficient sample" warning; no strength claim is made from this sample.

## Check-extension comparison (V21-49)

Fixed depth 5, deterministic seed, 4 s deadline, null move off;
`TestCheckExtension` logs the variants. Position
`r5k1/5ppp/8/8/8/8/5PPP/3R2K1 w - - 0 1`:

| `MaxCheckPlies` | Score | Nodes | Elapsed |
|---:|---:|---:|---:|
| 0 (nonextended) | 32 | 8937 | ~0.21 s |
| 1 | 32 | 10296 | ~0.15 s |
| 4 | 32 | 9076 | ~0.14 s |

The extension is applied only at depth >= 3 so low-budget analysis is not
destabilised; `TestAnalyzeMateAndForcedMovesEndToEnd` stayed green. Match
harness post-change: `games=2 W=0 D=2 L=0 score=0.500 plies=320` with the
insufficient-sample warning — no strength improvement is claimed.

## Quiescence pruning comparison (V21-50)

`TestQuiescenceDeltaAndSEEPruning` calls qsearch directly on the kiwipete
position at depth 2, alpha=0: nodes fell from 21 to 8 while the score stayed
226. `TestQuiescenceKeepsCapturesInCheck` confirms that an in-check position
with a legal capture returns identical nodes and score with pruning on and off.

Delta margin is 150 cp. SEE pruning never removes promotions or checking
captures. The `Analysis` profile keeps both pruners disabled: pruning a
marginally losing capture changed a blunder classification in
`TestAnalyzeMistakesEndpointReplaysBlunder`, so analysis stays faithful while
Medium/Hard gameplay search uses the faster qsearch. Match harness post-change:
`games=2 W=0 D=2 L=0 score=0.500 plies=165`, insufficient sample; no strength
claim is made.

## Rule-aware repetition (V21-51)

Search and quiescence now use `chess.ClaimableThreefold` (third occurrence) and
`chess.AutomaticFivefold` (fifth) instead of a twofold draw. `TestRepetitionThresholds`
records counts 1–6; `TestRepetitionOnePriorWithWinningAlternative` shows a mate
in one is no longer scored as a draw at count 2; `TestRepetitionAutomaticFivefoldAndTT`
confirms the forced draw stores no TT entry. Quiescence observes the same
threshold but never mutates the repeats map. Match harness post-change:
`games=2 W=0 D=2 L=0 score=0.500 plies=165`, insufficient sample.

## Independent TT generations (V21-52)

`StartSearch()` is gone; every search calls `NewTTSearch()` for a unique
generation token stored on its `searchCtx`. `TTStoreGen`/`TTProbeGen` tag and
filter by that token, while `TTStore`/`TTProbe` remain as direct-table wrappers
for tests and benchmarks. `TestConcurrentTT` runs two searches in parallel on
non-overlapping key ranges and asserts each keeps 200/200 hits; CI additionally
runs it under `-race`. A same-key write from another search is a physical slot
collision (addressed by V21-53), not a generation invalidation.

## TT replacement and sizing (V21-53)

`TTStoreGen` now uses depth-preferred replacement: a shallower entry never
evicts a deeper one in the same generation. Entries carry an explicit
`occupied` bit so `TTFill`/`TTTotalFill` count real filled slots rather than
every write. `ConfigureTT(shards, bits)` resizes the table (power-of-two shards
1–64, 8–22 bits per shard) when no search is running; `TTConfig` and
`TTMemoryBytes` report the resulting shape and exact byte count. The default
16×2^18 layout is unchanged, so no profile-dependent correctness change is
introduced. `TestTTDepthPreferredReplacement`, `TestTTOccupancyAccounting` and
`TestTTConfigurableSize` cover the policy; match harness stayed
`games=2 W=0 D=2 L=0 score=0.500 plies=165` (insufficient sample).

## Variant terminals and Three-Check leaf cost (V21-54)

The single-legal-move shortcut now uses `variantTerminalScore` (with the
perspective negated back to the original mover) instead of checking only
Three-Check; `TestKOTHSearchWithBareKingsSeeksCenter` and
`TestVariantTerminalScoring` cover KOTH/Three-Check decisiveness.

Three-Check leaf eval (`evaluateForSearch` on
`r3k2r/ppp2ppp/2n2n2/3pp3/8/2N2N2/PPP2PPP/R3K2R b KQkq - 0 8 +0+0`,
Analysis profile, `testing.AllocsPerRun(200)`): **4 allocs/op**, score 417.
The checking-potential scan is capped at `maxThreeCheckScanMoves = 8` legal
moves and uses a direct king-attack test rather than regenerating legal moves
per candidate. Standard-chess evaluation is unchanged.

## Clock-aware time management (V21-56)

`ai.TimeBudgetForClock(remaining, increment, profile)` reserves a safety margin
of at least a quarter of the remaining clock (or the increment, whichever is
larger) with a 100 ms floor, then clamps the allocation to at most a third of
the remaining time and the profile maximum (20 ms floor for live clocks).
Measured with `ai.Hard` (1800 ms max): 1s/0 → 333 ms, 3s/2 → 1000 ms,
60s/0 → 1800 ms. Unlimited/casual games fall back to the profile budget.

The AI goroutine no longer returns on `ctx.Err()`: a deadline cancellation
still plays the best move found so far or a legal fallback, while a superseded
generation (`g.gen` changed by reset/rematch) still suppresses the stale move.
`TestTimeManagement` and `TestAIAlwaysMoves` cover both paths. Note that
`TestAnalyzeMistakesEndpointReplaysBlunder` has a 20 ms analysis budget and is
timing-sensitive under heavy parallel load; it is not edited here.

## Root PVS for MultiPV (V21-57)

`searchMultiPV` probes later root moves with a null window and re-searches
fail-highs with a full window; the top `multiPV` candidates are then re-searched
with a full window at the same depth so published lines keep exact, equal-depth
scores. Start position, depth 3, deterministic seed: full-window sweep 3453
nodes vs root PVS 1605 nodes; head scores agree.

Puzzle verification calls `analyzePositionWithConfig` with root PVS disabled:
several equal mate scores make the head move ordering ambiguous under PVS, and
the puzzle bank requires its specific solution move. This keeps
`TestPuzzleBankHasVerifiedUniqueSolutions` green without changing live analysis.

## Book variety and puzzle cache keys (V21-59)

`BookMoveWithHistory` downweights moves whose child position has already been
seen (25% per repeat, floor 1) instead of banning them; with a fixed seed,
`e2e4` at the start fell from 225/300 to 47/300 when its child hash had 20 prior
occurrences. The book RNG is now seeded deterministically (`SetBookSeed`), and
`game.go` passes the game's hash ledger. Puzzle verification cache keys include
the engine version and verification budget in milliseconds, and the cache is
capped at 512 entries. `OpeningMoves` now rejects variants and malformed FENs
before consulting the ECO index. No test depends on the wall clock.

## Backup timings (V21-71)

`TestBackupRestore` writes 40 users plus 40 ratings, closes the store and
copies `snapshot.json` and `events.jsonl` into a fresh temporary directory:
backup (close/snapshot) ~12 ms, restore copy ~18 ms for a ~14.6 KB snapshot on
the local 4-CPU arm64 machine. These are indicative single-run numbers, not a
performance claim. `scripts/backup_verify.sh` adds SHA-256 verification and a
restore guard that refuses to overwrite an existing store.

## Mandatory CI gates (V21-74)

`make ci` chains `check` (test, vet, all-JS `node --check`, static DOM/asset
audit, build), `cover`, `sse-live`, `observability`, `race` and `bench`. CI also
runs the benchmark threshold gate, the backup smoke and both race harnesses.
`make cover` enforces the floors in `docs/COVERAGE.md`; `make sse-live` exercises
all three SSE endpoints through the real wrapped server; `make observability`
checks request counters and redaction. Locally in Termux, `make ci` stops at the
`race` step because cgo headers are unavailable — CI runs that step on
`ubuntu-latest` (see `docs/RACE_AUDIT.md`).

## Pinned baseline metadata (V21-45)

Commit, toolchain, platform and CPU metadata for the executed benchmark baseline are recorded in `docs/BENCHMARK_BASELINE.md`; CI archives the authoritative `bench-metadata.txt` and `bench-results.log` artifacts.

## Phase 10 allocation work (2026-12-08, arm64)

`go test -run '^$' -bench='BenchmarkIsSquareAttacked|BenchmarkMakeUnmake|BenchmarkGenerateLegalMoves|BenchmarkFENParse|BenchmarkEvaluatePosition|BenchmarkTTProbeStore' -benchmem -count=3 ./internal/chess ./internal/ai`

| Benchmark | ns/op (range) | B/op | allocs/op |
|---|---|---|---|
| IsSquareAttacked | 170–188 | 0 | 0 |
| MakeUnmake | 136–143 | 0 | 0 |
| GenerateLegalMoves | 22,893–24,992 | 2,688 | 2 |
| FENParse | 5,935–7,062 | 224 | 17 |
| EvaluatePosition | 5,930–6,885 | 0 | 0 |
| TTProbeStore | 157–168 | 0 | 0 |

`Evaluate` was 2 allocs/op before replacing per-call slice literals with fixed
arrays; attack detection, make/unmake and TT probe/store were already 0 allocs.
`testing.AllocsPerRun` now fails on an attack/evaluation regression and on a
legal-move allocation above 2/op. The 500-player stress CPU profile is dominated
by syscalls and HTTP, with `GeneratePseudoMoves` the largest chess allocation.
