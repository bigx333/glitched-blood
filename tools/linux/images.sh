#!/bin/bash
# Makes the images for tools/linux/box.sh from ubuntu:24.04: tools/linux/images.sh [BLOOD-ARCHIVE]
#   nova-port-linux:base   git, attributes and access lists, Python, rg
#   nova-port-linux:mac    the same, with /tmp a link to /private/tmp and rg out of the way in /opt/rg, as on
#                          the Mac where the conformance suite's answers were recorded
#   nova-port-linux:blood  base with clang and Blood's own Linux release, to run package tests; needs the archive
#                          blood-0.0.25-linux-arm64.tar.gz of github.com/anomalyco/blood, whose sha256 is below
# Made with run and commit, not with build, which would leave a cache in the user's engine. Remove them with
# docker rmi nova-port-linux:base nova-port-linux:mac nova-port-linux:blood
set -euo pipefail
sum=68a0dd09f4386ee8a39c4120857e015fc94afa1830ca98341bb7a0fb294b2249
make() { # FROM TAG docker options... -- script
  local from=$1 tag=$2 opts=(); shift 2
  while [ "$1" != -- ]; do opts+=("$1"); shift; done
  docker run --pull never --name nova-port-mk --memory 3g --cpus 2 ${opts[@]+"${opts[@]}"} "$from" bash -euc "$2" || { docker rm nova-port-mk >/dev/null; exit 1; }
  docker commit nova-port-mk "nova-port-linux:$tag" >/dev/null; docker rm nova-port-mk >/dev/null
}
has() { docker image inspect "nova-port-linux:$1" >/dev/null 2>&1; }
has base || make ubuntu:24.04 base -- 'export DEBIAN_FRONTEND=noninteractive; apt-get update -q >/dev/null
  apt-get install -yq --no-install-recommends git ca-certificates curl attr acl ripgrep procps python3 lsof openssh-client zsh >/dev/null
  rm -rf /var/lib/apt/lists/*; mkdir -p /work; chown 1000:1000 /work'
has mac || make nova-port-linux:base mac --network none -- 'mkdir -p /private /opt/rg; mv /tmp /private/tmp; ln -s /private/tmp /tmp; mv /usr/bin/rg /opt/rg/rg'
[ $# -eq 0 ] || has blood || {
  echo "$sum  $1" | shasum -a 256 -c - || exit 1
  make nova-port-linux:base blood -v "$(cd "$(dirname "$1")" && pwd):/dl:ro" -- "export DEBIAN_FRONTEND=noninteractive; apt-get update -q >/dev/null
  apt-get install -yq --no-install-recommends clang lld llvm libc6-dev make rsync nodejs >/dev/null 2>&1; rm -rf /var/lib/apt/lists/*
  mkdir -p /opt/blood; tar -xzf '/dl/$(basename "$1")' -C /opt/blood; chmod -R a+rX /opt/blood"
}
docker images nova-port-linux --format '{{.Repository}}:{{.Tag}} {{.Size}}'
