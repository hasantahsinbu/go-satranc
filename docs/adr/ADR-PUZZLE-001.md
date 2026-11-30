# ADR-PUZZLE-001 — Authoritative timed puzzles

Status: accepted (v3.0).

Rush/Survival clocks, scores and strikes are computed by the server from verified events. Client-supplied score, strike and timestamp fields are ignored. Event IDs are idempotency keys. V21-64 puzzle progression is not duplicated.
