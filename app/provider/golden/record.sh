#!/bin/sh
# record.sh COPY [claude|pure...]: see README.md
set -eu
here=$(cd "$(dirname "$0")" && pwd)
copy=$(cd "$1" && pwd); shift
[ ! -e "$copy/.git" ] || { echo "$copy is a checkout; use a scratch copy" >&2; exit 2; }
home=$(mktemp -d "${TMPDIR:-/tmp}/nova-golden.XXXXXX")
trap 'rm -rf "$home"' EXIT
cp "$here/record_test.go.txt" "$copy/internal/daemon/provider/zz_golden_test.go"
(cd "$copy" && go test -c -o "$home/record" ./internal/daemon/provider)
clean="env -i HOME=$home PATH=/usr/bin:/bin TMPDIR=$home NOVA_SKIP_SHELL_PATH=1 NOVA_HUB_TOKEN=secret"
for d in "${@:-claude}"; do
  if [ "$d" = pure ]; then
    python3 "$here/pure.py" > "$home/pure.json"
    $clean PURE="$home/pure.json" "$home/record" -test.run '^TestPureRecord$'
    mv "$home/pure.json" "$here/pure.json"
    continue
  fi
  python3 "$here/scenarios.py" "$d" > "$home/$d.json"
  $clean GOLDEN="$home/$d.json" "$home/record" -test.run '^TestGoldenRecord$' -test.parallel 12 -test.timeout 25s
  mv "$home/$d.json" "$here/$d.json"
done
