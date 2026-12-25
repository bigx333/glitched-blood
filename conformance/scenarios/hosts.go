package scenarios

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"nova-conformance/internal/harness"
)

func init() {
	add("hosts/pairing", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		redeem := func(label, body string, h map[string]string) *harness.Res {
			if h == nil {
				h = map[string]string{"Content-Type": "application/json"}
			}
			return d.HTTP("POST /api/pair/redeem", "/api/pair/redeem", harness.HTTPOpts{Label: label, Header: h, Body: body, Headers: []string{"Retry-After"}})
		}
		p := d.Call("host.pairCreate", M{"label": "Phone", "ttlSeconds": 300})
		d.HTTP("GET /healthz", "/healthz", harness.HTTPOpts{Label: "in pairing mode"})
		c.CallAs("too long", "host.pairCreate", M{"ttlSeconds": 999999999})
		redeem("wrong content type", "{}", map[string]string{"Content-Type": "text/plain"})
		redeem("not json", "{", nil)
		redeem("no code", "{}", nil)
		redeem("unknown code", `{"code":"NOVA-AAAA-AAAA"}`, nil)
		r := redeem("lower case with spaces", `{"code":" `+strings.ToLower(p.Str("code"))+` ","label":"My phone"}`, nil)
		tok := r.Str("token")
		w.Hide(tok, "PAIRED-TOKEN")
		redeem("used code", `{"code":"`+p.Str("code")+`"}`, nil)
		paired := d.Dial(tok)
		paired.CallAs("paired client", "tag.create", M{"name": "from the phone"})
		q := c.CallAs("to revoke", "host.pairCreate", M{})
		d.Call("host.pairRevoke", nil)
		c.CallAs("nothing left", "host.pairRevoke", nil)
		redeem("revoked code", `{"code":"`+q.Str("code")+`"}`, nil)
		s := c.CallAs("for rpc", "host.pairCreate", M{})
		rr := d.Call("host.pairRedeem", M{"code": s.Str("code"), "label": "Laptop"})
		w.Hide(rr.Str("token"), "RPC-TOKEN")
		c.CallAs("used", "host.pairRedeem", M{"code": s.Str("code")})
		c.CallAs("unknown", "host.pairRedeem", M{"code": "NOVA-BBBB-BBBB"})
		d.Agent().CallAs("agent", "host.pairCreate", M{})
		x := c.CallAs("short lived", "host.pairCreate", M{"ttlSeconds": 1})
		sleep(1100)
		redeem("expired code", `{"code":"`+x.Str("code")+`"}`, nil)
		for range 6 {
			redeem("until limited", `{"code":"NOVA-CCCC-CCCC"}`, nil)
		}
		paired.Close()
		// Paired tokens survive a restart, the local ones do not.
		old := d.Token(false)
		d.Restart()
		again := d.Dial(tok)
		again.CallAs("paired client after restart", "tag.list", nil)
		again.Close()
		stale := d.Dial(old)
		stale.CallAs("old local token", "tag.list", nil).Loose("err.message")
	})

	add("hosts/registry", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		d.Call("host.list", M{})
		d.Call("host.get", M{"id": "local"})
		a := d.Call("host.add", M{"name": "Box", "transport": "direct", "address": "http://127.0.0.1:1", "token": "sekret-token-value", "extraHeaders": M{"X-A": "1"}, "enabled": false})
		id := a.Str("id")
		c.CallAs("no name", "host.add", M{"transport": "direct", "address": "http://127.0.0.1:1", "enabled": false})
		c.CallAs("bad transport", "host.add", M{"name": "x", "transport": "pigeon", "address": "http://127.0.0.1:1"})
		c.CallAs("no address", "host.add", M{"name": "x", "transport": "direct"})
		c.CallAs("bad url", "host.add", M{"name": "x", "transport": "direct", "address": "::::"}).Loose("err.message")
		c.CallAs("plaintext against tls", "host.add", M{"name": "x", "transport": "direct", "address": "http://127.0.0.1:1", "tlsRequired": true})
		s := c.CallAs("ssh", "host.add", M{"name": "Shell", "transport": "ssh", "ssh": M{"target": "me@box", "port": 2222}, "enabled": false})
		c.CallAs("ssh option injection", "host.add", M{"name": "Bad", "transport": "ssh", "ssh": M{"target": "-oProxyCommand=touch x"}})
		c.CallAs("by name", "host.get", M{"name": "Box"})
		c.CallAs("missing", "host.get", M{"id": "missing"})
		d.Call("host.update", M{"id": id, "name": "Box 2", "address": "http://127.0.0.1:2"})
		c.CallAs("missing", "host.update", M{"id": "missing", "name": "x"})
		c.CallAs("local", "host.update", M{"id": "local", "name": "Renamed"})
		c.CallAs("without disabled", "host.list", M{})
		c.CallAs("with disabled", "host.list", M{"includeDisabled": true})
		c.CallAs("machines", "host.list", M{"kind": "machine", "includeDisabled": true})
		d.Agent().CallAs("agent", "host.list", M{"includeDisabled": true})
		c.CallAs("local", "host.test", M{"id": "local"})
		c.CallAs("unreachable", "host.test", M{"transport": "direct", "address": "http://127.0.0.1:1"}).Loose("err.message", "ok.error")
		c.CallAs("missing", "host.test", M{"id": "missing"})
		c.CallAs("disabled", "host.connect", M{"id": id})
		c.CallAs("missing", "host.connect", M{"id": "missing"})
		d.Call("host.disconnect", M{"id": id})
		c.CallAs("disabled host", "thread.list", M{"hostId": id}).Loose("err.message")
		d.Call("host.remove", M{"id": id})
		c.CallAs("missing", "host.remove", M{"id": "missing"})
		c.CallAs("local", "host.remove", M{"id": "local"})
		c.CallAs("ssh", "host.remove", M{"id": s.Str("id")})
		c.CallAs("stopped", "host.discoverTailscale", M{})
		w.MustWrite("tailscale.json", `{"BackendState":"Running","Self":{"DNSName":"me.tail.ts.net.","HostName":"me","TailscaleIPs":["100.64.0.1"],"Online":true},"Peer":{"a":{"DNSName":"box.tail.ts.net.","HostName":"box","OS":"linux","TailscaleIPs":["100.64.0.2"],"Online":true},"b":{"DNSName":"off.tail.ts.net.","HostName":"off","OS":"macOS","TailscaleIPs":["100.64.0.3"],"Online":false}}}`)
		c.CallAs("running", "host.discoverTailscale", M{})
		w.Record("files", "secrets", d.Files("host-secrets.json"))
	})

	addSlow("hosts/federation", func(w *World) {
		hub := w.Daemon("hub")
		far := w.Daemon("far")
		c := hub.Full()
		_, fp := repoProject(w, far, "remote-repo")
		ft := far.Full().CallAs("on the far host", "thread.create", M{"title": "Far thread", "projectId": fp.Str("id"), "worktreeMode": "worktree", "providerId": "claude", "modelId": "sonnet"})
		code := far.Call("host.pairCreate", M{})
		h := hub.Call("host.pairRedeem", M{"code": code.Str("code"), "address": far.URL, "name": "Far"})
		w.Hide(h.Str("token"), "FAR-TOKEN")
		id := h.Str("hostId")
		c.CallAs("again", "host.pairRedeem", M{"code": code.Str("code"), "address": far.URL}).Loose("err.message")
		c.CallAs("far", "host.test", M{"id": id})
		hub.Call("host.connect", M{"id": id})
		c.CallAs("connected", "host.list", M{})
		ev := c.Stream("hub events", "subscribe.events", nil)
		for _, m := range []string{"project.list", "thread.list", "provider.list", "terminal.list", "worktree.list", "request.list"} {
			c.CallAs("everywhere", m, M{})
			c.CallAs("far only", m, M{"hostId": id})
		}
		tid := ft.Str("id")
		c.CallAs("far thread", "thread.get", M{"id": tid})
		say(hub, tid, "Hello over there [tool]")
		far.WaitQuiet()
		messages(hub, tid, "far thread")
		s := c.Stream("far thread", "subscribe.thread", M{"threadId": tid})
		sleep(300)
		say(hub, tid, "Once more")
		far.WaitQuiet()
		s.UntilDelta("run_end", 1)
		s.Quiet(150 * ms).RecordWith(kindsSeen)
		c.CallAs("far", "git.status", M{"threadId": tid})
		c.CallAs("far", "fs.list", M{"hostId": id, "rootPath": ft.Str("worktreePath")})
		c.CallAs("far", "fs.write", M{"hostId": id, "rootPath": ft.Str("worktreePath"), "relPath": "far.txt", "content": "far\n"})
		c.CallAs("far", "search.files", M{"hostId": id, "rootPath": ft.Str("worktreePath"), "query": "far"})
		c.CallAs("far", "project.browseDirs", M{"hostId": id, "path": w.Path("work")})
		term := c.CallAs("far", "terminal.create", M{"hostId": id, "cwd": w.Path("work"), "shell": "/bin/sh", "env": M{"PS1": "", "ENV": ""}})
		ts := c.Stream("far terminal", "terminal.attach", M{"terminalId": term.Str("id")})
		c.CallAs("far", "terminal.write", M{"terminalId": term.Str("id"), "dataBase64": b64("echo far-$((40+2))\n")})
		w.Record("terminal output", "over the link", ts.Until(6*second, func(it []any) bool { return strings.Contains(output(it), "far-42") }))
		c.CallAs("far", "terminal.close", M{"id": term.Str("id")})
		c.CallAs("make a thread there", "thread.create", M{"hostId": id, "title": "Made from the hub", "projectId": fp.Str("id"), "worktreeMode": "checkout"})
		c.CallAs("far", "provider.models", M{"hostId": id, "providerId": "codex"})
		// Move a thread from the hub to the far host.
		// Both have the same repository, as two clones of one remote would.
		w.Remote(w.Path("work/remote-repo"), "octo/shared")
		w.Git(w.Path("work"), "clone", "-q", w.Path("remotes/octo/shared.git"), "hub-clone")
		w.Git(w.Path("work/hub-clone"), "remote", "set-url", "origin", "git@github.com:octo/shared.git")
		hp := c.CallAs("same repository", "project.create", M{"name": "shared", "rootPath": w.Path("work/hub-clone")})
		mv := c.CallAs("to move", "thread.create", M{"title": "Moves", "projectId": hp.Str("id"), "worktreeMode": "worktree", "providerId": "claude", "modelId": "sonnet"})
		say(hub, mv.Str("id"), "[tool] before the move")
		m := hub.Call("thread.moveHost", M{"threadId": mv.Str("id"), "targetHostId": id, "targetProjectId": fp.Str("id"), "worktreeMode": "worktree", "includeDirtyPatch": true, "includeUnpushed": true}).Loose("err.message", "ok.warnings")
		if m.Err() == "" {
			messages(hub, m.Str("targetThread.id"), "moved")
		}
		far.WaitQuiet()
		c.CallAs("source after the move", "thread.get", M{"id": mv.Str("id")})
		c.CallAs("missing thread", "thread.moveHost", M{"threadId": "missing", "targetHostId": id})
		c.CallAs("missing host", "thread.moveHost", M{"threadId": mv.Str("id"), "targetHostId": "missing"})
		ev.Quiet(150 * ms).RecordWith(kindsSeen)
		far.Stop()
		sleep(300)
		c.CallAs("far host is gone", "thread.list", M{"hostId": id}).Loose("err.message")
		c.CallAs("still listed", "host.get", M{"id": id}).Loose("ok.lastError", "ok.status")
		hub.Call("host.disconnect", M{"id": id}).Loose("ok.lastError", "ok.status")
		hub.Call("host.remove", M{"id": id})
	})

	add("sandbox/docker", func(w *World) {
		up := newDocker()
		url := w.Serve("DOCKER", up)
		w.Setenv("DOCKER_HOST", url)
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("sandboxes", "subscribe.events", M{"tables": L{"sandboxes", "hosts"}})
		d.Call("sandbox.providers", nil)
		d.Call("sandbox.testCredentials", M{"providerId": "docker"})
		a := d.Call("sandbox.create", M{"providerId": "docker", "name": "Dev Box", "size": "small", "image": "debian:12", "skipBootstrap": true, "env": M{"A": "1"}, "launchId": "launch-d"})
		id := a.Str("sandbox.id")
		c.CallAs("unknown provider", "sandbox.create", M{"providerId": "nope", "skipBootstrap": true})
		c.CallAs("engine error", "sandbox.create", M{"providerId": "docker", "name": "boom", "image": "explode:1", "skipBootstrap": true})
		d.Call("sandbox.list", M{})
		c.CallAs("refresh", "sandbox.list", M{"providerId": "docker", "refresh": true})
		d.Agent().CallAs("agent", "sandbox.list", M{})
		d.Call("sandbox.exec", M{"providerId": "docker", "sandboxId": id, "command": "echo hi", "cwd": "/workspace"})
		c.CallAs("argv", "sandbox.exec", M{"providerId": "docker", "sandboxId": id, "argv": L{"false"}})
		c.CallAs("no command", "sandbox.exec", M{"providerId": "docker", "sandboxId": id})
		c.CallAs("missing", "sandbox.exec", M{"providerId": "docker", "sandboxId": "missing", "command": "x"})
		d.Call("sandbox.stop", M{"providerId": "docker", "sandboxId": id})
		c.CallAs("missing", "sandbox.stop", M{"providerId": "docker", "sandboxId": "missing"})
		c.CallAs("missing", "sandbox.start", M{"providerId": "docker", "sandboxId": "missing"})
		c.CallAs("unsupported", "sandbox.fork", M{"providerId": "docker", "sandboxId": id})
		c.CallAs("unsupported", "sandbox.snapshotCreate", M{"providerId": "docker", "sandboxId": id, "name": "s"})
		c.CallAs("unsupported", "sandbox.snapshotList", M{"providerId": "docker"})
		c.CallAs("unsupported", "sandbox.snapshotDelete", M{"providerId": "docker", "name": "s"})
		c.CallAs("unsupported", "sandbox.streamUrl", M{"providerId": "docker", "sandboxId": id})
		c.CallAs("hosts", "host.list", M{"kind": "sandbox"})
		d.Call("sandbox.delete", M{"providerId": "docker", "sandboxId": id})
		d.Agent().CallAs("agent", "sandbox.delete", M{"providerId": "docker", "sandboxId": id})
		c.CallAs("after delete", "sandbox.list", M{"refresh": true})
		ev.Quiet(150 * ms).RecordWith(func(items []any) any {
			// Updates of hosts also come from the background reconnecting.
			kept := []any{}
			for _, it := range items {
				if h, _ := it.(M)["hint"].(M); h["table"] != "hosts" || h["op"] != "update" {
					kept = append(kept, it)
				}
			}
			return harness.Canonical(kept)
		})
		w.Record("upstream", "requests to the engine", up.log())
	})

	add("sandbox/boat", func(w *World) {
		up := newBoat()
		url := w.Serve("BOAT", up)
		up.base = url
		w.Setenv("BOAT_API_URL", url+"/api/v1")
		d := w.Daemon("data")
		c := d.Full()
		c.CallAs("signed out", "sandbox.providers", nil)
		c.CallAs("signed out", "sandbox.oauthStatus", M{})
		c.CallAs("signed out", "sandbox.create", M{"providerId": "boat", "name": "x"})
		c.CallAs("no email", "sandbox.oauthStart", M{"providerId": "boat"})
		o := c.CallAs("claim", "sandbox.oauthStart", M{"providerId": "boat", "mode": "claim", "email": "octo@example.com", "baseUrl": url + "/api/v1"})
		_ = o
		c.CallAs("replaced by pkce", "sandbox.oauthStart", M{"providerId": "boat", "mode": "pkce", "clientId": "cid", "redirectUri": "http://127.0.0.1:9/cb", "baseUrl": url + "/api/v1"}).Loose("ok.authUrl")
		st := d.Peek("sandbox.oauthStatus", M{})
		state := between(st.Str("authUrl"), "state=", "&")
		w.Hide(state, "OAUTH-STATE")
		c.CallAs("wrong state", "sandbox.oauthComplete", M{"providerId": "boat", "state": "nope", "code": "c"})
		d.Call("sandbox.oauthComplete", M{"providerId": "boat", "state": state, "code": "good-code"})
		c.CallAs("signed in", "sandbox.oauthStatus", M{})
		c.CallAs("test", "sandbox.testCredentials", M{"providerId": "boat"})
		a := d.Call("sandbox.create", M{"providerId": "boat", "name": "Cloud", "size": "small", "skipBootstrap": true})
		id := a.Str("sandbox.id")
		c.CallAs("refresh", "sandbox.list", M{"providerId": "boat", "refresh": true})
		c.CallAs("boat", "sandbox.exec", M{"providerId": "boat", "sandboxId": id, "command": "echo hi"})
		d.Call("sandbox.snapshotCreate", M{"providerId": "boat", "sandboxId": id, "name": "snap-a"})
		d.Call("sandbox.snapshotList", M{"providerId": "boat"})
		d.Call("sandbox.snapshotDelete", M{"providerId": "boat", "name": "snap-a"})
		d.Call("sandbox.streamUrl", M{"providerId": "boat", "sandboxId": id, "surface": "desktop"})
		c.CallAs("boat", "sandbox.stop", M{"providerId": "boat", "sandboxId": id})
		c.CallAs("boat", "sandbox.delete", M{"providerId": "boat", "sandboxId": id})
		d.Call("sandbox.oauthDisconnect", M{"providerId": "boat"})
		c.CallAs("signed out again", "sandbox.oauthStatus", M{})
		c.CallAs("base url", "sandbox.setCredentials", M{"providerId": "boat", "baseUrl": url + "/api/v1", "extra": M{"org": "acme"}})
		d.Call("sandbox.deleteCredentials", M{"providerId": "boat"})
		c.CallAs("unknown", "sandbox.setCredentials", M{"providerId": "nope", "apiKey": "x"})
		d.Agent().CallAs("agent", "sandbox.setCredentials", M{"providerId": "boat", "apiKey": "x"})
		w.Record("files", "secrets", d.Files("sandbox-secrets.json"))
		w.Record("upstream", "requests to Boat", up.log())
	})
}

