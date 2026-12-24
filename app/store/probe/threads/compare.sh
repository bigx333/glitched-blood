#!/bin/sh
# compare.sh GO_CHECKOUT WORK_DIR BLOOD_BINARY [SEED...]
# Runs random scripts of thread calls against the original store and the port, and compares every
# result and every row they leave. BLOOD_BINARY is `blood build nova.store.probe.threads.main`.
# Builds the original's driver once, from a copy. STEPS is the length of a script, 600 unless set.
set -eu
here=$(cd "$(dirname "$0")" && pwd -P)
go_src=$1 work=$2 blood=$3
shift 3
[ $# -gt 0 ] || set -- 1 2 3 4 5 6
export PYTHONDONTWRITEBYTECODE=1
mkdir -p "$work"; work=$(cd "$work" && pwd -P)
if [ ! -x "$work/drive-go" ]; then
  m=$work/go-src; mkdir -p "$m/internal/daemon" "$m/cmd/drive"
  cp -R "$go_src/internal/protocol" "$go_src/internal/visual" "$m/internal/"
  cp -R "$go_src/internal/daemon/store" "$m/internal/daemon/"
  cp "$go_src/go.mod" "$go_src/go.sum" "$m/"; cp "$here/drive.go" "$m/cmd/drive/main.go"
  (cd "$m" && GOFLAGS=-mod=mod GOPROXY=off go build -o "$work/drive-go" ./cmd/drive)
fi
one() {
  d=$(mktemp -d "$work/seed-$1.XXXXXX"); mkdir "$d/go" "$d/blood"
  python3 "$here/gen.py" "$1" "${STEPS:-600}" > "$d/script"
  "$work/drive-go" "$d/go" "$d/script" > "$d/go/out.txt" && "$blood" "$d/blood" "$d/script" > "$d/blood/out.txt" &&
    python3 "$here/diff.py" "$d/go" "$d/blood" > "$d/report" 2>&1 || { echo "seed $1 FAILED, see $d"; cat "$d/report" 2>/dev/null; return 1; }
  echo "seed $1 $(cat "$d/report")"
}
# Three at a time.
failed=0
while [ $# -gt 0 ]; do
  pids=
  for _ in 1 2 3; do [ $# -gt 0 ] || break; one "$1" & pids="$pids $!"; shift; done
  for p in $pids; do wait "$p" || failed=1; done
done
exit $failed
