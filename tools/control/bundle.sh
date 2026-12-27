#!/bin/bash
# tools/control/bundle.sh COMMIT [build|journeys]: what a bundle for the user needs before the VM, from a clean clone
# at that commit: the off-screen app, the daemon and the fake CLIs, the bundle, and then all journeys of that commit.
# With the second word only that half. Everything is in /tmp/nova-port/control/COMMIT.
# Then: tools/control/vm/check.py BUNDLE --fakes FAKES
set -u; R=$(cd "$(dirname "$0")/../.." && pwd -P); C=$(git -C "$R" rev-parse --short "$1") || exit 1
# The clone builds with its own tools/blood. Older ones let several release builds run at once, of 18 GB each.
git -C "$R" merge-base --is-ancestor e1a6df9 "$C" || { echo "$C is from before e1a6df9, when tools/blood learned to build one at a time"; exit 1; }
O=/tmp/nova-port/control/$C F=/tmp/nova-port/control/$C/src half=${2:-}
export BLOOD_DB=$O/store MACOSX_DEPLOYMENT_TARGET=14.4 NOVA_CONTROL_BIN=$O/bin PYTHONDONTWRITEBYTECODE=1
one() { # The compiler only warns when it takes another folder's code.
  tools/blood build "$2" --dev -o "$O/bin/$1" > "$O/$1.log" 2>&1 && ! grep -q "using its checkout root" "$O/$1.log" || { tail -20 "$O/$1.log"; echo "$1 WASN'T BUILT"; exit 1; }
  echo "$1 $(date +%T)"
}
if [ "$half" != journeys ]; then
  [ ! -e "$F" ] || { echo "$F is there already"; exit 1; }
  mkdir -p "$O/bin"; git clone -q --shared --no-checkout "$R" "$F" && git -C "$F" checkout -q --detach "$C" || exit 1
  cd "$F" || exit 1; echo "$C $(date +%T)"
  one nova-driven nova.driven.main; one nova nova.nova.main
  (cd conformance && GOMAXPROCS=4 go build -mod=mod -o "$O/bin/fakes" .) || exit 1
  clang -fobjc-arc -framework AppKit tools/control/windows.m -o "$O/bin/windows" || exit 1
  tools/build-macos.sh --out "$O" 2>&1 | tail -1; [ -d "$O/Glitched Nova Blood.app" ] || exit 1; echo "bundle $(date +%T)"
fi
[ "$half" != build ] || exit 0
cd "$F" || exit 1
nice python3 tools/control/journeys.py --jobs "${JOBS:-3}" > "$O/journeys.txt" 2>&1; code=$?
grep -vE '^  pass|^$|^[A-Z][a-zA-Z ,]*$' "$O/journeys.txt" | cut -c1-300 | tail -60; date +%T; exit $code
