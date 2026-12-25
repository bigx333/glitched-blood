package scenarios

import (
	"time"

	"nova-conformance/internal/harness"
)

func init() {
	add("issues/crud", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("issue tables", "subscribe.events", M{"tables": L{"issues", "issue_states", "issue_labels", "issue_comments", "issue_relations"}})
		st := d.Call("issue.stateList", nil)
		_, p := repoProject(w, d, "alpha")
		lb := d.Call("issue.labelUpsert", M{"name": "bug", "color": "#f00"})
		d.Call("issue.labelList", nil)
		c.CallAs("rename", "issue.labelUpsert", M{"id": lb.Str("id"), "name": "defect", "color": "#f00"})
		c.CallAs("no name", "issue.labelUpsert", M{"color": "#f00"})
		w.Literal("2099-02-03T00:00:00Z")
		a := d.Call("issue.create", M{"title": "First", "description": "Text", "projectId": p.Str("id"), "priority": 2, "assignee": "me", "labelIds": L{lb.Str("id")}, "dueDate": "2099-02-03T00:00:00Z"})
		b := d.Call("issue.create", M{"title": "Second"})
		c.CallAs("no title", "issue.create", M{"title": ""})
		c.CallAs("bad state", "issue.create", M{"title": "x", "stateId": "missing"})
		c.CallAs("bad project", "issue.create", M{"title": "x", "projectId": "missing"})
		d.Agent().CallAs("agent", "issue.create", M{"title": "By an agent"})
		d.Call("issue.get", M{"id": a.Str("id")})
		c.CallAs("by code", "issue.get", M{"id": a.Str("code")})
		c.CallAs("not found", "issue.get", M{"id": "missing"})
		d.Call("issue.update", M{"id": a.Str("id"), "title": "First!", "priority": 1, "labelIds": L{}, "linkedPrUrls": L{"https://github.com/o/r/pull/1"}, "unread": true})
		c.CallAs("not found", "issue.update", M{"id": "missing", "title": "x"})
		c.CallAs("empty title", "issue.update", M{"id": a.Str("id"), "title": ""})
		d.Call("issue.move", M{"id": a.Str("id"), "stateId": st.Str("states.1.id"), "position": 0})
		c.CallAs("bad state", "issue.move", M{"id": a.Str("id"), "stateId": "missing", "position": 0})
		d.Call("issue.addComment", M{"issueId": a.Str("id"), "body": "A comment"})
		c.CallAs("author", "issue.addComment", M{"issueId": a.Str("id"), "body": "Another", "author": "robot"})
		c.CallAs("empty", "issue.addComment", M{"issueId": a.Str("id"), "body": ""})
		c.CallAs("not found", "issue.addComment", M{"issueId": "missing", "body": "x"})
		d.Call("issue.comments", M{"id": a.Str("id")})
		c.CallAs("not found", "issue.comments", M{"id": "missing"})
		r := d.Call("issue.relationAdd", M{"issueId": a.Str("id"), "targetIssueId": b.Str("id"), "kind": "blocks"})
		c.CallAs("itself", "issue.relationAdd", M{"issueId": a.Str("id"), "targetIssueId": a.Str("id"), "kind": "related"})
		c.CallAs("bad kind", "issue.relationAdd", M{"issueId": a.Str("id"), "targetIssueId": b.Str("id"), "kind": "hates"})
		c.CallAs("missing target", "issue.relationAdd", M{"issueId": a.Str("id"), "targetIssueId": "missing", "kind": "blocks"})
		c.CallAs("the other side", "issue.get", M{"id": b.Str("id")})
		d.Call("issue.list", M{})
		c.CallAs("project", "issue.list", M{"projectId": p.Str("id")})
		c.CallAs("query", "issue.list", M{"query": "first"})
		c.CallAs("priority", "issue.list", M{"priority": 0})
		c.CallAs("state", "issue.list", M{"stateId": st.Str("states.1.id")})
		d.Call("issue.relationDelete", M{"id": r.Str("id")})
		c.CallAs("not found", "issue.relationDelete", M{"id": "missing"})
		s := d.Call("issue.stateUpsert", M{"name": "Review", "category": "started", "color": "#0ff", "position": 9})
		c.CallAs("bad category", "issue.stateUpsert", M{"name": "Odd", "category": "odd"})
		c.CallAs("no name", "issue.stateUpsert", M{"category": "started"})
		d.Call("issue.stateReorder", M{"stateIds": L{s.Str("id"), st.Str("states.0.id")}})
		c.CallAs("in use", "issue.stateDelete", M{"id": st.Str("states.1.id")})
		d.Call("issue.stateDelete", M{"id": s.Str("id")})
		c.CallAs("after changes", "issue.stateList", nil)
		d.Call("issue.labelDelete", M{"id": lb.Str("id")})
		c.CallAs("not found", "issue.labelDelete", M{"id": "missing"})
		d.Call("issue.delete", M{"id": b.Str("id")})
		c.CallAs("not found", "issue.delete", M{"id": "missing"})
		d.Agent().CallAs("agent", "issue.delete", M{"id": a.Str("id")})
		ev.UntilHint("issues", "delete")
		ev.Quiet(100 * ms).Record()
	})

	add("automations/crud", func(w *World) {
		d := w.Daemon("data")
		scheduling(w, d)
		c := d.Full()
		ev := c.Stream("automations", "subscribe.events", nil)
		a := d.Call("automation.create", M{"name": "Nightly", "description": "Runs", "prompt": "Do the rounds", "cronExpr": "0 3 * * *", "timezone": "UTC", "enabled": true, "providerId": "claude", "modelId": "sonnet", "effort": "low", "permissionMode": "plan"})
		id := a.Str("id")
		b := c.CallAs("manual", "automation.create", M{"name": "Manual", "prompt": "[hang]", "enabled": false, "providerId": "claude", "modelId": "sonnet"})
		c.CallAs("bad cron", "automation.create", M{"name": "Bad", "prompt": "x", "cronExpr": "every day"}).Loose("err.message")
		c.CallAs("bad timezone", "automation.create", M{"name": "Bad", "prompt": "x", "cronExpr": "0 3 * * *", "timezone": "Mars/Base"}).Loose("err.message")
		c.CallAs("no name", "automation.create", M{"prompt": "x"})
		c.CallAs("no prompt", "automation.create", M{"name": "x"})
		c.CallAs("bad permission mode", "automation.create", M{"name": "x", "prompt": "x", "permissionMode": "root"})
		d.Call("automation.get", M{"id": id})
		c.CallAs("not found", "automation.get", M{"id": "missing"})
		d.Call("automation.update", M{"id": id, "name": "Hourly", "cronExpr": "0 * * * *", "timezone": "UTC"})
		c.CallAs("bad timezone alone", "automation.update", M{"id": id, "timezone": "Mars/Base"}).Loose("err.message")
		c.CallAs("clear the schedule", "automation.update", M{"id": id, "cronExpr": ""})
		c.CallAs("not found", "automation.update", M{"id": "missing", "name": "x"})
		d.Call("automation.toggle", M{"id": id, "enabled": false})
		c.CallAs("not found", "automation.toggle", M{"id": "missing", "enabled": true})
		d.Call("automation.trigger", M{"id": id})
		done := func(id, want string) {
			d.Poll(8*second, func() bool {
				r := d.Peek("automation.runs", M{"automationId": id})
				return r.Unknown() || r.Get("runs.0.status") == want
			})
			d.WaitEffects()
		}
		done(id, "succeeded")
		d.Call("automation.runs", M{"automationId": id})
		r := c.CallAs("hanging", "automation.trigger", M{"id": b.Str("id")})
		d.WaitThread(r.Str("threadId"), "working")
		sleep(200)
		d.Call("automation.cancelRun", M{"id": r.Str("id")})
		done(b.Str("id"), "canceled")
		c.CallAs("canceled", "automation.runs", M{"automationId": b.Str("id"), "limit": 1})
		c.CallAs("not found", "automation.cancelRun", M{"id": "missing"})
		c.CallAs("not found", "automation.trigger", M{"id": "missing"})
		c.CallAs("not found", "automation.runs", M{"automationId": "missing"})
		d.Call("automation.list", M{})
		d.Agent().CallAs("agent", "automation.list", M{})
		d.Agent().CallAs("agent", "automation.delete", M{"id": id})
		d.Call("automation.delete", M{"id": id})
		c.CallAs("not found", "automation.delete", M{"id": "missing"})
		d.Call("settings.notificationList", M{})
		c.CallAs("automation threads", "thread.list", M{"kind": "automation"})
		ev.Quiet(200 * ms).RecordWith(func(items []any) any {
			res := harness.Canonical(items).(M)
			delete(res, "seqIncreases") // the cancel and the end of its turn overtake each other
			return res
		})
	})

	// The normalised answers only say "ahead"; here the next run is computed.
	add("automations/schedules", func(w *World) {
		d := w.Daemon("data")
		scheduling(w, d)
		c := d.Full()
		create := func(label, cron, zone string, want func(now time.Time) map[string]time.Time) *harness.Res {
			before := w.Now()
			r := c.CallAs(label, "automation.create", M{"name": label, "prompt": "x", "cronExpr": cron, "timezone": zone, "enabled": true})
			after := w.Now()
			got, err := time.Parse(time.RFC3339Nano, r.Str("nextRunAt"))
			match := []any{}
			for _, now := range []time.Time{before, after} {
				for name, t := range want(now) {
					if err == nil && got.Equal(t) {
						match = append(match, name)
					}
				}
			}
			res := any(M{"$set": match})
			if len(want(before)) == 2 && len(match) == 4 {
				res = L{"<05:15 UTC or local>"} // the zones coincide in this run
			}
			w.Record("schedule", label, M{"nextRunIs": res})
			return r
		}
		at := func(hour, minute int, loc *time.Location) func(time.Time) time.Time {
			return func(now time.Time) time.Time {
				n := now.In(loc)
				t := time.Date(n.Year(), n.Month(), n.Day(), hour, minute, 0, 0, loc)
				if !t.After(now) {
					t = time.Date(n.Year(), n.Month(), n.Day()+1, hour, minute, 0, 0, loc)
				}
				return t
			}
		}
		create("daily in UTC", "0 3 * * *", "UTC", func(n time.Time) map[string]time.Time {
			return map[string]time.Time{"03:00 UTC": at(3, 0, time.UTC)(n)}
		})
		tokyo, _ := time.LoadLocation("Asia/Tokyo")
		create("daily in Tokyo", "30 4 * * *", "Asia/Tokyo", func(n time.Time) map[string]time.Time {
			return map[string]time.Time{"04:30 in Tokyo": at(4, 30, tokyo)(n), "04:30 UTC": at(4, 30, time.UTC)(n)}
		})
		create("no zone", "15 5 * * *", "", func(n time.Time) map[string]time.Time {
			return map[string]time.Time{"<05:15 UTC>": at(5, 15, time.UTC)(n), "<05:15 local>": at(5, 15, w.Zone())(n)}
		})
		first := create("first of the month", "0 0 1 * *", "UTC", func(n time.Time) map[string]time.Time {
			u := n.UTC()
			return map[string]time.Time{"next month": time.Date(u.Year(), u.Month()+1, 1, 0, 0, 0, 0, time.UTC)}
		}).Loose("ok.nextRunAt")
		year := create("new year", "0 0 1 1 *", "UTC", func(n time.Time) map[string]time.Time {
			return map[string]time.Time{"next year": time.Date(n.UTC().Year()+1, 1, 1, 0, 0, 0, 0, time.UTC)}
		}).Loose("ok.nextRunAt")
		leap := create("leap day", "0 0 29 2 *", "UTC", func(n time.Time) map[string]time.Time {
			y := n.UTC().Year()
			for t := time.Date(y, 2, 29, 0, 0, 0, 0, time.UTC); ; y, t = y+1, time.Date(y+1, 2, 29, 0, 0, 0, 0, time.UTC) {
				if t.Month() == 2 && t.After(n) {
					return map[string]time.Time{"next 29 February": t}
				}
			}
		}).Loose("ok.nextRunAt")
		// How far these are depends on the date, so they don't stay in the database.
		for _, r := range []*harness.Res{first, year, leap} {
			d.Call("automation.delete", M{"id": r.Str("id")})
		}
	})

	add("captains/crew", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		pid := p.Str("id")
		a := d.Call("captain.create", M{"title": "Ahab", "projectId": pid, "providerId": "claude", "modelId": "sonnet", "meta": M{"alias": "ahab", "description": "Hunts", "avatarEmoji": "🐋", "color": "#123456", "systemNote": "Be brief."}})
		b := c.CallAs("second", "captain.create", M{"title": "Bligh", "projectId": pid, "providerId": "codex", "modelId": "gpt-6-codex", "meta": M{"alias": "bligh"}})
		c.CallAs("same alias", "captain.create", M{"title": "Copy", "projectId": pid, "meta": M{"alias": "ahab"}})
		c.CallAs("no project", "captain.create", M{"title": "Lost", "meta": M{}})
		c.CallAs("missing project", "captain.create", M{"title": "Lost", "projectId": "missing", "meta": M{}})
		d.Call("captain.list", nil)
		d.Call("captain.update", M{"id": a.Str("id"), "title": "Captain Ahab", "meta": M{"alias": "ahab", "description": "Still hunts"}})
		c.CallAs("not found", "captain.update", M{"id": "missing", "meta": M{}})
		t := providerThread(d, "claude", "sonnet", "Sailor", M{"projectId": pid, "worktreeMode": "checkout"})
		tid := t.Str("id")
		d.Call("captain.crewAdd", M{"captainId": a.Str("id"), "threadId": tid})
		c.CallAs("twice", "captain.crewAdd", M{"captainId": a.Str("id"), "threadId": tid})
		c.CallAs("itself", "captain.crewAdd", M{"captainId": a.Str("id"), "threadId": a.Str("id")})
		c.CallAs("missing thread", "captain.crewAdd", M{"captainId": a.Str("id"), "threadId": "missing"})
		c.CallAs("missing captain", "captain.crewAdd", M{"captainId": "missing", "threadId": tid})
		d.Call("captain.crewList", M{"id": a.Str("id")})
		// The captain hears when crew work ends.
		say(d, tid, "Swab the deck")
		reported(d, a.Str("id"), 1)
		messages(d, a.Str("id"), "captain after crew finished")
		d.Call("captain.crewMove", M{"fromCaptainId": a.Str("id"), "toCaptainId": b.Str("id"), "threadId": tid})
		c.CallAs("wrong captain", "captain.crewMove", M{"fromCaptainId": a.Str("id"), "toCaptainId": b.Str("id"), "threadId": tid})
		c.CallAs("after move", "captain.crewList", M{"id": b.Str("id")})
		c.CallAs("by captain", "thread.list", M{"captainId": b.Str("id")})
		d.Call("captain.crewRemove", M{"captainId": b.Str("id"), "threadId": tid})
		c.CallAs("not crew", "captain.crewRemove", M{"captainId": b.Str("id"), "threadId": tid})
		c.CallAs("missing", "captain.crewList", M{"id": "missing"})
		d.Call("captain.promoteThread", M{"threadId": tid, "meta": M{"alias": "sailor"}})
		c.CallAs("already", "captain.promoteThread", M{"threadId": a.Str("id"), "meta": M{}})
		c.CallAs("missing", "captain.promoteThread", M{"threadId": "missing", "meta": M{}})
		d.Call("captain.demote", M{"id": tid})
		c.CallAs("not a captain", "captain.demote", M{"id": tid})
		d.Agent().CallAs("agent", "captain.list", nil)
		d.Agent().CallAs("agent", "captain.demote", M{"id": a.Str("id")})
		d.Call("settings.notificationList", M{})
	})

	add("subagents/lifecycle", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("everything", "subscribe.events", M{"tables": L{"threads", "worktrees"}})
		dir, p := repoProject(w, d, "alpha")
		w.Remote(dir, "octo/alpha")
		w.MustWrite("gh.json", ghState)
		parent := providerThread(d, "claude", "sonnet", "Boss", M{"projectId": p.Str("id"), "worktreeMode": "worktree"}).Str("id")
		reports := 0
		wait := func(*harness.Res) { reports++; reported(d, parent, reports) }
		a := d.Call("subagent.draft", M{"parentThreadId": parent, "title": "Helper", "prompt": "[tool] help", "providerId": "claude", "modelId": "sonnet"})
		ref := a.Str("thread.subagent.path")
		c.CallAs("change the draft", "subagent.draft", M{"parentThreadId": parent, "ref": ref, "title": "Better helper"})
		c.CallAs("missing parent", "subagent.draft", M{"parentThreadId": "missing", "title": "x"})
		d.Call("subagent.list", M{"parentThreadId": parent})
		c.CallAs("bad placement", "subagent.start", M{"parentThreadId": parent, "ref": ref, "placement": "moon"})
		wait(d.Call("subagent.start", M{"parentThreadId": parent, "ref": ref, "placement": "fresh"}))
		c.CallAs("twice", "subagent.start", M{"parentThreadId": parent, "ref": ref, "placement": "fresh"})
		d.Call("subagent.read", M{"parentThreadId": parent, "ref": ref})
		c.CallAs("limit", "subagent.read", M{"parentThreadId": parent, "ref": ref, "limit": 1})
		d.Call("subagent.diff", M{"parentThreadId": parent, "ref": ref})
		c.CallAs("path", "subagent.diff", M{"parentThreadId": parent, "ref": ref, "path": "notes.txt"})
		wait(d.Call("subagent.message", M{"parentThreadId": parent, "ref": ref, "text": "And more"}))
		c.CallAs("after a message", "subagent.read", M{"parentThreadId": parent, "ref": ref})
		c.CallAs("missing ref", "subagent.message", M{"parentThreadId": parent, "ref": "99", "text": "x"})
		c.CallAs("missing ref", "subagent.read", M{"parentThreadId": parent, "ref": "99"})
		b := c.CallAs("shared", "subagent.draft", M{"parentThreadId": parent, "title": "Hanger", "prompt": "[hang]", "providerId": "claude", "modelId": "sonnet"})
		bref := b.Str("thread.subagent.path")
		s := c.CallAs("shared", "subagent.start", M{"parentThreadId": parent, "ref": bref, "placement": "shared"})
		d.WaitThread(s.Str("thread.id"), "working")
		sleep(250)
		c.CallAs("tree", "subagent.list", M{"parentThreadId": parent, "tree": true})
		d.Call("subagent.stop", M{"parentThreadId": parent, "ref": bref})
		settle(d, s.Str("thread.id"))
		c.CallAs("all", "subagent.stop", M{"parentThreadId": parent, "all": true})
		c.CallAs("nothing named", "subagent.stop", M{"parentThreadId": parent})
		d.Call("subagent.openPR", M{"parentThreadId": parent, "ref": ref, "title": "Help", "body": "Helped", "draft": true, "commitMessage": "Help out"}).Loose("err.message")
		d.Agent().CallAs("agent", "subagent.openPR", M{"parentThreadId": parent, "ref": ref})
		d.Agent().CallAs("agent", "subagent.list", M{"parentThreadId": parent})
		c.CallAs("internal", "subagent.peer", M{}).Loose("err.message")
		settle(d, parent)
		messages(d, parent, "parent hears the reports")
		c.CallAs("after all", "subagent.list", M{"parentThreadId": parent, "tree": true})
		ev.Quiet(150 * ms).Record()
	})

	add("replies/actions", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := providerThread(d, "claude", "sonnet", "Buttons", nil)
		id := t.Str("id")
		s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
		say(d, id, "Offer me something")
		m := messages(d, id, "one answer")
		r := d.Agent().CallAs("agent", "reply_action.create", M{"threadId": id, "messageId": m.Str("messages.1.id"), "actions": L{
			M{"label": "Fix [it]", "prompt": "Please fix it", "target": "thread"}, M{"label": "Side job", "prompt": "Do a side job", "target": "subagent", "modelId": "sonnet"}}})
		c.CallAs("no actions", "reply_action.create", M{"threadId": id, "actions": L{}})
		c.CallAs("bad target", "reply_action.create", M{"threadId": id, "actions": L{M{"label": "x", "prompt": "x", "target": "moon"}}})
		c.CallAs("no label", "reply_action.create", M{"threadId": id, "actions": L{M{"prompt": "x", "target": "thread"}}})
		c.CallAs("missing thread", "reply_action.create", M{"threadId": "missing", "actions": L{M{"label": "x", "prompt": "x", "target": "thread"}}})
		d.Call("reply_action.list", M{"threadId": id})
		d.Agent().CallAs("agent", "reply_action.press", M{"actionId": r.Str("actions.0.id")})
		d.Call("reply_action.press", M{"threadId": id, "actionId": r.Str("actions.0.id")})
		settle(d, id)
		c.CallAs("twice", "reply_action.press", M{"threadId": id, "actionId": r.Str("actions.0.id")})
		sub := c.CallAs("subagent", "reply_action.press", M{"actionId": r.Str("actions.1.id")})
		if sub.Err() == "" {
			reported(d, id, 1)
		}
		c.CallAs("missing", "reply_action.press", M{"actionId": "missing"})
		c.CallAs("after pressing", "reply_action.list", M{"threadId": id})
		s.Quiet(150 * ms).Record()
	})

	add("requests/manual", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := providerThread(d, "claude", "sonnet", "Asked", nil)
		id := t.Str("id")
		s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
		q := d.Agent().CallAs("agent", "request.create", M{"threadId": id, "kind": "clarify", "title": "Pick", "description": "One of two", "questions": L{M{"id": "q", "prompt": "Which?", "allowOther": true, "options": L{M{"id": "a", "label": "A", "recommended": true}, M{"id": "b", "label": "B"}}}}})
		c.CallAs("waiting", "thread.get", M{"id": id})
		c.CallAs("bad kind", "request.create", M{"threadId": id, "kind": "bribe", "title": "x"})
		c.CallAs("missing thread", "request.create", M{"threadId": "missing", "kind": "clarify", "title": "x"})
		d.Call("request.list", M{})
		d.Agent().CallAs("agent", "request.list", M{"threadId": id})
		d.Call("request.resolve", M{"id": q.Str("id"), "resolution": M{"decision": "submit", "answers": M{"q": L{"b"}}, "note": "Because"}})
		settle(d, id)
		c.CallAs("twice", "request.resolve", M{"id": q.Str("id"), "resolution": M{"decision": "submit"}})
		settle(d, id)
		c.CallAs("missing", "request.resolve", M{"id": "missing", "resolution": M{"decision": "allow"}})
		messages(d, id, "after the answer")
		e := c.CallAs("credentials", "request.create", M{"threadId": id, "kind": "env_request", "title": "Need keys", "envFields": L{M{"key": "API_TOKEN", "secret": true, "required": true}, M{"key": "REGION", "defaultValue": "eu"}}})
		c.CallAs("credentials", "request.resolve", M{"id": e.Str("id"), "resolution": M{"decision": "submit", "envValues": M{"API_TOKEN": "tok-123456789", "REGION": "us"}, "envScope": "thread"}})
		settle(d, id)
		c.CallAs("stored", "project.envList", M{"scope": "thread", "scopeId": id})
		c.CallAs("no secrets in the answer", "request.get", M{"id": e.Str("id")})
		x := c.CallAs("to dismiss", "request.create", M{"threadId": id, "kind": "clarify", "title": "Later", "questions": L{M{"id": "q", "prompt": "Now?"}}})
		d.Call("request.dismiss", M{"id": x.Str("id")})
		sleep(150)
		settle(d, id)
		c.CallAs("missing", "request.dismiss", M{"id": "missing"})
		c.CallAs("missing", "request.get", M{"id": "missing"})
		c.CallAs("resolved", "request.list", M{"status": "resolved"})
		messages(d, id, "at the end")
		s.Quiet(150 * ms).RecordUnordered()
	})

	add("launches/lifecycle", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("launches", "subscribe.events", M{"tables": L{"launches"}})
		_, p := repoProject(w, d, "alpha")
		done := func(id string) {
			d.Poll(8*second, func() bool {
				r := d.Peek("launch.list", nil)
				for i := range r.Len("launches") {
					if l, _ := r.Get("launches").([]any)[i].(M); l["id"] == id {
						return l["status"] != "running"
					}
				}
				return true
			})
			d.WaitEffects()
		}
		d.Call("launch.start", M{"id": "l-good", "title": "Good", "projectName": "alpha", "thread": M{"title": "Launched", "projectId": p.Str("id"), "worktreeMode": "worktree", "providerId": "claude", "modelId": "sonnet", "initialPrompt": "Begin"}})
		done("l-good")
		c.CallAs("same id", "launch.start", M{"id": "l-good", "title": "Good", "thread": M{"title": "Again"}})
		d.Call("launch.start", M{"id": "l-bad", "title": "Bad", "thread": M{"title": "Broken", "projectId": p.Str("id"), "worktreeMode": "worktree", "baseBranch": "nope"}})
		done("l-bad")
		d.Call("launch.list", nil)
		d.Call("launch.retry", M{"id": "l-bad"})
		done("l-bad")
		d.Call("launch.dismiss", M{"id": "l-bad"})
		c.CallAs("captain", "launch.start", M{"id": "l-cap", "title": "Cap", "captain": M{"title": "Launched captain", "projectId": p.Str("id"), "meta": M{"alias": "lc"}}})
		done("l-cap")
		c.CallAs("neither thread nor captain", "launch.start", M{"id": "l-none", "title": "None"})
		c.CallAs("no id", "launch.start", M{"title": "None", "thread": M{"title": "x"}})
		c.CallAs("missing", "launch.retry", M{"id": "missing"})
		c.CallAs("missing", "launch.dismiss", M{"id": "missing"})
		c.CallAs("at the end", "launch.list", nil)
		for i := range d.Peek("thread.list", nil).Len("threads") {
			settle(d, d.Peek("thread.list", nil).Str("threads."+string(rune('0'+i))+".id"))
		}
		ev.Quiet(150 * ms).RecordWith(finalLaunches)
	})
}

// finalLaunches keeps the last state of every launch and its step names: how
// many progress events arrive between depends on timing.
func finalLaunches(items []any) any {
	last := M{}
	kinds := []any{}
	for _, it := range items {
		if l, ok := it.(M)["delta"].(M); ok {
			kinds = append(kinds, l["kind"])
			if v, ok := l["launch"].(M); ok {
				last[v["id"].(string)] = v
			}
		}
	}
	return M{"deltas": M{"(no thread)": []any{M{"kind": "launch", "last": last}}}, "kinds": M{"$set": kinds}}
}
