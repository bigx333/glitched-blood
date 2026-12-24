#!/usr/bin/env bash
# Render the original's shader effects at fixed times, as a GPU window shows
# them, and its sounds' samples, for `nova.parity.effects` to compare the port with.
#
#   app/parity/original/effects.sh OUTDIR
#
# NOVA_ORIGINAL and NOVA_EFFECTS_WORK override the original checkout and the
# scratch directory. MyGo's CPU renderer runs the .kage shaders; the scratch
# copy only tells the app that it draws on a GPU.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
mkdir -p "$1"
out="$(cd "$1" && pwd -P)"
original="${NOVA_ORIGINAL:-/Users/ncamargo/.t3/worktrees/glitched-nova/t3-9ccbc220-00347a785ad440c6}"
work="${NOVA_EFFECTS_WORK:-/tmp/nova-port/theme/original-effects}"
mkdir -p "$work/app" "$work/mygo"
mygo="$(cd "$original" && go list -m -f '{{.Dir}}' github.com/egoist/mygo)"
chmod -R u+w "$work/mygo"
rsync -a --delete --exclude .git "$original/" "$work/app/"
rsync -a --delete "$mygo/" "$work/mygo/"
chmod -R u+w "$work/mygo"
cp "$here/theme_effects_test.go" "$work/app/internal/ui/theme/zz_effects_test.go"
cp "$here/usage_effects_test.go" "$work/app/internal/ui/usage/zz_effects_test.go"
cp "$here/wind_effects_test.go" "$work/app/internal/ui/wind/zz_effects_test.go"
perl -0pi -e 's/(func \(p \*Painter\) Accelerated\(\) bool \{\n)/$1\treturn true\n/' "$work/mygo/ui/canvas.go"
grep -A1 'Painter) Accelerated' "$work/mygo/ui/canvas.go" | grep -q 'return true'
cd "$work/app"
go mod edit -replace "github.com/egoist/mygo=$work/mygo"
NOVA_EFFECTS="$out" go test -vet=off -count=1 -run '^TestDump(Effects|Sounds|Usage|Wind)$' ./internal/ui/theme/ ./internal/ui/usage/ ./internal/ui/wind/
