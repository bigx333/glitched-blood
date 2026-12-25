#!/bin/bash
# Package tests on Linux, from the committed code: tools/linux/packages.sh PACKAGE...
# Results go to build/linux/packages/<package>.txt as they come, so that a restart of the Mac costs one package.
# The compiler's store stays in the volume nova-port-blood; remove it with docker volume rm nova-port-blood.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); root=$(cd "$here/../.." && pwd); out=$root/build/linux/packages
[ $# -gt 0 ] || { sed -n '2,4p' "$0" >&2; exit 2; }
mkdir -p "$out"; chmod 777 "$out"
src=$(mktemp -d /tmp/linux-packages.XXXXXX); trap 'rm -rf "$src"' EXIT
git -C "$root" archive HEAD | tar -xf - -C "$src"; chmod -R a+rX "$src"
# One container for each, so that whoever needs the VM doesn't wait long. What was compiled before the time was
# up is in the store, so a second and third go get further.
for p in "$@"; do for go in 1 2 3; do code=0; "$here/box.sh" -i blood -v nova-port-blood:/keep -v "$src:/src:ro" -v "$out:/out" --user 0:0 -- bash -c '
  mkdir -p /keep/ws /keep/store /work/home; rsync -a --delete --exclude /.blood /src/ /keep/ws/; chown -R 1000:1000 /keep /work
  exec setpriv --reuid 1000 --regid 1000 --clear-groups env HOME=/work/home USER=ubuntu bash -c '\''
    cd /keep/ws; export BLOOD_DB=/keep/store PATH=/opt/blood:$PATH BLOOD_CC=clang BLOOD_THREADS=2 BLOOD_TEST_TIMEOUT_MS=120000
    for p in "$@"; do f=/out/$(echo "$p" | tr / _).txt; echo "=== $p"
      blood check $p > "$f" 2>&1 && blood test $p >> "$f" 2>&1 || true
      grep -vE "^\(\)|^  pass|native$|cached$|query-v2|^ *$" "$f" | cut -c1-500 | tail -40; done'\'' x "$@"' x "$p" || code=$?
  [ $code = 124 ] || break; echo "$p: out of time, go $go"; done; done
