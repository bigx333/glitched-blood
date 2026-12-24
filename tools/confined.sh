#!/bin/bash
# Runs a command that can't reach the user's real state: tools/confined.sh tools/blood test app/sandbox
# Any process of it is killed (exit 137) as soon as it touches ~/.glitched-nova*, ~/.claude* or ~/.codex*
# of the real home, whatever HOME says, or connects anywhere but to loopback. So a command that succeeds
# without a killed child did none of that.
# It doesn't stop: connecting to the user's own Nova on loopback (port 28480), as macOS can't leave out
# single ports, though its token can't be read; DNS lookups, which a system service makes; Unix sockets elsewhere, such as Docker's; the
# Keychain (set NOVA_DISABLE_KEYCHAIN=1); and what a daemon that is already running does when asked.
# tools/confined.sh --check only checks that the guard works, which every run does first. macOS only.
set -eu
[ $# -gt 0 ] || { echo "usage: $0 COMMAND... | --check" >&2; exit 2; }
[ -x /usr/bin/sandbox-exec ] || { echo "$0: needs macOS's sandbox-exec" >&2; exit 2; }
home=$(eval "cd ~$(id -un) && pwd -P")
quoted=$(printf '%s' "$home" | sed 's/[][\.*^$+?(){}|]/\\&/g')
kill='(with send-signal SIGKILL)'
profile="(version 1)
(allow default)
(deny file-read* file-write* (regex #\"^$quoted/\\.(glitched-nova|claude|codex)\") $kill)
(deny network-outbound (remote ip \"*:*\") $kill)
(allow network-outbound (remote ip \"localhost:*\"))"

# $1: what the guard must do with the rest, "killed" or "allowed".
expect() {
  local want=$1 code=0; shift
  /usr/bin/sandbox-exec -p "$profile" "$@" >/dev/null 2>&1 || code=$?
  case $want:$code in
    killed:137) ;;
    killed:*) echo "$0: the guard didn't stop: $* (exit $code)" >&2; exit 3 ;;
    allowed:0|allowed:1) ;;
    *) echo "$0: the guard stopped: $* (exit $code)" >&2; exit 3 ;;
  esac
}
{
  for name in .glitched-nova .claude .codex; do expect killed /bin/ls -d "$home/$name"; done
  # An address for documentation, which nobody has; and loopback, where either answer will do.
  expect killed /usr/bin/nc -z -w 1 192.0.2.1 443
  expect allowed /usr/bin/nc -z -w 1 127.0.0.1 9
  expect allowed /bin/ls -d "$home"
} 2> >(grep -v 'Killed: 9' >&2)
[ "$1" = --check ] && { echo "confined: the guard works"; exit 0; }
exec /usr/bin/sandbox-exec -p "$profile" "$@"
