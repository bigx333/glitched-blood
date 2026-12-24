#!/bin/sh
# compare.sh GO_CHECKOUT WORK_DIR DUMP_BINARY
# Builds the original package from a copy, runs both dumps over the same repositories, and prints
# every line that differs. DUMP_BINARY is `blood build nova.git.parity.main`.
set -eu
here=$(cd "$(dirname "$0")" && pwd -P)
go_src=$1 work=$2 blood=$3
mkdir -p "$work"; work=$(cd "$work" && pwd -P)
[ -d "$work/repos" ] || sh "$here/fixtures.sh" "$work/repos"
if [ ! -x "$work/go-dump" ]; then
  m=$work/go-src; mkdir -p "$m/internal/daemon/runtime" "$m/cmd/dump"
  cp -R "$go_src/internal/protocol" "$m/internal/"; cp -R "$go_src/internal/daemon/runtime/git" "$m/internal/daemon/runtime/"
  cp "$go_src/go.sum" "$m/"; cp "$here/dump.go" "$m/cmd/dump/main.go"
  printf 'module glitched-nova\n\ngo 1.27\n\nrequire github.com/google/uuid v1.6.0\n' > "$m/go.mod"
  (cd "$m" && GOFLAGS=-mod=mod GOTOOLCHAIN=local go build -o "$work/go-dump" ./cmd/dump)
fi
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
set --
for r in clean renames binary names conflict submodule unborn detached trees trees-wt large ahead plain; do set -- "$@" "$work/repos/$r"; done
rm -rf "$work/data-go" "$work/data-blood"
# The worktree times come from the directories, so nothing may write there between the two runs.
"$work/go-dump" "$work/data-go" "$@" > "$work/go.txt"
"$blood" "$work/data-blood" "$@" > "$work/blood.txt"
wc -l "$work/go.txt" "$work/blood.txt"
cmp "$work/go.txt" "$work/blood.txt" && echo identical
