#!/bin/bash
# Builds the original's daemon for Linux, to compare with: tools/linux/original.sh amd64|arm64 DIR
# DIR gets `novad-go` and beside it `libSqlitecore.so`, built from MyGo's own source with the SQLite of
# app/store/sqlite/vendor, which is the same release. Works on a copy; downloads nothing.
set -euo pipefail
[ $# -eq 2 ] || { sed -n '2,4p' "$0" >&2; exit 2; }
case $1 in amd64) zig=x86_64 ;; arm64) zig=aarch64 ;; *) echo "$0: unknown CPU $1" >&2; exit 2 ;; esac
root=$(cd "$(dirname "$0")/../.." && pwd)
original=/Users/ncamargo/.t3/worktrees/glitched-nova/t3-9ccbc220-00347a785ad440c6
mygo=$HOME/go/pkg/mod/github.com/egoist/mygo@v1.0.0-beta.15/plugins/sqlite/internal/sqlitecore/zig
mkdir -p "$2"; out=$(cd "$2" && pwd); work=$(mktemp -d "${TMPDIR:-/tmp}/original.XXXXXX"); trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
rsync -a --exclude .git --exclude node_modules "$original/" "$work/src/"
(cd "$work/src" && GOMAXPROCS=4 GOCACHE="$work/cache" GOPROXY=off GOFLAGS=-mod=mod CGO_ENABLED=0 GOOS=linux GOARCH="$1" nice go build -p 4 -trimpath -o "$out/novad-go" ./cmd/novad)
cp -R "$mygo/src" "$work/lib"; chmod -R u+w "$work/lib"
cd "$work"
ZIG_GLOBAL_CACHE_DIR=$work/zc ZIG_LOCAL_CACHE_DIR=$work/zc nice zig build-lib -dynamic -O ReleaseFast -target "$zig-linux-gnu.2.31" -lc -lm -lpthread --name Sqlitecore \
  "-I$root/app/store/sqlite/vendor" -DSQLITE_THREADSAFE=1 -DSQLITE_DQS=0 -DSQLITE_DEFAULT_FOREIGN_KEYS=1 -DSQLITE_ENABLE_FTS5=1 -DSQLITE_ENABLE_RTREE=1 \
  -DSQLITE_OMIT_LOAD_EXTENSION=1 -DSQLITE_OMIT_DEPRECATED=1 -DSQLITE_OMIT_SHARED_CACHE=1 \
  -cflags -std=c11 -fvisibility=hidden -- "$root/app/store/sqlite/vendor/sqlite3.c" -Mroot="$work/lib/mygo.zig"
cp libSqlitecore.so "$out/"
ls -l "$out"
