# go-satranc — Practical Task Tracker

Companion to `ROADMAP.md`. This file tracks execution status only. Updating this file and `ROADMAP.md` is part of every checkpoint.

Status values: `TODO`, `IN PROGRESS`, `BLOCKED`, `DONE`.  
Evidence values: `[S]` source-inspection finding, `[R]` runtime-confirmed, `[A]` assumption/recommendation.

## Execution rules

1. One task per commit. No unrelated changes.
2. Critical bug fixes require the regression test before or alongside implementation.
3. Preserve existing APIs and frontend behavior unless the task explicitly requires a change.
4. No SQLite, PostgreSQL, NNUE, Syzygy, or new module dependency without the relevant ADR.
5. A concurrency bug may be marked `[R]` only after `go test -race` reproduces or validates it.
6. Complete the checkpoint checklist below before marking a task `DONE`.

## Checkpoint checklist (copy into the task note)

- [ ] Task-specific regression test run
- [ ] `go test ./...`
- [ ] `go vet ./...`
- [ ] `go test -race ./...` in CI for concurrency/security tasks
- [ ] `node --check` on affected JS
- [ ] Static asset/DOM audit for frontend tasks
- [ ] `git diff --check`
- [ ] `git diff --stat`
- [ ] `git diff` reviewed
- [ ] `ROADMAP.md` updated
- [ ] `TASKS.md` updated
- [ ] Small focused commit created: `<type>(<scope>): <description>`

Commit examples:

- `fix(server): harden arena host authorization`
- `fix(chess): correct draw precedence`
- `test(server): reproduce arena pairing race`
- `docs(roadmap): move security mitigations into phase 1`

---

## Priority queue — Recommended first 10

| Order | ID | Why now | Parallel? |
|---|---|---|---|
| 1 | P0-04 | CI/race gate prerequisite for runtime evidence | No |
| 2 | P1-15 | Race harness; needed before calling races `[R]` | Yes, after P0-04 |
| 3 | P1-11 | Small critical authz fix | Yes |
| 4 | P1-12 | Token/key leakage mitigation | Yes |
| 5 | P1-13 | Global rate limiting / DoS mitigation | Yes |
| 6 | P1-14 | Request-size and query-length limits | Yes |
| 7 | P1-01 | Arena `Status` fix after regression test | After P1-15 |
| 8 | P1-02 | Arena `Finished` fix after regression test | After P1-15; separate commit |
| 9 | P1-03 + P1-04 | Series atomicity and seat-color swap | Sequence together |
| 10 | P1-05 + P1-08 | Unified finish bookkeeping and timeout hooks | After P1-03 |

---

## Phase 0 — Audit, CI, baselines

| ID | Task | Status | Pri | Deps | Regression test / evidence | Acceptance | Checkpoint | Commit |
|---|---|---|---|---|---|---|---|---|
| P0-01 | Finalize audit documents | DONE | High | None | `[S]`; 14 deliverables reviewed | Docs complete; no source modified | Complete | c7a422c |
| P0-02 | Benchmark suite skeleton | DONE | High | P0-01 | `[R]` benchmarks executed with `-benchtime=100x -benchmem` | All new benchmarks compile and run | Complete | 5775600 |
| P0-03 | Record baseline profiles | DONE | High | P0-02 | `[R]` benchmark output stored in `docs/BENCHMARKS.md` | Numbers stored with date/machine/commit | Complete | 94219cc |
| P0-04 | CI test/vet/build/race skeleton | DONE | High | P0-01 | `[A]` CI config added; local make gates pass | `make test vet js-check build` passed; `make -n ci` valid; race job present | Complete | 97b2185 |

## Phase 1 — Critical correctness, concurrency, immediate security

