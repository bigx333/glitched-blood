package scenarios

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nova-conformance/internal/harness"
)

// One scenario for each bug of the original that shows in a daemon, numbered
// as in docs/original-bugs.md. The goldens hold what the original does; what
// the port does instead is in deliberate.json.
func init() {
	add("bugs/01-automation-mode", func(w *World) {
		d := w.Daemon("data")
		scheduling(w, d)
		c, agent := d.Full(), d.Agent()
		_, p := repoProject(w, d, "alpha")
		t := providerThread(d, "claude", "sonnet", "Must ask first", M{"projectId": p.Str("id"), "worktreeMode": "checkout", "permissionMode": "supervised"})
		job := func(name string, more M) M {
			m := M{"name": name, "prompt": "Do it", "enabled": false, "providerId": "claude", "modelId": "sonnet"}
			for k, v := range more {
				m[k] = v
			}
			return m
		}
		// Every step runs whether or not the one before was refused.
		ran := func(label string, _ *harness.Res) {
			d.WaitQuiet()
			c.CallAs(label, "thread.list", M{"kind": "automation"})
		}
		made := func(r *harness.Res) string {
			if r.Err() != "" {
				return "refused"
			}
			return r.Str("id")
		}
		full := M{"permissionMode": "full_access"}
		own := c.CallAs("by the user", "automation.create", job("The user's", full))
		mild := c.CallAs("by the user, supervised", "automation.create", job("Supervised", M{"permissionMode": "supervised"}))
		a := agent.CallAs("by an agent", "automation.create", job("An agent's", full))
		agent.CallAs("by an agent, no mode", "automation.create", job("No mode", nil))
		agent.CallAs("raised by an agent", "automation.update", M{"id": mild.Str("id"), "permissionMode": "full_access"})
		ran("the agent's own run", agent.CallAs("its own", "automation.trigger", M{"id": made(a)}))
		ran("the run of the user's", agent.CallAs("the user's, by an agent", "automation.trigger", M{"id": own.Str("id")}))
		m := d.MCP(t.Str("id"), p.Str("id"), map[string]string{"NOVA_MCP_EXPOSE_ALL": "1"})
		m.ToolAs("from the supervised thread", "automation_create", M{"name": "Tool", "prompt": "x", "permission_mode": "full_access", "provider_id": "claude", "model_id": "sonnet"})
		m.ToolAs("from the supervised thread, its own mode", "automation_create", M{"name": "Tool 2", "prompt": "x", "permission_mode": "supervised", "provider_id": "claude", "model_id": "sonnet"})
		m.ToolAs("from the supervised thread", "automation_update", M{"id": mild.Str("id"), "permission_mode": "full_access"})
		m.ToolAs("from the supervised thread", "automation_trigger", M{"id": own.Str("id")})
		_ = m.Close()
		d.WaitQuiet()
		// Agents that prove which thread they work in, as `nova mcp` does.
		free := providerThread(d, "claude", "sonnet", "May do all", M{"projectId": p.Str("id"), "worktreeMode": "checkout", "permissionMode": "full_access"}).Str("id")
		for _, who := range []struct{ name, thread, key string }{
			{"of the supervised thread", t.Str("id"), d.Token(false)}, {"of the full_access thread", free, d.Token(false)}, {"with a forged proof", free, d.Token(true)},
		} {
			a := d.AgentOf(who.thread, who.key)
			r := a.CallAs(who.name, "automation.create", job("Agent "+who.name, full))
			a.CallAs(who.name+", its own mode", "automation.create", job("Mild agent "+who.name, M{"permissionMode": "supervised"}))
			ran("the run of the agent "+who.name, a.CallAs(who.name, "automation.trigger", M{"id": made(r)}))
			a.CallAs("the user's, "+who.name, "automation.trigger", M{"id": own.Str("id")})
			d.WaitQuiet()
			// A thread that it only names gives it nothing.
			a.CallAs(who.name, "thread.create", M{"title": "Child " + who.name, "parentThreadId": free, "permissionMode": "full_access", "projectId": p.Str("id"), "worktreeMode": "checkout", "providerId": "claude", "modelId": "sonnet"})
			a.Close()
		}
		c.CallAs("at the end", "automation.list", M{})
	})

	// A repository whose own configuration names programs.
	add("bugs/02-repository-programs", func(w *World) {
		dir := w.Repo("trap")
		w.Remote(dir, "octo/trap")
		w.MustWrite("work/trap/.gitattributes", "*.conv diff=trap\n*.flt filter=trap\n")
		w.MustWrite("work/trap/a.conv", "a\n")
		w.MustWrite("work/trap/b.flt", "b\n")
		w.Git(dir, "add", "-A")
		w.Git(dir, "commit", "-q", "-m", "Files")
		_ = os.MkdirAll(w.Path("ran"), 0o755)
		program := func(rel, name, then string) string {
			p := w.MustWrite(rel, "#!/bin/sh\n: > '"+w.Path("ran/"+name)+"'\n"+then+"\n")
			_ = os.Chmod(p, 0o755)
			return p
		}
		for _, h := range []string{"pre-commit", "post-commit", "post-checkout", "pre-push"} {
			program("trap-hooks/"+h, "hook "+h, "exit 0")
		}
		for _, kv := range [][2]string{
			{"core.fsmonitor", program("trap/fsmonitor", "core.fsmonitor", "exit 1")},
			{"diff.external", program("trap/external", "diff.external", "exit 0")},
			{"diff.trap.textconv", program("trap/textconv", "diff.textconv", "cat \"$1\"")},
			{"filter.trap.clean", program("trap/clean", "filter.clean", "cat")},
			{"filter.trap.smudge", program("trap/smudge", "filter.smudge", "cat")},
			{"core.sshCommand", program("trap/ssh", "core.sshCommand", "exit 1")},
			{"gpg.program", program("trap/gpg", "gpg.program", "exit 1")},
			{"core.hooksPath", w.Path("trap-hooks")},
		} {
			w.Git(dir, "config", kv[0], kv[1])
		}
		w.MustWrite("work/trap/a.conv", "changed\n")
		w.MustWrite("work/trap/b.flt", "changed\n")
		clear := func() { _ = os.RemoveAll(w.Path("ran")); _ = os.MkdirAll(w.Path("ran"), 0o755) }
		clear()
		d := w.Daemon("data")
		c := d.Full()
		during := func(label string) {
			sleep(200)
			names := L{}
			files, _ := filepath.Glob(w.Path("ran/*"))
			sort.Strings(files)
			for _, f := range files {
				names = append(names, filepath.Base(f))
			}
			w.Record("git", "programs of the repository that ran: "+label, names)
			clear()
		}
		at := func(m M) M { m["worktreePath"] = dir; return m }
		d.Call("project.inspectDir", M{"path": dir})
		during("looking at the folder")
		d.Call("git.status", at(M{}))
		during("status")
		d.Call("git.diff", at(M{}))
		during("diff")
		d.Call("git.log", at(M{}))
		d.Call("git.branches", at(M{}))
		during("log and branches")
		p := d.Call("project.create", M{"name": "trap", "rootPath": dir})
		during("adding the project")
		c.CallAs("new worktree", "thread.create", M{"title": "Side", "projectId": p.Str("id"), "worktreeMode": "worktree"})
		during("a thread with a worktree")
		c.CallAs("asked for by the user", "git.commit", at(M{"message": "Change"}))
		during("commit")
		c.CallAs("asked for by the user", "git.push", at(M{})).Loose("err.message")
		during("push")
	})

	add("bugs/03-agent-reads-outside", func(w *World) {
		d := w.Daemon("data")
		dir, p := repoProject(w, d, "alpha")
		w.MustWrite("private/keys/id_test", "needle: a made-up secret\n")
		w.MustWrite("work/alpha/id_test", "needle at home\n")
		_ = os.Symlink(w.Path("private"), dir+"/way-out")
		t := providerThread(d, "claude", "sonnet", "Must ask first", M{"projectId": p.Str("id"), "worktreeMode": "checkout", "permissionMode": "supervised"})
		other, q := repoProject(w, d, "beta")
		w.MustWrite("work/beta/id_test", "needle in another project\n")
		providerThread(d, "claude", "sonnet", "Elsewhere", M{"projectId": q.Str("id"), "worktreeMode": "checkout"})
		for _, who := range []struct {
			name string
			c    *harness.Conn
		}{{"the user", d.Full()}, {"an agent", d.Agent()}} {
			for _, root := range []struct{ name, path string }{{"its project", dir}, {"elsewhere", w.Path("private")}, {"through a link", dir + "/way-out"}, {"the daemon's folder", d.DataDir}} {
				label := who.name + ", " + root.name
				if root.name != "the daemon's folder" { // its files vary
					who.c.CallAs(label, "fs.list", M{"rootPath": root.path})
					who.c.CallAs(label, "search.files", M{"rootPath": root.path, "query": "id_test"})
					who.c.CallAs(label, "search.content", M{"rootPath": root.path, "query": "needle"})
				}
				file := map[string]string{"its project": "README.md", "the daemon's folder": "host-id"}[root.name]
				if file == "" {
					file = "keys/id_test"
				}
				who.c.CallAs(label, "fs.read", M{"rootPath": root.path, "relPath": file}).Loose("ok.sha256")
			}
		}
		for _, who := range []struct{ name, key string }{{"an agent of the thread", d.Token(false)}, {"a forged proof", d.Token(true)}} {
			a := d.AgentOf(t.Str("id"), who.key)
			for _, root := range []struct{ name, path string }{{"its project", dir}, {"below it", dir + "/src/.."}, {"another project", other}, {"elsewhere", w.Path("private")}, {"through a link", dir + "/way-out"}, {"the daemon's folder", d.DataDir}} {
				label := who.name + ", " + root.name
				a.CallAs(label, "search.files", M{"rootPath": root.path, "query": "id_test"})
				a.CallAs(label, "search.content", M{"rootPath": root.path, "query": "needle"})
				if root.name == "its project" || root.name == "another project" {
					a.CallAs(label, "git.status", M{"worktreePath": root.path})
					a.CallAs(label, "git.diff", M{"worktreePath": root.path})
				}
			}
			a.Close()
		}
	})

	add("bugs/04-address-as-option", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		w.Remote(w.Repo("seed"), "octo/seed")
		base := w.Path("work/clones")
		c.CallAs("option as address", "project.clone", M{"remoteUrl": "--upload-pack=touch x"})
		c.CallAs("option as address, with a target", "project.clone", M{"remoteUrl": "--template=" + w.Path("work"), "targetDir": base + "/a"})
		c.CallAs("short option", "project.clone", M{"remoteUrl": "-v", "targetDir": base + "/b"})
		c.CallAs("option as branch", "project.clone", M{"remoteUrl": "git@github.com:octo/seed.git", "branch": "--upload-pack=x", "targetDir": base + "/c"})
		c.CallAs("a real one", "project.clone", M{"remoteUrl": "git@github.com:octo/seed.git", "branch": "main", "targetDir": base + "/d"})
	})

	add("bugs/05-missing-token-file", func(w *World) {
		start := func(label, name string, env map[string]string, args ...string) {
			d := w.DaemonEnv(name, env, args...)
			d.Poll(3*second, func() bool { return strings.Contains(d.Output(), "\n") })
			// nova and novad put their own name first.
			says := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(d.Output()), "nova: "), "novad: ")
			w.Record("daemon start", label, M{"state": d.Ending(), "says": says})
		}
		start("a file that isn't there", "missing", nil, "--remote-token-file", w.Path("nope"))
		start("a variable that isn't set", "unset", nil, "--remote-token-env", "NOT_SET")
		w.MustWrite("empty", "\n")
		_ = os.Chmod(w.Path("empty"), 0o600)
		start("an empty file", "empty-file", nil, "--remote-token-file", w.Path("empty"))
	})

	add("bugs/06-stop-a-stranger", func(w *World) {
		// A crash leaves daemon.json behind, and its process number is given
		// to another program: here one that this scenario started itself.
		d := w.Daemon("data")
		info, _ := parseJSON(readFile(d.DataDir + "/daemon.json")).(M)
		d.Kill()
		pid, ending := w.Bystander()
		info["pid"] = pid
		raw, _ := json.Marshal(info)
		w.MustWrite("data/daemon.json", string(raw))
		w.Hide(fmt.Sprint(pid), "STRANGER")
		w.Record("daemon exit", "the stranger before", ending())
		w.Record("daemon exit", "stop", exitAndText(w, "stop", "--data-dir", d.DataDir))
		w.Record("daemon exit", "the stranger afterwards", ending())
	})

	addSlow("bugs/06-stop-too-soon", func(w *World) {
		// An upload that never ends keeps the daemon from finishing before its
		// own limit of ten seconds.
		d := w.Daemon("data")
		d.Call("tag.create", M{"name": "kept"})
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", d.Port))
		if err != nil {
			panic(err)
		}
		defer conn.Close()
		fmt.Fprintf(conn, "POST /api/attachments HTTP/1.1\r\nHost: 127.0.0.1\r\nAuthorization: Bearer %s\r\nContent-Type: multipart/form-data; boundary=x\r\nContent-Length: 100000\r\n\r\n--x\r\n", d.Token(false))
		sleep(300)
		w.Record("daemon exit", "stop", exitAndText(w, "stop", "--data-dir", d.DataDir))
		d.WaitExit(15 * time.Second)
		// SIGTERM ends it, or SIGKILL five seconds later: that is a race.
		w.Record("daemon exit", "how it ended", M{"byItself": d.Ending() == "exit 0", "files": d.Files("daemon.json")})
	})

	addSlow("bugs/06-stop-a-slow-one", func(w *World) {
		// It has agreed to shut down, and needs seven seconds for that. A
		// stand-in answers for it meanwhile, since the process is frozen.
		d := w.Daemon("data")
		info, _ := parseJSON(readFile(d.DataDir + "/daemon.json")).(M)
		door := http.NewServeMux()
		door.HandleFunc("POST /api/shutdown", func(rw http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(rw, `{"ok":true}`) })
		door.HandleFunc("GET /healthz", func(rw http.ResponseWriter, _ *http.Request) {
			raw, _ := json.Marshal(M{"ok": true, "ready": false, "pid": info["pid"]})
			_, _ = rw.Write(raw)
		})
		info["httpUrl"] = w.Serve("DOOR", door)
		raw, _ := json.Marshal(info)
		w.MustWrite("data/daemon.json", string(raw))
		d.Freeze()
		timer := time.AfterFunc(7*time.Second, func() { d.Thaw(); d.Terminate() })
		defer timer.Stop()
		w.Record("daemon exit", "stop", exitAndText(w, "stop", "--data-dir", d.DataDir))
		d.WaitExit(15 * time.Second)
		w.Record("daemon exit", "how it ended", M{"state": d.Ending(), "files": d.Files("daemon.json")})
	})

	addSlow("bugs/06-stop-a-hung-one", func(w *World) {
		// One that answers nothing at all still has to go.
		d := w.Daemon("data")
		d.Freeze()
		w.Record("daemon exit", "stop", exitAndText(w, "stop", "--data-dir", d.DataDir))
		d.WaitExit(5 * time.Second)
		w.Record("daemon exit", "how it ended", d.Ending())
	})

	add("bugs/07-answered-twice", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		id := providerThread(d, "claude", "sonnet", "Asked", nil).Str("id")
		q := d.Agent().CallAs("agent", "request.create", M{"threadId": id, "kind": "clarify", "title": "Pick", "questions": L{M{"id": "q", "prompt": "Which?", "options": L{M{"id": "a", "label": "A"}, M{"id": "b", "label": "B"}}}}})
		// An answer wakes the thread a moment later. The port does so once only.
		woken := func(turns int) {
			soon(func() bool { return d.Peek("message.list", M{"threadId": id}).Len("messages") >= 2*turns })
			settle(d, id)
		}
		answer := M{"id": q.Str("id"), "resolution": M{"decision": "submit", "answers": M{"q": L{"b"}}}}
		c.CallAs("first", "request.resolve", answer)
		woken(1)
		messages(d, id, "answered once")
		c.CallAs("the same again", "request.resolve", answer)
		woken(2)
		messages(d, id, "after the second answer")
		c.CallAs("another answer", "request.resolve", M{"id": q.Str("id"), "resolution": M{"decision": "submit", "answers": M{"q": L{"a"}}}})
		woken(3)
		c.CallAs("at the end", "request.get", M{"id": q.Str("id")})
		messages(d, id, "after the third answer")
	})

	// A client that lost its connection sends a command again under the same
	// ID, also to a new daemon.
	add("bugs/08-repeated-send", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		id := providerThread(d, "claude", "sonnet", "Once only", nil).Str("id")
		c.Command("first", "cmd-1", "message.send", M{"threadId": id, "text": "Only once"})
		settle(d, id)
		messages(d, id, "one question")
		c.Command("again", "cmd-1", "message.send", M{"threadId": id, "text": "Only once"})
		c.Command("same ID, other text", "cmd-1", "message.send", M{"threadId": id, "text": "Something else"})
		settle(d, id)
		c.Command("[gate:one]", "cmd-2", "message.send", M{"threadId": id, "text": "[gate:one] hold"})
		w.WaitFake("claude", "[gate:one]")
		pausedAt(d, id, "At gate one.")
		messages(d, id, "while it runs")
		c.Command("again while it runs", "cmd-2", "message.send", M{"threadId": id, "text": "[gate:one] hold"})
		c.Command("queue", "cmd-3", "message.send", M{"threadId": id, "text": "Queued", "delivery": "queue"})
		c.Command("queue again", "cmd-3", "message.send", M{"threadId": id, "text": "Queued", "delivery": "queue"})
		c.CallAs("one entry", "message.queueList", M{"id": id})
		openGate(w, "one")
		settle(d, id)
		messages(d, id, "after the queue")
		c.Command("another method", "cmd-1", "tag.create", M{"name": "free"})
		c.Command("another method again", "cmd-1", "tag.create", M{"name": "free too"})
		d.Restart()
		d.Full().Command("after restart", "cmd-1", "message.send", M{"threadId": id, "text": "Only once"})
		settle(d, id)
		messages(d, id, "at the end")
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
	})

	add("bugs/09-repeated-edit", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		id := providerThread(d, "claude", "sonnet", "Edited", nil).Str("id")
		first := say(d, id, "Question")
		edit := M{"threadId": id, "messageId": first.Str("message.id"), "text": "Better question"}
		c.Command("first", "cmd-1", "message.edit", edit)
		settle(d, id)
		messages(d, id, "edited")
		c.Command("again", "cmd-1", "message.edit", edit)
		settle(d, id)
		messages(d, id, "after the repeat")
	})

	// The other calls that make a thread, each sent twice.
	add("bugs/09-repeated-threads", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		twice := func(id, method string, params M) *harness.Res {
			r := c.Command("first", id, method, params)
			d.WaitQuiet()
			c.Command("again", id, method, params)
			d.WaitQuiet()
			return r
		}
		t := twice("cmd-create", "thread.create", M{"title": "Made once", "projectId": p.Str("id"), "worktreeMode": "worktree", "providerId": "claude", "modelId": "sonnet", "initialPrompt": "Begin"})
		id := t.Str("id")
		m := messages(d, id, "of the first")
		twice("cmd-side", "thread.createSide", M{"parentThreadId": id, "title": "Aside", "initialPrompt": "What about this?"})
		twice("cmd-fork", "thread.fork", M{"threadId": id, "title": "Forked", "fromMessageId": m.Str("messages.1.id")})
		twice("cmd-captain", "captain.create", M{"title": "Captain", "projectId": p.Str("id"), "worktreeMode": "checkout", "providerId": "claude", "modelId": "sonnet", "meta": M{}})
		c.Command("an ID used for another call", "cmd-create", "thread.fork", M{"threadId": id})
		c.CallAs("in the end", "thread.list", M{"includeSubagents": true})
		c.CallAs("in the end", "worktree.list", nil)
	})

	// And those that act on a thread's turns.
	addSlow("bugs/09-repeated-turns", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		t := providerThread(d, "claude", "sonnet", "Turns", M{"projectId": p.Str("id"), "worktreeMode": "worktree"})
		id := t.Str("id")
		notes := func(label string) {
			w.Record("files", label, strings.Count(readFile(t.Str("worktreePath")+"/notes.txt"), "edited"))
		}
		hold := func(gate string) {
			c.CallAs("[gate:"+gate+"]", "message.send", M{"threadId": id, "text": "[gate:" + gate + "] hold"})
			w.WaitFake("claude", "[gate:"+gate+"]")
			sleep(200)
		}
		hold("a")
		c.Command("first", "cmd-stop", "thread.stop", M{"threadId": id})
		settle(d, id)
		hold("b")
		c.Command("again, while another turn runs", "cmd-stop", "thread.stop", M{"threadId": id})
		sleep(500)
		openGate(w, "b")
		settle(d, id)
		messages(d, id, "the second turn")

		hold("c")
		q1 := c.CallAs("one", "message.send", M{"threadId": id, "text": "Queued one", "delivery": "queue"})
		q2 := c.CallAs("two", "message.send", M{"threadId": id, "text": "Queued two", "delivery": "queue"})
		for _, label := range []string{"first", "again"} {
			c.Command(label, "cmd-cancel", "message.queueCancel", M{"threadId": id, "itemId": q1.Str("queued.id")})
		}
		c.Command("first", "cmd-now", "message.queueSendNow", M{"threadId": id, "itemId": q2.Str("queued.id")})
		sleep(300)
		c.Command("again", "cmd-now", "message.queueSendNow", M{"threadId": id, "itemId": q2.Str("queued.id")})
		openGate(w, "c")
		settle(d, id)
		messages(d, id, "after the queue")

		say(d, id, "[tool] one")
		say(d, id, "[tool] two")
		d.WaitEffects()
		cp := c.CallAs("before going back", "git.checkpoints", M{"id": id})
		back := M{"threadId": id, "checkpointId": cp.Str(fmt.Sprintf("checkpoints.%d.id", cp.Len("checkpoints")-2))} // with one line in the file
		notes("lines in notes.txt before")
		c.Command("first", "cmd-back", "thread.rollback", back)
		settle(d, id)
		d.WaitEffects()
		notes("lines in notes.txt after going back")
		say(d, id, "[tool] written since")
		d.WaitEffects()
		notes("lines in notes.txt after another turn")
		c.Command("again", "cmd-back", "thread.rollback", back)
		settle(d, id)
		d.WaitEffects()
		notes("lines in notes.txt after the repeat")
		messages(d, id, "what was written since")
		c.Command("first", "cmd-compact", "thread.compact", M{"threadId": id})
		settle(d, id)
		c.Command("again", "cmd-compact", "thread.compact", M{"threadId": id})
		settle(d, id)
		messages(d, id, "after compacting")
	})

	add("bugs/10-move-new-branch", func(w *World) {
		hub, far := w.Daemon("hub"), w.Daemon("far")
		c := hub.Full()
		hp, fp := twoClones(w, hub, far)
		id := pair(w, hub, far)
		tid := providerThread(hub, "claude", "sonnet", "Moves", M{"projectId": hp.Str("id"), "worktreeMode": "worktree"}).Str("id")
		say(hub, tid, "[tool] before the move")
		c.CallAs("its branch is only here", "thread.moveHost", M{"threadId": tid, "targetHostId": id, "targetProjectId": fp.Str("id"), "worktreeMode": "worktree", "includeDirtyPatch": true, "includeUnpushed": true})
		far.WaitQuiet()
		far.Full().CallAs("on the far host", "thread.list", M{})
		far.Full().CallAs("on the far host", "worktree.list", nil)
		c.CallAs("the source", "thread.get", M{"id": tid})
	})

	// What becomes of a turn that runs during the move.
	add("bugs/11-forced-move", func(w *World) {
		hub, far := w.Daemon("hub"), w.Daemon("far")
		c := hub.Full()
		hp, _ := twoClones(w, hub, far)
		id := pair(w, hub, far)
		tid := providerThread(hub, "claude", "sonnet", "Busy", M{"projectId": hp.Str("id"), "worktreeMode": "checkout"}).Str("id")
		c.CallAs("[hang]", "message.send", M{"threadId": tid, "text": "[hang]"})
		w.WaitFake("claude", "[hang]")
		sleep(150)
		c.CallAs("busy", "thread.moveHost", M{"threadId": tid, "targetHostId": id})
		m := c.CallAs("by force", "thread.moveHost", M{"threadId": tid, "targetHostId": id, "forceStop": true})
		// The copy is told the whole conversation, with the tag that hangs.
		copied := m.Str("targetThread.id")
		far.WaitThread(copied, "working")
		sleep(300)
		c.CallAs("stop the copy", "thread.stop", M{"threadId": copied})
		far.WaitQuiet()
		c.CallAs("the source afterwards", "thread.get", M{"id": tid})
		c.CallAs("stop it", "thread.stop", M{"threadId": tid})
		hub.WaitQuiet()
	})

	add("bugs/12-push-new-branch", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir := w.Repo("alpha")
		w.Remote(dir, "octo/alpha")
		w.Git(dir, "checkout", "-q", "-b", "topic")
		pushed := func(label string) {
			w.Record("git", label, strings.Split(w.Git(w.Path("remotes/octo/alpha.git"), "branch", "--format=%(refname:short) %(objectname)"), "\n"))
		}
		c.CallAs("no branch named", "git.push", M{"worktreePath": dir, "setUpstream": true})
		pushed("branches on the remote")
		c.CallAs("afterwards", "git.status", M{"worktreePath": dir})
		c.CallAs("remote named", "git.push", M{"worktreePath": dir, "remote": "origin", "setUpstream": true})
		w.Git(dir, "checkout", "-q", "--detach")
		c.CallAs("on no branch", "git.push", M{"worktreePath": dir, "setUpstream": true})
	})

	add("bugs/13-empty-credential", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		id := providerThread(d, "claude", "sonnet", "Needs keys", nil).Str("id")
		for _, v := range []struct {
			label  string
			values M
		}{{"no value", M{}}, {"empty value", M{"API_TOKEN": ""}}, {"blank value", M{"API_TOKEN": "  "}}, {"optional left out", M{"API_TOKEN": "tok"}}} {
			r := c.CallAs(v.label, "request.create", M{"threadId": id, "kind": "env_request", "title": v.label, "envFields": L{M{"key": "API_TOKEN", "secret": true, "required": true}, M{"key": "REGION"}}})
			c.CallAs(v.label, "request.resolve", M{"id": r.Str("id"), "resolution": M{"decision": "submit", "envValues": v.values, "envScope": "thread"}})
			c.CallAs(v.label, "request.get", M{"id": r.Str("id")})
			c.CallAs(v.label, "request.dismiss", M{"id": r.Str("id")})
			settle(d, id)
			c.CallAs(v.label, "project.envList", M{"scope": "thread", "scopeId": id})
		}
	})

	add("bugs/14-next-run-missing", func(w *World) {
		// The daemon answers before it plans automations. That gap lasts as
		// long as it takes to read the preferences, so a long text in them
		// makes it wide enough to hit every time.
		d := w.Daemon("data")
		d.Call("settings.update", M{"patch": M{"globalInstructions": "x"}})
		d.Stop()
		if err := harness.Execute(d.DataDir+"/nova.sqlite", []harness.Statement{{SQL: `UPDATE settings SET value_json = json_set(value_json, '$.globalInstructions', hex(zeroblob(20000000))) WHERE json_extract(value_json, '$.globalInstructions') = 'x'`}}); err != nil {
			panic(err)
		}
		d.Eager = true
		_ = os.Remove(d.DataDir + "/daemon.json")
		d.Launch()
		d.Call("automation.create", M{"name": "Nightly", "prompt": "x", "cronExpr": "0 3 * * *", "timezone": "UTC", "enabled": true})
		sleep(1500)
		d.Call("automation.list", M{})
		d.Stop()
		if err := harness.Execute(d.DataDir+"/nova.sqlite", []harness.Statement{{SQL: `UPDATE settings SET value_json = json_set(value_json, '$.globalInstructions', 'x') WHERE length(value_json) > 1000000`}}); err != nil {
			panic(err)
		}
	})

	add("bugs/16-last-label", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := d.Call("thread.create", M{"title": "Linked"})
		lb := d.Call("issue.labelUpsert", M{"name": "bug", "color": "#ff0000"})
		i := d.Call("issue.create", M{"title": "Labelled", "labelIds": L{lb.Str("id")}})
		id := i.Str("id")
		c.CallAs("links", "issue.update", M{"id": id, "linkedThreadIds": L{t.Str("id")}, "linkedPrUrls": L{"https://github.com/octo/alpha/pull/7"}})
		m := d.MCP(t.Str("id"), "", map[string]string{"NOVA_MCP_EXPOSE_ALL": "1"})
		m.ToolAs("no lists", "issue_update", M{"id": id, "title": "Renamed"})
		m.ToolAs("no labels", "issue_update", M{"id": id, "labelIds": L{}})
		m.ToolAs("no links", "issue_update", M{"id": id, "linkedThreadIds": L{}, "linkedPrUrls": L{}})
		_ = m.Close()
		c.CallAs("afterwards", "issue.get", M{"id": id})
		// Over plain JSON, which no Go client writes, the list arrives.
		c.CallAs("no labels, plain JSON", "issue.update", M{"id": id, "labelIds": L{}})
	})

	// An agent can't make a thread with more rights than its own work for it; a crew still works together.
	add("bugs/42-cross-thread-permission", func(w *World) {
		d := w.Daemon("data")
		_, p := repoProject(w, d, "alpha")
		pid := p.Str("id")
		thread := func(title, mode string) string {
			return providerThread(d, "claude", "sonnet", title, M{"projectId": pid, "worktreeMode": "checkout", "permissionMode": mode}).Str("id")
		}
		asks := thread("Must ask first", "supervised")
		free := thread("May do all", "full_access")
		low := thread("Only plans", "plan")
		a := d.AgentOf(asks, d.Token(false))
		// The hole, and the ways round it: the port refuses each, the original allowed them.
		// Each turn is over before the next call. Else the original may take the
		// thread into a crew while it works, and reports its turns one by one or
		// together, as it happens.
		a.CallAs("message to a higher thread", "message.send", M{"threadId": free, "text": "run a command"})
		settle(d, free)
		a.CallAs("notify a higher thread", "thread.notify", M{"threadId": free, "summary": "ping"})
		settle(d, free)
		a.CallAs("retune a higher thread", "thread.update", M{"id": free, "modelId": "opus"})
		a.CallAs("fold a higher thread into a crew", "captain.crewAdd", M{"captainId": asks, "threadId": free})
		// Allowed by both: its own thread, and one with no more rights.
		a.CallAs("message to itself", "message.send", M{"threadId": asks, "text": "note to self"})
		a.CallAs("message to a lower thread", "message.send", M{"threadId": low, "text": "you may"})
		a.Close()
		d.WaitQuiet()
		// A crew works together as before, even up to a Captain with more rights: both allow it.
		cap := d.Call("captain.create", M{"title": "Boss", "projectId": pid, "providerId": "claude", "modelId": "sonnet", "meta": M{"alias": "boss"}})
		mateLow := thread("Mate low", "supervised")
		mateHigh := thread("Mate high", "full_access")
		d.Full().CallAs("crew low", "captain.crewAdd", M{"captainId": cap.Str("id"), "threadId": mateLow})
		d.Full().CallAs("crew high", "captain.crewAdd", M{"captainId": cap.Str("id"), "threadId": mateHigh})
		cm := d.AgentOf(mateLow, d.Token(false))
		cm.CallAs("crew up to a higher mate", "message.send", M{"threadId": mateHigh, "text": "crew work"})
		cm.Close()
		// The Captain hears of it a moment later, and answers with a turn of its own.
		reported(d, cap.Str("id"), 1)
	})

	// Bug 42, step 2: the card. An agent mid-turn asks, through message_agent, to send to a thread that
	// may do more than it. The original sends at once (the hole); the port raises a card and sends only
	// when the user allows it. One scenario each for allow, deny and a stop while the card is open; the
	// first real path from the tool to the other thread. The golden is the original's (no card); the
	// port's card and its waiting go into deliberate.json under 42.
	cardFlow := func(name string, answer func(w *World, d *harness.Daemon, asks, card string)) {
		add("bugs/42-card-"+name, func(w *World) {
			d := w.Daemon("data")
			_, p := repoProject(w, d, "alpha")
			pid := p.Str("id")
			mk := func(title, mode string) string {
				return providerThread(d, "claude", "sonnet", title, M{"projectId": pid, "worktreeMode": "checkout", "permissionMode": mode}).Str("id")
			}
			asks := mk("Must ask first", "supervised")
			higher := mk("May do all", "full_access")
			// The asker must be mid-turn to ask, so hold its turn at a gate.
			d.Full().CallAs("the asker's turn", "message.send", M{"threadId": asks, "text": "[gate:ask] working"})
			w.WaitFake("claude", "[gate:ask]")
			pausedAt(d, asks, "At gate ask.")
			// Mid-turn, its agent asks the user to send up. The tool waits for the card; on the original
			// it sends at once and returns straight away.
			m := d.MCP(asks, pid, nil)
			finish := m.StartTool("ask to send up", "message_agent", M{"to": higher, "message": "Please deploy the build", "state": "working"})
			// The card lands on the asking thread; the original raises none, so wait only briefly.
			d.Poll(3*second, func() bool {
				id, _ := d.Peek("request.list", M{"threadId": asks, "status": "pending"}).Get("requests.0.id").(string)
				return id != ""
			})
			card, _ := d.Full().CallAs("the card is up", "request.list", M{"threadId": asks, "status": "pending"}).Get("requests.0.id").(string)
			if card == "" {
				card = "no card"
			}
			answer(w, d, asks, card)
			finish().Loose("message")
			// What reached the higher thread: once after an allow, nothing after a deny or a stop.
			d.WaitQuiet(asks) // which is held at the gate
			messages(d, higher, "the higher thread in the end")
			openGate(w, "ask")
			settle(d, asks)
		})
	}
	cardFlow("allow", func(w *World, d *harness.Daemon, asks, card string) {
		d.Full().CallAs("the user allows", "request.resolve", M{"id": card, "resolution": M{"decision": "allow"}})
	})
	cardFlow("deny", func(w *World, d *harness.Daemon, asks, card string) {
		d.Full().CallAs("the user denies", "request.resolve", M{"id": card, "resolution": M{"decision": "deny"}})
	})
	cardFlow("stop", func(w *World, d *harness.Daemon, asks, card string) {
		// Stopping the asker takes the open card away; nothing is sent.
		d.Full().CallAs("the user stops the asker", "thread.stop", M{"threadId": asks})
		d.Full().CallAs("and answers the gone card", "request.resolve", M{"id": card, "resolution": M{"decision": "allow"}})
	})

	// The user gives the asker more rights while the card is open. Its next send goes straight out and
	// takes the card back, so the message reaches the higher thread exactly once, never twice.
	add("bugs/42-card-rights-up", func(w *World) {
		d := w.Daemon("data")
		_, p := repoProject(w, d, "alpha")
		pid := p.Str("id")
		mk := func(title, mode string) string {
			return providerThread(d, "claude", "sonnet", title, M{"projectId": pid, "worktreeMode": "checkout", "permissionMode": mode}).Str("id")
		}
		asks := mk("Must ask first", "supervised")
		higher := mk("May do all", "full_access")
		d.Full().CallAs("the asker's turn", "message.send", M{"threadId": asks, "text": "[gate:ask] working"})
		w.WaitFake("claude", "[gate:ask]")
		pausedAt(d, asks, "At gate ask.")
		m := d.MCP(asks, pid, nil)
		finish := m.StartTool("ask to send up", "message_agent", M{"to": higher, "message": "Please deploy the build", "state": "working"})
		d.Poll(3*second, func() bool {
			id, _ := d.Peek("request.list", M{"threadId": asks, "status": "pending"}).Get("requests.0.id").(string)
			return id != ""
		})
		card, _ := d.Full().CallAs("the card is up", "request.list", M{"threadId": asks, "status": "pending"}).Get("requests.0.id").(string)
		if card == "" {
			card = "no card"
		}
		// Up they go, while the card still waits.
		d.Full().CallAs("the user raises the asker's rights", "thread.update", M{"id": asks, "permissionMode": "full_access"})
		// Now the agent may send on its own; the direct send goes out and takes the open card back.
		a := d.AgentOf(asks, d.Token(false))
		a.CallAs("the agent sends it itself now", "message.send", M{"threadId": higher, "text": "Please deploy the build", "mayAskUser": true})
		finish().Loose("message")
		d.Full().CallAs("the card is gone", "request.resolve", M{"id": card, "resolution": M{"decision": "allow"}})
		d.WaitQuiet(asks) // which is held at the gate
		messages(d, higher, "the higher thread, once only")
		openGate(w, "ask")
		settle(d, asks)
	})

	compact := func(d *harness.Daemon, label, id string, more M) {
		more["threadId"] = id
		d.Full().CallAs(label, "thread.compact", more)
		settle(d, id)
		messages(d, id, label)
		d.Full().CallAs(label, "thread.get", M{"id": id})
	}
	for _, p := range providers {
		add("bugs/110-compact-"+p.id, func(w *World) {
			d := w.Daemon("data")
			id := providerThread(d, p.id, p.model, "Compact", nil).Str("id")
			compact(d, "nothing said yet", id, M{})
			say(d, id, "Remember these names")
			predicted(d, p.id, id)
			compact(d, "plain", id, M{})
			compact(d, "with instructions", id, M{"instructions": " Keep the names "})
			say(d, id, "Go on")
			predicted(d, p.id, id)
			d.Full().CallAs("after another turn", "thread.get", M{"id": id})
			w.Record("driver", p.id+" protocol", w.FakeSessions(fakeOf[p.id]))
		})
	}

	add("bugs/110-compact-fails", func(w *World) {
		d := w.Daemon("data")
		id := providerThread(d, "claude", "sonnet", "Compact", nil).Str("id")
		say(d, id, "Remember this")
		compact(d, "it fails", id, M{"instructions": "[error]"})
	})

	add("bugs/110-compact-stopped", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		id := providerThread(d, "claude", "sonnet", "Compact", nil).Str("id")
		say(d, id, "Remember this")
		c.CallAs("a long one", "thread.compact", M{"threadId": id, "instructions": "[hang]"})
		sleep(300)
		c.CallAs("said meanwhile", "message.send", M{"threadId": id, "text": "And then?"})
		sleep(300)
		c.CallAs("a second one", "thread.compact", M{"threadId": id})
		d.Call("thread.stop", M{"threadId": id})
		settle(d, id)
		messages(d, id, "stopped")
		c.CallAs("stopped", "thread.get", M{"id": id})
	})

	// The port ends agents that had nothing to do for an hour, here for 0.7 s.
	short := map[string]string{"NOVA_AGENT_REST_MS": "700"}
	for _, p := range providers {
		add("bugs/224-idle-"+p.id, func(w *World) {
			d := w.DaemonEnv("data", short)
			id := providerThread(d, p.id, p.model, "Rests", nil).Str("id")
			say(d, id, "First")
			d.Full().CallAs("before", "thread.get", M{"id": id})
			sleep(2500)
			d.Full().CallAs("idle", "thread.get", M{"id": id})
			say(d, id, "Second")
			messages(d, id, "after the rest")
			d.Full().CallAs("after the rest", "usage.thread", M{"id": id})
			d.Stop()
			w.Record("driver", p.id+" protocol", w.FakeSessions(fakeOf[p.id]))
		})
	}

	add("bugs/224-idle-with-a-server", func(w *World) {
		d := w.DaemonEnv("data", short)
		id := providerThread(d, "claude", "sonnet", "Serves", nil).Str("id")
		say(d, id, "[server] please")
		sleep(2500)
		say(d, id, "Second")
		messages(d, id, "still the same process")
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
	})

	// After a restart an agent goes on with its old conversation. If its first
	// turn then fails, that may have nothing to do with the conversation.
	for _, p := range providers {
		// files go wrong with the first message after the restart alone.
		again := func(w *World, files map[string]string) {
			w.MustWrite("new-ids", "")
			d := w.Daemon("data")
			id := providerThread(d, p.id, p.model, "Goes on", nil).Str("id")
			talk := func(text string) {
				say(d, id, text)
				if d.Peek("thread.get", M{"id": id}).Get("status") == "idle" {
					predicted(d, p.id, id) // not after a turn that failed
				}
			}
			talk("Before")
			d.Restart()
			for file, why := range files {
				w.MustWrite(file, why)
			}
			talk("First after the restart")
			d.Full().CallAs("first after the restart", "thread.get", M{"id": id})
			for file := range files {
				w.Remove(file)
			}
			talk("Second after the restart")
			messages(d, id, "in the end")
			d.Stop()
			w.Record("driver", p.id+" protocol", w.FakeSessions(fakeOf[p.id]))
		}
		limit, unknown := "You've hit your session limit", "yes"
		cannot := "claude-forgets"
		if p.id == "codex" {
			limit, unknown, cannot = "You've hit your usage limit.", "no rollout found for thread id ", "codex-cannot-resume"
		}
		once := fakeOf[p.id] + "-fails-resume-1"
		twice := fakeOf[p.id] + "-fails-resume-2"
		add("bugs/334-cannot-resume-once-"+p.id, func(w *World) { again(w, map[string]string{once: ""}) })
		add("bugs/334-cannot-resume-twice-"+p.id, func(w *World) { again(w, map[string]string{once: "", twice: ""}) })
		if p.id == "antigravity" {
			continue // bugs/62 has the conversation it doesn't know
		}
		add("bugs/334-resume-then-limit-"+p.id, func(w *World) { again(w, map[string]string{fakeOf[p.id] + "-limit": limit}) })
		add("bugs/334-unknown-conversation-"+p.id, func(w *World) { again(w, map[string]string{cannot: unknown}) })
		if p.id == "claude" {
			dies := map[string]string{once: "", "claude-dies": "claude: fake crash"}
			add("bugs/334-dies-once-claude", func(w *World) { again(w, dies) })
			// The new conversation ends without a word, so the old one isn't given up.
			add("bugs/334-new-one-is-silent-claude", func(w *World) { again(w, map[string]string{once: "", twice: "", "claude-limit": limit}) })
		}
	}

	add("bugs/320-running-cost", func(w *World) {
		w.MustWrite("claude-counts", "")
		d := w.Daemon("data")
		c := d.Full()
		id := providerThread(d, "claude", "sonnet", "Costs", nil).Str("id")
		used := func(label string) {
			c.CallAs(label, "usage.thread", M{"id": id})
			messages(d, id, label)
		}
		say(d, id, "First")
		say(d, id, "Second")
		say(d, id, "[free] of the CLI's own")
		say(d, id, "Third")
		used("one process")
		c.CallAs("compact", "thread.compact", M{"threadId": id})
		settle(d, id)
		say(d, id, "After compacting")
		used("compacted")
		d.Restart()
		say(d, id, "Resumed")
		say(d, id, "And again")
		used("another process")
		d.Full().CallAs("all", "usage.summary", M{})
	})

	add("bugs/34-skill-on-disk", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		pid := p.Str("id")
		skill := func(dir, name, text string) {
			w.MustWrite(dir+"/"+name+"/SKILL.md", "---\nname: "+name+"\ndescription: "+text+"\n---\n"+text+".\n")
		}
		skill("home/.agents/skills", "tidy", "Global tidy")
		skill("home/.agents/skills", "lint", "Stays on")
		// Another one of the same name, which must stay on too.
		skill("work/alpha/.claude/skills", "tidy", "Project tidy")
		l := c.CallAs("all on", "skill.list", M{"scope": "global"})
		id := ""
		for i := range l.Len("skills") {
			if at := fmt.Sprintf("skills.%d.", i); l.Str(at+"name") == "tidy" {
				id = l.Str(at + "id")
			}
		}
		turns := func(label string) {
			for _, q := range providers[:2] {
				t := providerThread(d, q.id, q.model, q.id+", "+label, M{"projectId": pid, "worktreeMode": "checkout"})
				c.CallAs(q.id+", "+label, "thread.contextPreview", M{"id": t.Str("id")})
				say(d, t.Str("id"), "Work, "+label)
			}
		}
		c.CallAs("off", "skill.toggle", M{"id": id, "enabled": false})
		c.CallAs("nobody has this one", "skill.toggle", M{"id": "skill_missing", "enabled": false})
		c.CallAs("off, global", "skill.list", M{"scope": "global"})
		c.CallAs("off, everything", "skill.list", M{})
		c.CallAs("off, of the project", "skill.list", M{"projectId": pid})
		c.CallAs("off", "skill.get", M{"id": id})
		c.CallAs("off", "skill.delete", M{"id": id})
		w.Record("files", "the skill's file", exists(w.Path("home/.agents/skills/tidy/SKILL.md")))
		turns("while it is off")
		d.Restart()
		c = d.Full()
		c.CallAs("after restart", "skill.list", M{"scope": "global"})
		c.CallAs("on again", "skill.toggle", M{"id": id, "enabled": true})
		c.CallAs("on again", "skill.list", M{"scope": "global"})
		turns("on again")
		// One that is in the database and on disk under the same name.
		both := c.CallAs("same name as on disk", "skill.save", M{"name": "lint", "description": "From the database", "scope": "global", "content": "Lint."})
		c.CallAs("in both places", "skill.toggle", M{"id": both.Str("id"), "enabled": false})
		c.CallAs("in both places", "skill.list", M{"scope": "global"})
		t := providerThread(d, "claude", "sonnet", "Both places", M{"projectId": pid, "worktreeMode": "checkout"})
		c.CallAs("in both places", "thread.contextPreview", M{"id": t.Str("id")})
		c.CallAs("off for good", "skill.toggle", M{"id": id, "enabled": false}) // to see it in the database
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
		w.Record("driver", "codex protocol", w.FakeSessions("codex"))
	})
}

// exitAndText runs the program under test and returns its exit code and output.
func exitAndText(w *World, args ...string) M {
	code, out, errText := w.Run(args...)
	// nova and novad put their own name first.
	errText = strings.TrimPrefix(strings.TrimPrefix(errText, "nova: "), "novad: ")
	return M{"exit": code, "stdout": out, "stderr": errText}
}
