#!/usr/bin/env bash
# Writes ../data.json from the original's own gallery fixture. The test runs in a scratch copy.
# usage: dump.sh ORIGINAL SCRATCH
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
original="$1" scratch="$2"
mkdir -p "$scratch"
rsync -a --exclude .git "$original/" "$scratch/"
cp "$here/dump_fixture_test.go" "$scratch/cmd/nova/"
cd "$scratch"
NOVA_DISABLE_KEYCHAIN=1 DUMP_OUT="$here/../data.json" go test -count=1 -run TestDumpFixture ./cmd/nova/