| ID | Task | Status | Pri | Deps | Regression test (first) | Acceptance | Evidence | Checkpoint | Commit |
|---|---|---|---|---|---|---|---|---|---|
| P1-01 | Arena `Status` lock fix | DONE | Critical | P1-15 | `[S]` race harness added; local race unavailable | `a.Status` now read under `m.mu`; harness passes without race detector | `[S]` | Complete | e990c7f |
| P1-02 | Arena `Finished` lock fix | DONE | Critical | P1-15 | `[S]` race harness added; local race unavailable | Pairing flag snapshotted under lock; harness passes without race detector | `[S]` | Complete | b1677c4 |
| P1-03 | Atomic series transition | DONE | Critical | P1-01, P1-02 | `[S]` race harness + non-race deadlock test | `room.mu` held throughout transition | `[S]` | Complete | 3bf6b2c |
| P1-04 | Swap seat colors in Bo3/Bo5 | DONE | Critical | P1-03 | `[R]` state test reproduced unswapped seats | Both seats have correct colors and legal-move views after swap | `[R]` | Complete | 3bf6b2c |
| P1-05 | Unified finish bookkeeping | DONE | Critical | P1-03 | `[R]` timeout hook test reproduced missing notification | Moves/actions/timeouts notify hooks exactly once | `[R]` | Complete | 2bf0e00 |
| P1-06 | Draw precedence + 75-move rule | DONE | Critical | None | `[R]` HTTP/AI tests reproduced draw-before-mate and 50-move auto draw | Mate wins at 100; 150 plies draw; 100 claimable, not automatic | `[R]` | Complete | b8a0a20 |
| P1-07 | Variant-aware terminal rules | DONE | High | P1-06 | `[R]` HTTP test reproduced bare-king KOTH auto-draw | KOTH bare kings not auto-drawn; Atomic bare kings remain drawn | `[R]` | Complete | 9a171e5 |
| P1-08 | Timeouts invoke hooks; janitor order | DONE | High | P1-05 | `[R]` timeout hook test reproduced missing notification | Timeout hooks invoked; arena Tick runs before room expiry cleanup | `[R]` | Complete | 2bf0e00 |
| P1-09 | Reset berserk flags | DONE | Medium | None | `[R]` `TestRematchClearsBerserkFlags` reproduced stale flags | New game starts fresh eligibility | `[R]` | Complete | be2b7e2 |
| P1-10 | Request cancellation for analysis/eval | DONE | High | None | `[R]` canceled-context HTTP test reproduced long-running work | Cancelled requests return 499 promptly; search workers receive context | `[R]` | Complete | b46e2f2 |
| P1-11 | Host-action authz hardening | DONE | Critical | None | `[R]` HTTP test reproduced missing/foreign host bypass | Invalid host gets JSON 403; valid unchanged | `[R]` | Complete | c23a493 |
| P1-12 | Stop token/key leakage | DONE | Critical | None | `[R]` HTTP/SSE tests reproduced token map and query-key acceptance | No tokens in arena SSE; no API secret in URL; UI key field now read-only | `[R]` | Complete | 72c8377 |
| P1-13 | Global rate limiting | DONE | Critical | P0-04 | `[R]` HTTP tests showed unlimited `/api/new` requests | 429 JSON after strict budget; per-IP and per-credential budgets; chat composed | `[R]` | Complete | 749ddda |
| P1-14 | Request-size/query limits | DONE | High | None | `[R]` HTTP tests reproduced unbounded query and editor clock values | 1 MiB JSON cap verified; bounded queries; editor clock clamped | `[R]` | Complete | 2218593 |
| P1-15 | Race reproduction harness | DONE | Critical | P0-04 | `[S]` harness added; local race blocked by missing cgo headers | Targeted race tests present; CI race job configured; labels remain `[S]` locally | `[S]` | Complete | eec7d4a |

## Phase 2 — Engine

| ID | Task | Status | Pri | Deps | Regression test (first) | Acceptance | Checkpoint | Commit |
|---|---|---|---|---|---|---|---|---|
| P2-01 | Repetition-aware search | DONE | High | P1-06 | `[R]` `TestSearchAvoidsReturningToRepeatedPosition` | Search avoids repeating drawn positions; game hash history passed into search | Complete | db20d75 |
| P2-02 | TT rule-state hardening | DONE | High | P2-01 | `[R]` `TestTTRuleStateSeparatesDrawContexts` | TT keys include halfmove and repetition context | Complete | 84fe405 |
| P2-03 | SEE + capture pruning | DONE | High | None | `[R]` `TestStaticExchangeEvaluation` | SEE used in capture ordering; bad captures pruned in quiescence | Complete | 77fc3ac |
| P2-04 | PVS | DONE | Medium | P2-01, P2-02 | `[R]` mate, TT and iterative-deepening suites pass with PVS | Zero-window search + re-search on fail-high | Complete | fefd130 |
| P2-05 | Aspiration windows | DONE | Medium | P2-04 | `[R]` depth and mate regression tests pass | Narrow root window with full re-search on fail-low/high | Complete | c0d1cb4 |
| P2-06 | Move-ordering upgrades | DONE | Medium | None | `[R]` counter-move test + BenchmarkOrderMoves (baseline 30921 ns/op -> 9209 ns/op locally) | sort.Slice ordering and counter-move bonus; mate suite green | Complete | be33249 |
| P2-07 | Single-pass MultiPV | DONE | Medium | P2-04 | `[R]` generation-count and sorted-line tests | One iterative deepening pass; comparable sorted candidate lines | Complete | 2e7ee62 |
| P2-08 | Chess960 analysis FEN fix | DONE | High | None | `[R]` `TestChess960AnalysisDerivesRooksFromBoard` | Rook files derived from board for variant analysis | Complete | d6c3a47 |
| P2-09 | PGN/SAN import | DONE | Medium | None | `[R]` round-trip, FEN/comment/variation/promotion tests | Export/import/export stable for main line | Complete | 8258f66 |

