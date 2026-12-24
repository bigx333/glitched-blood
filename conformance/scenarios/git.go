package scenarios

import "time"

func sleep(millis int) { time.Sleep(time.Duration(millis) * time.Millisecond) }

func init() {
	add("git/local", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, _ := repoProject(w, d, "alpha")
		at := func(m M) M { m["worktreePath"] = dir; return m }
		c.CallAs("clean", "git.status", at(M{}))
		w.MustWrite("work/alpha/src/main.go", "package main\n\nfunc main() {\n\tprintln(\"bye\")\n}\n")
		w.MustWrite("work/alpha/new file.txt", "one\ntwo\n")
		w.MustWrite("work/alpha/staged.txt", "s\n")
		w.Git(dir, "add", "staged.txt")
		w.Git(dir, "rm", "-q", "--cached", "src/util.go")
		c.CallAs("dirty", "git.status", at(M{}))
		d.Agent().CallAs("agent", "git.status", at(M{}))
		d.Call("git.diff", at(M{}))
		c.CallAs("one path", "git.diff", at(M{"path": "src/main.go"}))
		c.CallAs("range", "git.diff", at(M{"fromSha": w.Git(dir, "rev-parse", "HEAD~1"), "toSha": w.Git(dir, "rev-parse", "HEAD")}))
		c.CallAs("pull request preview", "git.diff", at(M{"scope": "pr_preview"}))
		c.CallAs("bad range", "git.diff", at(M{"fromSha": "nope", "toSha": "HEAD"})).Loose("err.message")
		c.CallAs("turn scope without thread", "git.diff", at(M{"scope": "turn"}))
		d.Call("git.branches", at(M{}))
		d.Call("git.checkout", at(M{"branch": "topic", "create": true}))
		c.CallAs("missing branch", "git.checkout", at(M{"branch": "nope"})).Loose("err.message")
		c.CallAs("option as branch", "git.checkout", at(M{"branch": "--orphan"})).Loose("err.message")
		c.CallAs("empty branch", "git.checkout", at(M{"branch": ""}))
		c.CallAs("one path", "git.commit", at(M{"message": "Only main", "paths": L{"src/main.go"}}))
		c.CallAs("everything", "git.commit", at(M{"message": "The rest\n\nWith a body."}))
		c.CallAs("nothing to commit", "git.commit", at(M{"message": "Empty"})).Loose("err.message")
		c.CallAs("no message", "git.commit", at(M{"message": " "}))
		d.Call("git.log", at(M{}))
		c.CallAs("limit", "git.log", at(M{"limit": 1}))
		c.CallAs("back to main", "git.checkout", at(M{"branch": "main"}))
		c.CallAs("branches", "git.branches", at(M{}))
		for _, m := range []string{"git.status", "git.branches", "git.log", "git.diff"} {
			c.CallAs("no repository", m, M{"worktreePath": w.Path("work")}).Loose("err.message")
			c.CallAs("no target", m, M{})
			c.CallAs("missing thread", m, M{"threadId": "missing"})
		}
		c.CallAs("missing thread", "git.turns", M{"id": "missing"})
		c.CallAs("missing thread", "git.checkpoints", M{"id": "missing"})
	})

	add("git/push", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, _ := repoProject(w, d, "alpha")
		c.CallAs("no remote", "git.push", M{"worktreePath": dir}).Loose("err.message")
		bare := w.Remote(dir, "octo/alpha")
		w.MustWrite("work/alpha/more.txt", "more\n")
		d.Call("git.commit", M{"worktreePath": dir, "message": "More"})
		c.CallAs("ahead", "git.status", M{"worktreePath": dir})
		d.Call("git.push", M{"worktreePath": dir})
		c.CallAs("level", "git.status", M{"worktreePath": dir})
		d.Call("git.checkout", M{"worktreePath": dir, "branch": "topic", "create": true})
		c.CallAs("new branch", "git.push", M{"worktreePath": dir, "remote": "origin", "branch": "topic", "setUpstream": true})
		c.CallAs("unknown remote", "git.push", M{"worktreePath": dir, "remote": "nope"}).Loose("err.message")
		w.Record("git", "remote branches", w.Git(bare, "branch", "--format=%(refname:short)"))
		d.Call("git.branches", M{"worktreePath": dir})
	})

	add("pulls/github", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		c.CallAs("logged out", "pr.list", M{"repoPath": dir}).Loose("err.message")
		w.MustWrite("gh.json", ghState)
		c.CallAs("no remote", "pr.list", M{"repoPath": dir})
		w.Remote(dir, "octo/alpha")
		at := func(m M) M { m["repoPath"] = dir; return m }
		d.Call("pr.list", at(M{}))
		c.CallAs("by project", "pr.list", M{"projectId": p.Str("id")})
		for _, s := range []string{"open", "draft", "merged", "closed"} {
			c.CallAs(s, "pr.list", at(M{"state": s}))
		}
		c.CallAs("author", "pr.list", at(M{"author": "someone"}))
		c.CallAs("refresh", "pr.list", at(M{"refresh": true}))
		c.CallAs("no repository", "pr.list", M{})
		d.Call("pr.get", at(M{"number": 7}))
		c.CallAs("by name", "pr.get", M{"repoFullName": "octo/alpha", "number": 7})
		c.CallAs("missing", "pr.get", at(M{"number": 99}))
		c.CallAs("no number", "pr.get", at(M{}))
		d.Call("pr.diff", at(M{"number": 7}))
		d.Call("pr.checks", at(M{"number": 7}))
		d.Call("pr.comments", at(M{"number": 7}))
		d.Agent().CallAs("agent", "pr.get", at(M{"number": 7}))
		d.Agent().CallAs("agent", "pr.diff", at(M{"number": 7}))
		d.Call("pr.comment", at(M{"number": 7, "body": "Looks good"}))
		c.CallAs("empty", "pr.comment", at(M{"number": 7, "body": ""}))
		c.CallAs("after comment", "pr.comments", at(M{"number": 7}))
		d.Call("pr.review", at(M{"number": 7, "event": "APPROVE", "body": "Ship it"}))
		c.CallAs("request changes", "pr.review", at(M{"number": 7, "event": "REQUEST_CHANGES", "body": "No"}))
		c.CallAs("comment", "pr.review", at(M{"number": 7, "event": "COMMENT", "body": "Hm"}))
		c.CallAs("bad event", "pr.review", at(M{"number": 7, "event": "SHRUG"}))
		d.Call("pr.markViewed", M{"pullId": "octo/alpha#7", "path": "src/main.go", "viewed": true})
		c.CallAs("viewed", "pr.diff", at(M{"number": 7}))
		c.CallAs("no pull", "pr.markViewed", M{"path": "x", "viewed": true})
		for _, a := range []string{"draft", "ready", "close", "reopen", "refresh", "explode"} {
			c.CallAs(a, "pr.action", at(M{"number": 7, "action": a}))
		}
		d.Call("pr.merge", at(M{"number": 7, "method": "squash", "deleteBranch": true}))
		c.CallAs("conflict", "pr.merge", at(M{"number": 8}))
		c.CallAs("bad method", "pr.merge", at(M{"number": 8, "method": "fastest"}))
		w.Git(dir, "checkout", "-q", "-b", "topic")
		w.MustWrite("work/alpha/t.txt", "t\n")
		w.Git(dir, "add", "-A")
		w.Git(dir, "commit", "-q", "-m", "Topic")
		d.Call("pr.create", at(M{"title": "Topic", "body": "Body", "baseBranch": "main", "headBranch": "topic", "draft": true}))
		c.CallAs("no title", "pr.create", at(M{"title": ""}))
		t := d.Call("thread.create", M{"title": "PR thread", "projectId": p.Str("id"), "worktreeMode": "checkout"})
		c.CallAs("linked to a thread", "pr.create", at(M{"title": "Topic 2", "threadId": t.Str("id")}))
		w.Record("gh calls", "arguments sent to gh", w.FakeCalls("gh"))
	})

	add("pulls/autopilot", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		w.MustWrite("gh.json", ghState)
		dir, p := repoProject(w, d, "alpha")
		w.Remote(dir, "octo/alpha")
		t := d.Call("thread.create", M{"title": "Pilot", "projectId": p.Str("id"), "worktreeMode": "checkout"})
		id := t.Str("id")
		c.CallAs("none", "pr.autopilot.get", M{"threadId": id})
		c.CallAs("empty", "pr.autopilot.list", M{})
		c.CallAs("no pull request", "pr.autopilot.set", M{"threadId": id, "enabled": true})
		d.Call("pr.autopilot.set", M{"threadId": id, "repoFullName": "octo/alpha", "prNumber": 7, "enabled": false})
		c.CallAs("bad repository", "pr.autopilot.set", M{"threadId": id, "repoFullName": "not a repo", "prNumber": 7})
		c.CallAs("missing thread", "pr.autopilot.set", M{"threadId": "missing", "repoFullName": "octo/alpha", "prNumber": 7})
		c.CallAs("agent", "pr.autopilot.get", M{"threadId": id})
		d.Agent().CallAs("agent", "pr.autopilot.set", M{"threadId": id, "enabled": false})
		c.CallAs("disabled", "pr.autopilot.trigger", M{"threadId": id})
		c.CallAs("missing", "pr.autopilot.trigger", M{"threadId": "missing"})
		c.CallAs("all", "pr.autopilot.list", M{"projectId": p.Str("id")})
		c.CallAs("enabled only", "pr.autopilot.list", M{"enabledOnly": true})
	})
}

