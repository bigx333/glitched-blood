package scenarios

func init() {
	// One change per table, to see the hint each of them sends.
	add("events/tables", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		w.MustWrite("gh.json", ghState)
		ev := c.Stream("every table", "subscribe.events", nil)
		dir, p := repoProject(w, d, "alpha")
		w.Remote(dir, "octo/alpha")
		pid := p.Str("id")
		d.Call("project.envSet", M{"scope": "global", "key": "A", "value": "1"})
		d.Call("project.setupUpdate", M{"projectId": pid, "installScript": "true"})
		d.Call("memory.save", M{"scope": "user", "file": "a.md", "title": "A", "body": "a"})
		d.Call("skill.save", M{"name": "tidy", "scope": "global", "content": "Tidy."})
		d.Call("mcp.upsert", M{"name": "fake", "scope": "global", "transport": "stdio", "command": w.Path("bin/mcp-fake"), "enabled": false})
		t := providerThread(d, "claude", "sonnet", "Everything", M{"projectId": pid, "worktreeMode": "worktree"})
		id := t.Str("id")
		d.Call("artifact.save", M{"threadId": id, "fileName": "pixel.png", "contentBase64": b64(string(pngPixel))})
		d.Call("pr.create", M{"repoPath": dir, "title": "Topic", "threadId": id})
		d.Call("pr.autopilot.set", M{"threadId": id, "repoFullName": "octo/alpha", "prNumber": 7, "enabled": false})
		d.Call("launch.start", M{"id": "l-1", "title": "L", "thread": M{"title": "Launched"}})
		c.CallAs("[until-steer]", "message.send", M{"threadId": id, "text": "[until-steer]"})
		ev.UntilDelta("text_delta", 1)
		q := c.CallAs("queue", "message.send", M{"threadId": id, "text": "Later", "delivery": "queue"})
		d.Call("message.queueCancel", M{"threadId": id, "itemId": q.Str("queued.id")})
		c.CallAs("steer", "message.steer", M{"threadId": id, "text": "Now"})
		ev.UntilDelta("run_end", 1)
		settle(d, id)
		ev.Quiet(200 * ms).RecordWith(kindsSeen)
	})

	// The only notification the daemon makes: a captain whose first run fails
	// is removed again and the user is told.
	add("events/notifications", func(w *World) {
		w.MustWrite("claude-fails", "")
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		ev := c.Stream("notifications", "subscribe.events", nil)
		c.CallAs("cannot start", "captain.create", M{"title": "Greeter", "projectId": p.Str("id"), "providerId": "claude", "modelId": "sonnet", "autoStart": true, "meta": M{"alias": "greeter"}})
		ev.UntilHint("notifications", "insert")
		ev.UntilHint("threads", "delete")
		n := d.Call("settings.notificationList", M{})
		c.CallAs("unread, limited", "settings.notificationList", M{"unreadOnly": true, "limit": 1})
		d.Call("settings.notificationMarkRead", M{"id": n.Str("notifications.0.id")})
		c.CallAs("after reading", "settings.notificationList", M{"unreadOnly": true})
		d.Call("captain.list", nil)
		ev.Quiet(200 * ms).RecordUnordered()
	})
}
