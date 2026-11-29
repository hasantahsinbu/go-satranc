#!/usr/bin/env bash
# V21-45/V21-74: run the coverage suite and enforce the floors recorded in
# docs/COVERAGE.md. A package that disappears or drops below its floor fails CI.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
log=$(mktemp)
trap 'rm -f "$log"' EXIT
CGO_ENABLED=0 go test -cover ./... 2>&1 | tee "$log"

check() {
  local pkg=$1 floor=$2 value
  value=$(awk -v p="$pkg" '
    $1 == "ok" && $2 == p {
      for (i = 1; i <= NF; i++) {
        if ($i == "coverage:") { gsub(/%/, "", $(i + 1)); print $(i + 1); exit }
      }
    }' "$log")
  if [[ -z "$value" ]]; then
    echo "cover gate: FAIL $pkg has no coverage line" >&2
    exit 1
  fi
  awk -v p="$pkg" -v v="$value" -v f="$floor" 'BEGIN {
    if (v + 0 < f + 0) {
      printf "cover gate: FAIL %s = %s%%, floor %s%%\n", p, v, f > "/dev/stderr"
      exit 1
    }
    printf "cover gate: %s = %s%% (floor %s%%) OK\n", p, v, f
  }'
}

check go-satranc 53.0
check go-satranc/internal/ai 87.0
check go-satranc/internal/chess 86.0
check go-satranc/internal/matchmaking 87.0
check go-satranc/internal/rating 75.0
check go-satranc/internal/realtime 58.0
check go-satranc/internal/server 78.0
check go-satranc/internal/storage 38.0
echo 'cover gate: PASS'
