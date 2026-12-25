#!/bin/sh
# Refresh a private build workspace and print its path:
#   tools/scratch.sh <area> <path you own>...
# It holds everyone's committed code (HEAD) plus your own directories as they are on disk,
# so a package someone else is halfway through editing can't break your builds.
#   cd "$(tools/scratch.sh theme app/theme app/gallery)" && blood check app/theme
# Edit in the shared checkout, never here: each run overwrites this copy.
set -eu
# `cd ""` stays where it is, which is how a patch once landed in the shared checkout. So a failure prints a
# path that isn't there.
head=
trap 'code=$?; [ -z "$head" ] || rm -rf "$head"; [ $code -eq 0 ] || echo /nonexistent/scratch.sh-failed' EXIT
[ $# -ge 2 ] || { sed -n '2,8p' "$0" >&2; exit 2; }
area=$1; shift
case "$area" in *[!A-Za-z0-9_-]*|"") echo "bad area: $area" >&2; exit 2 ;; esac
root=$(cd "$(dirname "$0")/.." && pwd -P)
base=/tmp/nova-port/$area
ws=$base/ws
mkdir -p "$ws"
head=$(mktemp -d "$base/head.XXXXXX")
git -C "$root" archive --format=tar HEAD | tar -xf - -C "$head"
for p in "$@"; do
  case "$p" in /*|*..*|"") echo "use a path relative to the repo: $p" >&2; exit 2 ;; esac
  p=${p%/}
  [ -e "$root/$p" ] || { echo "no such path: $p" >&2; exit 2; }
  mkdir -p "$head/$(dirname "$p")"
  rm -rf "${head:?}/$p"
  cp -Rp "$root/$p" "$head/$p"
done
# -c leaves unchanged files alone, so Blood's incremental cache stays warm.
rsync -rlpc --delete --exclude=/.blood "$head/" "$ws/"
echo "$ws"
