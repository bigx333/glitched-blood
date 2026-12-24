#!/bin/bash
# Checks the store against the original on one data directory: a new schema, taking turns, both
# running at once, and the WAL that a killed process leaves behind.
#   blood build nova.store.probe.main -o /tmp/store-probe && app/store/probe/compare.sh /tmp/store-probe
# Needs reference/nova-go, sqlite3 and python3. Works in a new directory under /tmp and stops only
# what it started. Prints "ok" lines and exits 1 on the first problem.
set -u
export PYTHONDONTWRITEBYTECODE=1
probe=$1
here=$(cd "$(dirname "$0")" && pwd)
nova=$here/../../../reference/nova-go
work=$(mktemp -d /tmp/store-compare.XXXXXX)
db=$work/data/nova.sqlite
mkdir -p "$work/home" "$work/blood"
go=
trap '[ -n "$go" ] && kill "$go" 2>/dev/null' EXIT
die() { echo "FAILED: $1 (files in $work)"; exit 1; }
start() {
  env -i PATH=/usr/bin:/bin HOME="$work/home" NOVA_DISABLE_KEYCHAIN=1 "$nova" daemon --data-dir "$work/data" --port 0 >> "$work/go.log" 2>&1 &
  go=$!
  for _ in $(seq 100); do python3 "$here/rpc.py" "$work/data" thread.list > /dev/null 2>&1 && return; sleep 0.1; done
  die "the original did not start"
}
stop() { kill "${1:--TERM}" "$go"; wait "$go" 2>/dev/null; go=; }
seed() { python3 "$here/seed.py" "$work/data" "$1" | grep -q '"failed": \[\]' || die "the original could not write ($1)"; }
write() { "$probe" write "$work/data" "$1" "$2" || die "the port could not write ($1)"; }
# check NAME ISSUES PROBE_ROWS
check() {
  got=$(sqlite3 "$db" "PRAGMA integrity_check; SELECT count(*) FROM pragma_foreign_key_check; SELECT count(*) FROM issues; SELECT count(*) FROM settings WHERE key LIKE 'probe_%'; SELECT count(*) FROM events WHERE event_type = 'probe'" | tr '\n' ' ')
  [ "$got" = "ok 0 $2 $3 $3 " ] || die "$1: got '$got', want 'ok 0 $2 $3 $3 '"
  echo "ok $1"
}
schema() { sqlite3 "$1" "SELECT type, name, tbl_name, rootpage, sql FROM sqlite_master ORDER BY rowid; SELECT version, name FROM schema_migrations; PRAGMA auto_vacuum; PRAGMA page_size"; }

start; seed one; stop; check "the original writes" 12 0
"$probe" migrate "$work/blood" 2> /dev/null || die "migrate"
[ "$(schema "$db")" = "$(schema "$work/blood/nova.sqlite")" ] || die "schemas differ"
echo "ok same schema"
write two 100; check "the port writes after it" 12 100
start; seed three; check "the original goes on" 24 100
write live1 200 & a=$!
write live2 200 & b=$!
seed four; wait $a || exit 1; wait $b || exit 1
check "both write at once" 36 500
stop -KILL; [ -s "$db-wal" ] || die "no WAL left to recover"
write afterkill 50; check "the port recovers the original's WAL" 36 550
"$probe" crash "$work/data" crash 200 2> "$work/crash.log" & c=$!
for _ in $(seq 200); do grep -q written "$work/crash.log" && break; sleep 0.05; done
kill -KILL $c; wait $c 2>/dev/null; [ -s "$db-wal" ] || die "no WAL left to recover"
start; seed five; check "the original recovers the port's WAL" 48 750
stop; check "all stopped" 48 750
