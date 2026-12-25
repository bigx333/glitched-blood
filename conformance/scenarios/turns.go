package scenarios

import (
	"fmt"

	"nova-conformance/internal/harness"
)

var providers = []struct{ id, model string }{{"claude", "sonnet"}, {"codex", "gpt-6-codex"}, {"antigravity", "gemini-4-pro"}}

var fakeOf = map[string]string{"claude": "claude", "codex": "codex", "antigravity": "agy"}

func init() {
	for _, p := range providers {
		add("turns/"+p.id+"-basic", func(w *World) {
			d := w.Daemon("data")
			c := d.Full()
			_, proj := repoProject(w, d, "alpha")
			t := providerThread(d, p.id, p.model, "Basic", M{"projectId": proj.Str("id"), "worktreeMode": "worktree"})
			id := t.Str("id")
			s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
			say(d, id, "Hello there")
			say(d, id, "[think] [tool] change a file")
			s.UntilDelta("run_end", 2)
			s.Quiet(200 * ms)
			m := messages(d, id, "two turns")
			d.Call("thread.get", M{"id": id})
			d.Call("git.turns", M{"id": id})
			cp := d.Call("git.checkpoints", M{"id": id})
			c.CallAs("last turn", "git.diff", M{"threadId": id, "scope": "turn"})
			d.Call("usage.thread", M{"id": id})
			for i := range m.Len("turnItems") {
				if m.Str(fmt.Sprintf("turnItems.%d.kind", i)) == "command" {
					item := m.Str(fmt.Sprintf("turnItems.%d.id", i))
					c.CallAs("command", "thread.readToolOutput", M{"threadId": id, "itemId": item})
					c.CallAs("part", "thread.readToolOutput", M{"threadId": id, "itemId": item, "offset": 2, "limit": 2})
					o := c.Stream("finished command", "subscribe.commandOutput", M{"threadId": id, "itemId": item})
					o.Quiet(100 * ms).RecordRaw()
					break
				}
			}
			c.CallAs("missing item", "thread.readToolOutput", M{"threadId": id, "itemId": "missing"})
			d.Call("thread.rollback", M{"threadId": id, "checkpointId": cp.Str("checkpoints.0.id")})
			w.Record("files", "after rollback", M{"notes": readFile(t.Str("worktreePath") + "/notes.txt")})
			d.WaitEffects()
			c.CallAs("missing checkpoint", "thread.rollback", M{"threadId": id, "checkpointId": "missing"})
			s.Quiet(100 * ms).Record()
			d.Stop()
			w.Record("driver", p.id+" protocol", w.FakeSessions(fakeOf[p.id]))
		})

		add("turns/"+p.id+"-requests", func(w *World) {
			d := w.Daemon("data")
			c := d.Full()
			t := providerThread(d, p.id, p.model, "Asks", M{"permissionMode": "supervised"})
			id := t.Str("id")
			s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
			asked := 0
			ask := func(label, prompt string, resolution M) {
				c.CallAs(label, "message.send", M{"threadId": id, "text": prompt})
				if !d.WaitThread(id, "waiting") {
					return
				}
				l := c.CallAs(label, "request.list", M{"threadId": id, "status": "pending"})
				rid := l.Str("requests.0.id")
				c.CallAs(label, "request.get", M{"id": rid})
				d.Agent().CallAs("agent", "request.resolve", M{"id": rid, "resolution": resolution})
				c.CallAs(label, "request.resolve", M{"id": rid, "resolution": resolution})
				settle(d, id)
				if p.id != "claude" {
					// A side job predicts the next message, which the next turn would end.
					asked++
					s.UntilDelta("prompt_suggestion", 2*asked-1)
				}
			}
			ask("allow", "[ask] once", M{"decision": "allow"})
			ask("deny", "[ask] twice", M{"decision": "deny", "note": "Too risky"})
			if p.id != "antigravity" {
				ask("answer", "[clarify] color", M{"decision": "submit", "answers": M{map[string]string{"claude": "q_1", "codex": "color"}[p.id]: L{"opt_2"}}})
			}
			c.CallAs("all", "request.list", M{"threadId": id})
			messages(d, id, "after the requests")
			s.Quiet(150 * ms).Record()
			d.Stop()
			w.Record("driver", p.id+" protocol", w.FakeSessions(fakeOf[p.id]))
		})

		add("turns/"+p.id+"-stop-and-fail", func(w *World) {
			d := w.Daemon("data")
			c := d.Full()
			t := providerThread(d, p.id, p.model, "Trouble", nil)
			id := t.Str("id")
			s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
			c.CallAs("idle thread", "thread.stop", M{"threadId": id})
			c.CallAs("[hang]", "message.send", M{"threadId": id, "text": "[hang]"})
			s.UntilDelta("text_delta", 1)
			w.WaitFake(fakeOf[p.id], "[hang]")
			sleep(150)
			d.Call("thread.stop", M{"threadId": id})
			settle(d, id)
			messages(d, id, "stopped")
			say(d, id, "[error] please")
			messages(d, id, "failed")
			c.CallAs("after error", "thread.get", M{"id": id})
			say(d, id, "[crash] now")
			messages(d, id, "crashed")
			c.CallAs("after crash", "thread.get", M{"id": id})
			say(d, id, "Back to normal")
			if p.id != "claude" {
				s.UntilDelta("prompt_suggestion", 1)
			}
			messages(d, id, "recovered")
			c.CallAs("teardown", "thread.stop", M{"threadId": id, "teardown": true})
			c.CallAs("not found", "thread.stop", M{"threadId": "missing"})
			s.Quiet(150 * ms).Record()
			d.Stop()
			w.Record("driver", p.id+" protocol", w.FakeSessions(fakeOf[p.id]))
		})
	}

	for _, p := range providers {
		add("turns/"+p.id+"-steer", func(w *World) {
			d := w.Daemon("data")
			c := d.Full()
			t := providerThread(d, p.id, p.model, "Steer", nil)
			id := t.Str("id")
			c.CallAs("idle", "message.steer", M{"threadId": id, "text": "Nothing runs yet"})
			settle(d, id)
			c.CallAs("[hang]", "message.send", M{"threadId": id, "text": "[hang]"})
			d.WaitThread(id, "working")
			w.WaitFake(fakeOf[p.id], "[hang]")
			sleep(150)
			st := c.CallAs("busy", "message.steer", M{"threadId": id, "text": "Go left"})
			sleep(250)
			if p.id == "antigravity" {
				// This provider takes no steers: the text waits in the queue.
				d.Call("thread.stop", M{"threadId": id})
			} else {
				d.Call("message.interruptSteer", M{"threadId": id, "messageId": st.Str("message.id")})
			}
			settle(d, id)
			messages(d, id, "afterwards")
			c.CallAs("missing thread", "message.steer", M{"threadId": "missing", "text": "x"})
			c.CallAs("missing thread", "message.interruptSteer", M{"threadId": "missing", "messageId": "x"})
			d.Stop()
			w.Record("driver", p.id+" protocol", w.FakeSessions(fakeOf[p.id]))
		})
	}

	add("turns/queue", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := providerThread(d, "claude", "sonnet", "Queue", nil)
		id := t.Str("id")
		s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
		c.CallAs("[until-steer]", "message.send", M{"threadId": id, "text": "[until-steer]"})
		s.UntilDelta("text_delta", 1)
		sleep(150)
		q1 := c.CallAs("queued", "message.send", M{"threadId": id, "text": "Queued one", "delivery": "queue"})
		q2 := c.CallAs("queued", "message.send", M{"threadId": id, "text": "Queued two", "delivery": "queue"})
		c.CallAs("queued", "message.send", M{"threadId": id, "text": "Queued three", "delivery": "queue"})
		d.Call("message.queueList", M{"id": id})
		d.Call("message.queueCancel", M{"threadId": id, "itemId": q1.Str("queued.id")})
		c.CallAs("again", "message.queueCancel", M{"threadId": id, "itemId": q1.Str("queued.id")})
		d.Call("message.queueSendNow", M{"threadId": id, "itemId": q2.Str("queued.id")})
		s.UntilDelta("run_end", 2)
		settle(d, id)
		c.CallAs("after the queue ran", "message.queueList", M{"id": id})
		messages(d, id, "after the queue ran")
		c.CallAs("[hang] again", "message.send", M{"threadId": id, "text": "[hang] again"})
		s.UntilDelta("run_start", 3)
		sleep(250)
		c.CallAs("interrupt", "message.send", M{"threadId": id, "text": "Do this instead", "delivery": "interrupt"})
		sleep(300)
		settle(d, id)
		messages(d, id, "after the interrupt")
		c.CallAs("bad delivery", "message.send", M{"threadId": id, "text": "x", "delivery": "pigeon"})
		settle(d, id)
		c.CallAs("missing thread", "message.queueList", M{"id": "missing"})
		c.CallAs("missing item", "message.queueSendNow", M{"threadId": id, "itemId": "missing"})
	})

	add("turns/messages", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := providerThread(d, "claude", "sonnet", "Versions", nil)
		id := t.Str("id")
		c.CallAs("empty text", "message.send", M{"threadId": id, "text": "  "})
		c.CallAs("missing thread", "message.send", M{"threadId": "missing", "text": "x"})
		c.CallAs("no thread", "message.send", M{"text": "x"})
		c.CallAs("missing attachment", "message.send", M{"threadId": id, "text": "x", "attachmentIds": L{"missing"}})
		settle(d, id)
		for i := range 4 {
			say(d, id, fmt.Sprintf("Question %d", i))
		}
		l := messages(d, id, "all")
		p := c.CallAs("last two", "message.list", M{"threadId": id, "limit": 2})
		c.CallAs("the two before", "message.list", M{"threadId": id, "limit": 2, "beforeId": p.Str("messages.0.id")})
		c.CallAs("unknown cursor", "message.list", M{"threadId": id, "limit": 2, "beforeId": "missing"})
		c.CallAs("missing thread", "message.list", M{"threadId": "missing"})
		n := l.Len("messages")
		user, answer := l.Str(fmt.Sprintf("messages.%d.id", n-2)), l.Str(fmt.Sprintf("messages.%d.id", n-1))
		d.Call("message.retry", M{"threadId": id, "messageId": answer})
		settle(d, id)
		messages(d, id, "after retry")
		e := d.Call("message.edit", M{"threadId": id, "messageId": user, "text": "Edited question"})
		settle(d, id)
		d.WaitCaptured(e.Str("run.id"))
		m := messages(d, id, "after edit")
		for i := range m.Len("messages") {
			if m.Int(fmt.Sprintf("messages.%d.versionCount", i)) > 1 {
				mid := m.Str(fmt.Sprintf("messages.%d.id", i))
				d.Call("message.switchVersion", M{"threadId": id, "messageId": mid, "version": 1})
				c.CallAs("out of range", "message.switchVersion", M{"threadId": id, "messageId": mid, "version": 9})
				break
			}
		}
		messages(d, id, "after switching")
		for _, m := range []string{"message.retry", "message.edit", "message.switchVersion"} {
			c.CallAs("missing message", m, M{"threadId": id, "messageId": "missing", "text": "x"})
		}
		last := d.Agent().CallAs("agent", "message.send", M{"threadId": id, "text": "From an agent"})
		settle(d, id)
		d.WaitCaptured(last.Str("run.id"))
		d.Agent().CallAs("agent", "message.edit", M{"threadId": id, "messageId": user, "text": "x"})
		messages(d, id, "after the agent wrote")
	})

	add("turns/misc", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := c.CallAs("untitled", "thread.create", M{"providerId": "claude", "modelId": "sonnet", "initialPrompt": "Explain the parser in detail"})
		id := t.Str("id")
		settle(d, id)
		sleep(300)
		c.CallAs("titled by the first prompt", "thread.get", M{"id": id})
		d.Call("thread.regenerateTitle", M{"id": id})
		sleep(200)
		c.CallAs("after regenerating", "thread.get", M{"id": id})
		d.Call("thread.compact", M{"threadId": id, "instructions": "Keep the names"})
		settle(d, id)
		messages(d, id, "after compacting")
		c.CallAs("missing thread", "thread.compact", M{"threadId": "missing"})
		o := d.Call("thread.create", M{"title": "Notifier"})
		c.CallAs("notify", "thread.notify", M{"threadId": id, "fromThreadId": o.Str("id"), "fromTitle": "Notifier", "state": "done", "status": "completed", "summary": "All done"})
		settle(d, id)
		messages(d, id, "after the notification")
		c.CallAs("missing thread", "thread.notify", M{"threadId": "missing", "summary": "x"})
		// With a first prompt the run may have failed before thread.create answers.
		x := c.CallAs("unknown provider", "thread.create", M{"title": "Nobody", "providerId": "nobody"}).Str("id")
		c.CallAs("unknown provider", "message.send", M{"threadId": x, "text": "Hi"})
		d.WaitThread(x, "error")
		c.CallAs("unknown provider", "thread.get", M{"id": x})
		n := c.CallAs("no provider", "thread.create", M{"title": "Default"})
		say(d, n.Str("id"), "Which provider answers?")
		messages(d, n.Str("id"), "default provider")
		d.Call("settings.notificationList", M{})
	})
	_ = harness.Any
}
