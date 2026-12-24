#!/bin/sh
# Records what the original does with 200 random pull requests, and with file names, thread ids and
# review reports:
#   record.sh <original repo>
# Works on a copy in a temporary directory; the original isn't written to.
set -eu
here=$(cd "$(dirname "$0")" && pwd -P)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git -C "$1" archive HEAD go.mod go.sum internal | tar -xf - -C "$work"
rm "$work"/internal/daemon/orchestrator/*_test.go
cp "$here/record_test.go.txt" "$work/internal/daemon/orchestrator/record_test.go"
cd "$work"
NOVA_GOLDEN_OUT="$here" go test -count=1 -run '^TestRecordGolden$' ./internal/daemon/orchestrator
