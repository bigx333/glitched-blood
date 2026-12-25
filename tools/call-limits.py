#!/usr/bin/env python3
"""How long the window waits for each call to the hub.

    tools/call-limits.py            names slow calls with a short limit; exit code 1 if there are any
    tools/call-limits.py --all      every call with its place and limit

A call that gives up tells the hub, and the original's hub then breaks the work off where it is
(230 in docs/original-bugs.md). What can take longer than 20 s in real life is listed here.
"""
import glob, os, re, sys

SLOW = {
    "clones, checkouts and work trees": "PROJECT_CLONE PROJECT_CREATE PROJECT_FIND_CHECKOUT PROJECT_BROWSE_DIRS PROJECT_SETUP_RUN GIT_CHECKOUT GIT_COMMIT GIT_PUSH GIT_DIFF THREAD_FORK THREAD_ROLLBACK THREAD_MOVE_HOST WORKTREE_ARCHIVE WORKTREE_RESTORE WORKTREE_DELETE WORKTREE_INSTALL_RIFT",
    "ending a thread's run and its files": "THREAD_ARCHIVE THREAD_DELETE",
    "GitHub's tool": "PROJECT_SEARCH_GITHUB PR_LIST PR_GET PR_DIFF PR_CHECKS PR_COMMENTS PR_COMMENT PR_REVIEW PR_ACTION PR_MERGE PR_CREATE",
    "machines and sandboxes": "HOST_ADD HOST_CONNECT HOST_TEST SANDBOX_LIST SANDBOX_PROVIDERS SANDBOX_CREATE SANDBOX_START SANDBOX_STOP SANDBOX_DELETE SANDBOX_FORK SANDBOX_SNAPSHOT_CREATE SANDBOX_STREAM_URL SANDBOX_SET_CREDENTIALS SANDBOX_TEST_CREDENTIALS",
    "sign-ins": "SANDBOX_OAUTH_START SANDBOX_OAUTH_COMPLETE SANDBOX_OAUTH_DISCONNECT POOL_LOGIN_CLAUDE_START POOL_LOGIN_CLAUDE_COMPLETE POOL_LOGIN_CODEX_START POOL_LOGIN_CODEX_POLL POOL_ACCOUNT_REFRESH_USAGE",
    "tools, skills and MCP servers": "PROVIDER_PROBE PROVIDER_UPDATE_CLI PROVIDER_CHECK_UPDATES SKILL_INSTALL SKILL_UPDATE SKILL_CHECK_UPDATES SKILL_SEARCH MCP_PROBE",
    "files and imports": "DRIVE_READ DRIVE_WRITE DRIVE_SYNC_MOUNT IMPORT_SCAN IMPORT_RUN FS_READ FS_WRITE ARTIFACT_SCAN",
    "buttons under an answer, which may start a thread": "REPLY_ACTION_PRESS",
}
# `thread.update` is slow only when it changes the project or the work tree.
SLOW_AT = {("ui/composer/footer.blood", "THREAD_UPDATE"), ("ui/shell/thread_actions.blood", "THREAD_UPDATE")}
# A guess at a file's owner is asked with little patience on purpose, and quitting has five seconds in all.
MEANT = {("ui/panes/file.blood", "FS_READ"), ("nova/live/loaded.blood", "SANDBOX_LIST"), ("nova/live/loaded.blood", "SANDBOX_PROVIDERS"), ("ui/shell/thread_actions.blood", "THREAD_UPDATE", "limit"),
         # These take one of the long ones by what is asked.
         ("ui/state/sandboxes.blood", "SANDBOX_START"), ("ui/state/sandboxes.blood", "SANDBOX_STOP")}
SHORT = re.compile(r"default_limit\(\)|^limit$|^CALL_LIMIT$|^call_limit\(\)$|seconds\([1-5]?\d\)$")

os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), "../app"))
slow = {m for all_ in SLOW.values() for m in all_.split()}


def last_argument(s, i):
    """The last argument of the call whose bracket opens at `i`."""
    depth, quoted, last, j = 0, False, i + 1, i
    while True:
        c = s[j]
        if c == '"' and s[j - 1] != "\\": quoted = not quoted
        elif not quoted:
            if c in "([{": depth += 1
            elif c in ")]}":
                depth -= 1
                if depth == 0: return s[last:j].strip()
            elif c == "," and depth == 1: last = j + 1
        j += 1


bad = 0
for f in sorted(glob.glob("ui/**/*.blood", recursive=True) + glob.glob("nova/**/*.blood", recursive=True)):
    if f.endswith("_tests.blood") or "/fixture/" in f or "/live/main" in f: continue
    s = open(f).read()
    for m in re.finditer(r"\b(?:call|run|try_it)\(([^()\n]*?)nova\.protocol\.METHOD_(\w+)", s):
        method, line = m.group(2), s.count("\n", 0, m.start()) + 1
        limit = "limit" if m.group(0).startswith("try_it") else last_argument(s, s.index("(", m.start()))
        short = SHORT.search(limit) and (method in slow or (f, method) in SLOW_AT) and (f, method) not in MEANT and (f, method, limit) not in MEANT
        if short: bad += 1
        if short or "--all" in sys.argv[1:]: print(f"{'short ' if short else '      '}app/{f}:{line}  {method}  {limit}")
if bad: print(f"{bad} calls can take longer than the window waits for them")
sys.exit(1 if bad else 0)
