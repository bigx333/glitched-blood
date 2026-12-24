#!/bin/bash
# Compares the port with the Go package: the same calls on two new data directories have to print
# the same results and leave the same rows and files.
#   blood build nova.store.probe.services.main -o /tmp/services-blood
#   cp main.go.txt COPY_OF_THE_ORIGINAL/cmd/services/main.go
#   (cd COPY_OF_THE_ORIGINAL && go build -o /tmp/services-go ./cmd/services)
#   compare.sh /tmp/services-blood /tmp/services-go
set -eu
here=$(cd "$(dirname "$0")" && pwd)
top=$(mktemp -d /tmp/services-compare.XXXXXX)
for side in blood go; do
  work=$top/$side/work
  mkdir -p "$work" "$top/$side/data"
  python3 "$here/dump.py" prepare "$work"
done
"$1" "$top/blood" > "$top/blood/out" &
"$2" "$top/go" > "$top/go/out"
wait $!
for side in blood go; do python3 "$here/dump.py" dump "$top/$side" > "$top/$side.txt"; done
if diff "$top/go.txt" "$top/blood.txt"; then echo "same: $(wc -l < "$top/go.txt" | tr -d ' ') lines"; else echo "DIFFERENT (files in $top)"; exit 1; fi
