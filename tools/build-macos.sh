#!/bin/bash
# Builds the macOS app. See --help.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd -P)
root=$(cd "$here/.." && pwd -P)

usage() {
  cat <<'HELP'
Usage: tools/build-macos.sh [options]

Builds a signed app in build/. By default it is a development build, "Glitched Nova Blood": an app of its
own for the system, with its data in ~/.nova-blood, that opens no nova:// links and refuses the data of
an installed Nova.

  --release-identity   Name, identifier, links and data folder of the original: for a build that replaces it.
                       It packs a program of its own, nova.release.main, that also takes over the
                       original's files. Never start it on a Mac where the original is in use
  --committed          Build the last commit instead of the files as they are
  --novad              Only build the daemon without a window, build/darwin-arm64/novad. With
                       --release-identity it is nova.novad.release.main, in build/release/novad
  --program FILE       Pack this program instead of building one: nova.nova.main, or nova.release.main with
                       --release-identity
  --linux-novad DIR    Take novad-linux-amd64 and novad-linux-arm64 from DIR, for sandboxes
  --out DIR            Put the result in DIR
  -h, --help

NOVA_CODESIGN_IDENTITY signs with a certificate; without it the signature is ad hoc.
MACOSX_DEPLOYMENT_TARGET is the oldest macOS the app starts on: 14.4, the oldest Blood 0.0.25 can build for (the original: 13.0).
BLOOD_DB is the compiler's store, as always.
HELP
}
say() { echo "[build-macos] $*"; }
die() { echo "[build-macos] error: $*" >&2; exit 1; }

release=0 committed=0 only_novad=0 program= linux= out=
while [ $# -gt 0 ]; do
  case "$1" in
    --release-identity) release=1 ;;
    --committed) committed=1 ;;
    --novad) only_novad=1 ;;
    --program|--linux-novad|--out)
      [ $# -ge 2 ] || die "$1 needs a value"
      case "$1" in --program) program=$2 ;; --linux-novad) linux=$2 ;; --out) out=$2 ;; esac
      shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "[build-macos] error: unknown option: $1 (see --help)" >&2; exit 2 ;;
  esac
  shift
done
[ "$(uname -sm)" = "Darwin arm64" ] || die "the app is built on a Mac with Apple silicon"

version=0.1.0
if [ $release = 1 ]; then name="Glitched Nova" id=dev.glitched.nova dir=release
else name="Glitched Nova Blood" id=dev.glitched.nova.blood dir=darwin-arm64; fi
out=${out:-$root/build/$dir}
mkdir -p "$out"
out=$(cd "$out" && pwd -P)
stage=$(mktemp -d "$out/.stage.XXXXXX")
trap 'rm -rf "$stage"' EXIT

# --- The source ---

source=$root
if [ $committed = 1 ]; then
  source=$root/build/committed
  mkdir -p "$source" "$stage/head"
  git -C "$root" archive HEAD | tar -xf - -C "$stage/head"
  # Files that are the same keep their times, and the compiler's store stays.
  rsync -rlpc --delete --exclude=/.blood "$stage/head/" "$source/"
  rm -rf "$stage/head"
fi

# Drops the symbols only a debugger reads. That breaks the compiler's signature, and `sign` replaces it. Taking it
# off first can leave a few bytes at the end of the file, which the `strip` of Xcode 16 refuses.
slim() { /usr/bin/strip -S -x "$1"; }
# Blood builds for macOS 15 unless told otherwise. Calls to newer systems are behind @available, which only
# looks at the system when the build is for an older one.
export MACOSX_DEPLOYMENT_TARGET=${MACOSX_DEPLOYMENT_TARGET:-14.4}
# build ENTRY FILE: an optimised build, with its symbols.
build() {
  say "building $1"
  (cd "$source" && "$here/blood" build "$1" -o "$2") 2>&1 | tee "$stage/build.log" || die "$1 doesn't build"
  # A compiler store belongs to one folder of source. With another's, Blood builds that one, and only warns.
  if grep -q 'using its checkout root' "$stage/build.log"; then die "BLOOD_DB is another folder's, whose source this would be; give $source one of its own"; fi
  rm "$stage/build.log"
}
sign() { /usr/bin/codesign --force --sign "${NOVA_CODESIGN_IDENTITY:--}" "$@"; }

if [ $only_novad = 1 ]; then
  if [ $release = 1 ]; then entry=nova.novad.release.main; else entry=nova.novad.main; fi
  build "$entry" "$stage/novad"
  slim "$stage/novad"
  sign --identifier "$id.novad" "$stage/novad"
  mv -f "$stage/novad" "$out/novad"
  say "done: $out/novad ($(du -h "$out/novad" | cut -f1 | tr -d ' '))"
  exit 0
fi

# --- The bundle ---

app=$stage/$name.app
bin=$app/Contents/MacOS
res=$app/Contents/Resources
mkdir -p "$bin" "$res"

