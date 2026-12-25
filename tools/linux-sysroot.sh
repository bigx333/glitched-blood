#!/bin/bash
# Makes a folder with musl, for static Linux programs: tools/linux-sysroot.sh amd64|arm64 OUT
# Everything comes from Zig, which carries musl's sources: musl's C library, start files and headers, the
# kernel's headers, and the compiler's helper functions. `tools/novad-linux.sh` uses it.
set -eu
[ $# -eq 2 ] || { echo "usage: $0 amd64|arm64 OUT" >&2; exit 2; }
case $1 in amd64) arch=x86_64 kernel=x86-linux-any ;; arm64) arch=aarch64 kernel=aarch64-linux-any ;; *) echo "$0: unknown CPU $1" >&2; exit 2 ;; esac
out=$2
zig=${ZIG:-zig}
version=$("$zig" version) || { echo "$0: needs Zig 0.16 (brew install zig)" >&2; exit 2; }
case $version in 0.16.*) ;; *) echo "$0: needs Zig 0.16, not $version" >&2; exit 2 ;; esac
[ -f "$out/zig-$version" ] && exit 0
ar=
for dir in /opt/homebrew/opt/llvm@23/bin /opt/homebrew/opt/llvm/bin /usr/lib/llvm-23/bin; do [ -x "$dir/llvm-ar" ] && { ar=$dir/llvm-ar; break; }; done
[ -n "$ar" ] || ar=$(command -v llvm-ar) || { echo "$0: needs llvm-ar (brew install llvm)" >&2; exit 2; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
printf '#include <stdio.h>\nint main(void) { printf("%%Lf", 1.0L); return 0; }\n' > "$work/t.c"
: > "$work/empty.c"
# A cache of its own, so that what's found in it is this build's.
export ZIG_GLOBAL_CACHE_DIR=$work/cache ZIG_LOCAL_CACHE_DIR=$work/cache
"$zig" cc -target "$arch-linux-musl" -static -O2 "$work/t.c" -o "$work/t"
"$zig" cc -target "$arch-linux-musl" -c "$work/empty.c" -o "$work/empty.o"
only() { # $1: the one file of that name
  local found; found=$(find "$work/cache/o" -name "$1")
  [ "$(printf '%s\n' "$found" | wc -l)" -eq 1 ] && [ -n "$found" ] || { echo "$0: Zig made none or several of $1" >&2; exit 1; }
  printf '%s' "$found"
}
libc=$(only libc.a); more=$(only libzigc.a); helpers=$(only libcompiler_rt.a)

lib=$work/root/usr/lib/$arch-linux-musl inc=$work/root/usr/include/$arch-linux-musl
mkdir -p "$lib" "$inc"
musl=$("$zig" env | sed -n 's/.*\.lib_dir = "\(.*\)",/\1/p')/libc
"$zig" cc -target "$arch-linux-musl" -c -O2 -fno-stack-protector -fno-sanitize=all -I "$musl/musl/arch/$arch" -I "$musl/musl/arch/generic" -I "$musl/musl/src/internal" -I "$musl/musl/src/include" "$musl/musl/crt/crt1.c" -o "$lib/crt1.o"
# musl's own are empty for programs that don't need `_init`.
cp "$work/empty.o" "$lib/crti.o"; cp "$work/empty.o" "$lib/crtn.o"
printf 'create %s\naddlib %s\naddlib %s\nsave\nend\n' "$lib/libc.a" "$libc" "$more" | "$ar" -M
# Clang asks for GCC's files. Its helper functions are here Zig's; nothing here unwinds the stack.
cp "$helpers" "$lib/libgcc.a"
printf '__attribute__((visibility("hidden"))) void *__dso_handle = 0;\n' > "$work/begin.c"
"$zig" cc -target "$arch-linux-musl" -c "$work/begin.c" -o "$lib/crtbeginT.o"
cp "$work/empty.o" "$lib/crtend.o"
for name in gcc_eh m pthread rt dl util crypt resolv; do "$ar" rcs "$lib/lib$name.a" "$work/empty.o"; done
for dir in any-linux-any "$kernel" generic-musl "$arch-linux-musl"; do cp -R "$musl/include/$dir/." "$inc/"; chmod -R u+w "$inc"; done
touch "$work/root/zig-$version"
rm -rf "$out"; mkdir -p "$(dirname "$out")"; mv "$work/root" "$out"
