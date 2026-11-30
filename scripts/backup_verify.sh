#!/usr/bin/env bash
# V21-71: create, verify and restore a go-satranc data-directory backup.
# No production directory is read or written unless explicitly named as the
# source argument. Restore always requires a separate, non-live target.
set -euo pipefail

usage() {
  cat <<'EOF'
usage: backup_verify.sh <command> [args]

commands:
  --help
  create <source-dir> <archive.tar.gz>
      Archive the data directory and write <archive.tar.gz>.sha256.
  verify <archive.tar.gz>
      Recompute the SHA-256 and compare it with the .sha256 sidecar.
  verify-json <manifest.json>
      Verify a versioned full-backup manifest checksum sidecar (V30-46).
  restore <archive.tar.gz> <target-dir>
      Verify first, then extract into an explicit, non-live target directory.
      Refuses to overwrite a directory that already contains events.jsonl or
      snapshot.json (i.e. an existing store).

example:
  scripts/backup_verify.sh create ./data /tmp/opencode/go-satranc-backup.tar.gz
  scripts/backup_verify.sh verify /tmp/opencode/go-satranc-backup.tar.gz
  scripts/backup_verify.sh restore /tmp/opencode/go-satranc-backup.tar.gz /tmp/opencode/restore-check
EOF
}

fail() { echo "backup verify: FAIL $*" >&2; exit 1; }

case "${1:-}" in
  --help|-h|help|"") usage; exit 0 ;;
esac

command=$1
shift

case "$command" in
  create)
    source_dir=${1:?source directory required}
    archive=${2:?archive path required}
    [[ -d "$source_dir" ]] || fail "source directory missing: $source_dir"
    mkdir -p "$(dirname "$archive")"
    parent=$(cd "$(dirname "$source_dir")" && pwd)
    base=$(basename "$source_dir")
    tar -czf "$archive" -C "$parent" "$base" || fail "archive creation failed"
    sha256sum "$archive" > "$archive.sha256" || fail "checksum write failed"
    echo "backup verify: created $archive ($(wc -c < "$archive") bytes)"
    ;;
  verify)
    archive=${1:?archive path required}
    [[ -f "$archive" ]] || fail "archive missing: $archive"
    [[ -f "$archive.sha256" ]] || fail "checksum sidecar missing: $archive.sha256"
    (cd "$(dirname "$archive")" && sha256sum -c "$(basename "$archive").sha256") \
      || fail "checksum mismatch"
    echo "backup verify: PASS checksum"
    ;;
  verify-json)
    manifest=${1:?manifest path required}
    [[ -f "$manifest" ]] || fail "manifest missing: $manifest"
    [[ -f "$manifest.sha256" ]] || fail "manifest checksum sidecar missing"
    (cd "$(dirname "$manifest")" && sha256sum -c "$(basename "$manifest").sha256") \
      || fail "manifest checksum mismatch"
    node -e 'const fs=require("node:fs");const m=JSON.parse(fs.readFileSync(process.argv[1],"utf8"));if(!m.version||m.version>2)process.exit(1);if(!/^[0-9a-f]{64}$/.test(m.checksum||""))process.exit(1)' "$manifest" \
      || fail "manifest version or checksum invalid"
    echo "backup verify: PASS versioned manifest"
    ;;
  restore)
    archive=${1:?archive path required}
    target=${2:?explicit target directory required}
    "$0" verify "$archive" || exit 1
    if [[ -e "$target/events.jsonl" || -e "$target/snapshot.json" ]]; then
      fail "refusing to restore over an existing store at $target"
    fi
    mkdir -p "$target"
    tar -xzf "$archive" -C "$target" --strip-components=1 || fail "restore extraction failed"
    [[ -f "$target/snapshot.json" ]] || fail "restored snapshot missing"
    echo "backup verify: PASS restore into $target"
    ;;
  *) usage; fail "unknown command: $command" ;;
esac