func between(s, a, b string) string {
	_, s, _ = strings.Cut(s, a)
	s, _, _ = strings.Cut(s, b)
	return s
}

// kindsSeen lists which events arrived, not how many: a remote host's events
// pass through reconnecting streams.
func kindsSeen(items []any) any {
	hints, deltas := []any{}, []any{}
	for _, it := range items {
		m, _ := it.(M)
		if h, ok := m["hint"].(M); ok && h["table"] != "providers" {
			hints = append(hints, M{"table": h["table"], "op": h["op"]})
		}
		if d, ok := m["delta"].(M); ok && d["kind"] != "provider_rate_limits" {
			deltas = append(deltas, M{"kind": d["kind"]})
		}
	}
	return M{"hints": M{"$set": hints}, "async": M{"$set": deltas}}
}

// verifier matches the random PKCE verifier.
var verifier = regexp.MustCompile(`code_verifier=[\w-]{43,128}`)

// fakeAPI records requests and answers them from handle.
type fakeAPI struct {
	mu     sync.Mutex
	calls  []any
	handle func(method, path string, body M) (int, any)
	base   string
}

func (f *fakeAPI) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body M
	_ = json.Unmarshal(raw, &body)
	f.mu.Lock()
	defer f.mu.Unlock()
	entry := M{"method": r.Method, "url": r.URL.String()}
	if len(raw) > 0 {
		entry["body"] = verifier.ReplaceAllString(string(raw), "code_verifier=<verifier>")
	}
	if a := r.Header.Get("Authorization"); a != "" {
		entry["authorization"] = a
	}
	f.calls = append(f.calls, entry)
	status, res := f.handle(r.Method, r.URL.Path, body)
	if b, ok := res.([]byte); ok {
		rw.WriteHeader(status)
		_, _ = rw.Write(b)
		return
	}
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	if res != nil {
		_ = json.NewEncoder(rw).Encode(res)
	}
}

