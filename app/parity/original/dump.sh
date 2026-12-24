#!/usr/bin/env bash
# Dump what each gallery scene of the original shows (texts, accessible
# elements and boxes, with their bounds) as JSON, from a scratch copy.
#
#   app/parity/original/dump.sh [outdir] [scene-substring]
#
# Default outdir: app/parity/dumps. NOVA_ORIGINAL and NOVA_DUMP_WORK override
# the original checkout and the scratch directory.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
out="${1:-$here/../dumps}"
only="${2:-}"
original="${NOVA_ORIGINAL:-/Users/ncamargo/.t3/worktrees/glitched-nova/t3-9ccbc220-00347a785ad440c6}"
work="${NOVA_DUMP_WORK:-/tmp/nova-port/theme/original}"
mkdir -p "$out" "$work/app" "$work/mygo"
chmod -R u+w "$work/mygo"
out="$(cd "$out" && pwd -P)"
mygo="$(cd "$original" && go list -m -f '{{.Dir}}' github.com/egoist/mygo)"
rsync -a --delete --exclude .git "$original/" "$work/app/"
rsync -a "$mygo/" "$work/mygo/"
chmod -R u+w "$work/mygo"
cp "$here/tester_dump.go" "$work/mygo/ui/zz_tester_dump.go"
cp "$here/gallery_dump_test.go" "$work/app/cmd/nova/zz_gallery_dump_test.go"
cd "$work/app"
go mod edit -replace "github.com/egoist/mygo=$work/mygo"
go test -c -o "$work/dump.test" ./cmd/nova/
# Four processes, each with its own scenes: one takes a minute alone.
export NOVA_DUMP="$out" NOVA_DUMP_ONLY="$only" NOVA_DISABLE_KEYCHAIN=1
shards=4 pids=() failed=0
cd cmd/nova
for ((i = 0; i < shards; i++)); do
  NOVA_DUMP_SHARD="$i/$shards" "$work/dump.test" -test.run '^TestDumpGallery$' &
  pids+=($!)
done
for pid in "${pids[@]}"; do wait "$pid" || failed=1; done
exit "$failed"
