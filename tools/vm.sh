#!/bin/bash
# A Mac of our own for everything that shows a window: a macOS 14 VM without a window on this Mac.
#   tools/vm.sh start              start it, unless it runs
#   tools/vm.sh key                put a new key into the running VM, when the one in ~/Library/Caches/nova-port-vm is gone
#   tools/vm.sh take AREA          wait for its one desktop and take it; free it as soon as you're done
#   tools/vm.sh free AREA
#   tools/vm.sh put AREA FILE...   copy files or folders into ~/t/AREA in the VM
#   tools/vm.sh run AREA 'CMD'     run a shell command in ~/t/AREA
#   tools/vm.sh app AREA PROGRAM [ARGS...]   start a program of ours in the desktop; its output is in PROGRAM.log
#   tools/vm.sh shot AREA OUT.png  a picture of the whole screen
#   tools/vm.sh hand AREA COMMAND...   real clicks, keys, scrolling, windows and VoiceOver's tree; tools/vm/hand.m lists them
#   tools/vm.sh get AREA NAME OUT  copy a file back
#   tools/vm.sh quit AREA          stop what runs from ~/t/AREA
# 4 cores, 8 GB, 1440x900 at 2x, no internet, no sound, no shared clipboard. The user is `admin`, with sudo.
# A program must be built for macOS 14 or older: MACOSX_DEPLOYMENT_TARGET=14.4, which tools/build-macos.sh sets. Open a
# bundle with: run AREA "open './Glitched Nova Blood.app'"
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd -P) vm=nova-ui-test v=/tmp/nova-port/vm
k=$(eval echo "~$(id -un)")/Library/Caches/nova-port-vm # The way in. /tmp is emptied by a restart.
die() { echo "vm: $*" >&2; exit 1; }
tart=/opt/homebrew/bin/tart
in_vm() {
  local ip; ip=$("$tart" ip "$vm" 2>/dev/null) || die "it isn't running; tools/vm.sh start"
  [ -f $k/key ] || die "its key is gone; tools/vm.sh key"
  /usr/bin/ssh -F /dev/null -o HostKeyAlias=$vm -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=$k/known_hosts -o LogLevel=ERROR \
    -o IdentityAgent=none -o IdentitiesOnly=yes -o ConnectTimeout=8 -o ControlMaster=auto -o ControlPath=$k/ssh -o ControlPersist=120 -i $k/key "admin@$ip" "$@"
}
# Our container of the Linux tests, if one runs. Never both at once: the user is at this Mac. No engine, no container; a paused one computes nothing.
container() { /usr/bin/perl -e 'alarm 5; exec @ARGV' docker ps --filter name=^nova-port- --filter status=running --format '{{.Names}}' 2>/dev/null | head -1 || true; }
# Whether somebody builds beside the user: a release build of the app takes 18 GB, and the VM 8. While they are away both fit. tools/control/vm/alone.sh keeps them away.
builds() { local p; [ ! -e "$root/build/away" ] || return 1; p=$(readlink /tmp/nova-port/slots/build 2>/dev/null) && [ "$p" != "${NOVA_BUILD_TURN:-}" ] && kill -0 "$p" 2>/dev/null; }
running() { "$tart" list --source local --format json | /usr/bin/python3 -I -c "import json,sys; sys.exit(not any(m['Name']=='$vm' and m['State']=='running' for m in json.load(sys.stdin)))"; }
holds() { [ "$(cat $v/lock/area 2>/dev/null)" = "$1" ] || die "take the desktop first: tools/vm.sh take $1"; touch $v/lock/area; }
cmd=${1:-}; [ -n "$cmd" ] || { sed -n '2,17p' "$0" >&2; exit 2; }; shift
if [ "$cmd" != start ] && [ "$cmd" != key ]; then
  area=${1:-}; [[ $area =~ ^[A-Za-z0-9_-]+$ ]] || die "which area?"; shift
