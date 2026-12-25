package scenarios

import "nova-conformance/internal/harness"

const farFuture = "2099-01-02T03:04:05Z"

func init() {
	// Rows of the tables and columns that other scenarios leave empty or
	// delete again. They stay in the database, and a restart must read them.
	add("storage/kept", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		pid := p.Str("id")
		w.MustWrite("work/alpha/logo.png", string(pngPixel))
		d.Call("project.update", M{"id": pid, "code": "ALP", "description": "First project", "icon": "rocket", "color": "#112233", "logoPath": dir + "/logo.png"})
		_, old := repoProject(w, d, "beta")
		d.Call("project.delete", M{"id": old.Str("id")})
		d.Call("project.setupUpdate", M{"projectId": pid, "installScript": "true", "runScript": "make run", "hooks": L{M{"name": "Lint", "command": "true", "cwd": "src", "timeoutSeconds": 5}}})

		f := d.Call("folder.create", M{"name": "Later"})
		d.Call("folder.update", M{"id": f.Str("id"), "icon": "moon", "color": "#445566", "collapsed": true})
		tag := d.Call("tag.create", M{"name": "urgent", "color": "#ff0000"})
		t := providerThread(d, "claude", "sonnet", "Full thread", M{"projectId": pid, "worktreeMode": "checkout", "folderId": f.Str("id"), "tags": L{tag.Str("id")}, "effort": "high", "speed": "fast", "permissionMode": "plan"})
		id := t.Str("id")
		u := providerThread(d, "claude", "sonnet", "Second in the folder", nil)
		d.Call("folder.assignThread", M{"folderId": f.Str("id"), "threadId": u.Str("id"), "position": 0})
		d.Call("tag.assign", M{"tagId": tag.Str("id"), "threadId": u.Str("id")})
		c.CallAs("snoozed", "thread.update", M{"id": id, "disposition": "snoozed", "snoozedUntil": farFuture, "compactAt": 120000,
			"todos":          L{M{"id": "1", "title": "Read", "status": "completed"}, M{"id": "2", "title": "Write", "status": "in_progress"}},
			"paneLayoutJson": M{"panes": L{M{"kind": "terminal", "size": 0.5}}}})
		c.CallAs("move to a project and folder", "thread.update", M{"id": u.Str("id"), "projectId": pid, "folderId": "", "worktreeMode": "checkout", "titleCustom": false})
		c.CallAs("back into the folder", "thread.update", M{"id": u.Str("id"), "folderId": f.Str("id")})
		d.Call("thread.settle", M{"id": u.Str("id"), "value": true})

		cap := d.Call("captain.create", M{"title": "Keeper", "projectId": pid, "worktreeMode": "checkout", "effort": "low", "permissionMode": "plan", "providerId": "claude", "modelId": "sonnet", "meta": M{"alias": "keeper"}})
		lb := d.Call("issue.labelUpsert", M{"name": "bug", "color": "#ff0000"})
		a := c.CallAs("every field", "issue.create", M{"title": "Broken", "description": "It **breaks**.", "projectId": pid, "captainId": cap.Str("id"), "stateId": "state_in_progress", "priority": 1, "assignee": "octo", "labelIds": L{lb.Str("id")}, "dueDate": farFuture})
		b := d.Call("issue.create", M{"title": "Also broken", "projectId": pid})
		c.CallAs("every field", "issue.update", M{"id": b.Str("id"), "description": "Later", "stateId": "state_todo", "assignee": "hubot", "labelIds": L{lb.Str("id")}, "linkedThreadIds": L{id}, "linkedPrUrls": L{"https://github.com/octo/alpha/pull/7"}, "dueDate": farFuture, "unread": true})
		d.Call("issue.relationAdd", M{"issueId": a.Str("id"), "targetIssueId": b.Str("id"), "kind": "blocks"})
		d.Call("issue.addComment", M{"issueId": a.Str("id"), "body": "Seen"})

		d.Call("memory.save", M{"scope": "user", "file": "style.md", "title": "Style", "description": "How to write", "body": "Short.", "sourceThreadId": id})
		d.Call("memory.save", M{"scope": "project", "projectId": pid, "file": "arch.md", "title": "Architecture", "body": "Layers."})
		d.Call("skill.save", M{"name": "tidy", "description": "Clean up", "scope": "project", "projectId": pid, "content": "Tidy.", "globs": L{"*.go", "src/**"}, "alwaysApply": true})
		d.Call("mcp.upsert", M{"name": "tools", "scope": "project", "projectId": pid, "transport": "stdio", "command": w.Path("bin/mcp-fake"), "args": L{"--quiet"}, "cwd": dir, "env": M{"A": "1"}, "instructions": "Use sparingly.", "enabled": false})
		d.Call("host.add", M{"name": "Box", "transport": "direct", "address": "http://127.0.0.1:1", "token": "sekret-token-value", "tokenHeader": "X-Token", "extraHeaders": M{"X-A": "1"}, "enabled": false})
		au := d.Call("automation.create", M{"name": "Nightly", "description": "Every night", "projectId": pid, "prompt": "Check", "cronExpr": "0 3 * * *", "timezone": "UTC", "enabled": false, "providerId": "claude", "modelId": "sonnet", "effort": "low", "permissionMode": "plan"})
		d.Call("automation.update", M{"id": au.Str("id"), "description": "Each night", "prompt": "Check again", "providerId": "codex", "modelId": "gpt-6-codex", "effort": "high", "permissionMode": "supervised"})
		c.CallAs("other project", "automation.update", M{"id": au.Str("id"), "projectId": ""})
		d.Call("project.envSet", M{"scope": "project", "scopeId": pid, "key": "REGION", "value": "eu"})
		d.Call("artifact.save", M{"threadId": id, "fileName": "demo.mp4", "contentBase64": b64(film()), "kind": "recording", "durationSeconds": 1.5, "publicUrl": "https://example.com/demo.mp4"})
		d.Call("visual.publish", M{"threadId": id, "kind": "html", "title": "Chart", "description": "A chart", "width": 640, "height": 480, "contentType": "text/html", "contentBase64": b64("<p>chart</p>"), "uiStateJson": `{"tab":1}`})
		for _, k := range []string{"to keep", "to revoke"} {
			q := c.CallAs(k, "host.pairCreate", M{"label": k})
			r := c.CallAs(k, "host.pairRedeem", M{"code": q.Str("code"), "label": k})
			w.Hide(r.Str("token"), "TOKEN "+k)
		}
		d.Restart()
		c = d.Full()
		for _, r := range []struct {
			label, method string
			params        any
		}{
			{"", "project.list", M{"includeArchived": true}}, {"", "project.setupGet", M{"id": pid}}, {"", "folder.list", nil}, {"", "tag.list", nil},
			{"", "thread.get", M{"id": id}}, {"in the folder", "thread.list", M{"folderId": f.Str("id")}}, {"with the tag", "thread.list", M{"tagId": tag.Str("id")}},
			{"", "captain.list", nil}, {"", "issue.list", M{}}, {"by label", "issue.list", M{"labelId": lb.Str("id")}}, {"by captain", "issue.list", M{"captainId": cap.Str("id")}},
			{"with archived", "issue.list", M{"includeArchived": true}}, {"", "issue.get", M{"id": a.Str("id")}}, {"", "memory.list", M{}}, {"of the project", "memory.list", M{"projectId": pid}},
			{"", "skill.list", M{"projectId": pid}}, {"", "mcp.list", M{"projectId": pid}}, {"by scope", "mcp.list", M{"scope": "project", "projectId": pid}},
			{"", "host.list", M{"includeDisabled": true}}, {"", "automation.list", M{}}, {"of the project", "automation.list", M{"projectId": pid}},
			{"", "artifact.list", M{"threadId": id}}, {"", "visual.list", M{"threadId": id}},
		} {
			label := "after restart"
			if r.label != "" {
				label += ", " + r.label
			}
			c.CallAs(label, r.method, r.params)
		}
	})

	// A client that lost its connection sends a command again under the same
	// ID. It must not run twice, not even in a new daemon.
	add("turns/command-ids", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := providerThread(d, "claude", "sonnet", "Once only", nil)
		id := t.Str("id")
		first := c.Command("first", "cmd-1", "message.send", M{"threadId": id, "text": "Only once"})
		settle(d, id)
		c.Command("again", "cmd-1", "message.send", M{"threadId": id, "text": "Only once"})
		c.Command("same ID, other text", "cmd-1", "message.send", M{"threadId": id, "text": "Something else"})
		settle(d, id)
		messages(d, id, "one question")
		c.Command("[gate:one]", "cmd-2", "message.send", M{"threadId": id, "text": "[gate:one] hold"})
		w.WaitFake("claude", "[gate:one]")
		sleep(150)
		c.Command("again while it runs", "cmd-2", "message.send", M{"threadId": id, "text": "[gate:one] hold"})
		c.Command("queue", "cmd-3", "message.send", M{"threadId": id, "text": "Queued", "delivery": "queue"})
		c.Command("queue again", "cmd-3", "message.send", M{"threadId": id, "text": "Queued", "delivery": "queue"})
		c.CallAs("one entry", "message.queueList", M{"id": id})
		openGate(w, "one")
		settle(d, id)
		m := messages(d, id, "after the queue")
		c.Command("edit", "cmd-4", "message.edit", M{"threadId": id, "messageId": first.Str("message.id"), "text": "Edited once"})
		settle(d, id)
		c.Command("edit again", "cmd-4", "message.edit", M{"threadId": id, "messageId": first.Str("message.id"), "text": "Edited once"})
		c.Command("retry", "cmd-5", "message.retry", M{"threadId": id, "messageId": m.Str("messages.1.id")})
		settle(d, id)
		c.Command("another method", "cmd-1", "tag.create", M{"name": "free"})
		c.Command("another method again", "cmd-1", "tag.create", M{"name": "free too"})
		d.Restart()
		d.Full().Command("after restart", "cmd-1", "message.send", M{"threadId": id, "text": "Only once"})
		settle(d, id)
		messages(d, id, "at the end")
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
	})

	// Another provider or model takes over in the middle of a conversation.
	add("turns/switch", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := providerThread(d, "claude", "sonnet", "Relay", nil)
		id := t.Str("id")
		s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
		say(d, id, "The word is heron")
		c.CallAs("other model", "message.send", M{"threadId": id, "text": "Same provider", "modelId": "opus", "effort": "high"})
		settle(d, id)
		c.CallAs("other provider", "message.send", M{"threadId": id, "text": "What was the word?", "providerId": "codex", "modelId": "gpt-6-codex", "effort": "low", "permissionMode": "plan"})
		settle(d, id)
		c.CallAs("after the switch", "thread.get", M{"id": id})
		m := messages(d, id, "two providers")
		c.CallAs("and back", "message.send", M{"threadId": id, "text": "And now?", "providerId": "claude", "modelId": "sonnet"})
		settle(d, id)
		c.CallAs("with another model", "message.retry", M{"threadId": id, "messageId": m.Str("messages.1.id"), "modelId": "haiku"})
		settle(d, id)
		c.CallAs("through the thread", "thread.update", M{"id": id, "providerId": "antigravity", "modelId": "gemini-4-pro"})
		say(d, id, "Third one")
		c.CallAs("unknown provider", "message.send", M{"threadId": id, "text": "x", "providerId": "nobody"})
		settle(d, id)
		messages(d, id, "at the end")
		d.Call("usage.thread", M{"id": id})
		s.Quiet(150 * ms).RecordWith(kindsSeen)
		d.Stop()
		for _, p := range providers {
			w.Record("driver", p.id+" protocol", w.FakeSessions(fakeOf[p.id]))
		}
	})

	// Fields that other scenarios don't send.
	add("threads/options", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		w.Remote(dir, "octo/alpha")
		pid := p.Str("id")
		upload := func(name, mime, data string) string {
			body, ct := harness.Upload("file", name, mime, []byte(data), nil)
			return d.HTTP("POST /api/attachments", "/api/attachments", harness.HTTPOpts{Label: name, Token: d.Token(false), Header: map[string]string{"Content-Type": ct}, Body: body}).Str("id")
		}
		note, pic := upload("note.txt", "text/plain", "read me\n"), upload("pixel.png", "image/png", string(pngPixel))
		cap := d.Call("captain.create", M{"title": "Cap", "projectId": pid, "worktreeMode": "worktree", "branch": "main", "speed": "fast", "providerId": "claude", "modelId": "sonnet", "meta": M{"alias": "cap"}})
		t := c.CallAs("with a prompt and files", "thread.create", M{"title": "Files", "projectId": pid, "worktreeMode": "worktree", "baseBranch": "main", "providerId": "claude", "modelId": "sonnet", "initialPrompt": "Look at these", "attachmentIds": L{note, pic}, "launchId": "l-9"})
		id := t.Str("id")
		settle(d, id)
		c.CallAs("[gate:a]", "message.send", M{"threadId": id, "text": "[gate:a] hold"})
		w.WaitFake("claude", "[gate:a]")
		sleep(150)
		c.CallAs("queued with a file and settings", "message.send", M{"threadId": id, "text": "Then this", "delivery": "queue", "attachmentIds": L{note}, "modelId": "opus", "effort": "high"})
		d.Call("message.queueList", M{"id": id})
		openGate(w, "a")
		settle(d, id)
		messages(d, id, "with files")
		c.CallAs("[until-steer]", "message.send", M{"threadId": id, "text": "[until-steer]"})
		w.WaitFake("claude", "[until-steer]")
		sleep(150)
		c.CallAs("with a file", "message.steer", M{"threadId": id, "text": "Use this", "attachmentIds": L{note}})
		settle(d, id)
		messages(d, id, "steered with a file")
		c.CallAs("for a captain", "thread.create", M{"title": "Crew", "projectId": pid, "captainId": cap.Str("id"), "worktreeMode": "checkout", "providerId": "claude", "modelId": "sonnet"})
		c.CallAs("missing file", "thread.create", M{"title": "x", "providerId": "claude", "modelId": "sonnet", "initialPrompt": "x", "attachmentIds": L{"missing"}})

		// The thread stands for its folder.
		tree := t.Str("worktreePath")
		d.Call("fs.write", M{"rootPath": tree, "relPath": "new.txt", "content": "new\n"})
		c.CallAs("by thread", "git.status", M{"threadId": id})
		c.CallAs("by thread", "git.checkout", M{"threadId": id, "branch": "topic", "create": true})
		k := c.CallAs("by thread", "git.commit", M{"threadId": id, "message": "Add a file"})
		w.Hide(k.Str("sha"), "COMMIT")
		c.CallAs("no branch named", "git.push", M{"threadId": id, "setUpstream": true})
		c.CallAs("by thread", "git.push", M{"threadId": id, "branch": "topic", "setUpstream": true})
		c.CallAs("by thread", "git.log", M{"threadId": id, "limit": 1})
		c.CallAs("by thread", "git.branches", M{"threadId": id})
		term := c.CallAs("by thread", "terminal.create", M{"threadId": id, "shell": "/bin/sh", "title": "Here", "env": M{"PS1": "", "ENV": ""}})
		c.CallAs("by thread", "terminal.list", M{"threadId": id})
		c.CallAs("other thread", "terminal.list", M{"threadId": cap.Str("id")})
		c.CallAs("by thread", "terminal.close", M{"id": term.Str("id")})

		// Credentials go to the file the request names.
		e := c.CallAs("to a file", "request.create", M{"threadId": id, "kind": "env_request", "title": "Need keys", "envFile": ".env.local", "toolName": "setup", "toolCallId": "call-1", "envFields": L{M{"key": "API_TOKEN", "secret": true, "required": true}}})
		c.CallAs("not ignored by git", "request.resolve", M{"id": e.Str("id"), "resolution": M{"decision": "submit", "envValues": M{"API_TOKEN": "tok"}, "envScope": "thread"}})
		c.CallAs("ignore it", "fs.write", M{"rootPath": tree, "relPath": ".gitignore", "content": ".env.local\n"})
		c.CallAs("missing value", "request.resolve", M{"id": e.Str("id"), "resolution": M{"decision": "submit", "envValues": M{}}})
		c.CallAs("to a file", "request.resolve", M{"id": e.Str("id"), "resolution": M{"decision": "submit", "envValues": M{"API_TOKEN": "tok 'quoted' $x"}, "envScope": "thread"}})
		settle(d, id)
		w.Record("files", "credentials", M{"env": readFile(tree + "/.env.local"), "mode": w.Modes("data/worktrees/alpha/Files")[".env.local"]})
		o := c.CallAs("outside the folder", "request.create", M{"threadId": id, "kind": "env_request", "title": "x", "envFile": "../../.env", "envFields": L{M{"key": "A"}}})
		c.CallAs("outside the folder", "request.resolve", M{"id": o.Str("id"), "resolution": M{"decision": "submit", "envValues": M{"A": "1"}, "envScope": "thread"}})
		c.CallAs("give up", "request.dismiss", M{"id": o.Str("id")})
		settle(d, id)
	})

	// Subagents on top of each other, on another base and torn down.
	addSlow("subagents/stacked", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		w.Git(dir, "branch", "release")
		w.Remote(dir, "octo/alpha")
		w.MustWrite("gh.json", ghState)
		parent := providerThread(d, "claude", "sonnet", "Boss", M{"projectId": p.Str("id"), "worktreeMode": "worktree"}).Str("id")
		reports := 0
		start := func(label, prompt string, place M) (ref string) {
			ref = c.CallAs(label, "subagent.draft", M{"parentThreadId": parent, "title": label, "prompt": prompt, "providerId": "claude", "modelId": "sonnet", "permissionMode": "supervised"}).Str("thread.subagent.path")
			place["parentThreadId"], place["ref"] = parent, ref
			if c.CallAs(label, "subagent.start", place).Err() == "" {
				reports++
				reported(d, parent, reports)
			}
			return ref
		}
		a := start("first", "[tool] one", M{"placement": "fresh"})
		start("stacked before a push", "x", M{"placement": "fresh", "stackOn": a})
		c.CallAs("push the first", "subagent.openPR", M{"parentThreadId": parent, "ref": a, "title": "First", "body": "One", "commitMessage": "Do one"})
		b := start("stacked on it", "[tool] two", M{"placement": "fresh", "stackOn": a})
		start("from another branch", "[tool] three", M{"placement": "fresh", "baseBranch": "release"})
		start("from no branch", "x", M{"placement": "fresh", "baseBranch": "nope"})
		start("stacked on nothing", "x", M{"placement": "fresh", "stackOn": "77"})
		c.CallAs("of the second", "subagent.diff", M{"parentThreadId": parent, "ref": b})
		c.CallAs("with teardown", "subagent.stop", M{"parentThreadId": parent, "refs": L{b}, "teardown": true})
		c.CallAs("at the end", "subagent.list", M{"parentThreadId": parent, "tree": true})
		d.Call("worktree.list", M{})
		messages(d, parent, "three reports")
	})
}