// log returns the distinct requests; status polling may repeat some.
func (f *fakeAPI) log() any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return M{"$set": append([]any(nil), f.calls...)}
}

// newDocker plays the part of the Docker engine API that novad uses.
func newDocker() *fakeAPI {
	f := &fakeAPI{}
	boxes := map[string]M{}
	n := 0
	f.handle = func(method, path string, body M) (int, any) {
		_, p, ok := strings.Cut(strings.TrimPrefix(path, "/"), "/")
		if path == "/_ping" {
			return 200, []byte("OK")
		}
		if !ok {
			return 404, M{"message": "page not found"}
		}
		parts := strings.Split(p, "/")
		switch {
		case p == "version":
			return 200, M{"Version": "29.0.0", "ApiVersion": "1.50"}
		case p == "info":
			return 200, M{"Architecture": "aarch64"}
		case p == "containers/create":
			if body["Image"] == "explode:1" {
				return 500, M{"message": "engine exploded"}
			}
			n++
			id := strings.Repeat(string(rune('a'+n)), 12)
			boxes[id] = M{"Id": id, "Name": "/dev-box", "Created": "2020-01-01T00:00:00Z", "Platform": "linux", "Image": "sha256:img", "State": M{"Status": "created"},
				"Config":          M{"Image": body["Image"], "WorkingDir": "/workspace", "Labels": body["Labels"]},
				"NetworkSettings": M{"Ports": M{}}}
			return 201, M{"Id": id, "Warnings": L{}}
		case p == "containers/json":
			out := L{}
			for id, b := range boxes {
				cfg := b["Config"].(M)
				out = append(out, M{"Id": id, "Names": L{b["Name"]}, "Image": cfg["Image"], "State": b["State"].(M)["Status"], "Labels": cfg["Labels"], "Created": 1577836800, "Ports": L{}})
			}
			return 200, out
		case parts[0] == "images":
			return 200, M{"Architecture": "arm64", "Os": "linux"}
		case parts[0] == "exec" && len(parts) == 3:
			if parts[2] == "start" {
				out := []byte("hi\n")
				hdr := make([]byte, 8)
				hdr[0] = 1
				binary.BigEndian.PutUint32(hdr[4:], uint32(len(out)))
				return 200, append(hdr, out...)
			}
			return 200, M{"Running": false, "ExitCode": map[string]int{"exec-false": 1}[parts[1]]}
		case parts[0] == "containers" && len(parts) >= 2:
			b := boxes[parts[1]]
			if b == nil {
				return 404, M{"message": "No such container: " + parts[1]}
			}
			if method == http.MethodDelete {
				delete(boxes, parts[1])
				return 204, nil
			}
			switch parts[2] {
			case "start":
				b["State"] = M{"Status": "running"}
				return 204, nil
			case "stop":
				b["State"] = M{"Status": "exited"}
				return 204, nil
			case "json":
				return 200, b
			case "exec":
				cmd, _ := json.Marshal(body["Cmd"])
				if string(cmd) == `["false"]` {
					return 201, M{"Id": "exec-false"}
				}
				return 201, M{"Id": "exec-ok"}
			}
		}
		return 404, M{"message": "page not found"}
	}
	return f
}

