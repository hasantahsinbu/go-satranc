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