## Phase 3 — Backend/persistence/session migration

| ID | Task | Status | Pri | Deps | Regression test (first) | Acceptance | Checkpoint | Commit |
|---|---|---|---|---|---|---|---|---|
| P3-00 | ADR-STORAGE-001 | DONE | Critical | None | `[A]` ADR approved; no runtime test | CGO-free JSONL+snapshot storage approved; ./data ignored | Complete | b4d56be |
| P3-01 | Storage interfaces | DONE | High | P3-00 | `[R]` compile-time implementation test | Repos for users/sessions/games/events/ratings/tournaments/analyses | Complete | bac4ad4 |
| P3-02 | Approved storage implementation | DONE | High | P3-01 | `[R]` round-trip, truncated-tail and corrupt-snapshot recovery tests | JSONL + atomic snapshot engine matches ADR; stdlib only | Complete | e5bab9a |
| P3-03 | Full session/token model | DONE | Critical | P1-11..P1-14, P3-02 | `[R]` issue/validate/seat-authz matrix tests | Server-issued sessions with legacy clientId compatibility | Complete | 1a0ca60 |
| P3-04 | Persist games/events | DONE | High | P3-02 | `[R]` `TestActiveGameSurvivesManagerRestart` | Active game state and event stream survive manager restart | Complete | fb835c3 |
| P3-05 | Persist tournaments/statistics | DONE | Medium | P3-02, P3-03 | `[R]` `TestTournamentStandingsSurviveManagerRestart` | Tournaments and standings survive manager restart | Complete | f9c5d9d |
| P3-06 | Glicko-2 service | DONE | Medium | P3-05 | `[R]` direction, strength and idle-period tests | Per-variant Glicko-2 service with unit tests | Complete | 505a348 |
| P3-07 | SSE resume/replay | DONE | Medium | P3-02 | `[R]` `TestHubReplayAfterLastEventID` | Last-Event-ID replay wired into room and arena SSE handlers | Complete | 06710be |

## Phase 4 — Frontend

| ID | Task | Status | Pri | Deps | Regression test (first) | Acceptance | Checkpoint | Commit |
|---|---|---|---|---|---|---|---|---|
| P4-01 | Extract shared SVG/nav | DONE | Medium | None | `[R]` static audit: 0 duplicated defs/nav, shell present on all pages | Shared shell injected from `/shared-shell.js` | Complete | c21cae7 |
| P4-02 | Core modules | DONE | High | None | `[R]` node --check + static audit | `window.GSCore` available on all pages; `window.GS` unchanged | Complete | b7f09cf |
| P4-03 | Split analysis.js imports | DONE | High | P4-02 | `[R]` node --check + audit: no `with(S)` | Explicit GS/Core destructuring; analysis page wiring intact | Complete | 53b8125 |
| P4-04 | Board/arrow renderer extraction | DONE | High | P4-02 | `[R]` fake-DOM board smoke + static audit | Shared GSBoard renderer used by play and analysis | Complete | 74564ac |
| P4-05 | Page controllers | DONE | Medium | P4-02 | `[R]` static audit: 7 controllers present | Page-specific init moved out of shared.js `init()` | Complete | 13fae74 |
| P4-06 | Accessibility pass | DONE | High | P4-04 | `[R]` a11y static audit + node --check | Focus rings, skip link, grid keyboard nav, aria-live, dialog focus restore | Complete | 95c8dd9 |
| P4-07 | Timer/state scheduler | DONE | Medium | P4-02 | `[R]` timer audit: eval/ai/room/arena/ping/rush registered | Page-aware GSTimers scheduler; only clock timer remains direct | Complete | 1c8db47 |
| P4-08 | SW hash versioning | DONE | Medium | P4-01 | `[R]` asset-manifest route test + SW static audit | Cache version derived from SHA-256 of embedded assets | Complete | 88eb2ac |

