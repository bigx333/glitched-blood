#!/bin/bash
# Runs a command in a Linux container of ours, with no network, as an ordinary user:
#   tools/linux/box.sh [-i IMAGE] [docker options...] -- COMMAND...
# IMAGE is a tag of nova-port-linux, which tools/linux/images.sh makes: mac (default), base or blood.
# It keeps the rules of PORTING.md: one container at a time, never beside the VM, with little memory and few
# cores, for ten minutes at most, and only when the Mac has memory to spare. It waits $WAIT minutes (10) for its
# turn. tools/vm.sh waits for these containers in the same way, so keep their names. Exit code 124: out of time.
set -euo pipefail
image=mac; opts=()
[ "${1:-}" != -i ] || { image=$2; shift 2; }
while [ $# -gt 0 ] && [ "$1" != -- ]; do opts+=("$1"); shift; done
[ $# -gt 1 ] || { sed -n '2,7p' "$0" >&2; exit 2; }
shift
busy() {
  # By the program's name: a shell may have these words in its command.
  if ps -axo args= | awk '$1 ~ /(^|\/)tart$/ && $2 == "run" { found = 1 } END { exit !found }'; then echo "the VM runs"; return; fi
  if [ -n "$(docker ps -q --filter name=^nova-port-)" ]; then echo "another container of ours runs"; return; fi
  local free; free=$(memory_pressure -Q | sed -n 's/.*percentage: \([0-9]*\)%/\1/p')
  [ "${free:-0}" -ge 40 ] || echo "only $free % of the Mac's memory is free"
}
for _ in $(seq $((${WAIT:-10} * 20))); do why=$(busy); [ -n "$why" ] || break; sleep 3; done
[ -z "$why" ] || { echo "$0: $why" >&2; exit 75; }
# Never asks a registry for the image.
exec docker run --pull never --rm --init --name "nova-port-box-$$" --network none --memory 3g --memory-swap 3g --cpus 2 \
  --user 1000:1000 -e HOME=/work/home -e NOVA_DISABLE_KEYCHAIN=1 -w /work ${opts[@]+"${opts[@]}"} "nova-port-linux:$image" timeout -k 5 580 "$@"
