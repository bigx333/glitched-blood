#!/bin/bash
# Prints a hash of everything a build of the app is made from, committed or not:
#   tools/build-fingerprint.sh [ROOT]
# tools/build-macos.sh puts it in the bundle, and tools/start.sh rebuilds when it has changed.
set -euo pipefail
root=${1:-$(cd "$(dirname "$0")/.." && pwd -P)}
inputs=(app pkg workspace.blood package.lock LICENSE THIRD-PARTY-NOTICES.md licenses tools/build-macos.sh tools/macos)
cd "$root"
sum() { shasum -a 256 | cut -d' ' -f1; }
# A copy of the sources inside another checkout, as --committed makes, is only files.
if [ "$(git rev-parse --show-toplevel 2>/dev/null)" = "$(pwd -P)" ]; then
  {
    git ls-tree -r HEAD -- "${inputs[@]}"
    echo diff
    git diff --binary HEAD -- "${inputs[@]}"
    echo untracked
    git ls-files --others --exclude-standard -z -- "${inputs[@]}" | LC_ALL=C sort -z | xargs -0 shasum -a 256
  } | sum
else
  find "${inputs[@]}" -type f -not -path '*/.blood/*' -print0 | LC_ALL=C sort -z | xargs -0 shasum -a 256 | sum
fi
