#!/usr/bin/env bash
# Draw the original's version of the gallery's scenes that `reference/desktop` lacks: the shell, menus, tips, the
# editor, rich text, the browser, pages, Drive, side panes, Settings, visuals. And Home and New Tab with their shaders.
#
#   app/parity/original/rest.sh OUTDIR
#
# OUTDIR gets <scene>-<dark|light>.png under the names the port's gallery uses. NOVA_ORIGINAL and NOVA_REST_WORK
# override the original checkout and the scratch directory. It opens no window, and its HOME is in the scratch directory.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
mkdir -p "$1"; out="$(cd "$1" && pwd -P)"
original="${NOVA_ORIGINAL:-/Users/ncamargo/.t3/worktrees/glitched-nova/t3-9ccbc220-00347a785ad440c6}"
work="${NOVA_REST_WORK:-/tmp/nova-port/theme/original-rest}"
mkdir -p "$work/app" "$work/mygo" "$work/home" "$work/menus" "$work/logs"
mygo="$(cd "$original" && go list -m -f '{{.Dir}}' github.com/egoist/mygo)"
chmod -R u+w "$work/mygo"
rsync -a --delete --exclude .git "$original/" "$work/app/"
rsync -a --delete "$mygo/" "$work/mygo/"
chmod -R u+w "$work/mygo"
app="$work/app"
cp "$here/tester_dump.go" "$work/mygo/ui/zz_tester_dump.go"
cp "$here/gallery_dump_test.go" "$app/cmd/nova/zz_gallery_dump_test.go"
for f in rest shell menu area; do cp "$here/rest/${f}_scenes_test.go" "$app/cmd/nova/zz_${f}_scenes_test.go"; done
cp "$here/../../ui/fixture/original/tip_test.go" "$app/cmd/nova/zz_tip_test.go"
cp "$here/rest/browser_scenes_test.go" "$app/internal/ui/panes/zz_browser_test.go"
cp "$here/rest/annotate_scene_test.go" "$app/internal/ui/panes/zz_annotate_test.go"
cp "$here/rest/pages_export.go" "$app/internal/ui/pages/zz_export.go"
cp "$here/rest/thread_export.go" "$app/internal/ui/thread/zz_export.go"
# The account pool counts from the real time. Its data here is of the tester's clock, as the port's.
perl -pi -e 's/\btime\.Now\(\)/time.Unix(1_000_000, 0)/g' "$app/internal/ui/pages/settings_account_pool.go"
# With NOVA_ACCEL the app thinks that it draws on a GPU, and MyGo's CPU renderer runs its shaders.
printf 'package ui\n\nimport "os"\n\nvar zzAccel = os.Getenv("NOVA_ACCEL") != ""\n' > "$work/mygo/ui/zz_accel.go"
perl -0pi -e 's/(func \(p \*Painter\) Accelerated\(\) bool \{\n)/$1\tif zzAccel {\n\t\treturn true\n\t}\n/' "$work/mygo/ui/canvas.go"
grep -A1 'Painter) Accelerated' "$work/mygo/ui/canvas.go" | grep -q zzAccel
cd "$app"
go mod edit -replace "github.com/egoist/mygo=$work/mygo"
# The Mac is shared: four threads to compile, one for each of the six programs that draw.
export GOMAXPROCS=4
nice go test -c -o "$work/nova.test" ./cmd/nova/
nice go test -c -o "$work/panes.test" ./internal/ui/panes/

export HOME="$work/home" NOVA_DISABLE_KEYCHAIN=1 GOMAXPROCS=1
pids=() failed=0
# draw LOG DIR TEST PATTERN [NAME=VALUE...]
draw() { local log="$work/logs/$1.log" dir="$2" bin="$3" run="$4"; shift 4; (cd "$dir" && nice env "$@" "$work/$bin" -test.run "$run" > "$log" 2>&1 || { tail -20 "$log" >&2; exit 1; }) & pids+=($!); }
finish() { for p in "${pids[@]}"; do wait "$p" || failed=1; done; pids=(); }
draw home cmd/nova nova.test '^TestUIGallery$/^(01|02|28)-' NOVA_ACCEL=1 "NOVA_UI_GALLERY=$out"
draw dialogs cmd/nova nova.test '^TestUIGallery$/^(27|29|30)-' NOVA_ACCEL=1 "NOVA_UI_GALLERY=$out"
draw rich cmd/nova nova.test '^TestRest$/^(9|10|11)' "NOVA_DUMP=$out"
draw more cmd/nova nova.test '^TestRest$/^(13|19)' "NOVA_DUMP=$out"
draw drive cmd/nova nova.test '^TestRest$/^23' "NOVA_DUMP=$out"
draw browser internal/ui/panes panes.test '^TestZZ' "NOVA_DUMP=$out"
finish
for i in 0 1 2 3; do draw "shell$i" cmd/nova nova.test '^TestShellScenes$' NOVA_ACCEL=1 "NOVA_DUMP_SHARD=$i" "NOVA_DUMP=$out"; done
draw tips cmd/nova nova.test '^TestTipPictures$' "TIP_OUT=$out"
draw menus cmd/nova nova.test '^TestDumpMenus$' "NOVA_DUMP=$work/menus"
finish
# Every kind of node a widget can have, as the port's scene has it.
sed -n '/^priv const EVERY_NODE/,/^"""$/p' "$here/../../gallery/visual_scenes.blood" | sed '1d;$d' > "$work/widget.json"
areas=(NOVA_SETTINGS="$here/../../ui/settings/testdata/gallery.json" NOVA_WIDGET="$work/widget.json" "NOVA_DUMP=$out")
draw pages1 cmd/nova nova.test '^TestAreas$/^1[2349].-(threads|issue|visual|pane-tab|side)' "${areas[@]}"
draw pages2 cmd/nova nova.test '^TestAreas$/^1[34].-(pull|auto)' "${areas[@]}"
draw panes cmd/nova nova.test '^TestAreas$/pane-' "${areas[@]}"
draw drive2 cmd/nova nova.test '^TestAreas$/-drive-' "${areas[@]}"
finish
draw settings1 cmd/nova nova.test '^TestAreas$/^(20|21[0-3])' "${areas[@]}"
draw settings2 cmd/nova nova.test '^TestAreas$/^(21[4-9]|22)' "${areas[@]}"
finish
for mode in dark light; do
  for x in menu-kinds:106-menu-kinds menu-kinds-keys:107-menu-keys menu-kinds-flip:108-menu-flip menu-kinds-end:109-menu-end menu-submenu:111-menu-submenu menu-submenu-left:112-menu-submenu-left; do
    cp "$work/menus/${x%%:*}-$mode.png" "$out/${x#*:}-$mode.png"
  done
done
exit "$failed"
