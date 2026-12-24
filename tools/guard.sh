#!/bin/sh
# Stands in for the original's programs in reference/, so none of them can touch the user's real app.
# Installed as reference/nova-go and reference/novad-go; the programs themselves are in reference/bin/.
#
# Without a data directory they open ~/.glitched-nova, replace the running daemon and migrate its
# database; an unknown word even opens the window. That happened once, on 25 December 2026.
real_home=$(eval echo "~$(id -un)")
name=$(basename "$0")
program=$(cd "$(dirname "$0")" && pwd -P)/bin/$name
refuse() {
  echo "$name: refused: $1" >&2
  echo "Set HOME to a temporary directory, or pass --data-dir <temporary directory>. See PORTING.md, rule 6." >&2
  exit 64
}
dir=${NOVA_DATA_DIR:-}
want=
for a in "$@"; do
  if [ -n "$want" ]; then dir=$a; want=; continue; fi
  case "$a" in --data-dir|-data-dir) want=1 ;; --data-dir=*|-data-dir=*) dir=${a#*=} ;; esac
done
case "$dir" in "$real_home"/.glitched-nova*|"~"/.glitched-nova*) refuse "that is the user's real data" ;; esac
if [ "${HOME:-$real_home}" = "$real_home" ] && [ -z "$dir" ]; then
  case "$#:${1:-}" in 1:--help|1:-h|1:help|1:version|1:--version) ;; *) refuse "it would use the user's real data" ;; esac
fi
exec "$program" "$@"
