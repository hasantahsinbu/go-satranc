# ADR-FRONTEND-001 — Frontend decomposition and IDB migration (V40-51/52)

Status: accepted (v4.0).

1. `window.GS`, `GSBoard`, `GSAccount` and `GSCore` facades remain stable;
   controllers under `web/pages/` keep registering `GSPages.<page>`.
2. Cross-cutting features (chat, archive filters, rematch, command palette)
   are additive IIFEs that use only stdlib browser APIs.
3. IndexedDB version 5 keeps `puzzleRush` with `keyPath:'id'` so version 3/4
   records remain readable; new stores are created only when absent.
4. Migrations never delete records. A failed upgrade leaves the previous
   version usable through `dbFallback`, which is bounded and scoped by user.
