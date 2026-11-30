# ADR-SOCIAL-001 — Shareable challenges and social data

Status: accepted (v3.0).

Challenge links carry a version, HMAC, expiry and public preferences only — never tokens, passwords or private room IDs. Replay is bounded. Private rooms never open from a link. Badges and leaderboards derive from server records; IndexedDB is a user-scoped read cache.