fi
case "$cmd" in
  start)
    [ -f $k/key ] || waits=no # Without the key nobody can see whether its desktop is up.
    if ! running; then
      # Its pieces take a few minutes. It isn't ours to stop: its owner does that.
      for i in $(seq 120); do c=$(container); [ -n "$c" ] || break; [ "$i" != 1 ] || echo "vm: waiting for the container $c" >&2; sleep 5; done
      [ -z "$c" ] || die "the container $c still runs after ten minutes; ask its owner"
      for i in $(seq 360); do builds || break; [ "$i" != 1 ] || echo "vm: waiting for a build" >&2; sleep 5; done
      ! builds || die "somebody has been building for half an hour"
      mkdir -p $v
      # In a session of its own, so that it doesn't end with the shell of whoever started it.
      echo "== $(date '+%F %T') started" >> $v/run.log
      /usr/bin/python3 -I -c 'import os,sys; os.fork() and os._exit(0); os.setsid(); os.execv(sys.argv[1], sys.argv[1:])' "$tart" run "$vm" --no-graphics --no-audio --no-clipboard --net-host >> $v/run.log 2>&1 < /dev/null
    fi
    [ -z "${waits:-}" ] || { for _ in $(seq 60); do "$tart" ip "$vm" > /dev/null 2>&1 && break; sleep 1; done; echo "vm: its key is gone; tools/vm.sh key"; exit 0; }
    for _ in $(seq 40); do (in_vm 'pgrep -qx Dock') 2>/dev/null && { echo "vm: ready"; exit 0; }; sleep 1.5; done
    die "it didn't come up in a minute: $(tail -3 $v/run.log 2>/dev/null)" ;;
  key)
    # The image's own published login; the VM can only be reached from this Mac.
    ip=$("$tart" ip "$vm" 2>/dev/null) || die "it isn't running; tools/vm.sh start"
    mkdir -p $k; chmod 700 $k; rm -f $k/key.new $k/key.new.pub
    /usr/bin/ssh-keygen -q -t ed25519 -N '' -C nova-port-vm -f $k/key.new
    printf '#!/bin/sh\necho admin\n' > $k/ask; chmod 700 $k/ask; trap 'rm -f $k/ask $k/key.new $k/key.new.pub' EXIT
    SSH_ASKPASS=$k/ask SSH_ASKPASS_REQUIRE=force /usr/bin/ssh -F /dev/null -o HostKeyAlias=$vm -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=$k/known_hosts \
      -o LogLevel=ERROR -o IdentityAgent=none -o PubkeyAuthentication=no -o NumberOfPasswordPrompts=1 -o ConnectTimeout=8 "admin@$ip" \
      'umask 077; mkdir -p ~/.ssh; touch ~/.ssh/authorized_keys; { grep -v " nova-port-vm$" ~/.ssh/authorized_keys; cat; } > ~/.ssh/new; mv ~/.ssh/new ~/.ssh/authorized_keys' < $k/key.new.pub
    mv $k/key.new $k/key; mv $k/key.new.pub $k/key.pub; in_vm true && echo "vm: a new key" ;;
  take)
    # First come, first served: only the oldest ticket of a living process may take the desktop.
    # NOVA_VM_FIRST=1 goes before all others: only for what the coordinator has named.
    line=$v/line; mkdir -p $line
    ticket=$line/$(printf '%011d-%07d' "$([ -n "${NOVA_VM_FIRST:-}" ] && echo 0 || date +%s)" $$); echo "$area" > "$ticket"
    trap 'rm -f "$ticket"' EXIT; trap 'exit 143' INT TERM HUP
    first() {
      local t
      for t in $line/*; do
        [ "$t" = "$ticket" ] && return 0
        kill -0 $((10#${t##*-})) 2>/dev/null && return 1
        rm -f "$t"
      done
    }
    until [ "$(cat $v/lock/area 2>/dev/null)" = "$area" ]; do
      if first; then
        mkdir $v/lock 2>/dev/null && break
        # Whoever took it has done nothing with it for ten minutes.
        if [ -n "$(find $v/lock/area -mmin +10 2>/dev/null)" ]; then echo "vm: taking over from $(cat $v/lock/area)" >&2; break; fi
      fi
      sleep 2
    done
    echo "$area" > $v/lock/area; in_vm "mkdir -p ~/t/$area" ;;
  free) [ "$(cat $v/lock/area 2>/dev/null)" = "$area" ] && rm $v/lock/area && rmdir $v/lock || true ;;
  put) for f in "$@"; do COPYFILE_DISABLE=1 tar -C "$(dirname "$f")" -cf - "$(basename "$f")" | in_vm "mkdir -p ~/t/$area && tar -C ~/t/$area -xf -"; done ;;
  run) in_vm "cd ~/t/$area && { $*
}" ;;
  app)
    holds "$area"; p=$1; shift
    needs=$(in_vm "cd ~/t/$area && otool -l ./$(printf %q "$p") 2>/dev/null | awk '\$1 == \"minos\" { print int(\$2); exit }'")
    [ "${needs:-0}" -lt 15 ] || die "$p is built for macOS $needs; build it with MACOSX_DEPLOYMENT_TARGET=14.4"
    args=; for a in "$@"; do args+=" $(printf %q "$a")"; done
    in_vm "cd ~/t/$area && mkdir -p home && trap '' HUP && export HOME=\$PWD/home NOVA_DISABLE_KEYCHAIN=1 && { ./$(printf %q "$p")$args > $(printf %q "$(basename "$p")").log 2>&1 < /dev/null & echo \$!; }" ;;
  shot) holds "$area"; in_vm "/usr/sbin/screencapture -x /tmp/shot.png && cat /tmp/shot.png" > "$1"; echo "$1" ;;
  hand)
    holds "$area"
    new=$(/usr/bin/shasum "$root/tools/vm/hand.m" | cut -c1-12)
    if [ "$(in_vm 'cat ~/hand.of 2>/dev/null')" != "$new" ]; then
      /usr/bin/clang -fobjc-arc -mmacosx-version-min=13.0 -framework AppKit -framework ApplicationServices -o $v/hand "$root/tools/vm/hand.m"
      in_vm "cat > ~/hand.new && chmod 755 ~/hand.new && mv ~/hand.new ~/hand && echo $new > ~/hand.of" < $v/hand
    fi
    args=; for a in "$@"; do args+=" $(printf %q "$a")"; done
    in_vm "~/hand$args" ;;
  get) in_vm "cat ~/t/$area/$(printf %q "$1")" > "$2" ;;
  quit) in_vm "for p in \$(ps -axo pid=,comm= | grep \"/t/$area/\\|^ *[0-9]* \\./\" | awk '{print \$1}'); do kill \$p 2>/dev/null; done; true" ;;
  *) sed -n '2,17p' "$0" >&2; exit 2 ;;
esac
