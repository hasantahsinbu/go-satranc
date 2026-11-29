# Coverage baseline (V21-38)

Recorded with `CGO_ENABLED=0 go test -cover ./...` on the v2.1 working tree.
Numbers are the observed statement coverage at the V21-38 checkpoint. They are
floors: a future change that drops a package below its recorded value is a
regression, even if `go test ./...` still passes.

| Package | Observed | Floor |
|---|---:|---:|
| `go-satranc` (root) | 54.3% | 54.0% |
| `go-satranc/internal/ai` | 87.7% | 87.0% |
| `go-satranc/internal/chess` | 86.7% | 86.0% |
| `go-satranc/internal/matchmaking` | 87.7% | 87.0% |
| `go-satranc/internal/rating` | 75.0% | 75.0% |
| `go-satranc/internal/realtime` | 59.0% | 58.0% |
| `go-satranc/internal/server` | 78.7% | 78.0% |
| `go-satranc/internal/storage` | 41.6% | 41.0% |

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
