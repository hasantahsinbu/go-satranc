# ADR-STORAGE-001: CGO-Free File-Backed Persistence

Status: Approved (2026-11-26)

## Context

Local builds on Termux require `CGO_ENABLED=0` because cgo headers are unavailable. The project must remain standard-library-only. SQLite via a pure-Go driver is a possible future option, but introducing any new module dependency requires an explicit architecture decision. Live games, rooms, tournaments, sessions, ratings, and analyses currently exist only in memory and are lost on restart.

## Decision

Implement persistence under `internal/storage/` using only the Go standard library:

- An append-only JSONL event log for mutations (`events.jsonl`).
- Periodic atomic JSON snapshots of current state (`snapshot.json.tmp` -> rename to `snapshot.json`).
- A configurable data directory, default `./data`, selected by `GO_SATRANC_DATA_DIR`.
- Repository interfaces for users, sessions, games, game events, ratings, tournaments, and analyses, so a pure-Go SQL driver can be swapped later without changing server logic.
- Runtime state files are excluded from version control via `./data/`.

## Consequences

- No cgo and no new module dependencies.
- Restart recovery loads the latest valid snapshot, then replays events after the snapshot sequence.
- File writes are serialized by the storage engine; snapshots are atomic via temp-file + rename.
- A future SQL implementation only needs to satisfy the repository interfaces; this ADR does not authorize SQL now.
- Single-process deployment is assumed; multi-process concurrent writers are out of scope.

## Validation

- Round-trip unit tests for every repository.
- Crash-recovery tests for truncated JSONL tail and missing/corrupt snapshot fallback.
- Server restart recovery tests for live games and tournaments.
