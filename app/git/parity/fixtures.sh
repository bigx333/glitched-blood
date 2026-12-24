#!/bin/sh
# fixtures.sh DIR: creates the repositories compare.sh looks at.
set -eu
root=$1
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_DATE='2026-01-02T03:04:05+0200' GIT_COMMITTER_DATE='2026-01-02T03:04:05+0200'
export GIT_AUTHOR_NAME='José' GIT_AUTHOR_EMAIL=a@example.com GIT_COMMITTER_NAME=c GIT_COMMITTER_EMAIL=c@example.com
new() { mkdir -p "$root/$1"; cd "$root/$1"; git init -q -b main; }
base() {
  new "$1"
  for i in 1 2 3 4 5 6 7 8 9 10; do echo "line $i"; done > a.txt
  printf 'b\0c' > data.bin; mkdir -p 'dir with space'; echo x > 'dir with space/f.txt'; echo gone > gone.txt
  git add -A; git commit -q -m 'first | pipe'; echo more >> a.txt; git commit -qam 'second: <&> "q"'
}

base clean
git remote add origin https://github.com/acme/clean.git

base renames
git mv a.txt renamed.txt; git mv 'dir with space/f.txt' 'dir with space/g h.txt'; echo tail >> renamed.txt
git rm -q gone.txt; echo staged > new.txt; git add new.txt; echo unstaged >> new.txt

base binary
printf 'b\0d' > data.bin; printf '\0\1\2' > untracked.bin; : > empty.txt; printf 'no newline' > tail.txt
printf 'latin \351\n' > latin.txt; printf 'crlf\r\n' > crlf.txt
printf '++ plus\n-- minus\n' >> a.txt
chmod +x gone.txt

base names
echo 1 > 'café.txt'; echo 2 > '日本語.md'; echo 3 > 'tab	name.txt'; echo 4 > 'quote".txt'; echo 5 > ' lead.txt'
mkdir -p 'x b'; echo 6 > 'x b/y.txt'; echo 7 > '-dash.txt'; printf '8\n' > 'new
line.txt'
git add 'café.txt' 'x b/y.txt' 'tab	name.txt'; ln -s a.txt link; mkfifo pipe

base conflict
git checkout -q -b side; echo side > a.txt; git rm -q gone.txt; git commit -qam side
git checkout -q main; echo main > a.txt; echo kept >> gone.txt; git commit -qam main
git merge -q side >/dev/null 2>&1 || :

base submodule
git -c protocol.file.allow=always submodule --quiet add "$root/clean" sub; git commit -qm 'add sub'
echo dirty >> sub/a.txt; echo u > sub/new; git -C sub commit -qam 'move sub'; echo again >> sub/a.txt

new unborn
echo i > .gitignore; echo s > staged; echo u > other; git add staged .gitignore

base detached
git checkout -q --detach HEAD~1; echo d >> a.txt

base trees
git branch topic; git worktree add -q "$root/trees-wt" topic; echo w > "$root/trees-wt/w.txt"
git worktree add -q --detach "$root/trees-det"

base large
awk 'BEGIN { for (i = 0; i < 90000; i++) print "0123456789 0123456789 é " i }' > big.txt
awk 'BEGIN { for (i = 0; i < 90000; i++) print "abcdefghij abcdefghij " i }' > tracked.txt; git add tracked.txt
awk 'BEGIN { for (i = 0; i < 9000; i++) print "third" i }' > third.txt

base ahead
git clone -q --bare "$root/ahead" "$root/ahead.git"; git remote add origin "$root/ahead.git"; git fetch -q
git branch -q -u origin/main; echo l >> a.txt; git commit -qam local

mkdir -p "$root/plain"; echo x > "$root/plain/x"
