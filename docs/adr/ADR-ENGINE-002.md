# ADR-ENGINE-002 — Tunable engine surface

Status: accepted (v3.0).

Only knobs on the explicit registry in internal/ai/tuning.go may vary in sweeps; arbitrary weights and production profile defaults are immutable. Matches use a fixed seed, fixed depth and outcome records that discard aborted games. No ELO is claimed below ten games.
