#!/usr/bin/env bash
# Draw the original's terminal in a few states, and record the bytes it sends for keys, the mouse and
# text, from a scratch copy, without a window or a shell.
#
#   app/ui/terminal/original/draw.sh OUTDIR [pictures|input|clipboard|pointer|prompt|resize|kitty|links|smooth]
#
# `clipboard` prints what it does when a program uses the clipboard; with NOVA_CLIP_SIZES=1, its size limit.
# `pointer` prints the pointer's shape for each name a program can ask for.
# `prompt`, `kitty` and `links` write `prompt.jsonl`, `kitty.jsonl` and `links.jsonl`, which `testdata` keeps (links in `pkg/ui/terminal/testdata`): what
# an Option+click sends, what Kitty's clipboard sequence does, and which links it finds in lines of text.
# `resize` writes `resize.jsonl`: what is left of the screen when a shell at its prompt gets another width.
# `smooth` writes `smooth.jsonl`: how far its smoothing of a trackpad and a wheel moves the content in each frame.
# With NOVA_KITTY_BIG=1, `kitty` tries large copies instead.
# OUTDIR gets `<state>-<dark|light>.png` and `input.json`, from which `testdata/input.jsonl` was made.
# NOVA_ORIGINAL and NOVA_TERM_WORK override the original's checkout and the scratch directory.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
mkdir -p "${1:?usage: draw.sh OUTDIR [pictures|input|clipboard|pointer|prompt|resize|kitty|links|smooth]}"
out="$(cd "$1" && pwd -P)"
case "${2:-all}" in pictures) run=Pictures ;; input) run=Input ;; clipboard) run=Clipboard ;; pointer) run=Pointer ;; prompt) run=Prompt ;; resize) run=Resize ;; kitty) run=Kitty ;; links|smooth) run= ;; *) run='(Pictures|Input)' ;; esac
original="${NOVA_ORIGINAL:-/Users/ncamargo/.t3/worktrees/glitched-nova/t3-9ccbc220-00347a785ad440c6}"
work="${NOVA_TERM_WORK:-/tmp/nova-port/terminal/original}"
mkdir -p "$work/app" "$work/home"
if [ "${2:-}" = smooth ]; then
  mygo="$(cd "$original" && go list -m -f '{{.Dir}}' github.com/egoist/mygo)"
  mkdir -p "$work/smooth"
  # Up to where it moves a terminal
  sed -e '/^\/\/ scrollPixels scrolls/,$d' -e 's/^package terminal$/package main/' -e '/mygo/d' "$mygo/plugins/terminal/smooth.go" > "$work/smooth/smooth.go"
  cp "$here/smooth/main.go.txt" "$work/smooth/main.go"
  printf 'module smooth\n\ngo 1.24\n' > "$work/smooth/go.mod"
  cd "$work/smooth" && go run . > "$out/smooth.jsonl"
  exit
fi
if [ "${2:-}" = links ]; then
  mygo="$(cd "$original" && go list -m -f '{{.Dir}}' github.com/egoist/mygo)"
  mkdir -p "$work/links"
  sed 's/^package terminal$/package main/' "$mygo/plugins/terminal/links.go" > "$work/links/links.go"
  cp "$here/links/main.go.txt" "$work/links/main.go"
  printf 'module links\n\ngo 1.24\n' > "$work/links/go.mod"
  cd "$work/links" && go run . > "$out/links.jsonl"
  exit
fi
rsync -a --delete --exclude .git "$original/" "$work/app/"
cp "$here/terminal_test.go" "$work/app/cmd/nova/zz_terminal_test.go"
cp "$here/clipboard_test.go" "$work/app/cmd/nova/zz_clipboard_test.go"
cp "$here/pointer_test.go" "$work/app/cmd/nova/zz_pointer_test.go"
cp "$here/prompt_test.go" "$work/app/cmd/nova/zz_prompt_test.go"
cp "$here/resize_test.go" "$work/app/cmd/nova/zz_resize_test.go"
# Ghostty's emulator, which MyGo keeps in the user's cache. It is only read.
vt="${MYGO_GHOSTTY_VT:-$(ls "$HOME"/Library/Caches/mygo/natives/*/libghostty-vt.dylib | head -1)}"
cd "$work/app"
go test -c -o "$work/term.test" ./cmd/nova/
cd cmd/nova
HOME="$work/home" NOVA_DISABLE_KEYCHAIN=1 MYGO_GHOSTTY_VT="$vt" NOVA_TERM_OUT="$out" NOVA_TERM_SAMPLE="$here/../testdata/sample.txt" \
  "$work/term.test" -test.run "^TestTerminal$run\$"
