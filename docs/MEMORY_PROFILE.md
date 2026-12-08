# Memory and allocation hotspots (V40-54)

Measured with `make bench` (stdlib benchmarks, `CGO_ENABLED=0`, 100x):

- Search TT is sharded and generation-scoped; `ClearTT` is explicit in tests.
  Bounded by shard entry count (`ConfigureTT`).
- Puzzle verification cache is capped at 512 entries; soundness cache at 512.
- Explorer cache is capped at 64 positions and invalidated by a store
  signature derived from game metadata.
- Event log per game is capped at 2048 in-memory events; sessions, rush
  sessions and custom puzzles have deterministic eviction caps.
- IDB fallback maps are user-scoped and cleared on logout; the social cache
  uses `social:<userId>:` keys.

No allocation reduction is claimed without the matching benchmark output.

## Phase 10 stress memory snapshot

CI-safe run (32 players, 10 s): 27,259 requests, 0 unexpected 5xx, peak 150
goroutines, peak heap 36.2 MB. Full manual run (500 players, 90 s, 40 rooms,
4 tournaments): 555,219 requests, 0 unexpected 5xx, 0 panics, peak 2,162
goroutines, peak heap 71.5 MB. Heap `alloc_space` top entries were `net/url`,
`net/textproto.MIMEHeader`, `net/http.Header.Clone`, `GeneratePseudoMoves`,
`io.ReadAll` and HTTP transport request construction. Profiles are written mode
0600 outside the repository and are never exposed at `/debug/pprof`.
