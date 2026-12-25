#!/bin/bash
# Commits a patch into a checkout where others have unfinished edits in the same files:
#   tools/commit-patch.sh PATCH "commit message"
# The commit is HEAD plus the patch, nothing else. The live files get the patch too, beside the edits
# that are there. If it fits neither, nothing changes. Test the patch on HEAD first (tools/scratch.sh).
set -euo pipefail
[ $# -eq 2 ] || { sed -n '2,6p' "$0" >&2; exit 2; }
patch=$(cd "$(dirname "$1")" && pwd -P)/$(basename "$1") message=$2
cd "$(dirname "$0")/.."
work=$(mktemp -d /tmp/nova-port/commit-patch.XXXXXX)
git apply --numstat "$patch" | cut -f3 > "$work/files"
while read -r f; do
  if [ -e "$f" ]; then mkdir -p "$work/before/$(dirname "$f")"; cp -p "$f" "$work/before/$f"; fi
  git diff --cached --quiet -- "$f" || { echo "someone has staged $f" >&2; exit 1; }
done < "$work/files"
old=$(git rev-parse HEAD)
GIT_INDEX_FILE="$work/index" git read-tree "$old"
GIT_INDEX_FILE="$work/index" git apply --cached "$patch" || { echo "it doesn't fit HEAD" >&2; exit 1; }
tree=$(GIT_INDEX_FILE="$work/index" git write-tree)
git apply --check "$patch" || { echo "it doesn't fit the live files, which are unchanged" >&2; exit 1; }
new=$(printf '%s\n' "$message" | git commit-tree "$tree" -p "$old")
# Fails, and changes nothing, if somebody has committed in the meantime.
git update-ref -m "commit: ${message%%$'\n'*}" refs/heads/main "$new" "$old"
git apply "$patch"
while read -r f; do git reset -q -- "$f"; done < "$work/files"
# What the commit holds: check that nothing is missing. A patch can lose a part without an error, as when two
# names differ only in capitals, which are one file on a Mac.
git show --stat --format='%h %s' "$new" | cat
# A patch made from an old copy of a file takes out what others have added since.
gone=$(comm -23 <(git show --format= "$new" | sed -n 's/^-test "/test "/p' | sort) <(git show --format= "$new" | sed -n 's/^+test "/test "/p' | sort))
[ -z "$gone" ] || printf 'CAREFUL, this commit takes out tests. If that is not meant, put them back at once:\n%s\n' "$gone"
gone=$(comm -23 <(git show --format= "$new" | sed -nE 's/^-(### [0-9]+)\..*/\1/p' | sort) <(git show --format= "$new" | sed -nE 's/^\+(### [0-9]+)\..*/\1/p' | sort))
[ -z "$gone" ] || printf 'CAREFUL, this commit takes entries out of the list of bugs. If that is not meant, put them back at once:\n%s\n' "$gone"
echo "the live files as they were: $work/before"
