#!/usr/bin/env bash
# V21-45 benchmark threshold gate. Reads a `make bench` log and fails when a
# tracked microbenchmark regresses by more than the recorded factor relative to
# the reproducible baseline in docs/BENCHMARKS.md. Hardware varies between CI
# runners, so the gate is deliberately a wide order-of-magnitude bound; exact
# numbers belong in the recorded baseline, not in a brittle assertion.
set -euo pipefail

log=${1:?usage: bench_gate.sh BENCH_LOG}
if [[ ! -f "$log" ]]; then
  echo "bench gate: missing log $log" >&2
  exit 1
fi

# Baseline ns/op measured with `make bench` (benchtime=100x). Override via env
# when recording a new machine baseline; see docs/BENCHMARKS.md.
tt_baseline=${TT_PROBE_BASELINE_NS:-195}
fen_baseline=${FEN_PARSE_BASELINE_NS:-3825}
max_factor=${BENCH_MAX_FACTOR:-20}

extract() {
  local name=$1
  awk -v n="$name" '
    $1 ~ ("^" n "($|-)") {
      for (i = 1; i <= NF; i++) {
        if ($i == "ns/op") { print $(i - 1); found = 1; exit }
      }
    }
    END { if (!found) exit 2 }
  ' "$log"
}

check() {
  local name=$1 baseline=$2 value
  if ! value=$(extract "$name"); then
    echo "bench gate: $name missing from $log" >&2
    exit 1
  fi
  awk -v name="$name" -v v="$value" -v b="$baseline" -v f="$max_factor" '
    BEGIN {
      limit = b * f
      if (v + 0 > limit) {
        printf "bench gate: FAIL %s = %s ns/op, baseline %s ns/op, limit %s\n", name, v, b, limit > "/dev/stderr"
        exit 1
      }
      printf "bench gate: %s = %s ns/op (baseline %s, limit %s) OK\n", name, v, b, limit
    }
  '
}

check BenchmarkTTProbeStore "$tt_baseline"
check BenchmarkFromFEN "$fen_baseline"
echo 'bench gate: PASS'
