#!/bin/sh
# Rewrite the golden JSON from the original Go package, which is only read:
#   app/protocol/golden/generate.sh <original repo>
# Works on a copy in a temporary directory. Commit the result.
set -eu
[ $# -eq 1 ] || { sed -n '2,4p' "$0" >&2; exit 2; }
src=$(cd "$1" && pwd)/internal/protocol
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/protocol" "$tmp/registry"
cp "$src"/*.go "$tmp/protocol/"
rm -f "$tmp"/protocol/*_test.go
cp "$here/gen/main.go.txt" "$tmp/main.go"
cp "$here/gen/behaviour.go.txt" "$tmp/behaviour.go"
cp "$here/gen/registry.go.txt" "$tmp/registry/main.go"
printf 'module glitched-nova-golden\n\ngo 1.27\n' > "$tmp/go.mod"
cd "$tmp"
go run ./registry protocol > registry_gen.go
go run . "$here"
