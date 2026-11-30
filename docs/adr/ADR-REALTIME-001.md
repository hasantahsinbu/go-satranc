# ADR-REALTIME-001 — Realtime transport selection

Status: accepted (v3.0).

TRANSPORT_MODE defaults to a local hub. Ably mirroring requires a configured key and never widens capabilities. SSE replay is bounded to 256 events and publish is non-blocking; a full subscriber loses events rather than stalling the server.
