package scenarios

import "nova-conformance/internal/harness"

// pair makes the daemon far a host of hub and connects them.
func pair(w *World, hub, far *harness.Daemon) (hostID string) {
	code := far.Call("host.pairCreate", M{})
	h := hub.Call("host.pairRedeem", M{"code": code.Str("code"), "address": far.URL, "name": "Far"})
	w.Hide(h.Str("token"), "FAR-TOKEN")
	hub.Call("host.connect", M{"id": h.Str("hostId")})
	return h.Str("hostId")
}

// twoClones registers one repository on both daemons, as two clones of one
// remote.
func twoClones(w *World, hub, far *harness.Daemon) (onHub, onFar *harness.Res) {
	dir, onFar := repoProject(w, far, "shared")
	w.Remote(dir, "octo/shared")
	w.Git(w.Path("work"), "clone", "-q", w.Path("remotes/octo/shared.git"), "hub-clone")
	w.Git(w.Path("work/hub-clone"), "remote", "set-url", "origin", "git@github.com:octo/shared.git")
	return hub.Call("project.create", M{"name": "shared", "rootPath": w.Path("work/hub-clone")}), onFar
}

func init() {
	addSlow("hosts/move", func(w *World) {
		hub, far := w.Daemon("hub"), w.Daemon("far")
		c := hub.Full()
		hp, fp := twoClones(w, hub, far)
		id := pair(w, hub, far)
		t := providerThread(hub, "claude", "sonnet", "Moves", M{"projectId": hp.Str("id"), "worktreeMode": "worktree"})
		tid := t.Str("id")
		c.CallAs("with todos", "thread.update", M{"id": tid, "todos": L{M{"id": "1", "title": "Go", "status": "pending"}}})
		say(hub, tid, "[tool] before the move")
		wait := func() { hub.WaitQuiet(); far.WaitQuiet(); hub.WaitEffects(); far.WaitEffects() }
		a := c.CallAs("project by repository", "thread.moveHost", M{"threadId": tid, "targetHostId": id, "includeDirtyPatch": true})
		wait()
		messages(hub, a.Str("targetThread.id"), "on the far host")
		w.Record("files", "patch", M{"notes": readFile(w.Path("work/shared/notes.txt"))})
		b := c.CallAs("other provider, own folder, archived here", "thread.moveHost", M{"threadId": tid, "targetHostId": id, "targetProjectId": fp.Str("id"), "worktreeMode": "existing_worktree", "targetPath": w.Path("work/shared"), "archiveSource": true, "providerId": "codex", "modelId": "gpt-6-codex"})
		wait()
		c.CallAs("archived", "thread.get", M{"id": tid})
		back := c.CallAs("and back", "thread.moveHost", M{"threadId": b.Str("targetThread.id"), "targetHostId": "local", "worktreeMode": "worktree", "includeDirtyPatch": true})
		wait()
		messages(hub, back.Str("targetThread.id"), "back home")
		s := c.CallAs("without a project", "thread.create", M{"title": "Loose", "providerId": "claude", "modelId": "sonnet"})
		c.CallAs("nothing to match", "thread.moveHost", M{"threadId": s.Str("id"), "targetHostId": id})
		wait()
	})

	// Every kind of call that a hub passes on to the host it names.
	add("hosts/calls", func(w *World) {
		hub, far := w.Daemon("hub"), w.Daemon("far")
		c := hub.Full()
		_, fp := twoClones(w, hub, far)
		pid := fp.Str("id")
		id := pair(w, hub, far)
		dir := w.Path("work/shared")
		on := func(m M) M { m["hostId"] = id; return m }
		in := func(m M) M { m["hostId"] = id; m["worktreePath"] = dir; return m }
		file := func(m M) M { m["hostId"] = id; m["rootPath"] = dir; return m }
		c.CallAs("", "fs.mkdir", file(M{"relPath": "docs"}))
		c.CallAs("", "fs.write", file(M{"relPath": "docs/a.md", "content": "needle\n"}))
		c.CallAs("", "fs.read", file(M{"relPath": "docs/a.md"}))
		c.CallAs("", "fs.stat", file(M{"relPath": "docs/a.md"}))
		c.CallAs("", "fs.rename", file(M{"fromPath": "docs/a.md", "toPath": "docs/b.md"}))
		c.CallAs("missing", "fs.read", file(M{"relPath": "nope"}))
		c.CallAs("outside", "fs.read", file(M{"relPath": "../../../etc/passwd"}))
		c.CallAs("", "search.content", file(M{"query": "needle"}))
		c.CallAs("", "search.global", on(M{"query": "shared"}))
		c.CallAs("", "git.status", in(M{}))
		c.CallAs("", "git.diff", in(M{"scope": "uncommitted"}))
		c.CallAs("", "git.checkout", in(M{"branch": "topic", "create": true}))
		k := c.CallAs("", "git.commit", in(M{"message": "Add docs"}))
		w.Hide(k.Str("sha"), "COMMIT")
		c.CallAs("nothing to commit", "git.commit", in(M{"message": "Again"}))
		c.CallAs("", "git.log", in(M{"limit": 2}))
		c.CallAs("", "git.push", in(M{"branch": "topic", "setUpstream": true}))
		c.CallAs("", "git.branches", in(M{}))
		w.Record("git", "pushed from the far host", w.Git(w.Path("remotes/octo/shared.git"), "log", "--format=%s", "topic"))
		c.CallAs("", "fs.delete", file(M{"relPath": "docs"}))
		c.CallAs("", "worktree.ensure", on(M{"projectId": pid, "name": "Side", "branch": "side"}))
		c.CallAs("", "project.inspectDir", on(M{"path": dir}))
		c.CallAs("", "project.findCheckouts", on(M{"repoFullName": "octo/shared"}))
		n := c.CallAs("", "project.create", on(M{"name": "made far", "rootPath": w.Repo("other")}))
		c.CallAs("made there", "project.get", M{"id": n.Str("id")})
		far.Full().CallAs("on the far host", "project.list", M{})
		c.CallAs("", "provider.capabilities", on(M{"providerId": "claude"}))
		c.CallAs("", "provider.probe", on(M{"providerId": "claude"}))
		c.CallAs("", "import.scan", on(M{}))
		c.CallAs("free port", "ports.probe", on(M{"port": 1}))
		cap := c.CallAs("", "captain.create", on(M{"title": "Far captain", "projectId": pid, "providerId": "claude", "modelId": "sonnet", "meta": M{"alias": "farcap"}}))
		c.CallAs("with the far one", "captain.list", nil)
		t := c.CallAs("", "thread.create", on(M{"title": "Far crew", "projectId": pid, "providerId": "claude", "modelId": "sonnet", "worktreeMode": "worktree"}))
		tid := t.Str("id")
		c.CallAs("", "captain.crewAdd", M{"captainId": cap.Str("id"), "threadId": tid})
		c.CallAs("", "thread.update", M{"id": tid, "title": "Renamed from the hub"})
		c.CallAs("", "thread.pin", M{"id": tid, "value": true})
		c.CallAs("", "git.branches", M{"threadId": tid})
		c.CallAs("", "terminal.list", M{"threadId": tid})
		a := c.CallAs("", "artifact.save", M{"threadId": tid, "fileName": "pixel.png", "contentBase64": b64(string(pngPixel))})
		c.CallAs("", "artifact.list", M{"threadId": tid})
		hub.HTTP("GET /api/artifacts/{threadId}/{sha256}", a.Str("artifact.apiUrl"), harness.HTTPOpts{Label: "through the hub", Token: hub.Token(false), Headers: []string{"Content-Type"}})
		c.CallAs("", "thread.archive", M{"id": tid, "value": true})
		far.Full().CallAs("on the far host", "thread.get", M{"id": tid})
		c.CallAs("unknown host", "git.status", M{"hostId": "missing", "worktreePath": dir})
		c.CallAs("agent", "fs.read", M{"hostId": id, "rootPath": dir, "relPath": "README.md"})
		hub.WaitQuiet()
		far.WaitQuiet()
	})

	// An agent on one host can't drive a thread with more rights on another host either.
	addSlow("far/42-cross-thread-permission", func(w *World) {
		hub, far := w.Daemon("hub"), w.Daemon("far")
		onHub, onFar := twoClones(w, hub, far)
		id := pair(w, hub, far)
		// A full_access thread on the far host, made through the hub.
		farThread := hub.Full().CallAs("far full thread", "thread.create", M{"hostId": id, "projectId": onFar.Str("id"), "title": "May do all", "providerId": "claude", "modelId": "sonnet", "worktreeMode": "worktree", "permissionMode": "full_access"}).Str("id")
		// A supervised thread on the hub.
		asks := providerThread(hub, "claude", "sonnet", "Must ask first", M{"projectId": onHub.Str("id"), "worktreeMode": "checkout", "permissionMode": "supervised"}).Str("id")
		a := hub.AgentOf(asks, hub.Token(false))
		// Relayed to the far host: the port refuses, the original let it run there with the full token.
		a.CallAs("message a higher thread on another host", "message.send", M{"threadId": farThread, "text": "run a command"})
		a.Close()
		hub.WaitQuiet()
		far.WaitQuiet()
	})

	// What a thread on another host may do isn't always said by its own mode: it
	// may have none, and then runs with that host's default, or one nobody knows.
	addSlow("far/42-rights-not-plain", func(w *World) {
		hub, far := w.Daemon("hub"), w.Daemon("far")
		onHub, onFar := twoClones(w, hub, far)
		id := pair(w, hub, far)
		there := func(title string, more M) string {
			for k, v := range (M{"hostId": id, "projectId": onFar.Str("id"), "title": title, "providerId": "claude", "modelId": "sonnet", "worktreeMode": "worktree"}) {
				more[k] = v
			}
			return hub.Full().CallAs(title, "thread.create", more).Str("id")
		}
		plain, none, odd := there("Nothing said", M{}), there("No mode of its own", M{}), there("A mode nobody knows", M{})
		low := there("Must ask too", M{"permissionMode": "supervised"})
		far.Full().CallAs("a mode nobody knows", "thread.update", M{"id": odd, "permissionMode": "root"})
		asks := providerThread(hub, "claude", "sonnet", "Must ask first", M{"projectId": onHub.Str("id"), "worktreeMode": "checkout", "permissionMode": "supervised"}).Str("id")
		a := hub.AgentOf(asks, hub.Token(false))
		// The port refuses all but the last, the original let them through. The first may do no more than the
		// agent, but the hub can't see that host's default.
		a.CallAs("no mode, where one must ask", "message.send", M{"threadId": plain, "text": "run a command"})
		far.WaitQuiet()
		far.Full().CallAs("everything is allowed on the far host", "settings.update", M{"patch": M{"defaultPermissions": "full_access"}})
		for _, t := range [][2]string{{"no mode of its own", none}, {"a mode nobody knows", odd}} {
			a.CallAs(t[0], "message.send", M{"threadId": t[1], "text": "run a command"})
			far.WaitQuiet()
			a.CallAs(t[0], "thread.notify", M{"threadId": t[1], "summary": "ping"})
			far.WaitQuiet()
			a.CallAs(t[0], "thread.update", M{"id": t[1], "title": "By agent"})
		}
		// Allowed by both: it may do no more than the agent.
		a.CallAs("no more rights", "message.send", M{"threadId": low, "text": "you may"})
		a.Close()
		hub.WaitQuiet()
		far.WaitQuiet()
	})

	// A subagent that works on another machine.
	addSlow("subagents/far", func(w *World) {
		hub, far := w.Daemon("hub"), w.Daemon("far")
		c := hub.Full()
		hp, fp := twoClones(w, hub, far)
		id := pair(w, hub, far)
		parent := providerThread(hub, "claude", "sonnet", "Boss", M{"projectId": hp.Str("id"), "worktreeMode": "worktree"}).Str("id")
		reports := 0
		wait := func(*harness.Res) { reports++; reported(hub, parent, reports); far.WaitQuiet() }
		a := c.CallAs("far", "subagent.draft", M{"parentThreadId": parent, "title": "Remote helper", "prompt": "[tool] help", "providerId": "claude", "modelId": "sonnet", "hostId": id, "effort": "low"})
		ref := a.Str("thread.subagent.path")
		c.CallAs("unknown host", "subagent.draft", M{"parentThreadId": parent, "title": "x", "hostId": "missing"})
		c.CallAs("not started", "subagent.message", M{"parentThreadId": parent, "ref": ref, "text": "x"})
		wait(c.CallAs("far", "subagent.start", M{"parentThreadId": parent, "ref": ref, "placement": "fresh"}))
		c.CallAs("far", "subagent.read", M{"parentThreadId": parent, "ref": ref})
		c.CallAs("far", "subagent.diff", M{"parentThreadId": parent, "ref": ref})
		wait(c.CallAs("far", "subagent.message", M{"parentThreadId": parent, "ref": ref, "text": "And more"}))
		c.CallAs("far", "subagent.list", M{"parentThreadId": parent, "tree": true})
		b := c.CallAs("in a named project", "subagent.draft", M{"parentThreadId": parent, "title": "Hanger", "prompt": "[hang]", "providerId": "claude", "modelId": "sonnet", "hostId": id, "projectId": fp.Str("id")})
		bref := b.Str("thread.subagent.path")
		c.CallAs("shared", "subagent.start", M{"parentThreadId": parent, "ref": bref, "placement": "shared"})
		w.WaitFake("claude", "[hang]")
		sleep(200)
		c.CallAs("far", "subagent.stop", M{"parentThreadId": parent, "refs": L{bref}})
		far.WaitQuiet()
		// The hub hears of it when it next asks the far host.
		hub.Poll(8*second, func() bool {
			r := hub.Peek("subagent.list", M{"parentThreadId": parent, "tree": true})
			return r.Unknown() || r.Str("subagents.1.status") == "idle"
		})
		hub.WaitQuiet()
		messages(hub, parent, "the parent hears the reports")
		c.CallAs("at the end", "subagent.list", M{"parentThreadId": parent, "tree": true})
		far.Full().CallAs("on the far host", "thread.list", M{"includeSubagents": true})
	})

	add("sandbox/wake", func(w *World) {
		docker, boat := newDocker(), newBoat()
		w.Setenv("DOCKER_HOST", w.Serve("DOCKER", docker))
		url := w.Serve("BOAT", boat)
		boat.base = url
		w.Setenv("BOAT_API_URL", url+"/api/v1")
		d := w.Daemon("data")
		c := d.Full()
		a := c.CallAs("every field", "sandbox.create", M{"providerId": "docker", "name": "Dev Box", "size": "small", "image": "debian:12", "skipBootstrap": true, "labels": M{"team": "blue"}, "ttlSeconds": 3600, "autoStopIdleMs": 600000, "ephemeral": true, "repoUrl": "https://github.com/octo/alpha.git"})
		id := a.Str("sandbox.id")
		c.CallAs("environment", "sandbox.exec", M{"providerId": "docker", "sandboxId": id, "command": "env", "env": M{"A": "1"}, "timeoutSeconds": 5})
		c.CallAs("docker", "sandbox.stop", M{"hostId": a.Str("host.id")})
		c.CallAs("stopped", "sandbox.list", M{"refresh": true})
		// Setting novad up needs a Linux build of it. Why there is none is the
		// program's own affair, so the texts may differ.
		c.CallAs("docker", "sandbox.start", M{"providerId": "docker", "sandboxId": id}).Loose("err.message")
		c.CallAs("running", "sandbox.list", M{"refresh": true}).Loose("ok.sandboxes.0.lastError")
		c.CallAs("claim", "sandbox.oauthStart", M{"providerId": "boat", "mode": "pkce", "clientId": "cid", "redirectUri": "http://127.0.0.1:9/cb", "baseUrl": url + "/api/v1"}).Loose("ok.authUrl")
		state := between(d.Peek("sandbox.oauthStatus", M{}).Str("authUrl"), "state=", "&")
		w.Hide(state, "OAUTH-STATE")
		d.Call("sandbox.oauthComplete", M{"providerId": "boat", "state": state, "code": "good-code"})
		b := c.CallAs("boat", "sandbox.create", M{"providerId": "boat", "name": "Cloud", "size": "small", "skipBootstrap": true})
		bid := b.Str("sandbox.id")
		c.CallAs("boat", "sandbox.stop", M{"providerId": "boat", "sandboxId": bid})
		c.CallAs("boat", "sandbox.start", M{"providerId": "boat", "sandboxId": bid}).Loose("err.message")
		c.CallAs("every sandbox", "sandbox.list", M{}).Loose("ok.sandboxes.0.lastError", "ok.sandboxes.1.lastError")
		c.CallAs("as hosts", "host.list", M{"kind": "sandbox", "includeDisabled": true}).Loose("ok.hosts.0.lastError", "ok.hosts.1.lastError")
		c.CallAs("together with the sandbox", "host.remove", M{"id": b.Str("host.id"), "deleteSandbox": true})
		d.Restart()
		d.Full().CallAs("after restart", "sandbox.list", M{})
		w.Record("upstream", "requests to the engine", docker.log())
		w.Record("upstream", "requests to Boat", boat.log())
	})
}
