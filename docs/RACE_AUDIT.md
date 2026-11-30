# Race-detector harness and finding labels (V21-41)

## Why this file exists

The audit classified three concurrency findings as **SUSPECTED**, not
CONFIRMED, because `CGO_ENABLED=1 go test -race` cannot build in the audit
environment (missing libc/cgo headers: `stdlib.h`, `stdint.h`, `errno.h`,
`stdio.h`). A static race reading is never upgraded without linked
`-race` output. This file records the harness that produces that output and
keeps the labels honest until it exists.

## Harness

`internal/server/race_harness_test.go` (pre-existing) covers:

| Test | SUSPECTED finding | Interleaving |
|---|---|---|
| `TestRaceHarnessArenaStatusAndPairing` | arena `Status`/`Finished` | join / host action / tick |
| `TestRaceHarnessArenaPairFinished` | arena result recording | tick / result recording |
| `TestRaceHarnessSeriesTransition` | best-of-3 transition | series result / rematch |

`internal/server/race_broadcast_test.go` (added in V21-41) covers the third
finding:

| Test | SUSPECTED finding | Interleaving |
|---|---|---|
| `TestRaceBroadcastSeatInterleaving` | `Broadcast` seat-ID window (`room.go`: IDs read under `room.mu`, released, then re-locked in `snapshotLocked`) | broadcast / leave / join / snapshot, with every published state payload validated |
| `TestRaceSnapshotConcurrentWithBroadcast` | torn room state under concurrent readers | 300 broadcasts vs 300 snapshots |

All tests use bounded loops and bounded deadlines; none uses `time.Sleep`.

## CI wiring

`.github/workflows/ci.yml` race job now:

1. runs `make race` (full suite) and tees output to `race-full.log`;
2. runs `CGO_ENABLED=1 go test -race ./internal/server -run 'TestRace' -count=1 -v`
   and tees output to `race-harness.log`;
3. uploads both logs as the `race-logs` artifact on every outcome.

GitHub's default `bash -e -o pipefail` makes a race report fail the job, so a
newly detected race is not silently archived.

## Current labels

| Finding | Label | Evidence |
|---|---|---|
| arena `Status`/`Finished` | SUSPECTED | harness present; CI `-race` output pending |
| best-of-3 transition | SUSPECTED | harness present; CI `-race` output pending |
| `Broadcast` seat window | SUSPECTED | harness present; CI `-race` output pending |

**No label is upgraded in this task.** To upgrade one, link the CI
`race-harness.log` artifact: a clean run permits "REFUTED (CI output: <run URL>,
artifact `race-logs`)"; a report with a stack trace permits "CONFIRMED" and
requires a follow-up fix task. The earlier note that races fixed by V21-07 or
V21-68 may change locking is still valid; re-run the job after those changes.

## Local evidence record (V21-41 partial gap closure)

`CGO_ENABLED=1 go test -race ./...` cannot build in the Termux shell used for
this repository: the cgo toolchain cannot find `pthread.h`, `stdlib.h`,
`stdint.h` and `errno.h`. Therefore no race result is claimed locally. The
authoritative `-race` logs are produced by the `race` job in
`.github/workflows/ci.yml` and uploaded as the `race-logs` artifact via
`actions/upload-artifact@v4`; the harness targets are
`TestRace*`, `TestConcurrentTT` and the full suite. Static findings remain
`SUSPECTED` until those linked CI logs say otherwise.
