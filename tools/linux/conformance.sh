#!/bin/bash
# The conformance suite in a Linux container:
#   tools/linux/conformance.sh record DIR            the original in DIR (tools/linux/original.sh) gives GOLDEN
#   tools/linux/conformance.sh check NOVAD [args]    a Linux novad against GOLDEN, with the harness's own arguments
# GOLDEN is build/linux/golden, or $GOLDEN. On Linux the original answers some calls differently than on the Mac
# (its platform, sizes of folders, the system's list of MIME types), so the Mac's recordings are no measure there.
# The harness is that of the commit $REV (HEAD), not of the shared folder, where someone may be changing it: give
# the commit the novad was built from, and record and check with the same one.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); root=$(cd "$here/../.." && pwd)
golden=${GOLDEN:-$root/build/linux/golden}
[ $# -ge 2 ] || { sed -n '2,8p' "$0" >&2; exit 2; }
what=$1 bin=$2; shift 2
case $(docker version --format '{{.Server.Arch}}') in arm64) cpu=arm64 ;; *) cpu=amd64 ;; esac
work=$(mktemp -d /tmp/linux-conformance.XXXXXX); trap 'rm -rf "$work"' EXIT
mkdir -p "$work/r" "$work/b" "$golden"
git -C "$root" archive "${REV:-HEAD}" conformance docs/original-bugs.md | tar -xf - -C "$work/r"
(cd "$work/r/conformance" && GOMAXPROCS=4 GOCACHE=${GOCACHE:-/tmp/nova-port/linux/gocache} GOFLAGS=-mod=mod GOPROXY=off CGO_ENABLED=0 GOOS=linux GOARCH=$cpu nice go build -p 4 -o "$work/r/conformance/ncf" .)
if [ -d "$bin" ]; then cp "$bin"/* "$work/b/"; else cp "$bin" "$work/b/novad-port"; fi
chmod -R a+rX "$work"; chmod 777 "$golden"
box() { "$here/box.sh" -v "$work/r:/r:ro" -v "$work/b:/b:ro" -v "$golden:/golden" -- bash -c "$@"; }
case $what in
  record)
    # What three runs of the original don't agree on is masked. The Mac's recording knows more there.
    box 'mkdir -p /work/home; cp -r /r /work/r; cd /work/r/conformance; ./ncf record -bin /b/novad-go -j 4 "$@" | tee /work/said
      grep "^masked" /work/said | sed "s/^masked //; s/:.*//" | sort -u | while read -r s; do echo "kept the Mac recording of $s"; cp "/r/conformance/golden/$s.json" "golden/$s.json"; done
      cp -r golden/. /golden/' x "$@" ;;
  check)
    # In events/notifications the original leaves more or fewer rows, depending on whether it deletes a Captain or
    # keeps the state after its failed run first. deliberate.json is written for the fewer, so where the recording
    # here has the others, the Mac's serves.
    box 'mkdir -p /work/home; cp -r /r /work/r; cp -r /golden /work/golden; cd /work/r/conformance; bin=$(ls /b/novad-*)
      ./ncf check -bin "$bin" -golden /work/golden -scenario "no such scenario" 2>&1 | sed -n "s/^\([a-z0-9-]*\/[a-z0-9-]*\): .*the golden holds.*/\1/p" | sort -u | while read -r s; do
        echo "takes the Mac recording of $s"; cp "golden/$s.json" "/work/golden/$s.json"; done
      ./ncf check -bin "$bin" -golden /work/golden -j 4 "$@"' x "$@" ;;
  *) echo "$0: record or check" >&2; exit 2 ;;
esac
