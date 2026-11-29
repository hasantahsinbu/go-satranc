# Opening repertoire (V21-61)

## Endpoints

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/repertoire` | Create (`id` empty) or update (requires matching `version`) |
| GET | `/api/repertoire` | List the caller's white and black repertoires |
| POST | `/api/repertoire/import` | Validate a PGN through the tested import path, then store it verbatim |
| GET | `/api/repertoire/export?id=…` | Return the stored PGN text unchanged |
| POST | `/api/repertoire/delete` | Delete by `id`, with optional version check |

## Ownership and conflicts

The owner is the server-issued identity from `sessionToken` or the session
cookie. Callers without a session share the `guest` owner; guest repertoires are
replaceable by any guest, while signed-in users' repertoires are isolated and
cannot be read, updated or deleted by another identity (403 on update, 404 on
read/delete of a foreign record).

Updates use optimistic concurrency: a client must send the `version` it read.
A stale version returns **409 Conflict** with the current `version` in the
response; the stored line is not overwritten. Successful writes increment the
version. This is intentional conflict behavior — no silent last-write-wins.

## Persistence and cache

Records are append-only `repertoire.put` / `repertoire.delete` events in the
file store with atomic snapshots, so acknowledged writes survive restart
(`TestRepertoireCreateListAndPersistence`). The PGN is stored verbatim: an
import with a variation `(2. Bc4 Nf6)` exports byte-for-byte identical text.

`web/core/storage.js` exposes `core.storage.repertoire` helpers. IndexedDB is a
read cache only (`getCached`, `setCached`, `clearCached`, `sync`); the server is
authoritative and the client never writes a repertoire back to storage
directly.