if [ $release = 1 ]; then nova="$bin/$name" entry=nova.release.main; else nova=$bin/nova entry=nova.nova.main; fi
if [ -n "$program" ]; then
  [ -x "$program" ] || die "no program at $program"
  # The wrong one would touch an installed Nova's files from a development build, or leave them behind after
  # replacing it. Only nova.release.main holds these words.
  if LC_ALL=C grep -aqE 'nova-identity:release|nova\.release\.main' "$program"; then is=1; else is=0; fi
  [ $is = $release ] || die "this bundle needs $entry, and $program isn't that"
  cp "$program" "$nova"
else
  build "$entry" "$nova"
fi
slim "$nova"
chmod 755 "$nova"
minimum=$(/usr/bin/otool -l "$nova" | awk '/LC_BUILD_VERSION/ { on = 1 } on && $1 == "minos" { print $2; exit }')
[ -n "$minimum" ] || die "can't tell which macOS $nova needs"
if [ $release = 0 ]; then
  /usr/bin/cc -std=c17 -Os -Wall -Wextra -Werror -arch arm64 "-mmacosx-version-min=$minimum" \
    "-DNOVA_NAME=\"$name\"" '-DNOVA_DATA=".nova-blood"' "$here/macos/launch.c" -o "$bin/$name"
fi

# The app looks for these under the paths they have in the repository.
for f in app/theme/fonts/SpaceGrotesk-Medium.ttf app/theme/fonts/NovaIcons.ttf app/theme/fonts/BodoniModa-Regular.ttf app/richtext/draw/fonts/RichIcons.ttf app/theme/icons/app-icon.png app/theme/icons/app-icon-vampire.png app/theme/icons/app-icon-vampire-120.png; do
  mkdir -p "$res/$(dirname "$f")"
  install -m 644 "$source/$f" "$res/$f"
done
# A new one has to be added above, or it is only found in the repository.
grep -oE 'join\(resources, "[^"]+"\)' "$source/app/nova/desktop/run.blood" | cut -d'"' -f2 | while read -r f; do
  [ -e "$res/$f" ] || die "the app looks for $f, which isn't in the bundle"
done
for f in LICENSE THIRD-PARTY-NOTICES.md; do install -m 644 "$source/$f" "$res/$f"; done
mkdir -p "$res/licenses"
install -m 644 "$source"/licenses/*.txt "$res/licenses/"
install -m 644 "$source/pkg/THIRD-PARTY-NOTICES.md" "$res/licenses/Blood-third-party.md"
"$here/macos/icns.py" "$source/app/theme/icons/app-icon.png" "$res/AppIcon.icns"
if [ -n "$linux" ]; then
  for arch in amd64 arm64; do
    [ -f "$linux/novad-linux-$arch" ] || die "no novad-linux-$arch in $linux"
    install -m 755 "$linux/novad-linux-$arch" "$res/novad-linux-$arch"
  done
fi

if [ $release = 1 ]; then
  links="
	<key>CFBundleURLTypes</key>
	<array>
		<dict>
			<key>CFBundleURLName</key>
			<string>$id</string>
			<key>CFBundleURLSchemes</key>
			<array>
				<string>glitched-nova</string>
				<string>nova</string>
			</array>
		</dict>
	</array>"
else links=; fi
cat >"$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDisplayName</key>
	<string>$name</string>
	<key>CFBundleExecutable</key>
	<string>$name</string>
	<key>CFBundleIconFile</key>
	<string>AppIcon.icns</string>
	<key>CFBundleIdentifier</key>
	<string>$id</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>$name</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>$version</string>$links
	<key>CFBundleVersion</key>
	<string>$version</string>
	<key>LSMinimumSystemVersion</key>
	<string>$minimum</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSPrincipalClass</key>
	<string>NSApplication</string>
	<key>NSSupportsAutomaticGraphicsSwitching</key>
	<true/>
</dict>
</plist>
PLIST
/usr/bin/plutil -lint -s "$app/Contents/Info.plist"
printf 'APPL????' >"$app/Contents/PkgInfo"
"$here/build-fingerprint.sh" "$source" >"$res/.build-stamp"

# --- The signature ---

for f in "$res"/novad-linux-*; do [ ! -e "$f" ] || chmod 755 "$f"; done
# The launcher becomes this program, so to the system it is the running app: with another identifier than the
# bundle's, macOS refuses its notifications without asking anybody.
[ $release = 1 ] || sign --identifier "$id" "$nova"
sign "$app"
# app/nova/driven has a socket through which tests use the window. It is a program of its own, and none of
# it may be in what people run.
while IFS= read -r -d '' f; do
  if LC_ALL=C grep -aqE 'nova_drive_|NOVA_DRIVE_|nova\.driven' "$f"; then die "${f#"$app"/} holds the test driver's socket"; fi
done < <(find "$app" -type f -print0)
/usr/bin/codesign --verify --deep --strict "$app"

target=$out/$name.app
if [ -e "$target" ]; then
  [ -f "$target/Contents/Resources/.build-stamp" ] || die "$target isn't a build of this script; move it away first"
  rm -rf "$target"
fi
mv "$app" "$target"
say "done: $target ($(du -sh "$target" | cut -f1 | tr -d ' '))"
