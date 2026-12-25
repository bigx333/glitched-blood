#!/bin/bash
# Builds the headless daemon for Linux, on a Mac or on Linux: tools/novad-linux.sh amd64|arm64 OUT
# It is nova.novad.release.main: on servers and in sandboxes it is the only Nova.
# The program is static (musl and SQLite are in it) and asks nothing of the system or of newer CPUs.
# Needs Zig 0.16 and LLVM with lld: brew install zig llvm lld
# Keeps the compiler's store and musl in build/linux; NOVA_LINUX_WORK names another folder.
set -eu
[ $# -eq 2 ] || { echo "usage: $0 amd64|arm64 OUT" >&2; exit 2; }
case $1 in amd64) arch=x86_64 ;; arm64) arch=aarch64 ;; *) echo "$0: unknown CPU $1" >&2; exit 2 ;; esac
here=$(cd "$(dirname "$0")" && pwd -P)
root=$(dirname "$here")
mkdir -p "$(dirname "$2")"
out=$(cd "$(dirname "$2")" && pwd -P)/$(basename "$2")
work=${NOVA_LINUX_WORK:-$root/build/linux}
mkdir -p "$work"
"$here/linux-sysroot.sh" "$1" "$work/musl-$1"

# Without BLOOD_CPU the program wouldn't start on x86-64 without AVX2, nor on arm64 before Armv8.2.
export BLOOD_CPU=generic BLOOD_MUSL_SYSROOT=$work/musl-$1 BLOOD_DB=${BLOOD_DB:-$work/store}
cd "${NOVA_SOURCE:-$root}"
log=$(mktemp)
trap 'rm -f "$log" "$out.new"' EXIT
"$here/blood" build nova.novad.release.main --target "$arch-unknown-linux-musl" --release -o "$out.new" > "$log" 2>&1 || { cat "$log" >&2; exit 1; }

# It must not need anything of the system it runs on: no loader, no libraries.
"$here/linux-check.py" "$1" "$out.new"
mv -f "$out.new" "$out"