## Phase 5 — Analysis/training

| ID | Task | Status | Pri | Deps | Regression test (first) | Acceptance | Checkpoint | Commit |
|---|---|---|---|---|---|---|---|---|
| P5-01 | Evaluation graph | DONE | Medium | P4-04 | `[R]` static test + node --check | Responsive eval graph with hover tooltip and click-to-jump | Complete | 82297ea |
| P5-02 | Classification v2 | DONE | Medium | P2 | `[R]` deterministic brilliant/bucket unit tests | Phase, material, forced-line and alternative signals; Brilliant only under strict criteria | Complete | b063af0 |
| P5-03 | Opening explorer | DONE | Medium | P3-05 | `[R]` API test aggregates saved-game stats | `/api/opening/explorer` + /analysis panel with ECO and W/D/L per move | Complete | cb425f5 |
| P5-04 | Puzzle verification | DONE | High | P2 | `[R]` `TestPuzzleBankHasVerifiedUniqueSolutions` + `TestVerifyPuzzleUniqueRejectsAmbiguousOrWrong` | Engine best move matches solution with an unambiguous margin; `PuzzleByID` serves only verified puzzles | Complete | 79d21fd |
| P5-05 | Review mistakes queue | DONE | Medium | P5-01, P5-02 | `[R]` `TestAnalyzeMistakesEndpointReplaysBlunder` (httptest server) | Replayable queue with pre/post FEN, played move and engine best move | Complete | 77986af |
| P5-06 | Endgame practice | DONE | Low | P2, P5-04 | `[R]` `TestEndgameDrillBankIsVariantAware` + `TestEndgameVerifyEndpointSolvesDrill` | Dedicated `/endgame` mode; variant goals validated before client moves | Complete | 283a8cd |

## Phase 6 — Accounts/ratings/competitive

| ID | Task | Status | Pri | Deps | Regression test (first) | Acceptance | Checkpoint | Commit |
|---|---|---|---|---|---|---|---|---|
| P6-01 | User accounts | DONE | High | P3-03 | `[R]` `TestPasswordHashUsesSaltedPBKDF2` + `TestAuthRegisterLoginMeLogoutHTTP` | Salted PBKDF2 hashes; register/login/me/logout; no plaintext secrets in responses; guest play unchanged | Complete | d711059 |
| P6-02 | Rating exposure | DONE | Medium | P3-06, P6-01 | `[R]` `TestRatingServicePersistsPerUserAndVariant` + `TestRatingsAPIExposure` | Five per-variant pools persisted and exposed; shown in profile, lobby badge and game header; guest play unchanged | Complete | b0c08fd |
| P6-03 | Real round-robin | DONE | Medium | P1, P3-05 | `[R]` `TestRoundRobinSchedulesEveryPairOnce` + `TestRoundRobinSchedulePersistsInSnapshot` | Full round-robin pairings with balanced colours, no overlapping rounds, schedule persisted | Complete | 7cb94a3 |
| P6-04 | Enforce berserk/tournament rules | DONE | High | P1-11..P1-14, P6-01 | `[R]` `TestBerserkRejectedWhenTournamentDisallowsIt` + `TestBerserkUsesServerSeatAndRejectsForeignIdentity` | `AllowBerserk` and pairing eligibility enforced; server seat colour; no game-id bypass | Complete | 83e9745 |
| P6-05 | Matchmaking | DONE | Low | P3, P6-01 | `[R]` `TestQueueSimulationPairsFairly` + `TestMatchmakingAPIJoinsAndPairsPlayers` | Rating-aware queue by variant/time control with expanding range; both players notified | Complete | e97db84 |

## Phase 7 — Production readiness