// newBoat plays the Boat cloud API.
func newBoat() *fakeAPI {
	f := &fakeAPI{}
	state := "ready"
	snaps := L{}
	box := func() M {
		return M{"id": "sb_1", "name": "Cloud", "state": state, "type": "small", "url": "https://sb-1.boat.example", "ip": "10.0.0.1", "createdAt": "2020-01-01T00:00:00Z", "updatedAt": "2020-01-01T00:00:00Z", "desktopAvailable": true, "labels": M{"managed-by": "nova"}}
	}
	f.handle = func(method, path string, body M) (int, any) {
		p := strings.TrimPrefix(path, "/api/v1")
		switch {
		case path == "/api/boat/agent/identity" || path == "/api/boat/agent/identity/claim":
			return 200, M{"claim_token": "claim-1", "user_code": "ABCD-EFGH", "verification_uri": f.base + "/activate", "expires_in": 600, "interval": 5}
		case path == "/api/boat/oauth2/token":
			return 200, M{"access_token": "boat-access", "refresh_token": "boat-refresh", "expires_in": 360000, "scope": "sandboxes"}
		case path == "/api/boat/oauth2/revoke":
			return 200, M{}
		case p == "/me":
			return 200, M{"ok": true, "type": "me", "user": M{"id": "u1", "login": "octo", "email": "octo@example.com", "accountStatus": "active"}}
		case p == "/sandboxes" && method == http.MethodPost:
			state = "ready"
			return 201, M{"ok": true, "type": "sandbox", "status": "ready", "sandbox": box()}
		case p == "/sandboxes":
			return 200, M{"ok": true, "sandboxes": L{box()}, "pageInfo": M{"hasMore": false, "limit": 100}}
		case p == "/saved-snapshots" && method == http.MethodPost:
			s := M{"name": body["name"], "status": "ready", "sandboxId": "sb_1", "createdAt": "2020-01-01T00:00:00Z"}
			snaps = append(snaps, s)
			return 201, M{"ok": true, "snapshot": s}
		case p == "/saved-snapshots":
			return 200, M{"ok": true, "snapshots": snaps}
		case strings.HasPrefix(p, "/saved-snapshots/"):
			if method == http.MethodDelete {
				snaps = L{}
				return 200, M{"ok": true}
			}
			if len(snaps) == 0 {
				return 404, M{"ok": false, "error": M{"code": "not_found", "message": "No such snapshot"}}
			}
			return 200, M{"ok": true, "snapshot": snaps[0]}
		case strings.HasSuffix(p, "/commands"):
			return 200, M{"ok": true, "type": "command", "success": true, "commandId": "cmd_1", "exitCode": 0, "stdout": "hi\n", "stderr": ""}
		case strings.HasSuffix(p, "/desktop"), strings.HasSuffix(p, "/browser"):
			return 200, M{"ok": true, "desktopUrl": "https://stream.boat.example/desktop", "browserUrl": "https://stream.boat.example/browser"}
		case strings.HasSuffix(p, "/host"):
			return 200, M{"ok": true, "url": "https://sb-1-8080.boat.example"}
		case strings.HasSuffix(p, "/stop"):
			state = "archived"
			return 200, M{"ok": true, "sandbox": box()}
		case strings.HasSuffix(p, "/resume"):
			state = "ready"
			return 200, M{"ok": true, "sandbox": box()}
		case strings.HasPrefix(p, "/sandboxes/"):
			if method == http.MethodDelete {
				return 200, M{"ok": true}
			}
			return 200, M{"ok": true, "type": "sandbox", "sandbox": box()}
		}
		return 404, M{"ok": false, "error": M{"code": "not_found", "message": "no route " + method + " " + path}}
	}
	return f
}

