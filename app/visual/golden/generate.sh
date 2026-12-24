#!/bin/sh
# Rewrite calls.tsv and files/ from the original Go package, which is only read:
#   app/visual/golden/generate.sh <original repo>
# Works on a copy in a temporary directory. Commit the result.
set -eu
[ $# -eq 1 ] || { sed -n '2,4p' "$0" >&2; exit 2; }
src=$(cd "$1" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/visual"
cp "$src"/internal/visual/*.go "$tmp/visual/"
rm -f "$tmp"/visual/*_test.go
printf 'package visual\n\nconst BootstrapScript = bootstrapScriptTemplate\n' > "$tmp/visual/export_gen.go"
cp "$here/gen/main.go.txt" "$tmp/main.go"
image=$(awk '$1 == "golang.org/x/image" { print $2 }' "$src/go.mod")
printf 'module glitched-nova-golden\n\ngo 1.27\n\nrequire golang.org/x/image %s\n' "$image" > "$tmp/go.mod"
grep '^golang.org/x/image ' "$src/go.sum" > "$tmp/go.sum"
cd "$tmp"
go run . "$here"
