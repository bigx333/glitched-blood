#!/bin/bash
# Starts the app for development, away from the user's own Nova. See --help.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd -P)
root=$(cd "$here/.." && pwd -P)
app="$root/build/darwin-arm64/Glitched Nova Blood.app"
nova="$app/Contents/MacOS/Glitched Nova Blood"

usage() {
  cat <<'HELP'
Usage: tools/start.sh [options] [-- arguments for nova]

Builds the app when the sources have changed, and runs it in front until its window closes. Its data and
home folder are temporary, and both and its daemon are gone afterwards.

  --data-dir DIR    Keep the data in DIR. The daemon goes on running there, until --stop
  --home DIR        Its home folder: agents' logins, settings, skills. Beside --data-dir it's DIR.home
  --real-home       Your own home folder, so that agents are logged in. Nova's data still isn't yours
  --hub-only        Only the daemon, without a window
  --listen ADDR     Where the daemon listens, such as 0.0.0.0:3773. Beyond this Mac it makes a token
  --pair            Print a pairing code. Needs --data-dir
  --stop            Stop the daemon in --data-dir
  --build           Build in any case
  --no-build        Don't build, unless there is no app yet
  -h, --help

It refuses ~/.glitched-nova and ~/.glitched-nova-dev, the data of the installed Nova.
HELP
}
say() { echo "[nova] $*"; }
die() { echo "[nova] error: $*" >&2; exit 1; }

data= home= real=0 hub_only=0 listen= pair=0 stop=0 build=auto
while [ $# -gt 0 ]; do
  case "$1" in
    --data-dir|--home|--listen)
      [ $# -ge 2 ] && [ -n "$2" ] || die "$1 needs a value"
      case "$1" in --data-dir) data=$2 ;; --home) home=$2 ;; --listen) listen=$2 ;; esac
      shift ;;
    --data-dir=?*) data=${1#*=} ;;
    --real-home) real=1 ;;
    --hub-only) hub_only=1 ;;
    --pair) pair=1 ;;
    --stop) stop=1 ;;
    --build) build=yes ;;
    --no-build) build=no ;;
    -h|--help) usage; exit 0 ;;
    --) shift; break ;;
    *) echo "[nova] error: unknown option: $1 (see --help)" >&2; exit 2 ;;
  esac
  shift
done
for a in "$@"; do case "$a" in --data-dir*|-data-dir*|--dev|-dev) die "give $a to this script, not to nova" ;; esac; done
[ $stop = 0 ] && [ $pair = 0 ] || [ -n "$data" ] || die "--stop and --pair need --data-dir"
[ -z "$home" ] || [ $real = 0 ] || die "--home or --real-home, not both"

# The real place of a path, whose last parts needn't exist.
real_path() {
  local p=$1 rest=
  case "$p" in "~"|"~/"*) p=$HOME${p#"~"} ;; /*) ;; *) p=$PWD/$p ;; esac
  while [ ! -d "$p" ]; do rest=/$(basename "$p")$rest; p=$(dirname "$p"); done
  p=$(cd "$p" && pwd -P)
  echo "${p%/}$rest"
}
own_home=$(cd "$(eval "echo ~$(id -un)")" && pwd -P)
refuse_installed() {
  local low theirs
  low=$(echo "$1" | tr '[:upper:]' '[:lower:]') theirs=$(echo "$own_home/.glitched-nova" | tr '[:upper:]' '[:lower:]')
  case "$low" in "$theirs"*) die "$1 is the data of the installed Nova" ;; esac
}

temp= keep=1
nova() { env -u NOVA_DEV -u NOVA_HUB_URL HOME="$home" NOVA_DATA_DIR="$data" "$nova" "$@"; }

# Runs it as if in front. Bash would handle a signal only after it has ended.
child=
run() {
  (exec env -u NOVA_DEV -u NOVA_HUB_URL HOME="$home" NOVA_DATA_DIR="$data" "$nova" "$@") &
  child=$!
  wait "$child"
}

finish() {
  local code=$?
  trap - EXIT INT TERM
  if [ -n "$child" ]; then kill "$child" 2>/dev/null || true; wait "$child" 2>/dev/null || true; fi
  if [ $keep = 0 ] && [ -f "$data/daemon.json" ]; then nova stop --data-dir "$data" >/dev/null 2>&1 || true; fi
  [ -z "$temp" ] || rm -rf "$temp"
  exit $code
}
trap finish EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if [ -n "$data" ]; then data=$(real_path "$data"); refuse_installed "$data"
else
  temp=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/nova-start.XXXXXX")" && pwd -P)
  data=$temp/data keep=0
fi
if [ $real = 1 ]; then home=$own_home
else
  home=$(real_path "${home:-$([ -n "$temp" ] && echo "$temp/home" || echo "$data.home")}")
  mkdir -p "$home"
  export NOVA_DISABLE_KEYCHAIN=1
fi

if [ $stop = 1 ]; then
  [ -x "$nova" ] || die "there is no app yet"
  nova stop --data-dir "$data"
  exit
fi

why=
if [ ! -x "$nova" ]; then why="there is no app yet"
elif [ $build = yes ]; then why="--build"
elif [ $build = auto ] && [ "$(cat "$app/Contents/Resources/.build-stamp" 2>/dev/null)" != "$("$here/build-fingerprint.sh")" ]; then why="the sources have changed"; fi
if [ -n "$why" ]; then say "building the app: $why"; "$here/build-macos.sh"; fi

# --- The daemon, when it is more than the app's own ---

daemon=(--data-dir "$data")
if [ -n "$listen" ]; then
  daemon+=(--listen "$listen")
  case "$listen" in
    127.*|localhost:*|"[::1]":*) ;;
    *)
      mkdir -p "$data" && chmod 700 "$data"
      [ -s "$data/remote-token" ] || (umask 077; openssl rand -hex 32 >"$data/remote-token")
      daemon+=(--remote-token-file "$data/remote-token")
      say "remote token: $data/remote-token" ;;
  esac
else daemon+=(--port 0); fi

say "data: $data"
if [ $hub_only = 1 ] && [ $pair = 0 ]; then run daemon "${daemon[@]}"; exit; fi
if [ $hub_only = 1 ] || [ $pair = 1 ] || [ -n "$listen" ]; then
  mkdir -p "$data" && chmod 700 "$data"
  if ! nova status --data-dir "$data" --json >/dev/null 2>&1; then
    nova daemon "${daemon[@]}" >>"$data/daemon.log" 2>&1 </dev/null &
    for _ in $(seq 40); do
      nova status --data-dir "$data" --json >/dev/null 2>&1 && break
      sleep 0.25
    done
    nova status --data-dir "$data" --json >/dev/null 2>&1 || { tail -n 40 "$data/daemon.log" >&2; die "the daemon didn't start"; }
  fi
  [ $pair = 0 ] || nova pair --data-dir "$data"
  if [ $hub_only = 1 ]; then wait; exit; fi
fi
run --data-dir "$data" --port 0 "$@"
