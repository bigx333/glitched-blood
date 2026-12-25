#!/bin/sh
# Runs in the VM, in ~/t/control: a home, the fake CLIs, and a project that is a clone of a "GitHub" in a folder.
set -e
R=$PWD; mkdir -p home bin fakelog gates work remotes/octo
for f in claude codex agy gh tailscale; do ln -sf $R/fakes bin/$f; done
export HOME=$R/home GIT_CONFIG_NOSYSTEM=1
printf '[user]\n\tname = Nova Tester\n\temail = tester@example.com\n[init]\n\tdefaultBranch = main\n[protocol "file"]\n\tallow = always\n[url "%s/remotes/"]\n\tinsteadOf = https://github.com/\n' "$R" > home/.gitconfig
git init -q --bare -b main remotes/octo/alpha.git
git init -q -b main work/alpha; cd work/alpha
printf '# alpha\n\nA repository to test with.\n' > README.md; printf 'first line\n' > notes.txt; i=0; while [ $i -lt 400 ]; do echo "line $i"; i=$((i+1)); done > long.txt
printf 'package main\n\nfunc one() {\n\ta := 1\n\t_ = a\n}\n\nfunc two() {\n\tb := 2\n\t_ = b\n}\n' > code.go; git add -A; git commit -q -m "Initial commit"; git remote add origin https://github.com/octo/alpha.git; git push -q -u origin main
git checkout -q -b feature; echo "from the feature branch" >> notes.txt; git commit -q -am "Add a line"; git push -q -u origin feature
H=$(git rev-parse HEAD); git diff main..feature > $R/diff.txt; git checkout -q main; cd $R
python3 - "$H" <<'P'
import json,sys
p={"number":7,"title":"Add new line","body":"Adds **one** line.","state":"OPEN","isDraft":False,"url":"https://github.com/octo/alpha/pull/7","author":{"login":"octotester"},"headRefName":"feature","baseRefName":"main","headRefOid":sys.argv[1],"mergeable":"MERGEABLE","reviewDecision":"REVIEW_REQUIRED","labels":[],"reviewRequests":[],"additions":1,"deletions":0,"changedFiles":1,"statusCheckRollup":[],"reviews":[],"comments":[{"id":"IC_1","author":{"login":"rev"},"body":"First look","createdAt":"2020-01-01T00:00:00Z"}],"checkList":[],"createdAt":"2020-01-01T00:00:00Z","updatedAt":"2020-01-02T00:00:00Z"}
json.dump({"repo":"octo/alpha","diff":open("diff.txt").read(),"pulls":[p],"repos":[],"search":[],"apiRepos":[]},open("gh.json","w"))
P
echo ready
