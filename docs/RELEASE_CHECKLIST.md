# v2.1.0 release checklist (V21-76)

## Dependency closure

All tasks V21-01 through V21-75 are recorded `DONE` in `TASKS.md` and mirrored
in the `ROADMAP.md` ledger. No task remains `NOT STARTED`, `BLOCKED`, `READY`,
`IN PROGRESS`, `IMPLEMENTED`, `TESTED` or `REVIEWED`.

## Gates run before the tag

| Gate | Command | Evidence |
|---|---|---|
| Tests | `make test` | `CGO_ENABLED=0 go test ./...` green |
| Vet | `make vet` | `go vet ./...` green |
| All JS syntax | `make js-check` | every `web/**/*.js` and `scripts/*.js` passes `node --check` |
| Static DOM/asset audit | `make static-audit` | `TestStaticAudit` green |
| Build | `make build` | stdlib-only binary builds with `CGO_ENABLED=0` |
| Coverage floors | `make cover` | `scripts/cover_gate.sh` PASS against `docs/COVERAGE.md` |
| Live SSE | `make sse-live` | all three wrapped-server streams deliver frames |
| Observability | `make observability` | request counters and redaction verified |
| Backup | `scripts/backup_verify.sh` smoke | create/verify/restore PASS in CI |
| Benchmarks | `make bench` + `scripts/bench_gate.sh` | threshold gate PASS, metadata archived |
| Race | `make race` + harnesses | CI `ubuntu-latest` only; local Termux cannot build cgo race binaries (see `docs/RACE_AUDIT.md`) |
| Security | `TestSecurityRegression`, `TestAuditLog` | zero open Critical/High findings, chain verifies |
| Release smoke | `TestReleaseHTTPSmoke`, `TestE2E`, `TestEmbeddedServiceWorker` | page routes, API, SW and isolated loopback server green |

`make ci` chains the locally runnable gates; the race job is a separate CI job.
On Termux, `make ci` stops at `race` because cgo headers are absent — this is
expected and does not block the tag because CI performs that step.

## Rollback and tagging

- Annotated rollback tag `v2.1.0-rollback` is created at the last pre-release
  commit, so the release can be undone locally with `git reset --hard`.
- Annotated tag `v2.1.0` is created **only in this release task**, after all
  gates and the release commit. The earlier planning audit explicitly did not
  create a tag.
- No `git push` is performed. Only the pre-existing `v2.0.0.2` tag and the two
  v2.1 tags exist locally.

## Post-tag verification

```sh
git tag -n
git diff --check
CGO_ENABLED=0 go test ./...
```
