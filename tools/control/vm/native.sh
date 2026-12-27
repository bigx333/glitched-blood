#!/bin/bash
# tools/control/vm/native.sh [TEST.blood ...]: the native tests of pkg/ui in the VM, where their windows disturb nobody.
# Takes the last commit. Without names it runs all that tools/blood leaves out on this Mac, but for pkg/ui/desktop and
# those of other systems. The VM's own compiler is too old for C23, so it gets this Mac's from Xcode, with its SDK; both
# stay there, in ~/t/native. The VM has to run: tools/control/vm/alone.sh tools/control/vm/native.sh
#
# Three of mac_smoke_tests can't pass there: the VM has no iOS SDK and no Metal compiler, and it doesn't load the
# library of shaders that was compiled before (metallib_reload).
#
# Now and then one of webview_tests crashes: "MPSKernel MTLComputePipelineStateCache unable to load function F11H" (or
# F11V). That is macOS 14's own: with a web page it draws the icons of its sharing services, on threads of its own, with
# shaders from a cache that programs without a bundle share. While that is empty and other programs that fill it end, it
# aborts. A program with nothing but a WKWebView does so too: 3 times in 66 rounds, and our tests 4 times in 69.
set -euo pipefail; root=$(cd "$(dirname "$0")/../../.." && pwd -P); vm=$root/tools/vm.sh
pack=$(mktemp -d /tmp/nova-port/native.XXXXXX)
trap '"$vm" free native; rm -f "$pack"/*.tgz; rmdir "$pack"' EXIT
tests=("$@")
[ $# -gt 0 ] || tests=(pkg/ui/{nova_mac,mac_held,mac_pace,mac_display_link,mac_smoke,mac_shell,app_host,window_host,gpu_abi,field_offsets,rounded_clip,turn_shader,round21_a11y_spring,round21_field,round21_metal,shader}_tests.blood pkg/ui/app/{runner_internal,pace}_tests.blood pkg/ui/webview/webview_tests.blood)
"$vm" take native

blood=$(sed -n 's/^blood=.*toolchains\/\(v[0-9.]*\)\/blood.*/\1/p' "$root/tools/blood")
if [ "$("$vm" run native 'cat have 2>/dev/null || true')" != "$blood" ]; then
  chain=$(dirname "$(dirname "$(dirname "$(xcrun -f clang)")")") sdk=$(cd "$(xcrun --show-sdk-path)" && pwd -P)
  (cd "$chain" && ls -d usr/bin/{clang,ld,nm,ar,ranlib,strip,libtool,dsymutil,codesign_allocate,otool,llvm-otool,lipo} usr/lib/clang usr/lib/*.dylib 2>/dev/null) | tar -C "$chain" -T - -czf "$pack/chain.tgz"
  tar -C "$sdk" --exclude 'usr/share' --exclude '*.swiftmodule' --exclude '*.swiftinterface' -czf "$pack/sdk.tgz" .
  tar -C "$HOME/.blood/toolchains" -czf "$pack/blood.tgz" "$blood"
  "$vm" put native "$pack/chain.tgz" "$pack/sdk.tgz" "$pack/blood.tgz"
  "$vm" run native "rm -rf chain sdk blood home/store; mkdir chain sdk blood; for f in chain sdk blood; do tar xzf \$f.tgz -C \$f && rm \$f.tgz; done; echo $blood > have"
fi
git -C "$root" archive --format=tar HEAD | gzip -1 > "$pack/src.tgz"
"$vm" put native "$pack/src.tgz"
"$vm" run native 'cat > go.sh' <<'GO'
R=$PWD; rm -rf src shim; mkdir -p src shim home; tar xzf src.tgz -C src
export SDKROOT=$R/sdk MACOSX_DEPLOYMENT_TARGET=14.4 HOME=$R/home NOVA_DISABLE_KEYCHAIN=1
cat > shim/xcrun <<X
#!/bin/sh
[ "\$1" != --sdk ] || shift 2
case "\$1" in --show-sdk-path) echo "$R/sdk"; exit ;; -f|--find) echo "$R/chain/usr/bin/\$2"; exit ;; esac
t=\$1; shift; exec "$R/chain/usr/bin/\$t" "\$@"
X
chmod +x shim/xcrun
for t in chain/usr/bin/*; do ln -s "$R/$t" shim/; done
export PATH=$R/shim:/usr/bin:/bin:/usr/sbin:/sbin BLOOD_DB=$R/home/store BLOOD_JOBS=4 BLOOD_OFFLINE=1 BLOOD_CC=$R/shim/clang BLOOD_MACOSX_SDK=$R/sdk
cd src; "$R"/blood/*/blood test "$@" --timeout 180 --no-color
echo "ended with $?"
GO
# Apart from the connection, which may break off.
"$vm" run native "nohup sh go.sh ${tests[*]} > go.log 2>&1 < /dev/null &"
for _ in $(seq 150); do
  sleep 4
  if "$vm" run native 'tail -1 go.log' | grep -q '^ended with'; then "$vm" run native 'cat go.log'; "$vm" run native 'tail -1 go.log' | grep -q 'with 0$'; exit; fi
done
echo "no end after ten minutes:"; "$vm" run native 'tail -20 go.log'; exit 1
