#!/bin/sh
# Rewrite calls.tsv from the original's handoff, compaction window and prediction prompt:
#   app/orchestrator/upkeep_golden/generate.sh <original repo>
# The original is only read. Its pure functions are copied into a small program in a temporary
# directory. Commit the result.
set -eu
[ $# -eq 1 ] || { sed -n '2,5p' "$0" >&2; exit 2; }
src=$(cd "$1" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/internal/protocol" "$tmp/internal/daemon/provider" "$tmp/extract"
cp "$src"/internal/protocol/*.go "$tmp/internal/protocol/"
rm -f "$tmp"/internal/protocol/*_test.go
cp "$here/gen/main.go.txt" "$tmp/main.go"
cp "$here/gen/extract.go.txt" "$tmp/extract/main.go"
printf 'module glitched-nova\n\ngo 1.27\n' > "$tmp/go.mod"
cd "$tmp"
go run ./extract "$src/internal/daemon" "$tmp"
go run . > "$here/calls.tsv"
