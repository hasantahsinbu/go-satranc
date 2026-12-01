# Exhaustive Forensic Audit — Defect Ledger

Audit date: 2026-12-01. Findings are added only after source tracing or a
reproduction. Severity uses **P0** (critical/security or widespread data loss),
**P1** (high-impact correctness/reliability), **P2** (functional edge case), and
**P3** (low-impact hygiene/UX).

| ID | Severity | Subsystem | Root Cause | Fix Applied | Verification Test | Status |
|---|---|---|---|---|---|---|
| AUD-STRUCT-001 | P2 | Build / JS verification | `make js-smoke` omitted four checked-in regression programs (`board_keyboard_smoke.js`, `chess960_premove_smoke.js`, `logout_dom_smoke.js`, and `pgn_roundtrip.js`), allowing their protected behaviour to regress while the mandatory gate stayed green. | Wired every JavaScript test into the target and added a completeness gate over `scripts/*.js`. | `TestMakefileJSSmokeCoverage`; `make js-smoke` | Fixed |
| AUD-STORE-001 | P1 | Segmented persistence | `WriteSegment` hashes a JSON array while `readSegmentFile` hashes concatenated JSONL event records. Every non-empty segment therefore fails its own checksum and is silently skipped during recovery. | Pending. | `TestSegmentRoundTripChecksum` | Reproduced |
| AUD-STORE-002 | P1 | Segmented persistence | Segment temp files and post-rotation live-log truncation use `os.WriteFile`/`os.Rename` without file and directory `fsync`; acknowledged rotation metadata is not crash-durable as claimed. | Pending. | Source audit plus segment rotation/recovery regression coverage | Confirmed |

## Verification boundary

The final gate results and any environment limitations are recorded here after
all fixes. A green pre-existing test alone is not treated as proof that its
untested edge case is correct.
