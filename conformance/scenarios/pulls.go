package scenarios

import (
	"encoding/binary"
	"encoding/json"
	"strings"

	"nova-conformance/internal/harness"
)

// film is an MP4 header that says it lasts 1.5 seconds.
func film() string {
	box := func(kind string, body []byte) []byte {
		return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(body))), kind...), body...)
	}
	head := make([]byte, 20)
	binary.BigEndian.PutUint32(head[12:], 1000)
	binary.BigEndian.PutUint32(head[16:], 1500)
	return string(append(box("ftyp", []byte("isom\x00\x00\x02\x00isom")), box("moov", box("mvhd", head))...))
}

// pullState is ghState with a pull request whose head is the pushed branch
// "feature" of octo/alpha.
func pullState(change func(state, pr M)) string {
	var state M
	_ = json.Unmarshal([]byte(ghState), &state)
	pr := state["graphql"].(M)["data"].(M)["repository"].(M)["pullRequest"].(M)
	pr["headRefOid"] = "$pushed"
	change(state, pr)
	raw, _ := json.MarshalIndent(state, "", " ")
	return string(raw)
}

func init() {
	// A pull request with a failing check gets fixed, pushed and reviewed.
	addSlow("pulls/autopilot-fix", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		w.Remote(dir, "octo/alpha")
		base := w.Git(dir, "rev-parse", "HEAD")
		w.Git(dir, "checkout", "-q", "-b", "feature")
		w.MustWrite("work/alpha/new.txt", "new\n")
		w.Git(dir, "add", "-A")
		w.Git(dir, "commit", "-q", "-m", "Feature")
		w.Git(dir, "push", "-q", "-u", "origin", "feature")
		head := w.Git(dir, "rev-parse", "HEAD")
		w.Git(dir, "rev-parse", "HEAD^{tree}")
		w.MustWrite("gh.json", pullState(func(state, pr M) {
			pr["baseRefOid"] = base
			state["failingHead"] = head
			state["failing"] = L{M{"name": "build [tool]", "status": "COMPLETED", "conclusion": "FAILURE"}, M{"name": "lint", "status": "COMPLETED", "conclusion": "SUCCESS"}}
		}))
		t := providerThread(d, "claude", "sonnet", "Pilot", M{"projectId": p.Str("id"), "worktreeMode": "checkout"})
		id := t.Str("id")
		ev := c.Stream("autopilot", "subscribe.events", M{"tables": L{"pr_autopilot"}})
		done := func(what func(*harness.Res) bool) {
			d.Poll(10*second, func() bool { return what(d.Peek("pr.autopilot.get", M{"threadId": id})) })
			settle(d, id)
			d.WaitEffects()
		}
		c.CallAs("on", "pr.autopilot.set", M{"threadId": id, "repoFullName": "octo/alpha", "prNumber": 7, "enabled": true}).Loose("ok.updatedAt")
		done(func(r *harness.Res) bool { return r.Str("readinessStatus") == "done" || r.Get("needsUser") == true })
		c.CallAs("fixed", "pr.autopilot.get", M{"threadId": id})
		messages(d, id, "the automatic fix")
		w.Record("git", "pushed", M{"log": strings.Split(w.Git(w.Path("remotes/octo/alpha.git"), "log", "--format=%an <%ae> %s", "feature"), "\n"),
			"files": strings.Split(w.Git(w.Path("remotes/octo/alpha.git"), "ls-tree", "-r", "--name-only", "feature"), "\n"),
			"left":  strings.Count(w.Git(dir, "worktree", "list"), "\n"), "checkout": w.Git(dir, "status", "--porcelain")})
		c.CallAs("another pull request while on", "pr.autopilot.set", M{"threadId": id, "repoFullName": "octo/alpha", "prNumber": 8, "enabled": true})
		// The review finds something, the fix is pushed, the next review is clean.
		w.MustWrite("review.json", `{"verdict":"blocking","summary":"One bug.","findings":[{"path":"new.txt","line":1,"body":"Not [tool] enough"}]}`)
		c.CallAs("with reviews", "pr.autopilot.set", M{"threadId": id, "autoReviewEnabled": true}).Loose("ok.updatedAt")
		c.CallAs("now", "pr.autopilot.trigger", M{"threadId": id}).Loose("ok.updatedAt", "ok.reviewStatus", "ok.reviewAttempts", "ok.reviewUpdatedAt", "ok.readinessStatus", "ok.readinessReason")
		done(func(r *harness.Res) bool {
			return r.Str("reviewStatus") == "clean" && r.Str("readinessStatus") == "done" || r.Get("needsUser") == true
		})
		c.CallAs("reviewed", "pr.autopilot.get", M{"threadId": id})
		messages(d, id, "after the review")
		c.CallAs("enabled only", "pr.autopilot.list", M{"enabledOnly": true})
		c.CallAs("off", "pr.autopilot.set", M{"threadId": id, "enabled": false})
		ev.Quiet(150 * ms).RecordWith(kindsSeen)
		w.Record("gh calls", "arguments sent to gh", w.FakeCalls("gh"))
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
	})

	// Autopilot asks for help when it can't go on.
	add("pulls/autopilot-stuck", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		w.Remote(dir, "octo/alpha")
		pilot := func(title string, change func(pr M)) string {
			w.MustWrite("gh.json", pullState(func(_, pr M) { pr["headRefOid"] = strings.Repeat("a", 40); change(pr) }))
			id := providerThread(d, "claude", "sonnet", title, M{"projectId": p.Str("id"), "worktreeMode": "checkout"}).Str("id")
			c.CallAs(title, "pr.autopilot.set", M{"threadId": id, "repoFullName": "octo/alpha", "prNumber": 7, "enabled": true}).Loose("ok.updatedAt")
			d.Poll(8*second, func() bool {
				r := d.Peek("pr.autopilot.get", M{"threadId": id})
				head, _ := r.Get("headSha").(string)
				return head != "" && (r.Get("needsUser") == true || r.Get("pendingWake") != true)
			})
			r := c.CallAs(title, "pr.autopilot.get", M{"threadId": id})
			if title == "unknown commit" {
				r.Loose("ok.lastError") // git's lines come in no fixed order
			}
			c.CallAs(title, "thread.get", M{"id": id})
			if title != "pending checks" { // one stays on in the database
				c.CallAs(title+": off", "pr.autopilot.set", M{"threadId": id, "enabled": false})
			}
			return id
		}
		pilot("unknown commit", func(pr M) { pr["mergeable"] = "CONFLICTING" })
		pilot("pending checks", func(pr M) {
			pr["commits"] = M{"nodes": L{M{"commit": M{"statusCheckRollup": M{"contexts": M{"nodes": L{M{"context": "ci", "state": "PENDING"}}}}}}}}
		})
		pilot("merged", func(pr M) { pr["state"] = "MERGED" })
		pilot("closed", func(pr M) { pr["state"] = "CLOSED" })
		pilot("feedback from a bot", func(pr M) {
			pr["latestOpinionatedReviews"] = M{"nodes": L{M{"id": "R1", "state": "CHANGES_REQUESTED", "body": "Do it", "createdAt": "2020-01-01T00:00:00Z", "authorAssociation": "MEMBER", "author": M{"login": "helper[bot]", "__typename": "Bot"}}}}
		})
		w.Remove("gh.json")
		id := providerThread(d, "claude", "sonnet", "Signed out", M{"projectId": p.Str("id"), "worktreeMode": "checkout"}).Str("id")
		c.CallAs("signed out", "pr.autopilot.set", M{"threadId": id, "repoFullName": "octo/alpha", "prNumber": 7, "enabled": true}).Loose("ok.updatedAt")
		d.Poll(8*second, func() bool { return d.Peek("pr.autopilot.get", M{"threadId": id}).Get("lastError") != nil })
		c.CallAs("signed out", "pr.autopilot.get", M{"threadId": id})
		c.CallAs("off", "pr.autopilot.set", M{"threadId": id, "enabled": false})
	})

	add("artifacts/pull", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		w.MustWrite("gh.json", ghState)
		dir, p := repoProject(w, d, "alpha")
		w.Remote(dir, "octo/alpha")
		t := d.Call("thread.create", M{"title": "Shots", "projectId": p.Str("id"), "worktreeMode": "checkout"})
		id := t.Str("id")
		a := d.Call("artifact.save", M{"threadId": id, "fileName": "pixel.png", "contentBase64": b64(string(pngPixel)), "publicUrl": "https://example.com/pixel.png"})
		b := c.CallAs("recording", "artifact.save", M{"threadId": id, "fileName": "demo.mp4", "contentBase64": b64(film())})
		c.CallAs("recording with a duration", "artifact.save", M{"threadId": id, "fileName": "long.mp4", "contentBase64": b64(film() + "x"), "kind": "recording", "durationSeconds": 2.5})
		c.CallAs("wrong pull request", "artifact.attachPR", M{"threadId": id, "prNumber": 7, "prUrl": "https://github.com/octo/other/pull/7", "artifactIds": L{a.Str("artifact.id")}, "updateBody": true})
		c.CallAs("no such pull request", "artifact.attachPR", M{"threadId": id, "prNumber": 99, "artifactIds": L{a.Str("artifact.id")}})
		c.CallAs("one", "artifact.attachPR", M{"threadId": id, "prNumber": 7, "artifactIds": L{a.Str("artifact.id")}})
		c.CallAs("another, in the description", "artifact.attachPR", M{"threadId": id, "prNumber": 7, "artifactIds": L{b.Str("artifact.id")}, "updateBody": true})
		c.CallAs("twice", "artifact.attachPR", M{"threadId": id, "prNumber": 7, "artifactIds": L{b.Str("artifact.id")}, "updateBody": true})
		c.CallAs("with a section", "pr.get", M{"repoPath": dir, "number": 7, "refresh": true})
		c.CallAs("of the pull request", "artifact.list", M{"prUrl": "https://github.com/octo/alpha/pull/7"})
		c.CallAs("of the project's pull request", "artifact.list", M{"projectId": p.Str("id"), "prNumber": 7, "kind": "recording"})
		c.CallAs("every one of the thread", "artifact.list", M{"threadId": id})
		m := d.MCP(id, p.Str("id"), map[string]string{"NOVA_MCP_EXPOSE_ALL": "1"})
		m.ToolAs("all of the thread", "artifact_attach_pr", M{"pr_number": 7})
		_ = m.Close()
		w.Record("gh calls", "arguments sent to gh", w.FakeCalls("gh"))
	})

	add("threads/suggestion", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		id := providerThread(d, "claude", "sonnet", "What next", nil).Str("id")
		s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
		say(d, id, "Write code [suggest]")
		s.UntilDelta("prompt_suggestion", 1)
		c.CallAs("from the provider", "thread.promptSuggestion", M{"id": id})
		say(d, id, "Something else")
		c.CallAs("gone with the next turn", "thread.promptSuggestion", M{"id": id})
		say(d, id, "Again [suggest]")
		s.UntilDelta("prompt_suggestion", 3)
		d.Call("settings.update", M{"patch": M{"promptSuggestions": false}})
		sleep(100)
		c.CallAs("switched off", "thread.promptSuggestion", M{"id": id})
		s.Quiet(150 * ms).RecordWith(func(items []any) any {
			out := L{}
			for _, it := range items {
				if e, _ := it.(M)["delta"].(M); e["kind"] == "prompt_suggestion" {
					out = append(out, e["promptSuggestion"])
				}
			}
			return out
		})
	})
}