| ID | Task | Status | Pri | Deps | Regression test (first) | Acceptance | Checkpoint | Commit |
|---|---|---|---|---|---|---|---|---|
| P7-01 | Load/abuse tests for rate limits | DONE | High | P1-13 | `[R]` `TestRateLimitBurstPerIPEnforcesStrictBudget` + `TestRateLimitBurstIsolatesDistinctIPsAndCredentials` | 30/200 budget under concurrent burst; JSON 429 + `Retry-After`; metrics in `docs/BENCHMARKS.md` | Complete | cbb6151 |
| P7-02 | Security headers/CSP | DONE | High | None | `[R]` `TestSecurityHeadersOnAllPages` + `TestSecurityHeadersOnEmbeddedPages` | CSP/nosniff/DENY/Referrer/Permissions on all pages; HSTS only on secure; SW and same-origin JS unaffected | Complete | 3fa6e66 |
| P7-03 | Graceful shutdown/drain | DONE | High | P3 | `[R]` `TestManagerFlushPersistsLiveGamesAndArenas` + `TestBackgroundWorkersStopOnCancel` + `TestEvaluatorWorkersExitOnStop` | Context-driven ticker shutdown, evaluator drain, full state flush before exit | Complete | 85c6ef8 |
| P7-04 | Observability | DONE | Medium | P3 | `[R]` `TestStructuredLogRedactsSecrets` + `TestHealthAndMetricsEndpoints` | Redacted JSON logs; `/healthz` and `/api/metrics` with uptime, live counts and request counters | Complete | 2e78239 |
| P7-05 | Secret removal/release hygiene | DONE | High | All | `[R]` `TestReleaseHygieneGitignore` + `TestReleaseHygieneNoHardcodedSecrets` + `TestReadmeCoversReleaseTopics` | Binary untracked but present locally; no hardcoded secrets; README covers features/architecture/build/test/run | Complete | 0c7a03c |
| P7-06 | Release hardening | DONE | High | All | `[R]` `TestReleaseHTTPSmoke` + full Section 12 gate run | All gates green; nested assets fixed; all phases complete; annotated `v2.0.0.2` tag | Complete | 0e29c13 |

---

## Evidence log

| Finding | Evidence | Runtime confirmation | Notes |
|---|---|---|---|
| Arena `Status` unsynchronized read | `[S]` | Not confirmed | Race detector not run locally |
| Arena `Finished` unsynchronized read | `[S]` | Not confirmed | Race detector not run locally |
| Bo3 non-atomic transition | `[S]` | Not confirmed | Race harness added; CI race pending |
| Bo3 seat-color swap | `[R]` | Confirmed by `TestSeriesNextGameSwapsSeatColors` | State test showed host stayed White before fix |
| Timeout missed result hooks | `[R]` | Confirmed by `TestRoomTimeoutNotifiesGameOverOnce` | Timeout produced no game-over notification before fix |
| Draw precedence and 75-move rule | `[R]` | Confirmed by `TestQuietMateAtHalfmove100IsNotDraw` and AI search test | Mate at halfmove 100 was scored as draw; 50-move clock ended games automatically |
| KOTH insufficient-material misclassification | `[R]` | Confirmed by `TestKOTHBareKingsAreNotAutomaticallyDrawn` | Bare-king KOTH was declared drawn before fix |
| Berserk flags survive reset | `[R]` | Confirmed by `TestRematchClearsBerserkFlags` | Rematch exposed stale berserk eligibility before fix |
| Analysis ignores request cancellation | `[R]` | Confirmed by `TestCanceledAnalysisRequestsReturnPromptly` | Canceled request ran a full analysis before fix |
| Host auth bypass | `[R]` | Confirmed by `TestTournamentHostAuthorization` | HTTP test showed 200 for missing host before fix |
| Token leakage in arena SSE | `[R]` | Confirmed by `TestArenaPairingEventDoesNotLeakTokens` | Public SSE payload contained token map before fix |
| Ably key exposure via URL | `[R]` | Confirmed by `TestAblyTokenEndpointRejectsQueryKey` | Endpoint minted token from query-supplied key before fix |
| Missing API rate limits | `[R]` | Confirmed by `TestAPIRateLimiter*` | Strict endpoint accepted unlimited requests before fix |
| Unbounded query / editor clock inputs | `[R]` | Confirmed by `TestAPIQueryLengthLimit` and `TestEditorRoomClampsClockSettings` | HTTP tests showed 404 for long query and unclamped editor room clock |

Do not change any row from `[S]` to `[R]` without a linked race test output, HTTP test output, or browser reproduction note.
