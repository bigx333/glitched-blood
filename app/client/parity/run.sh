#!/bin/sh
# Compares saved hubs, the provider cache and mDNS packets with the original's, in both directions.
#   run.sh BLOOD_PARITY_BINARY GO_MODULE_COPY
# GO_MODULE_COPY is a scratch copy of the original's go.mod and internal/{client,protocol,visual,daemon/lifecycle}.
set -eu
here=$(cd "$(dirname "$0")" && pwd); blood=$1; mod=$2
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
mkdir -p "$mod/cmd/clientparity"; cp "$here/go/main.go" "$mod/cmd/clientparity/"
(cd "$mod" && go build -o "$tmp/go" ./cmd/clientparity)
# The cache's time of writing differs.
same() { for f in hubs.json hub-secrets.json client-models-cache.json; do
  sed 's/"updatedAt": .*/"updatedAt": T/' "$1/$f" > "$tmp/a"; sed 's/"updatedAt": .*/"updatedAt": T/' "$2/$f" > "$tmp/b"
  cmp "$tmp/a" "$tmp/b" && [ "$(ls -l "$1/$f" | cut -c1-10)" = "$(ls -l "$2/$f" | cut -c1-10)" ] && echo "ok $3 $f"; done; }
mkdir "$tmp/g" "$tmp/b1"
"$tmp/go" write "$tmp/g"; "$blood" write "$tmp/b1"; same "$tmp/g" "$tmp/b1" "written the same:"
cp -Rp "$tmp/g" "$tmp/g2"; "$blood" again "$tmp/g2"; same "$tmp/g" "$tmp/g2" "Go's, read and saved by Blood:"
cp -Rp "$tmp/b1" "$tmp/b2"; "$tmp/go" again "$tmp/b2"; same "$tmp/b1" "$tmp/b2" "Blood's, read and saved by Go:"
g=$("$tmp/go" mdns -); b=$("$blood" mdns); [ "$g" = "$b" ] && echo "ok mDNS packets"
[ "$("$tmp/go" read "$b")" = "$("$blood" read "$g")" ] && echo "ok mDNS reading: $("$blood" read "$g")"
