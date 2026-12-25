#!/usr/bin/env bash
# Draw the original's terminal in a few states, and record the bytes it sends for keys, the mouse and
# text, from a scratch copy, without a window or a shell.
#
#   app/ui/terminal/original/draw.sh OUTDIR [pictures|input|clipboard|pointer]
#
# `clipboard` prints what it does when a program uses the clipboard; with NOVA_CLIP_SIZES=1, its size limit.
# `pointer` prints the pointer's shape for each name a program can ask for.
# OUTDIR gets `<state>-<dark|light>.png` and `input.json`, from which `testdata/input.jsonl` was made.
# NOVA_ORIGINAL and NOVA_TERM_WORK override the original's checkout and the scratch directory.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
mkdir -p "${1:?usage: draw.sh OUTDIR [pictures|input|clipboard|pointer]}"
out="$(cd "$1" && pwd -P)"
case "${2:-all}" in pictures) run=Pictures ;; input) run=Input ;; clipboard) run=Clipboard ;; pointer) run=Pointer ;; *) run='(Pictures|Input)' ;; esac
original="${NOVA_ORIGINAL:-/Users/ncamargo/.t3/worktrees/glitched-nova/t3-9ccbc220-00347a785ad440c6}"
work="${NOVA_TERM_WORK:-/tmp/nova-port/terminal/original}"
mkdir -p "$work/app" "$work/home"
rsync -a --delete --exclude .git "$original/" "$work/app/"
cp "$here/terminal_test.go" "$work/app/cmd/nova/zz_terminal_test.go"
cp "$here/clipboard_test.go" "$work/app/cmd/nova/zz_clipboard_test.go"
cp "$here/pointer_test.go" "$work/app/cmd/nova/zz_pointer_test.go"
# Ghostty's emulator, which MyGo keeps in the user's cache. It is only read.
vt="${MYGO_GHOSTTY_VT:-$(ls "$HOME"/Library/Caches/mygo/natives/*/libghostty-vt.dylib | head -1)}"
cd "$work/app"
go test -c -o "$work/term.test" ./cmd/nova/
cd cmd/nova
HOME="$work/home" NOVA_DISABLE_KEYCHAIN=1 MYGO_GHOSTTY_VT="$vt" NOVA_TERM_OUT="$out" NOVA_TERM_SAMPLE="$here/../testdata/sample.txt" \
  "$work/term.test" -test.run "^TestTerminal$run\$"