// ghState is what the fake gh knows.
const ghState = `{
 "repo": "octo/alpha",
 "diff": "diff --git a/src/main.go b/src/main.go\nindex 1111111..2222222 100644\n--- a/src/main.go\n+++ b/src/main.go\n@@ -1,3 +1,4 @@\n package main\n \n+// new\n func main() {\ndiff --git a/old.txt b/new.txt\nsimilarity index 100%\nrename from old.txt\nrename to new.txt\ndiff --git a/logo.png b/logo.png\nnew file mode 100644\nindex 0000000..3333333\nBinary files /dev/null and b/logo.png differ\n",
 "graphql": {"data": {"repository": {"pullRequest": {"state": "OPEN", "url": "https://github.com/octo/alpha/pull/7", "headRefOid": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "headRefName": "feature", "baseRefName": "main", "baseRefOid": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "mergeable": "MERGEABLE", "reviewDecision": "", "headRepository": {"nameWithOwner": "octo/alpha"}, "isCrossRepository": false, "author": {"login": "octotester"}, "latestOpinionatedReviews": {"nodes": []}, "reviewThreads": {"nodes": []}, "commits": {"nodes": []}}}}},
 "pulls": [
  {"number": 7, "title": "Add new line", "body": "Adds a line.", "state": "OPEN", "isDraft": false, "url": "https://github.com/octo/alpha/pull/7", "author": {"login": "octotester", "avatarUrl": "https://example.com/a.png"}, "headRefName": "feature", "baseRefName": "main", "headRefOid": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "mergeable": "MERGEABLE", "reviewDecision": "REVIEW_REQUIRED", "labels": [{"name": "bug"}], "reviewRequests": [{"login": "rev"}, {"name": "team"}], "additions": 1, "deletions": 0, "changedFiles": 3,
   "statusCheckRollup": [{"name": "build", "status": "COMPLETED", "conclusion": "SUCCESS", "detailsUrl": "https://ci/1", "startedAt": "2020-01-01T00:00:00Z", "completedAt": "2020-01-01T00:01:00Z"}, {"context": "legacy", "state": "PENDING", "targetUrl": "https://ci/2"}],
   "reviews": [{"id": "R1", "author": {"login": "rev"}, "state": "COMMENTED", "body": "hm", "submittedAt": "2020-01-01T00:00:00Z"}],
   "comments": [{"id": "IC_1", "author": {"login": "rev"}, "body": "First", "createdAt": "2020-01-01T00:00:00Z"}],
   "checkList": [{"name": "build", "state": "SUCCESS", "bucket": "pass", "link": "https://ci/1", "startedAt": "2020-01-01T00:00:00Z", "completedAt": "2020-01-01T00:01:00Z"}, {"name": "lint", "state": "FAILURE", "bucket": "fail", "link": "https://ci/3"}, {"name": "e2e", "state": "IN_PROGRESS", "bucket": "pending"}, {"name": "docs", "state": "SKIPPED", "bucket": "skipping"}],
   "createdAt": "2020-01-01T00:00:00Z", "updatedAt": "2020-01-02T00:00:00Z"},
  {"number": 8, "title": "Conflicting", "body": "", "state": "OPEN", "isDraft": true, "url": "https://github.com/octo/alpha/pull/8", "author": {"login": "someone"}, "headRefName": "other", "baseRefName": "main", "headRefOid": "cccccccccccccccccccccccccccccccccccccccc", "mergeable": "CONFLICTING", "reviewDecision": "", "labels": [], "reviewRequests": [], "additions": 5, "deletions": 5, "changedFiles": 1, "statusCheckRollup": [], "reviews": [], "comments": [], "checkList": [], "createdAt": "2020-01-01T00:00:00Z", "updatedAt": "2020-01-02T00:00:00Z"},
  {"number": 5, "title": "Old", "body": "", "state": "MERGED", "isDraft": false, "url": "https://github.com/octo/alpha/pull/5", "author": {"login": "someone"}, "headRefName": "old", "baseRefName": "main", "headRefOid": "dddddddddddddddddddddddddddddddddddddddd", "mergeable": "UNKNOWN", "reviewDecision": "APPROVED", "labels": [], "reviewRequests": [], "additions": 1, "deletions": 1, "changedFiles": 1, "statusCheckRollup": [], "reviews": [], "comments": [], "checkList": [], "createdAt": "2019-01-01T00:00:00Z", "updatedAt": "2019-01-02T00:00:00Z"}
 ],
 "apiRepos": [{"full_name": "octo/alpha", "name": "alpha", "owner": {"login": "octo"}, "description": "First", "html_url": "https://github.com/octo/alpha", "clone_url": "https://github.com/octo/alpha.git", "ssh_url": "git@github.com:octo/alpha.git", "default_branch": "main", "language": "Go", "private": true, "stargazers_count": 3, "pushed_at": "2020-01-01T00:00:00Z"}],
 "repos": [{"nameWithOwner": "octo/alpha", "name": "alpha", "owner": {"login": "octo"}, "description": "First", "url": "https://github.com/octo/alpha", "sshUrl": "git@github.com:octo/alpha.git", "defaultBranchRef": {"name": "main"}, "primaryLanguage": {"name": "Go"}, "isPrivate": true, "stargazerCount": 3, "pushedAt": "2020-01-01T00:00:00Z"}],
 "search": [{"fullName": "world/nova", "name": "nova", "owner": {"login": "world"}, "description": "A nova", "url": "https://github.com/world/nova", "defaultBranch": "main", "language": "Rust", "isPrivate": false, "stargazersCount": 99, "updatedAt": "2020-01-01T00:00:00Z"}]
}
`
