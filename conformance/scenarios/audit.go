package scenarios

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"nova-conformance/internal/fakes"
	"nova-conformance/internal/harness"
)

// The bugs of the original from number 38 on in docs/original-bugs.md: see
// bugs.go for how these scenarios work.

// attach uploads a file and returns its ID.
func attach(d *harness.Daemon, name, mime, data string) string {
	body, ct := harness.Upload("file", name, mime, []byte(data), nil)
	return d.HTTP("POST /api/attachments", "/api/attachments", harness.HTTPOpts{Label: name, Token: d.Token(false), Header: map[string]string{"Content-Type": ct}, Body: body}).Str("id")
}

// mentions lists the files in a folder that have text in their name or, for
// anything but a database, in what they hold.
func mentions(dir, text string) L {
	found := []string{}
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if strings.Contains(filepath.Base(p), text) {
			found = append(found, rel)
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), "nova.sqlite") && strings.Contains(readFile(p), text) {
			found = append(found, rel+" (inside)")
		}
		return nil
	})
	sort.Strings(found)
	out := L{}
	for _, f := range found {
		out = append(out, f)
	}
	return out
}

func init() {
	add("bugs/38-button-folder", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		w.MustWrite("private/secret.txt", "made up\n")
		id := providerThread(d, "claude", "sonnet", "Buttons", M{"projectId": p.Str("id"), "worktreeMode": "checkout"}).Str("id")
		d.WaitCaptured(say(d, id, "Offer me something").Str("run.id")) // before the folder changes below
		m := messages(d, id, "one answer")
		button := func(label, folder string) string {
			return d.Agent().CallAs(label, "reply_action.create", M{"threadId": id, "messageId": m.Str("messages.1.id"), "actions": L{M{"label": label, "prompt": "Work there", "target": "thread", "cwd": folder}}}).Str("actions.0.id")
		}
		_ = os.Mkdir(dir+"/part", 0o755)
		stays, moves := button("stays", dir+"/src"), button("is replaced", dir+"/part")
		button("outside", w.Path("private"))
		_ = os.Remove(dir + "/part")
		_ = os.Symlink(w.Path("private"), dir+"/part")
		for _, b := range [][2]string{{"stays", stays}, {"is replaced", moves}} {
			c.CallAs(b[0], "reply_action.press", M{"threadId": id, "actionId": b[1]})
			d.WaitQuiet()
		}
		c.CallAs("afterwards", "reply_action.list", M{"threadId": id})
		c.CallAs("afterwards", "thread.list", M{})
	})

	add("bugs/39-container-left", func(w *World) {
		up := newDocker()
		w.Setenv("DOCKER_HOST", w.Serve("DOCKER", up))
		d := w.Daemon("data")
		c := d.Full()
		c.CallAs("can't be started", "sandbox.create", M{"providerId": "docker", "name": "stuck", "image": "nostart:1", "skipBootstrap": true})
		c.CallAs("in Nova's list", "sandbox.list", M{})
		w.Record("upstream", "requests to the engine", up.log())
	})

	add("bugs/45-mcp-server-ended", func(w *World) {
		// Over HTTP the server is restarted and no longer knows the session.
		var mu sync.Mutex
		session, seen := 1, L{}
		url := w.Serve("MCP", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			mu.Lock()
			defer mu.Unlock()
			mine := fmt.Sprint("session-", session)
			got := r.Header.Get("Mcp-Session-Id")
			if m["id"] != nil && m["method"] != "tools/list" {
				seen = append(seen, M{"method": m["method"], "session": got})
			}
			if m["method"] != "initialize" && got != mine {
				rw.WriteHeader(http.StatusNotFound)
				return
			}
			rw.Header().Set("Mcp-Session-Id", mine)
			a := fakes.MCPAnswer(m, " in "+mine)
			if a == nil {
				rw.WriteHeader(http.StatusAccepted)
				return
			}
			rw.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(rw).Encode(a)
		}))
		d := w.Daemon("data")
		c := d.Full()
		once := d.Call("mcp.upsert", M{"name": "once", "scope": "global", "transport": "stdio", "command": w.Path("bin/mcp-fake"), "args": L{"--once"}, "enabled": true}).Str("id")
		web := c.CallAs("http", "mcp.upsert", M{"name": "web", "scope": "global", "transport": "http", "url": url + "/mcp", "enabled": true}).Str("id")
		call := func(label, id string) {
			c.CallAs(label, "mcp.call", M{"serverId": id, "toolName": "echo", "args": M{"text": "hi"}}).Loose("err.message")
		}
		call("a program", once)
		sleep(300) // it ends after its first answer
		call("a program that has ended", once)
		call("over HTTP", web)
		mu.Lock()
		session++
		mu.Unlock()
		call("over HTTP, restarted", web)
		call("over HTTP, once more", web)
		mu.Lock()
		w.Record("upstream", "calls to the HTTP server", seen)
		mu.Unlock()
	})

	add("bugs/46-links", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, _ := repoProject(w, d, "alpha")
		state := func(label string) {
			out := M{}
			for _, n := range []string{"src/main.go", "README.md", "to-src", "to-readme", "renamed"} {
				kind := "missing"
				if i, err := os.Lstat(dir + "/" + n); err == nil {
					kind = "file"
					if i.Mode()&os.ModeSymlink != 0 {
						kind = "link"
					}
				}
				out[n] = kind
			}
			w.Record("files", label, out)
		}
		_ = os.Symlink("README.md", dir+"/to-readme")
		_ = os.Symlink("src", dir+"/to-src")
		state("before")
		c.CallAs("a link to a file", "fs.rename", M{"rootPath": dir, "fromPath": "to-readme", "toPath": "renamed"})
		state("after renaming the link to a file")
		c.CallAs("a link to a folder", "fs.delete", M{"rootPath": dir, "relPath": "to-src"})
		state("after deleting the link to a folder")
	})

	addSlow("bugs/47-given-up-clone", func(w *World) {
		d := w.Daemon("data")
		w.Remote(w.Repo("seed"), "octo/seed")
		target := w.Path("work/clones/seed")
		clone := M{"remoteUrl": "git@github.com:octo/seed.git", "targetDir": target}
		w.MustWrite("slow-ssh", "")
		stop, finish := d.Full().Start("given up", "project.clone", clone)
		d.Poll(5*second, func() bool { return exists(target) })
		sleep(300)
		stop()
		finish().Loose("err.message")
		sleep(2500) // whatever git left running has ended
		w.Record("files", "after giving up", M{"folder": exists(target), "whole": exists(target + "/README.md")})
		w.Remove("slow-ssh")
		d.Full().CallAs("the same again", "project.clone", clone)
	})

	addSlow("bugs/48-boat-renewal", func(w *World) {
		// Boat takes a refresh token back when it gives a new one.
		boat := newBoat()
		var mu sync.Mutex
		slow, serial := false, 1
		url := w.Serve("BOAT", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/boat/oauth2/token" {
				boat.ServeHTTP(rw, r)
				return
			}
			raw, _ := io.ReadAll(r.Body)
			mu.Lock()
			current := fmt.Sprint("refresh-", serial)
			renewal, known := strings.Contains(string(raw), "grant_type=refresh_token"), strings.Contains(string(raw), current)
			if renewal && known || !renewal {
				serial++
			}
			next, wait := serial, slow
			slow = false
			mu.Unlock()
			rw.Header().Set("Content-Type", "application/json")
			if renewal && !known {
				rw.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(rw, `{"error":"invalid_grant","error_description":"token was used"}`)
				return
			}
			if wait {
				time.Sleep(1200 * time.Millisecond)
			}
			_ = json.NewEncoder(rw).Encode(M{"access_token": fmt.Sprint("access-", next), "refresh_token": fmt.Sprint("refresh-", next), "expires_in": 60, "scope": "sandboxes"})
		}))
		boat.base = url
		w.Setenv("BOAT_API_URL", url+"/api/v1")
		d := w.Daemon("data")
		c := d.Full()
		signIn := func() {
			c.CallAs("sign in", "sandbox.oauthStart", M{"providerId": "boat", "mode": "pkce", "clientId": "cid", "redirectUri": "http://127.0.0.1:9/cb", "baseUrl": url + "/api/v1"}).Loose("ok.authUrl", "ok.flowId")
			state := between(d.Peek("sandbox.oauthStatus", M{}).Str("authUrl"), "state=", "&")
			w.Hide(state, "OAUTH-STATE")
			d.Call("sandbox.oauthComplete", M{"providerId": "boat", "state": state, "code": "good-code"})
		}
		slowly := func() (gone *harness.Conn) {
			mu.Lock()
			slow = true
			mu.Unlock()
			gone = d.Dial(d.Token(false))
			_ = gone.Write(`{"id":1,"method":"sandbox.list","params":{"providerId":"boat","refresh":true}}`)
			d.Poll(5*second, func() bool { mu.Lock(); defer mu.Unlock(); return !slow })
			return gone
		}
		signIn()
		slowly().Close()
		sleep(1600)
		c.CallAs("after a caller left", "sandbox.list", M{"providerId": "boat", "refresh": true})
		c.CallAs("after a caller left", "sandbox.oauthStatus", M{})
		// Credentials deleted while a renewal is under way stay deleted.
		signIn()
		waits := slowly()
		d.Call("sandbox.deleteCredentials", M{"providerId": "boat"})
		sleep(1600)
		waits.Close()
		c.CallAs("after deleting", "sandbox.oauthStatus", M{})
		w.Record("files", "stored secrets", strings.Contains(readFile(d.DataDir+"/sandbox-secrets.json"), "refresh-"))
	})

	add("bugs/50-second-daemon", func(w *World) {
		d := w.Daemon("data")
		before := []string{readFile(d.DataDir + "/ipc-token"), readFile(d.DataDir + "/ipc-token-agent")}
		w.MustWrite("token", "a-static-remote-token-of-some-length\n")
		_ = os.Chmod(w.Path("token"), 0o600)
		w.Record("daemon exit", "a second one with a token", exitAndText(w, "daemon", "--data-dir", d.DataDir, "--port", "0", "--remote-token-file", w.Path("token")))
		w.Record("tokens", "of the first one", M{"full": readFile(d.DataDir+"/ipc-token") == before[0], "agent": readFile(d.DataDir+"/ipc-token-agent") == before[1]})
		w.Record("daemon exit", "pairing with the first one", exitAndText(w, "pair", "--data-dir", d.DataDir))
	})

	add("bugs/57-address-with-password", func(w *World) {
		d := w.Daemon("data")
		ev := d.Full().Stream("progress", "subscribe.events", nil)
		for _, a := range [][2]string{{"readable", "https://me:made-up-1@127.0.0.1:1/x.git"}, {"unreadable", "https://me:made^up%2@127.0.0.1:1/x.git"}} {
			r := d.Peek("project.clone", M{"remoteUrl": a[1], "targetDir": w.Path("work/clones/" + a[0]), "launchId": a[0]})
			w.Record("clone", a[0], M{"fails": r.Err() != "", "showsPassword": strings.Contains(r.Text(), "made")})
		}
		sleep(200)
		text, _ := json.Marshal(ev.Items())
		w.Record("clone", "progress", M{"showsPassword": strings.Contains(string(text), "made")})
	})

	add("bugs/58-codex-items", func(w *World) {
		d := w.Daemon("data")
		_, p := repoProject(w, d, "alpha")
		id := providerThread(d, "codex", "gpt-6-codex", "Items", M{"projectId": p.Str("id"), "worktreeMode": "worktree"}).Str("id")
		say(d, id, "[new-items]")
		messages(d, id, "an edit and a failed call")
	})

	add("bugs/59-codex-subagent", func(w *World) {
		d := w.Daemon("data")
		id := providerThread(d, "codex", "gpt-6-codex", "Helper", nil).Str("id")
		say(d, id, "[subagent]")
		sleep(600) // the original has long said that the turn is over
		settle(d, id)
		messages(d, id, "after the helper")
	})

	add("bugs/60-question-taken-back", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		for _, p := range providers[:2] {
			w.Remove("gates/asked")
			w.Remove("gates/seen")
			id := providerThread(d, p.id, p.model, p.id, M{"permissionMode": "supervised"}).Str("id")
			c.CallAs(p.id, "message.send", M{"threadId": id, "text": "[takeback]"})
			d.WaitThread(id, "waiting")
			c.CallAs(p.id+" asks", "request.list", M{"threadId": id})
			openGate(w, "asked")
			sleep(500)
			c.CallAs(p.id+" no longer waits", "request.list", M{"threadId": id})
			c.CallAs(p.id+" no longer waits", "thread.get", M{"id": id})
			openGate(w, "seen")
			d.WaitThread(id, "idle") // the original still said "waiting"
			settle(d, id)
			messages(d, id, p.id+" went on")
			c.CallAs(p.id+" in the end", "thread.get", M{"id": id})
		}
	})

	add("bugs/61-why-it-failed", func(w *World) {
		d := w.Daemon("data")
		id := providerThread(d, "claude", "sonnet", "Fails", nil).Str("id")
		say(d, id, "[errors]")
		messages(d, id, "failed")
	})

	add("bugs/62-forgotten-conversation", func(w *World) {
		d := w.Daemon("data")
		id := providerThread(d, "antigravity", "gemini-4-pro", "Long talk", nil).Str("id")
		say(d, id, "The word is heron")
		d.Stop()
		w.MustWrite("agy-forgets", "")
		d.Launch()
		say(d, id, "What was the word?")
		messages(d, id, "afterwards")
		d.Stop()
		w.Record("driver", "antigravity protocol", w.FakeSessions("agy"))
	})

	add("bugs/63-imported-sessions", func(w *World) {
		d := w.Daemon("data")
		dir, _ := repoProject(w, d, "alpha")
		n := 0
		line := func(session, uuid, role, text string, more M) string {
			n++
			m := M{"type": role, "uuid": uuid, "sessionId": session, "cwd": dir, "timestamp": fmt.Sprintf("2020-01-01T00:00:%02dZ", n), "message": M{"role": role, "content": L{M{"type": "text", "text": text}}}}
			for k, v := range more {
				m[k] = v
			}
			raw, _ := json.Marshal(m)
			return string(raw) + "\n"
		}
		shared := func(s string) string {
			n = 0
			return line(s, "u-0", "user", "Caveat: The messages below were generated by the user while running local commands.", M{"isMeta": true}) +
				line(s, "u-1", "user", "Please help", nil) + line(s, "u-2", "assistant", "Sure", nil) +
				line(s, "u-3", "user", "You are a helper. Look it up.", M{"isSidechain": true}) + line(s, "u-4", "assistant", "Looked it up.", M{"isSidechain": true})
		}
		w.MustWrite("home/.claude/projects/-work-alpha/s1.jsonl", shared("s1"))
		w.MustWrite("home/.claude/projects/-work-alpha/s2.jsonl", shared("s2")+line("s2", "u-5", "user", "Another way", nil)+line("s2", "u-6", "assistant", "Yes", nil))
		s := d.Call("import.scan", M{})
		r := d.Call("import.run", M{"candidateIds": L{s.Str("candidates.0.id"), s.Str("candidates.1.id")}})
		for i, name := range []string{"first", "second"} {
			id := r.Str(fmt.Sprintf("threadIds.%d", i))
			d.CallAs(name, "thread.get", M{"id": id})
			messages(d, id, name)
		}
	})

	addSlow("bugs/64-edit-in-the-middle", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		id := providerThread(d, "claude", "sonnet", "Versions", M{"projectId": p.Str("id"), "worktreeMode": "worktree"}).Str("id")
		first := say(d, id, "First question [tool]").Str("message.id")
		say(d, id, "Second question")
		say(d, id, "Third question")
		messages(d, id, "three questions")
		e := c.CallAs("the first", "message.edit", M{"threadId": id, "messageId": first, "text": "Better first question"})
		settle(d, id)
		messages(d, id, "after the edit")
		say(d, id, "Asked after the edit")
		now := messages(d, id, "going on from there")
		edited := e.Str("message.id")
		for i := range now.Len("messages") {
			if now.Int(fmt.Sprintf("messages.%d.versionCount", i)) > 1 {
				edited = now.Str(fmt.Sprintf("messages.%d.id", i))
			}
		}
		for _, v := range []int{1, 2, 1} {
			c.CallAs(fmt.Sprint("to version ", v), "message.switchVersion", M{"threadId": id, "messageId": edited, "version": v})
			messages(d, id, fmt.Sprint("version ", v))
		}
		say(d, id, "Asked in version 1")
		messages(d, id, "going on in version 1")
		c.CallAs("[gate:run]", "message.send", M{"threadId": id, "text": "[gate:run] hold"})
		w.WaitFake("claude", "[gate:run]")
		sleep(200)
		c.CallAs("while a turn runs", "message.switchVersion", M{"threadId": id, "messageId": edited, "version": 2})
		openGate(w, "run")
		settle(d, id)
		messages(d, id, "after the turn")
		d.Restart()
		messages(d, id, "after a restart")
		// Another provider is told the version that is shown.
		d.CallAs("another provider", "message.send", M{"threadId": id, "text": "What did I ask?", "providerId": "codex", "modelId": "gpt-6-codex"})
		settle(d, id)
		told, _ := json.Marshal(w.FakeSessions("codex"))
		has := M{}
		for _, text := range []string{"First question [tool]", "Better first question", "Second question", "Asked after the edit", "Asked in version 1"} {
			has[text] = strings.Contains(string(told), text)
		}
		w.Record("driver", "what the other provider is told of", has)
	})

	add("bugs/65-files-and-retry", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		pic := attach(d, "pixel.png", "image/png", string(pngPixel))
		id := providerThread(d, "claude", "sonnet", "Pictures", nil).Str("id")
		q := c.CallAs("with a picture", "message.send", M{"threadId": id, "text": "What is wrong here?", "attachmentIds": L{pic}}).Str("message.id")
		settle(d, id)
		say(d, id, "Another question")
		m := messages(d, id, "two questions")
		c.CallAs("the first answer", "message.retry", M{"threadId": id, "messageId": m.Str("messages.1.id")})
		settle(d, id)
		messages(d, id, "after the retry")
		c.CallAs("the text alone", "message.edit", M{"threadId": id, "messageId": q, "text": "What is wrong in this picture?"})
		settle(d, id)
		messages(d, id, "after the edit")
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
	})

	add("bugs/66-fork-of-a-running-turn", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		id := providerThread(d, "claude", "sonnet", "Writes", nil).Str("id")
		say(d, id, "Before")
		s := c.Stream("thread", "subscribe.thread", M{"threadId": id})
		c.CallAs("[gate:fork]", "message.send", M{"threadId": id, "text": "[gate:fork] hold"})
		s.UntilDelta("text_delta", 1)
		sleep(300)
		f := c.CallAs("while it writes", "thread.fork", M{"threadId": id, "title": "Fork"}).Str("id")
		messages(d, f, "of the fork")
		openGate(w, "fork")
		settle(d, id)
		messages(d, f, "of the fork, after the turn")
		d.Restart()
		messages(d, f, "of the fork, after a restart")
	})

	add("bugs/68-codes", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		_, q := repoProject(w, d, "beta")
		c.CallAs("code", "project.update", M{"id": p.Str("id"), "code": "APP"})
		c.CallAs("same code", "project.update", M{"id": q.Str("id"), "code": "APP"})
		make := func(title, project string) string {
			return d.CallAs(title, "thread.create", M{"title": title, "projectId": project, "worktreeMode": "checkout"}).Str("id")
		}
		one := make("one", p.Str("id"))
		make("two", p.Str("id"))
		make("three", p.Str("id"))
		c.CallAs("the first", "thread.delete", M{"id": one})
		make("after a deletion", p.Str("id"))
		make("in the other project", q.Str("id"))
		c.CallAs("in the end", "thread.list", M{})
	})

	addSlow("bugs/69-deleted-thread", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		run := func(title string) string {
			id := providerThread(d, "claude", "sonnet", title, M{"projectId": p.Str("id"), "worktreeMode": "worktree"}).Str("id")
			d.CallAs(title, "project.envSet", M{"scope": "thread", "scopeId": id, "key": "TOKEN", "value": "made-up-" + title, "secret": true})
			say(d, id, "[tool] for "+title)
			d.WaitEffects()
			return id
		}
		gone, kept := run("deleted"), run("kept")
		w.Record("files", "that name the thread before", mentions(d.DataDir, gone))
		d.CallAs("deleted", "thread.delete", M{"id": gone})
		sleep(500)
		d.WaitEffects()
		w.Record("files", "that name the deleted thread", mentions(d.DataDir, gone))
		w.Record("files", "that hold its secret", mentions(d.DataDir, "made-up-deleted"))
		c.CallAs("deleted", "project.envList", M{"scope": "thread", "scopeId": gone, "reveal": true})
		c.CallAs("kept", "project.envList", M{"scope": "thread", "scopeId": kept, "reveal": true})
		messages(d, kept, "kept")
		d.Restart()
		say(d, kept, "Still here?")
		d.Stop()
		w.Record("files", "that name the deleted thread after a restart", mentions(d.DataDir, gone))
	})

	add("bugs/70-same-moment", func(w *World) {
		oldDatabase(w, "data", 14, func(in func(string, M)) {
			in("threads", dated(1, M{"id": "t1", "title": "Imported", "provider_id": "claude", "model_id": "sonnet"}))
			in("runs", M{"id": "r1", "thread_id": "t1", "ordinal": 1, "provider_id": "claude", "model_id": "sonnet", "status": "completed", "started_at": at(1), "completed_at": at(2)})
			for i := range 5 {
				in("messages", dated(1, M{"id": fmt.Sprint("m", i), "thread_id": "t1", "run_id": "r1", "role": []string{"user", "assistant"}[i%2], "text": fmt.Sprint("Text ", i)}))
			}
		})
		d := w.Daemon("data")
		d.WaitProbed() // it counts in highSeq
		before := ""
		for i := range 4 {
			q := M{"threadId": "t1", "limit": 2}
			if before != "" {
				q["beforeId"] = before
			}
			r := d.CallAs(fmt.Sprint("page ", i+1), "message.list", q)
			if r.Len("messages") > 0 {
				before = r.Str("messages.0.id")
			}
		}
	})

	add("bugs/73-unreadable-host-id", func(w *World) {
		d := w.Daemon("data")
		d.Stop()
		file := d.DataDir + "/host-id"
		id := readFile(file)
		_ = os.Chmod(file, 0)
		d.Launch()
		d.Poll(3*second, func() bool { return strings.Contains(d.Output(), "\n") })
		w.Record("daemon start", "with a host ID it can't read", M{"running": d.Ending() == "running", "says": strings.Contains(d.Output(), "host-id")})
		d.Stop()
		_ = os.Chmod(file, 0o600)
		w.Record("tokens", "the host ID afterwards", M{"same": readFile(file) == id})
		w.MustWrite("data/host-id", "")
		d.Launch()
		w.Record("daemon start", "with an empty one", M{"state": d.Ending(), "new": strings.TrimSpace(readFile(file)) != ""})
	})

	add("bugs/74-skill-updates", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		src := w.Repo("skills")
		skill := func(name, text string) {
			w.MustWrite("work/skills/skills/"+name+"/SKILL.md", "---\nname: "+name+"\ndescription: "+text+"\n---\n"+text+".\n")
		}
		push := func(first bool) {
			w.Git(src, "add", "-A")
			w.Git(src, "commit", "-q", "-m", "Skills")
			w.Git(src, "rev-parse", "HEAD")
			if first {
				w.Remote(src, "octo/skills")
			} else {
				w.Git(src, "push", "-q", "origin", "main")
			}
		}
		names := []string{"changed", "removed", "plain"}
		for _, n := range names {
			skill(n, "First")
		}
		skill("mine", "From the repository")
		push(true)
		home := "home/.agents/skills/"
		w.MustWrite(home+"mine/SKILL.md", "---\nname: mine\ndescription: Written here\n---\nWritten here.\n")
		for _, n := range names {
			c.CallAs(n, "skill.install", M{"source": "octo/skills", "skillId": n, "scope": "global"})
		}
		c.CallAs("over one the user wrote", "skill.install", M{"source": "octo/skills", "skillId": "mine", "scope": "global"})
		w.MustWrite(home+"changed/SKILL.md", "---\nname: changed\ndescription: By hand\n---\nBy hand.\n")
		w.MustWrite(home+"changed/notes.txt", "mine\n")
		_ = os.RemoveAll(w.Path(home + "removed"))
		for _, n := range names {
			skill(n, "Second")
		}
		push(false)
		state := func(label string) {
			out := M{"notes": readFile(w.Path(home + "changed/notes.txt"))}
			for _, n := range append([]string{"mine"}, names...) {
				_, text, _ := strings.Cut(readFile(w.Path(home+n+"/SKILL.md")), "description: ")
				out[n], _, _ = strings.Cut(text, "\n")
			}
			w.Record("files", label, out)
		}
		state("before the update")
		c.CallAs("all", "skill.checkUpdates", M{"scope": "global"})
		c.CallAs("all", "skill.update", M{"scope": "global"})
		state("after the update")
		c.CallAs("the changed one by name", "skill.update", M{"scope": "global", "names": L{"changed"}})
		state("after naming the changed one")
	})

	add("bugs/75-where-a-skill-was", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		src := w.Repo("whole")
		text := func(s string) string {
			return "---\nname: Whole Thing!\ndescription: " + s + "\n---\n" + s + ".\n"
		}
		w.MustWrite("work/whole/SKILL.md", text("First"))
		w.Git(src, "add", "-A")
		w.Git(src, "commit", "-q", "-m", "One skill")
		w.Git(src, "rev-parse", "HEAD")
		w.Remote(src, "octo/whole")
		c.CallAs("a repository that is a skill", "skill.install", M{"source": "octo/whole", "scope": "global"})
		w.MustWrite("work/whole/SKILL.md", text("Second"))
		w.Git(src, "commit", "-q", "-am", "Better")
		w.Git(src, "rev-parse", "HEAD")
		w.Git(src, "push", "-q", "origin", "main")
		c.CallAs("a repository that is a skill", "skill.checkUpdates", M{"scope": "global"})
		c.CallAs("a repository that is a skill", "skill.update", M{"scope": "global"})
		c.CallAs("afterwards", "skill.list", M{"scope": "global"})
	})

	add("bugs/76-stray-words", func(w *World) {
		// Every command has a folder of this world to fall back on, so that
		// the original stops nothing else.
		d, other := w.Daemon("data"), w.Daemon("other")
		w.Setenv("NOVA_DATA_DIR", other.DataDir)
		run := func(label string, args ...string) {
			r := exitAndText(w, args...)
			r["running"] = M{"named": d.Ending(), "other": other.Ending()}
			w.Record("daemon exit", label, r)
		}
		run("status, the word last", "status", "--data-dir", d.DataDir, "dev")
		run("status, before --json", "status", "--data-dir", d.DataDir, "dev", "--json")
		run("pair", "pair", "--data-dir", d.DataDir, "dev")
		run("daemon", "daemon", "--data-dir", d.DataDir, "--port", "0", "stop")
		code, out, text := w.Run("stop", "dev", "--data-dir", d.DataDir)
		other.WaitExit(8 * time.Second)
		w.Record("daemon exit", "stop, the word first", M{"exit": code, "stdout": out, "stderr": strings.TrimPrefix(strings.TrimPrefix(text, "nova: "), "novad: "), "named": d.Ending() == "running", "other": other.Ending() == "running"})
	})

	// Codex and Antigravity number what they ask from the start in every process.
	for _, p := range providers {
		add("bugs/223-same-number-"+p.id, func(w *World) {
			d := w.Daemon("data")
			thread := func(title string) string {
				return providerThread(d, p.id, p.model, title, M{"permissionMode": "supervised"}).Str("id")
			}
			ask := func(label, id string) string {
				d.Full().CallAs(label+" asks", "message.send", M{"threadId": id, "text": "[ask] " + label})
				w.WaitFake(fakeOf[p.id], "[ask] "+label)
				// The original never shows some of these, so this can't wait for good.
				for range 60 {
					if d.Peek("thread.get", M{"id": id}).Get("status") == "waiting" {
						break
					}
					sleep(50)
				}
				card, _ := d.Full().CallAs(label+" asks", "request.list", M{"threadId": id, "status": "pending"}).Get("requests.0.id").(string)
				return card
			}
			// Where no card came, the turn would wait for good.
			answer := func(label, id, card, decision string) {
				if card == "" {
					card = "no card"
				}
				r := d.Full().CallAs(label+" is answered", "request.resolve", M{"id": card, "resolution": M{"decision": decision}})
				if r.Err() != "" { // not a step of its own: the port has nothing to stop
					d.Peek("thread.stop", M{"threadId": id})
				}
				d.WaitThread(id, "idle")
				messages(d, id, label+" in the end")
			}
			first, second := thread("First"), thread("Second")
			answer("first", first, ask("first", first), "allow")
			answer("second", second, ask("second", second), "allow")
			if p.id != "codex" {
				return
			}
			d.WaitQuiet()
			d.Restart()
			answer("first after a restart", first, ask("first after a restart", first), "allow")
			one, two := thread("One"), thread("Two")
			cardOne, cardTwo := ask("one of two", one), ask("the other", two)
			answer("the other", two, cardTwo, "deny")
			answer("one of two", one, cardOne, "allow")
		})
	}

	// Agents may name their calls alike in every process, and the fakes do.
	for _, p := range providers {
		add("bugs/283-calls-named-alike-"+p.id, func(w *World) {
			d := w.Daemon("data")
			ids := map[string]string{}
			for _, title := range []string{"first", "second"} {
				ids[title] = providerThread(d, p.id, p.model, title, nil).Str("id")
				say(d, ids[title], "[tool] "+title)
			}
			for _, title := range []string{"first", "second"} {
				m := messages(d, ids[title], title+" in the end")
				item, _ := m.Get("turnItems.0.id").(string)
				if item == "" {
					item = "no item" // the original lost the second one's
				}
				d.Full().CallAs(title+" in the end", "thread.readToolOutput", M{"threadId": ids[title], "itemId": item})
			}
		})
	}

	add("bugs/122-comment-on-a-file", func(w *World) {
		d := w.Daemon("data")
		dir, p := repoProject(w, d, "alpha")
		w.Remote(dir, "octo/alpha")
		w.MustWrite("gh.json", ghState)
		c := d.Full()
		say := func(label string, more M) {
			more["repoPath"], more["number"], more["body"] = dir, 7, "About "+label
			c.CallAs(label, "pr.comment", more)
		}
		say("the file", M{"path": "src/main.go"})
		say("a line", M{"path": "src/main.go", "line": 2})
		say("a removed line", M{"path": "src/main.go", "line": 1, "side": "LEFT"})
		say("a line that isn't in the diff", M{"path": "src/main.go", "line": 900})
		say("a line of no file", M{"line": 2})
		say("nothing in particular", M{})
		t := d.Call("thread.create", M{"title": "Reviewer", "projectId": p.Str("id"), "worktreeMode": "checkout"})
		m := d.MCP(t.Str("id"), p.Str("id"), nil)
		m.Tool("pr_comment", M{"number": 7, "body": "From a tool", "path": "src/main.go", "line": 2, "side": "RIGHT"})
		c.CallAs("in the end", "pr.comments", M{"repoPath": dir, "number": 7})
		w.Record("gh calls", "arguments sent to gh", w.FakeCalls("gh"))
	})

	for _, bin := range []string{"nova", "novad"} {
		addFor(bin, "bugs/278-"+bin+"-arguments", func(w *World) {
			d := w.Daemon("data")
			run := func(label string, args ...string) { w.CLI(bin+" "+args[0], opts{Label: label}, args...) }
			for _, c := range []string{"daemon", "stop", "pair", "mcp", "browser-mcp"} {
				run("help of "+c, c, "--help")
			}
			run("half a second", "pair", "--data-dir", d.DataDir, "--ttl", "500ms")
			// NOVA_DATA_DIR stands for the user's own, and nothing is there.
			w.Setenv("NOVA_DATA_DIR", w.Path("own"))
			run("an empty folder", "stop", "--data-dir", "")
			run("an empty folder", "status", "--data-dir=")
			run("an empty folder", "pool", "status", "--data-dir", "")
		})
	}

	addFor("nova", "bugs/281-hubs", func(w *World) {
		d, data := w.Daemon("remote"), w.Path("client")
		run := func(label string, args ...string) {
			w.CLI("nova hub "+args[0], opts{Label: label, Env: map[string]string{"TOK": d.Token(false)}}, append(append([]string{"hub"}, args...), "--data-dir", data)...)
		}
		run("active", "add", d.URL, "--token-env", "TOK", "--name", "My", "--use")
		run("again", "add", d.URL, "--token-env", "TOK", "--json")
		run("a name in two words", "remove", "My", "server")
		run("a word too many", "use", "local", "extra")
		run("afterwards", "list")
	})
}
