# Coverage baseline (V21-38)

Recorded with `CGO_ENABLED=0 go test -cover ./...` on the v2.1 working tree.
Numbers are the observed statement coverage at the V21-38 checkpoint. They are
floors: a future change that drops a package below its recorded value is a
regression, even if `go test ./...` still passes.

| Package | Observed | Floor |
|---|---:|---:|
| `go-satranc` (root) | 53.7% | 53.0% |
| `go-satranc/internal/ai` | 88.5% | 87.0% |
| `go-satranc/internal/chess` | 87.1% | 86.0% |
| `go-satranc/internal/matchmaking` | 87.7% | 87.0% |
| `go-satranc/internal/rating` | 75.0% | 75.0% |
| `go-satranc/internal/realtime` | 59.0% | 58.0% |
| `go-satranc/internal/server` | 78.6% | 78.0% |
| `go-satranc/internal/storage` | 39.0% | 38.0% |

`go-satranc/cmd/match` is a CLI wrapper with no business logic and no statements
covered by unit tests; it is excluded from the floor set. `go-satranc/scripts`
contains no instrumented Go statements.

## API route inventory

`internal/server/api_coverage_test.go::TestAPIRouteInventory` enumerates every
dispatched `/api/` case, asserts its route is still wired in `handlers.go`, and
asserts a named request test exists for it. Adding a route without a covering
test, or deleting either half, fails the server package test suite.

The low-coverage packages (`internal/storage`, `internal/realtime`, root) are
tracked by later tasks (V21-44, V21-41, V21-42 respectively); this task records
the baseline only and does not edit existing tests to hide failures.

## V21-74 re-baseline

Floors were re-measured at the V21-74 checkpoint after the Phase 11–13 features
added new (partly exercised) storage and server code. Observed values:
root 53.7%, ai 88.5%, chess 87.1%, matchmaking 87.7%, rating 75.0%,
realtime 59.0%, server 78.6%, storage 39.0%. The floors above were lowered only
where the observed value moved, so they remain floors rather than aspirational
targets. `make cover` runs `scripts/cover_gate.sh`, which fails if a package
disappears from the coverage output or drops below its recorded floor.

## Phase 10 packages

New packages are tracked without inventing floors: `internal/ai/cluster` 73.3%,
`internal/ai/tb5` 12.2% (the heavy generation/codec paths are exercised by the
real CLI milestone), `internal/chess/custom` 63.4%, `internal/coach` 81.5%,
`internal/lan` 67.2%, `internal/stress` 86.3%. Existing floors were not lowered;
the Phase 10 final run is root 74.8%, ai 87.4%, chess 88.8%, matchmaking 87.7%,
rating 75.0%, realtime 72.3%, server 78.1%, storage 55.4%. `make cover` passes.
