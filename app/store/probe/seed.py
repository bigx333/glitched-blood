"""Create a spread of rows through a running daemon's RPC. usage: seed.py DATA_DIR TAG"""
import json, os, sys, time
from rpc import Client

d, tag = sys.argv[1], sys.argv[2]
c = Client(d)
repo = f"{os.path.dirname(os.path.abspath(d))}/repos/{tag}"
os.makedirs(repo, exist_ok=True)
done, failed = [], []


def t(m, p):
    try:
        r = c.call(m, p)
        done.append(m)
        return r
    except RuntimeError as e:
        failed.append(str(e))
        return {}


def ident(r):
    if not isinstance(r, dict):
        return ""
    if "id" in r:
        return r["id"]
    for v in r.values():
        if isinstance(v, dict) and "id" in v:
            return v["id"]
    return ""


p = ident(t("project.create", {"name": f"P {tag}", "rootPath": repo, "description": "naïve ☃ 日本"}))
folder = ident(t("folder.create", {"name": f"F {tag}"}))
label = ident(t("tag.create", {"name": f"tag-{tag}"}))
threads = [ident(t("thread.create", {"title": f"T{i} {tag}", "projectId": p, "worktreeMode": "checkout"})) for i in range(5)]
t("thread.update", {"id": threads[0], "title": f"renamed {tag}"})
issues = [ident(t("issue.create", {"title": f"I{i} {tag}", "projectId": p, "description": "x" * 6000})) for i in range(12)]
t("issue.update", {"id": issues[0], "stateId": "state_done", "linkedThreadIds": [threads[0]]})
t("issue.addComment", {"issueId": issues[0], "body": "comment"})
t("issue.relationAdd", {"issueId": issues[0], "targetIssueId": issues[1], "kind": "blocks"})
t("automation.create", {"name": f"A {tag}", "prompt": "p", "cronExpr": "0 0 1 1 *", "enabled": False})
t("drive.volumeCreate", {"scope": "user", "name": f"V {tag}"})
t("memory.save", {"scope": "user", "file": f"m-{tag}.md", "title": "M", "body": "b" * 9000})
t("host.add", {"name": f"H {tag}", "transport": "direct", "address": "203.0.113.1", "httpUrl": "http://203.0.113.1:1", "enabled": False})
t("settings.update", {"patch": {"theme": "dark"}})
print(json.dumps({"ok": len(done), "failed": failed, "threads": c.call("thread.list")["total"],
                  "issues": len(c.call("issue.list")["issues"])}))
