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

---

# v3.0.0 release checklist (V30-50)

All V30 tasks V30-01 through V30-50 are recorded `DONE` in `TASKS.md`; the
four formerly BLOCKED tasks (V30-26, V30-27, V30-33, V30-47) were unblocked by
closing the V21-22 partial gap (cookie-only credential delivery).

## Gates executed for this plan

| Gate | Command | Result |
|---|---|---|
| Tests (serialised) | `CGO_ENABLED=0 go test -p 1 ./...` | PASS |
| Vet | `go vet ./...` | PASS |
| JS syntax | `make js-check` | PASS |
| VM frontend smokes | `make js-smoke` | PASS (device-only mobile matrix UNVERIFIED) |
| Static audit | `make static-audit` | PASS |
| Coverage floors | `bash scripts/cover_gate.sh` | PASS |
| Backup verification | `scripts/backup_verify.sh create/verify/restore/verify-json` | PASS |
| Deterministic tuning + corpus | `make v3-gates` | PASS |
| Build | `CGO_ENABLED=0 go build ./...` | PASS |
| Race | `make race` | CI-only (cgo headers absent locally) |

## Tagging policy

The annotated `v3.0.0` tag is **planned, not created** by this run. It must be
created only during release execution, after a final clean gate run and a
local `v3.0.0-rollback` tag at the last pre-release commit. No `git push` is
performed. The gate-integrity test (`TestV3GateIntegrity`) prevents a gate from
being silently removed from `Makefile` or CI.

---

# v4.0.0 release checklist (V40-64)

All V40 tasks V40-01 through V40-64 are recorded `DONE` in `TASKS.md`. The
two originally BLOCKED tasks (V40-46, V40-48) were unblocked by implementing
their prerequisites in this run (spectator evaluation toggle and the QoL
regression suite) with explicit authz and accessibility tests.

Gates: `make ci`, `make js-smoke` (all VM smokes), `make v3-gates`,
`bash scripts/cover_gate.sh`, `make static-audit`, the new fuzz targets
(PGN/diagram, sanitizer, rematch, profanity) and `scripts/backup_verify.sh`.
The annotated `v4.0.0` tag is **planned, not created** by this run; no push
is performed. Device-only mobile checks are recorded as UNVERIFIED with exact
steps rather than claimed as passed.

## Phase 10 gate additions

- [ ] `--gen-tb5` evidence (all requested materials complete/verified, or the
  documented compute limitation with no incomplete file published).
- [ ] `--stress` CI-safe and manual runs recorded; no unexpected 5xx/panic and
  shutdown returns near baseline.
- [ ] Two-viewport browser sweep including `/variant-maker`, `/lan`, `/leagues`,
  `/scanner`, `/report`, `/puzzle-studio`, article/study/room flows.
- [ ] Permissions-Policy is `camera=(self), microphone=(self)` exactly.
- [ ] New smoke scripts are in `make js-smoke`; new assets are in
  `webAssetFiles`, `pageRoutes`, service-worker precache and navigation.
- [ ] `docs/PHASE10_BUG_ANALYSIS.md` and `docs/AUDIT_DEFECTS.md` updated.
