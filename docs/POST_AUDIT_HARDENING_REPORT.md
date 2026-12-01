# Post-Audit Critical Hardening — Final Report

Date: 2026-12-01. Branch `master`, starting commit `b61d616`,
report commit is the final head. All five mandated subsystems were implemented,
tested and committed; the working tree is clean.

## 1. Session epoch crash + durability (`e789bef`)

- `SessionManager.epochs` is now guarded by a dedicated `epochMu sync.RWMutex`;
  `epochWriteMu` serialises bump-and-persist so concurrent revocations cannot
  overwrite each other's snapshots. Every read (`Issue`, `Validate`,
  `epochOf`) takes the read lock; no unlocked map access remains.
- Epochs persist atomically through `storage.FileStore.PutEpochs/GetEpochs`
  (`session-epochs.json`: temp file → `Sync` → `Rename` → directory `Sync`),
  and are reloaded in `NewSessionManager` at startup.
- `TestSessionEpochConcurrentStress`: 120 goroutines × 2 s of `Issue` /
  `RevokeAll` / `Validate` — Go's runtime map detector would abort the process
  on any unsynchronised access; it passes with `CGO_ENABLED=0`.
- `TestSessionEpochPersistsAcrossRestart`: revoked tokens stay invalid after a
  store close/reopen; new tokens remain valid.
- Also fixed a date-dependent PGN test that had passed only because the
  November date header contained the substring `"1."`.

## 2. Storage index + non-blocking writes (`57bea51`)

- `FileStore` keeps a normalised `username -> userID` map rebuilt on open and
  updated on every user put/delete (including replay). `GetUserByUsername` is
  O(1); account register/login/find use it instead of `ListUsers` scans.
- `mu` is now an `RWMutex` (all read methods take `RLock`). Physical writes
  happen under a separate `diskMu`; `commit` serialises the event through
  disk I/O and applies to memory under a brief lock, so no read waits on
  `fsync`. Snapshot/compaction copy state under a brief `RLock` and write
  under `diskMu`. `AppendGameEvent` and `RotateSegments` were converted too.
- Tests: index correctness + reload, case-insensitive lookup, username update,
  60 concurrent registrations with full log replay, 8 readers during writes,
  parallel-login service test, `BenchmarkUsernameLookup`.

## 3. Proxy-aware rate limiter (`de4cd3c`, `b160e22`, `ced6c02`)

- `extractClientIP` safely parses `CF-Connecting-IP`, leftmost valid public
  `X-Forwarded-For` hop, and `X-Real-IP` with `net.ParseIP`; malformed values
  are ignored. `TRUST_PROXY` boolean and `TRUST_PROXY_CIDRS` configure trust;
  by default only private/loopback peers are trusted, so a public client
  cannot spoof its way into a fresh bucket.
- `allowKey` touches only the active bucket (O(1)); a fixed-size FIFO ring
  gives O(1) eviction. Expired buckets are removed by one context-bound
  janitor goroutine (1-minute ticker) that exits on shutdown; handlers built
  without a context spawn no goroutine.
- `APIHandler(mgr, ctx...)` / `newHandler(mgr, fs, ctx...)` thread the server
  context from `main.go`.
- Tests: header precedence/spoofing, distinct buckets behind one proxy,
  janitor cleanup + cancellation, plus the existing tier/budget tests.

## 4. AI resource bounds (`dd2fa0b`)

- All bot searches (`SearchDetailed`, `SearchDetailedWithHistory`) acquire a
  bounded semaphore sized by `CHESS_AI_MAX_CONCURRENCY` or `NumCPU`, honouring
  cancellation and deadline while waiting; cancelled games get a legal
  fallback move instead of a dropped turn.
- Transposition table defaults to **16 MB** via `CHESS_TT_MB` (was ~128 MB),
  with power-of-two entry counts and configurable up to 128 MB+.
  Fixed a real sharding bug: shard selection now uses high key bits while
  slot selection uses low bits — previously both used low bits, collapsing
  the table to one shard's distinct slots.
- Tests: TT sizing boundaries (1/16/128 MB), boundary-key store/probe,
  semaphore peak ≤ 2 under 8 concurrent searches, cancellation while queued.
- Stabilised a 20 ms analysis test that flaked under load (V40-F-01).

## 5. Incremental board rendering (`bcec15d`, `31cd891`)

- `renderSquares` creates the 64 square nodes once per host in a `WeakMap`,
  then diffs piece / selection / legal-target / capture / last-move / check /
  premove state in place. It preserves drag-owned classes and never sets
  `host.innerHTML`; flips reorder existing nodes rather than replacing them.
- All local `<script src>` tags in `web/*.html` now use `defer` (112 tags),
  preserving execution order and unblocking first paint.
- Added `100dvh`, all four `env(safe-area-inset-*)` rules to header, dock,
  nav, modals, and a `max-width:420px` / 44px touch-target block.
- `scripts/board_incremental_smoke.js` proves node identity is preserved
  across moves, highlights, drag classes and flips. `static_audit_test.go`
  now rejects render-blocking script tags and `host.innerHTML` wiping.
- Updated an asset test whose regex assumed non-deferred tags.

## Mandatory verification (executed separately; exact exit statuses)

| # | Command | Exit | Result |
|---|---------|------|--------|
| 1 | `go test ./...` | 0 | PASS — all 9 packages |
| 2 | `go vet ./...` | 0 | PASS — no diagnostics |
| 3 | `CGO_ENABLED=0 go test ./...` | 0 | PASS — all packages |
| 4 | `CGO_ENABLED=0 go build ./...` | 0 | PASS — pure-Go build |
| 5 | `make js-check` | 0 | PASS — all JS files parse |
| 6 | `make js-smoke` | 0 | PASS — 18 gates incl. new board diff gate |
| 7 | `make static-audit` | 0 | PASS — DOM/asset/script audit |

Notes: the race detector remains unavailable in this proot environment
(missing libc headers); no race result is claimed. Mobile device/visual
verification is limited to the VM/static smoke gates.

## Commit list (this mission)

| Commit | Message |
|--------|---------|
| `e789bef` | fix(auth): protect session epoch map with RWMutex and persist epochs atomically |
| `57bea51` | perf(storage): add O(1) username index and non-blocking group-commit persistence |
| `de4cd3c` | fix(ratelimit): support reverse-proxy client IPs and O(1) bucket cleanup |
| `b160e22` | fix(ratelimit): wire server context into handler janitor lifecycle |
| `dd2fa0b` | perf(engine): add AI search concurrency semaphore and configurable TT memory |
| `bcec15d` | perf(ui): implement incremental 64-square board DOM diffing, deferred scripts, and mobile safe-area polish |
| `31cd891` | test(ui): update asset assertions for deferred script tags |
| `ced6c02` | fix(ratelimit): only trust proxy headers from internal peers by default |
