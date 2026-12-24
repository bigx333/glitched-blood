#!/bin/sh
# Records what the Go package answers: golden/generate.sh <copy of the original's repository>
# Never pass the original itself: this puts a file into the copy.
set -eu
here=$(cd "$(dirname "$0")" && pwd -P)
[ $# -eq 1 ] && [ -f "$1/go.mod" ] && [ ! -e "$1/.git" ] || { echo "usage: $0 <copy without .git>" >&2; exit 2; }
cp "$here/record_test.go.txt" "$1/internal/daemon/runtime/workspace/zz_record_test.go"
trap 'rm -f "$1/internal/daemon/runtime/workspace/zz_record_test.go"' EXIT
cd "$1"
NOVA_GOLDEN_OUT="$here/calls.tsv" go test -count=1 -run TestRecordGolden ./internal/daemon/runtime/workspace/
