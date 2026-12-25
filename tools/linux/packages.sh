#!/bin/bash
# Package tests on Linux, from the committed code: tools/linux/packages.sh PACKAGE...
# Options of `blood test` may follow a package: "app/git -k cancelled". LIVE="PATHS" takes those as they are on
# disk, PATCH=FILE applies a patch, AGAIN=1 runs tests again that have passed.
# Results go to build/linux/packages/<package>.txt as they come, so that a restart of the Mac costs one package.
# Eleven test files of app/server that start a whole daemon can't be compiled here: the compiler needs more than
# 6 GB for them (tried 25 Dec, one thread, one file). The conformance suite has to do for those.
# The compiler's store stays in the volume nova-port-blood; remove it with docker volume rm nova-port-blood.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); root=$(cd "$here/../.." && pwd); out=$root/build/linux/packages
[ $# -gt 0 ] || { sed -n '2,9p' "$0" >&2; exit 2; }
mkdir -p "$out"; chmod 777 "$out"
src=$(mktemp -d /tmp/linux-packages.XXXXXX); trap 'rm -rf "$src"' EXIT
git -C "$root" archive HEAD | tar -xf - -C "$src"
for p in ${LIVE:-}; do rm -rf "${src:?}/$p"; mkdir -p "$(dirname "$src/$p")"; cp -Rp "$root/$p" "$src/$p"; done
[ -z "${PATCH:-}" ] || patch -s -p1 -d "$src" < "$PATCH"
chmod -R a+rX "$src"
# One container for each, so that whoever needs the VM doesn't wait long. What was compiled before the time was
# up is in the store, so a second and third go get further.
for p in "$@"; do for go in 1 2 3; do code=0; "$here/box.sh" -i blood -v nova-port-blood:/keep -v "$src:/src:ro" -v "$out:/out" -e BLOOD_NO_VERDICT_CACHE=${AGAIN:-} -e THREADS=${THREADS:-2} --user 0:0 -- bash -c '
  mkdir -p /keep/ws /keep/store /work/home; rsync -a --delete --exclude /.blood /src/ /keep/ws/; chown -R 1000:1000 /keep /work
  exec setpriv --reuid 1000 --regid 1000 --clear-groups env HOME=/work/home USER=ubuntu bash -c '\''
    cd /keep/ws; export BLOOD_DB=/keep/store PATH=/opt/blood:$PATH BLOOD_CC=clang BLOOD_THREADS=${THREADS:-2} BLOOD_TEST_TIMEOUT_MS=120000
    for p in "$@"; do f=/out/$(echo "$p" | tr "/ " __).txt; echo "=== $p"
      c=${p%% *}; case $c in *.blood) c=$(dirname $c) ;; esac; blood check $c > "$f" 2>&1 && blood test $p >> "$f" 2>&1 || true
      grep -vE "^\(\)|^  pass|native$|cached$|query-v2|^ *$" "$f" | cut -c1-500 | tail -40; done'\'' x "$@"' x "$p" || code=$?
  [ $code = 124 ] || break; echo "$p: out of time, go $go"; done; done