// poolUpstream plays Anthropic's and ChatGPT's APIs behind the account pool.
type poolUpstream struct {
	mu      sync.Mutex
	limited map[string]bool
	calls   []any
}

func newPoolUpstream() *poolUpstream { return &poolUpstream{limited: map[string]bool{}} }

// limit lets an access token run into its rate limit from now on.
func (p *poolUpstream) limit(token string) { p.mu.Lock(); p.limited[token] = true; p.mu.Unlock() }

func (p *poolUpstream) log() any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]any(nil), p.calls...)
}

func (p *poolUpstream) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	h := M{}
	for _, k := range []string{"Authorization", "X-Api-Key", "Anthropic-Beta", "Anthropic-Version", "Chatgpt-Account-Id", "Cookie", "X-Nova-Token"} {
		if v := r.Header.Get(k); v != "" {
			h[k] = v
		}
	}
	p.calls = append(p.calls, M{"method": r.Method, "path": r.URL.String(), "headers": h, "body": string(body)})
	out := rw.Header()
	out.Set("Content-Type", "application/json")
	out.Set("Request-Id", "req_up")
	if strings.HasPrefix(r.URL.Path, "/codex") {
		out.Set("X-Codex-Primary-Used-Percent", "25")
		out.Set("X-Codex-Primary-Window-Minutes", "300")
		out.Set("X-Codex-Primary-Reset-At", "4070908800")
		out.Set("X-Codex-Secondary-Used-Percent", "60")
		out.Set("X-Codex-Secondary-Window-Minutes", "10080")
		out.Set("X-Codex-Secondary-Reset-At", "4071340800")
		_, _ = io.WriteString(rw, `{"ok":"codex"}`)
		return
	}
	limited := p.limited[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	for k, v := range map[string]string{"5h-Utilization": "0.25", "5h-Reset": "4070908800", "5h-Status": "allowed", "7d-Utilization": "0.5", "7d-Reset": "4071340800", "7d-Status": "allowed", "Status": "allowed", "Representative-Claim": "five_hour"} {
		if limited {
			v = map[string]string{"5h-Utilization": "1", "5h-Status": "rejected", "Status": "rejected"}[k]
			if v == "" {
				continue
			}
		}
		out.Set("Anthropic-Ratelimit-Unified-"+k, v)
	}
	if limited {
		out.Set("Anthropic-Ratelimit-Unified-5h-Reset", "4070908800")
		out.Set("Retry-After", "3600")
		rw.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(rw, `{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`)
		return
	}
	_, _ = io.WriteString(rw, `{"ok":"claude"}`)
}
