#!/bin/sh
# Porting a diagram type of pele-go. See ../README.md.
#   port.sh setup                    copies of pele-go in $scratch: go (yours to change) and oracle (as published)
#   port.sh draft TYPE               a Blood draft of go/diagrams/TYPE, in $scratch/draft/TYPE
#   port.sh gotest TYPE              pele-go's own tests of TYPE, on your changed copy
#   port.sh check TYPE... [SHARED]   blood check, with these directories of app/pele as they are on disk
#   port.sh test TYPE... [SHARED]    the package's tests, likewise
#   port.sh build TYPE... [SHARED]   the parity program, likewise
#   port.sh compare TYPE [LIMIT]     every case of TYPE against pele-go; shows LIMIT differences (2)
#   port.sh golden TYPE              writes parity/testdata/TYPE.jsonl, the cases that are committed
# Everything goes to /tmp/nova-port/$PELE_AREA, which must be your own: PELE_AREA=pele-b.
set -eu
[ $# -ge 1 ] || { sed -n '2,12p' "$0" >&2; exit 2; }
[ -n "${PELE_AREA:-}" ] || { echo "set PELE_AREA to a scratch name of your own, such as pele-b" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd -P)
root=$(cd "$here/../../.." && pwd -P)
scratch=/tmp/nova-port/$PELE_AREA
export PATH="$HOME/.blood/toolchains/v0.0.25:$PATH" BLOOD_DB="$scratch/store"
mkdir -p "$scratch/cases"
cmd=$1; shift

# The Go package of a type, or of one of the shared parts.
package() {
  if [ -d "$scratch/go/diagrams/$1" ] && [ "$1" != flowchart ]; then echo "./diagrams/$1"
  elif [ -d "$scratch/go/internal/diagrams/$1" ]; then echo "./internal/diagrams/$1"
  else echo "./internal/$1"; fi
}

# What pele-go calls a type whose directory has another name.
kind() { case "$1" in quadrant) echo quadrantChart ;; *) echo "$1" ;; esac; }

# A private workspace with your directories, and a line for each type that types.blood doesn't list yet.
workspace() {
  paths=""
  for d in "$@"; do paths="$paths app/pele/$d"; done
  # shellcheck disable=SC2086
  ws=$("$root/tools/scratch.sh" "$PELE_AREA" $paths)
  for d in "$@"; do
    if grep -q "pub fn diagram()" "$ws/app/pele/$d/$d.blood" 2>/dev/null && ! grep -q "nova.pele.$d.diagram()" "$ws/app/pele/types.blood"; then
      perl -pi -e "s/^    \\[\n/    [\n        nova.pele.$d.diagram(),\n/" "$ws/app/pele/types.blood"
    fi
  done
  cd "$ws"
}

case "$cmd" in
setup)
  module=$(cd /tmp && go mod download -json github.com/Broderick-Westrope/pele-go@v0.2.0 | sed -n 's/^.*"Dir": "\(.*\)".*$/\1/p')
  for copy in go oracle; do
    [ ! -e "$scratch/$copy" ] || { echo "$scratch/$copy is already there" >&2; continue; }
    cp -R "$module" "$scratch/$copy"
    chmod -R u+w "$scratch/$copy"
  done
  (cd "$scratch/go" && cat "$here"/pele-go*.patch | patch -s -p1 -E && mkdir -p cmd && cp -R "$here/draft" cmd/draft)
  # The published module lacks the recorded answers of the TypeScript library, which the exporter doesn't need.
  (cd "$scratch/oracle" && cp "$here/export_test.go" . &&
    perl -pi -e 's/if _, err := os.Stat\(shardPath\(typ\)\); !ok \|\| err != nil/if !ok/' parity_test.go) ;;
draft)
  for t in "$@"; do set -- "$@" "$(package "$t")"; shift; done
  cd "$scratch/go" && GOFLAGS=-mod=mod go run ./cmd/draft -o "$scratch/draft" "$@" ;;
gotest)
  cd "$scratch/go" && go vet "$(package "$1")" && go test -count=1 "$(package "$1")" && go test -count=1 -run "TestCorpusParity/$(kind "$1")\$" . ;;
check) workspace "$@"; "$root/tools/blood" check app/pele ;;
test) workspace "$@"; "$root/tools/blood" test app/pele ;;
build) workspace "$@"; "$root/tools/blood" build app/pele/parity -o "$scratch/parity" ;;
compare)
  cases="$scratch/cases/$1.jsonl"
  [ -s "$cases" ] || (cd "$scratch/oracle" && PELE_TYPE=$(kind "$1") PELE_OUT="$cases" PELE_EXTRA="$here/extra/$1.json $scratch/cases/extra-$1.json" go test -count=1 -run 'TestExportDrawings$' .)
  rm -f "$cases".part.*
  split -l $(($(wc -l < "$cases") / 3 + 1)) "$cases" "$cases.part."
  bad=0
  pids=""
  for part in "$cases".part.a?; do "$scratch/parity" svg "$part" "${2:-2}" > "$part.out" 2>&1 & pids="$pids $!"; done
  for pid in $pids; do wait "$pid" || bad=1; done
  cut -c1-600 "$cases".part.*.out
  exit $bad ;;
golden)
  mkdir -p "$here/../parity/testdata"
  cd "$scratch/oracle" && PELE_TYPE=$(kind "$1") PELE_EXTRA="$here/extra/$1.json $scratch/cases/extra-$1.json" PELE_GOLDEN="$here/../parity/testdata/$1.jsonl" go test -count=1 -run 'TestExportGolden$' . ;;
*) echo "unknown command: $cmd" >&2; exit 2 ;;
esac
