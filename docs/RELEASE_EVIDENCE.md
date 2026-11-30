# Release gate evidence (V21-76 partial-gap closure)

The v2.1 release checklist claims that every gate is green. This file records
where the evidence actually lives so the claim can be checked instead of
trusted. CI artifacts are the authoritative record; local output is recorded
here with the exact command and status.

| Gate | Local command | Local result | Authoritative evidence |
|---|---|---|---|
| Tests | `CGO_ENABLED=0 go test ./...` | PASS | CI `check` job |
| Vet | `go vet ./...` | PASS | CI `check` job |
| JS syntax | `make js-check` | PASS | CI `check` job |
| Static audit | `make static-audit` | PASS | CI `check` job |
| Build | `make build` | PASS | CI `check` job |
| Coverage | `bash scripts/cover_gate.sh` | PASS | CI `cover` job |
| SSE live | `make sse-live` | PASS | CI `sse-live` job |
| Observability | `make observability` | PASS | CI `observability` job |
| Backup smoke | `scripts/backup_verify.sh` | PASS | CI backup step |
| Benchmarks | `make bench` + `scripts/bench_gate.sh` | PASS | `bench-baseline` artifact |
| Race | `make race` | NOT RUN LOCALLY (cgo headers absent) | `race-logs` CI artifact |

No result above is upgraded to CONFIRMED from a CI configuration alone; CI
artifacts must be linked when the release is executed. The local race build
failure is expected and documented in `docs/RACE_AUDIT.md`.
