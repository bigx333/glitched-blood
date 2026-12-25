package scenarios

import (
	"fmt"

	"nova-conformance/internal/harness"
)

func init() {
	add("threads/crud", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("threads", "subscribe.events", M{"tables": L{"threads"}})
		d.Call("thread.list", nil)
		a := d.Call("thread.create", M{"title": "First"})
		id := a.Str("id")
		one := c.Stream("one thread", "subscribe.thread", M{"threadId": id})
		c.CallAs("untitled", "thread.create", M{})
		c.CallAs("nothing", "thread.create", nil)
		c.CallAs("all options", "thread.create", M{"title": "Full", "providerId": "codex", "modelId": "gpt-6-codex", "effort": "high", "speed": "fast", "permissionMode": "plan"})
		c.CallAs("bad permission mode", "thread.create", M{"title": "Bad", "permissionMode": "root"})
		c.CallAs("bad kind", "thread.create", M{"title": "Bad kind", "kind": "wizard"})
		c.CallAs("missing parent", "thread.create", M{"title": "Orphan", "parentThreadId": "missing"})
		c.CallAs("missing project", "thread.create", M{"title": "Orphan", "projectId": "missing"})
		d.Call("thread.get", M{"id": id})
		c.CallAs("not found", "thread.get", M{"id": "missing"})
		c.CallAs("no id", "thread.get", M{})
		d.Agent().CallAs("agent", "thread.get", M{"id": id})
		w.Literal("2099-05-01T10:00:00Z")
		d.Call("thread.update", M{"id": id, "title": "Renamed", "providerId": "claude", "modelId": "sonnet", "effort": "low", "speed": "", "permissionMode": "auto_edit", "branch": "b", "baseBranch": "main", "compactAt": 1000,
			"todos": L{M{"id": "t1", "title": "Do it", "status": "pending"}}, "paneLayoutJson": M{"split": 0.5, "panes": L{"chat", "diff"}}})
		c.CallAs("snooze", "thread.update", M{"id": id, "disposition": "snoozed", "snoozedUntil": "2099-05-01T10:00:00Z"})
		c.CallAs("clear snooze", "thread.update", M{"id": id, "clearSnooze": true})
		c.CallAs("bad permission mode", "thread.update", M{"id": id, "permissionMode": "root"})
		c.CallAs("bad disposition", "thread.update", M{"id": id, "disposition": "lost"})
		c.CallAs("empty title", "thread.update", M{"id": id, "title": ""})
		c.CallAs("not found", "thread.update", M{"id": "missing", "title": "x"})
		d.Agent().CallAs("agent", "thread.update", M{"id": id, "title": "By agent"})
		d.Call("thread.pin", M{"id": id, "value": true})
		d.Call("thread.settle", M{"id": id, "value": true})
		c.CallAs("undo", "thread.settle", M{"id": id, "value": false})
		d.Call("thread.markRead", M{"id": id, "unread": true})
		c.CallAs("read", "thread.markRead", M{"id": id})
		d.Call("thread.archive", M{"id": id, "value": true})
		c.CallAs("without archived", "thread.list", M{})
		c.CallAs("with archived", "thread.list", M{"includeArchived": true})
		c.CallAs("undo", "thread.archive", M{"id": id, "value": false})
		for _, m := range []string{"thread.pin", "thread.settle", "thread.archive", "thread.markRead", "thread.delete", "thread.children", "thread.contextPreview", "thread.regenerateTitle", "thread.promptSuggestion"} {
			c.CallAs("not found", m, M{"id": "missing"})
		}
		d.Call("thread.contextPreview", M{"id": id})
		d.Call("thread.promptSuggestion", M{"id": id})
		d.Call("thread.delete", M{"id": id})
		c.CallAs("deleted", "thread.get", M{"id": id})
		d.Agent().CallAs("agent", "thread.delete", M{"id": id})
		ev.UntilHint("threads", "delete")
		ev.Quiet(100 * ms).Record()
		one.Record()
		c.Stream("missing", "subscribe.thread", M{"threadId": "missing"}).Quiet(50 * ms).Record()
	})

	add("threads/paging", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		for i := range 7 {
			t := c.CallAs(fmt.Sprintf("number %d", i), "thread.create", M{"title": fmt.Sprintf("Thread %d", i), "providerId": []string{"claude", "codex"}[i%2]})
			if i == 2 || i == 5 {
				d.Call("thread.pin", M{"id": t.Str("id"), "value": true})
			}
		}
		for _, p := range []M{{"limit": 3}, {"limit": 3, "offset": 3}, {"limit": 3, "offset": 6}, {"limit": 3, "offset": 20}, {"limit": 0}, {"limit": -1}, {"offset": 2}} {
			c.CallAs("page", "thread.list", p)
		}
		c.CallAs("query", "thread.list", M{"query": "read 3"})
		c.CallAs("query is not a pattern", "thread.list", M{"query": "%"})
		c.CallAs("kind", "thread.list", M{"kind": "captain"})
		c.CallAs("status", "thread.list", M{"status": "working"})
		d.Agent().CallAs("agent", "thread.list", M{"limit": 1})
	})

	add("threads/family", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		t := providerThread(d, "claude", "sonnet", "Parent", M{"projectId": p.Str("id"), "worktreeMode": "worktree"})
		id := t.Str("id")
		say(d, id, "First question")
		say(d, id, "Second [tool]")
		m := messages(d, id, "parent")
		f := d.Call("thread.fork", M{"threadId": id, "title": "Forked"})
		messages(d, f.Str("id"), "fork")
		mid := c.CallAs("from the first answer", "thread.fork", M{"threadId": id, "fromMessageId": m.Str("messages.1.id"), "newWorktree": true})
		messages(d, mid.Str("id"), "partial fork")
		c.CallAs("missing message", "thread.fork", M{"threadId": id, "fromMessageId": "missing"})
		c.CallAs("not found", "thread.fork", M{"threadId": "missing"})
		s := d.Call("thread.createSide", M{"parentThreadId": id, "title": "Aside", "initialPrompt": "What about this?"})
		settle(d, s.Str("id"))
		messages(d, s.Str("id"), "side")
		c.CallAs("not found", "thread.createSide", M{"parentThreadId": "missing"})
		d.Call("thread.children", M{"id": id})
		d.Agent().CallAs("agent", "thread.children", M{"id": id})
		c.CallAs("side threads", "thread.list", M{"kind": "side_thread"})
		c.CallAs("with children", "thread.delete", M{"id": id})
		c.CallAs("after delete", "thread.list", M{"includeArchived": true, "includeSubagents": true})
	})

	add("threads/restart", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := providerThread(d, "claude", "sonnet", "Persistent", nil)
		id := t.Str("id")
		say(d, id, "Remember me")
		d.Call("settings.update", M{"patch": M{"userName": "Keeper"}})
		d.Call("tag.create", M{"name": "kept"})
		before := readFile(d.DataDir + "/ipc-token")
		host := readFile(d.DataDir + "/host-id")
		d.Restart()
		w.Record("tokens", "after restart", M{"rotated": readFile(d.DataDir+"/ipc-token") != before, "sameHost": readFile(d.DataDir+"/host-id") == host})
		d.Full().CallAs("after restart", "thread.get", M{"id": id})
		messages(d, id, "after restart")
		d.Full().CallAs("after restart", "tag.list", nil)
		w.Record("settings", "after restart", d.Peek("settings.get", nil).Get("userName"))
		say(d, id, "Still there?")
		messages(d, id, "continued")
		// A crash in the middle of a turn must leave a usable thread.
		d.Full().CallAs("[hang]", "message.send", M{"threadId": id, "text": "[hang]"})
		d.WaitThread(id, "working")
		w.WaitFake("claude", "[hang]")
		sleep(1000) // what it said is on the screen, and nothing follows (bug 139)
		d.Kill()
		d.Launch()
		d.Full().CallAs("after crash", "thread.get", M{"id": id})
		messages(d, id, "after crash")
		say(d, id, "Recovered?")
		messages(d, id, "recovered")
		_ = c
	})

	add("events/replay", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		for i := range 3 {
			d.Call("tag.create", M{"name": fmt.Sprintf("t%d", i)})
		}
		s := c.Stream("from the start", "subscribe.events", M{"tables": L{"tags"}, "afterSeq": 1})
		has := func(n int) { s.Until(5*second, func(it []any) bool { return len(it) >= n }) }
		has(2) // what was missed
		s.Quiet(150 * ms).RecordWith(seqs)
		d.Call("tag.create", M{"name": "live"})
		has(3)
		s.Quiet(150 * ms).RecordWith(seqs)
		s.Cancel()
		sleep(100)
		d.Call("tag.create", M{"name": "after cancel"})
		s.Quiet(100 * ms).RecordWith(seqs)
		c.Stream("future", "subscribe.events", M{"afterSeq": 999999, "tables": L{"tags"}}).Quiet(100 * ms).Record()
		p := d.Call("project.create", M{"name": "p", "rootPath": w.Repo("p")})
		q := d.Call("project.create", M{"name": "q", "rootPath": w.Repo("q")})
		byProject := c.Stream("one project", "subscribe.events", M{"projectId": p.Str("id")})
		d.Call("issue.create", M{"title": "in p", "projectId": p.Str("id")})
		d.Call("issue.create", M{"title": "in q", "projectId": q.Str("id")})
		d.Call("issue.create", M{"title": "nowhere"})
		byProject.UntilHint("issues", "insert")
		byProject.Quiet(200 * ms).Record()
		d.Agent().Stream("agent", "subscribe.events", nil).Quiet(50 * ms).Record()
	})
}

// seqs records how many events arrived and that their numbers rise.
func seqs(items []any) any {
	rising, last := true, int64(0)
	tables := []any{}
	for _, it := range items {
		h, _ := it.(M)["hint"].(M)
		n := harness.Number(h["seq"])
		rising = rising && n > last
		last = n
		tables = append(tables, fmt.Sprint(h["table"], " ", h["op"]))
	}
	return M{"events": tables, "rising": rising}
}
