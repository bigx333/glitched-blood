#!/bin/bash
# tools/control/vm/alone.sh COMMAND [ARGS...]: runs COMMAND with the VM up, and nobody building beside it: a release
# build takes 18 GB of memory, the VM 8. It takes the one turn that tools/blood has for builds, starts the VM, runs
# COMMAND, and shuts the VM down. Whoever builds waits meanwhile; tests and checks go on.
set -u; here=$(cd "$(dirname "$0")/../.." && pwd -P); turn=${NOVA_BLOOD_QUEUE:-/tmp/nova-port}/slots/build; mkdir -p "$(dirname "$turn")"
[ $# -gt 0 ] || { sed -n '2,4p' "$0" >&2; exit 2; }
began=$(date +%s)
until ln -s $$ "$turn" 2>/dev/null; do
  owner=$(readlink "$turn" 2>/dev/null || true)
  if [ -n "$owner" ] && ! kill -0 "$owner" 2>/dev/null; then mv "$turn" "$turn.dead.$$" 2>/dev/null && rm -f "$turn.dead.$$"; continue; fi
  sleep 0.2
done
child=
over() { [ -z "$child" ] || kill "$child" 2>/dev/null; /opt/homebrew/bin/tart stop nova-ui-test 2>/dev/null; [ "$(readlink "$turn" 2>/dev/null)" != $$ ] || rm -f "$turn"; echo "the VM is off, and builds go on $(date +%T)"; }
trap over EXIT; trap 'exit 143' INT TERM HUP
echo "nobody builds, after $(($(date +%s) - began)) s $(date +%T)"
NOVA_BUILD_TURN=$$ "$here/vm.sh" start || exit 1
"$@" & child=$!
wait "$child"; code=$?; child=
exit $code
