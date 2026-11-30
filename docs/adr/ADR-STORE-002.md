# ADR-STORE-002 — Portable backup and restore

Status: accepted (v3.0).

Backups are versioned, checksummed JSON with all record types except sessions and password hashes. Restore targets must be isolated and empty; per-owner import rejects any foreign record before writing. Existing events.jsonl and snapshot.json readers remain valid.
