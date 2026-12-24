package scenarios

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"

	"nova-conformance/internal/fakes"
	"nova-conformance/internal/harness"
)

func init() {
	add("settings/preferences", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("settings", "subscribe.events", M{"tables": L{"preferences", "custom_themes", "notifications"}})
		d.Call("settings.get", nil)
		d.Call("settings.update", M{"patch": M{"userName": "Ada", "sidebarWidth": 312.5, "keepAwake": false, "compactAtOverrides": M{"sonnet": 1000}, "favoriteModelIds": L{"a", "b"}, "shortcuts": L{}}})
		c.CallAs("bare patch", "settings.update", M{"userEmail": "ada@example.com"})
		c.CallAs("null resets", "settings.update", M{"patch": M{"favoriteModelIds": nil, "promptSuggestions": false}})
		c.CallAs("unknown key", "settings.update", M{"patch": M{"nonsense": 1}})
		c.CallAs("wrong type", "settings.update", M{"patch": M{"sidebarWidth": "wide"}}).Loose("err.message")
		c.CallAs("not an object", "settings.update", M{"patch": 5}).Loose("err.message")
		c.CallAs("bad permission mode", "settings.update", M{"patch": M{"defaultPermissions": "root"}})
		c.CallAs("after changes", "settings.get", nil)
		d.Agent().CallAs("agent", "settings.get", nil)
		d.Call("settings.themeList", nil)
		t := d.Call("settings.themeUpsert", M{"name": "Dusk", "appearance": "dark", "tokens": M{"accent": "#abcdef"}})
		c.CallAs("change", "settings.themeUpsert", M{"id": t.Str("id"), "name": "Dusk 2", "appearance": "light", "tokens": M{}})
		c.CallAs("no name", "settings.themeUpsert", M{"appearance": "dark"})
		c.CallAs("bad appearance", "settings.themeUpsert", M{"name": "x", "appearance": "neon"})
		c.CallAs("one theme", "settings.themeList", nil)
		d.Call("settings.themeDelete", M{"id": t.Str("id")})
		c.CallAs("missing", "settings.themeDelete", M{"id": "missing"})
		c.CallAs("missing", "settings.notificationMarkRead", M{"id": "missing"})
		c.CallAs("all", "settings.notificationMarkRead", M{"all": true})
		c.CallAs("after reading", "settings.notificationList", M{"unreadOnly": true})
		ev.Quiet(100 * ms).Record()
	})

	add("skills/local", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		w.MustWrite("work/alpha/.claude/skills/deploy/SKILL.md", "---\nname: deploy\ndescription: Ship it\nglobs: \"*.go, *.md\"\nalwaysApply: true\n---\nRun the script.\n")
		w.MustWrite("work/alpha/.claude/skills/broken/SKILL.md", "no front matter\n")
		d.Call("skill.list", M{})
		c.CallAs("project", "skill.list", M{"projectId": p.Str("id")})
		a := d.Call("skill.save", M{"name": "Tidy Up", "description": "Clean", "scope": "global", "content": "Tidy.", "globs": L{"*.go"}})
		c.CallAs("project scope", "skill.save", M{"name": "local", "scope": "project", "projectId": p.Str("id"), "content": "Local."})
		c.CallAs("no name", "skill.save", M{"scope": "global", "content": "x"})
		c.CallAs("escaping name", "skill.save", M{"name": "../../x", "scope": "global", "content": "x"})
		c.CallAs("project scope without project", "skill.save", M{"name": "x", "scope": "project", "content": "x"})
		d.Call("skill.get", M{"id": a.Str("id")})
		c.CallAs("missing", "skill.get", M{"id": "missing"})
		d.Call("skill.toggle", M{"id": a.Str("id"), "enabled": false})
		c.CallAs("missing", "skill.toggle", M{"id": "missing", "enabled": true})
		d.Agent().CallAs("agent", "skill.list", M{"scope": "global"})
		d.Call("skill.delete", M{"id": a.Str("id")})
		c.CallAs("missing", "skill.delete", M{"id": "missing"})
		c.CallAs("after delete", "skill.list", M{"projectId": p.Str("id")})
		_ = dir
	})

	add("skills/registry", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		src := w.Repo("skills")
		w.MustWrite("work/skills/skills/lint/SKILL.md", "---\nname: lint\ndescription: Lint things\n---\nLint.\n")
		w.MustWrite("work/skills/skills/lint/extra.sh", "echo hi\n")
		w.Git(src, "add", "-A")
		w.Git(src, "commit", "-q", "-m", "Skill")
		w.Git(src, "rev-parse", "HEAD")
		w.Remote(src, "octo/skills")
		d.Call("skill.install", M{"source": "octo/skills", "skillId": "lint", "scope": "global"})
		c.CallAs("again", "skill.install", M{"source": "octo/skills", "skillId": "lint", "scope": "global"})
		c.CallAs("ambiguous or root", "skill.install", M{"source": "octo/skills", "scope": "global"})
		c.CallAs("missing skill", "skill.install", M{"source": "octo/skills", "skillId": "nope", "scope": "global"})
		c.CallAs("bad source", "skill.install", M{"source": "../../etc", "skillId": "x"})
		c.CallAs("missing repository", "skill.install", M{"source": "octo/none", "skillId": "x"}).Loose("err.message")
		d.Call("skill.checkUpdates", M{"scope": "global"})
		w.MustWrite("work/skills/skills/lint/SKILL.md", "---\nname: lint\ndescription: Lint more\n---\nLint more.\n")
		w.Git(src, "commit", "-q", "-am", "Better")
		w.Git(src, "rev-parse", "HEAD")
		w.Git(src, "push", "-q", "origin", "main")
		c.CallAs("behind", "skill.checkUpdates", M{"scope": "global"})
		d.Call("skill.update", M{"scope": "global"})
		c.CallAs("up to date", "skill.update", M{"scope": "global", "names": L{"lint"}})
		c.CallAs("unknown name", "skill.update", M{"scope": "global", "names": L{"nope"}})
		c.CallAs("installed", "skill.list", M{})
		c.CallAs("offline", "skill.search", M{"query": "lint"}).Loose("err.message")
	})

	add("mcp/servers", func(w *World) {
		var mu sync.Mutex
		url := w.Serve("MCP", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			mu.Lock()
			a := fakes.MCPAnswer(m, " via http "+r.Header.Get("X-Key"))
			mu.Unlock()
			if a == nil {
				rw.WriteHeader(http.StatusAccepted)
				return
			}
			rw.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(rw).Encode(a)
		}))
		d := w.Daemon("data")
		c := d.Full()
		d.Call("mcp.list", nil)
		a := d.Call("mcp.upsert", M{"name": "fake", "scope": "global", "transport": "stdio", "command": w.Path("bin/mcp-fake"), "env": M{"FAKE_SUFFIX": "!"}, "enabled": true})
		id := a.Str("id")
		h := c.CallAs("http", "mcp.upsert", M{"name": "web", "scope": "global", "transport": "http", "url": url + "/mcp", "headers": M{"X-Key": "k1"}, "enabled": true})
		b := c.CallAs("broken", "mcp.upsert", M{"name": "broken", "scope": "global", "transport": "stdio", "command": w.Path("bin/mcp-fake"), "args": L{"--broken"}, "enabled": true})
		c.CallAs("no name", "mcp.upsert", M{"transport": "stdio", "command": "x"})
		c.CallAs("bad transport", "mcp.upsert", M{"name": "odd", "transport": "pigeon"})
		c.CallAs("no command", "mcp.upsert", M{"name": "empty", "scope": "global", "transport": "stdio"})
		d.Call("mcp.probe", M{"id": id})
		c.CallAs("http", "mcp.probe", M{"id": h.Str("id")})
		c.CallAs("broken", "mcp.probe", M{"id": b.Str("id")}).Loose("err.message", "ok.lastError")
		d.Call("mcp.tools", M{"id": id})
		d.Call("mcp.call", M{"serverId": id, "toolName": "echo", "args": M{"text": "hi"}})
		c.CallAs("http", "mcp.call", M{"serverId": h.Str("id"), "toolName": "echo", "args": M{"text": "hi"}})
		c.CallAs("tool error", "mcp.call", M{"serverId": id, "toolName": "fail"})
		c.CallAs("missing tool", "mcp.call", M{"serverId": id, "toolName": "nope"})
		c.CallAs("missing server", "mcp.call", M{"serverId": "missing", "toolName": "echo"})
		d.Call("mcp.get", M{"id": id})
		c.CallAs("missing", "mcp.get", M{"id": "missing"})
		d.Call("mcp.toggle", M{"id": id, "enabled": false})
		c.CallAs("disabled", "mcp.call", M{"serverId": id, "toolName": "echo", "args": M{"text": "hi"}})
		// Enabled servers reach the providers through the thread's MCP config.
		t := providerThread(d, "claude", "sonnet", "Uses MCP", nil)
		say(d, t.Str("id"), "Hello")
		w.Record("mcp config", "claude", parseJSON(readFile(d.DataDir+"/mcp-configs/"+t.Str("id")+".json")))
		x := providerThread(d, "codex", "gpt-6-codex", "Uses MCP too", nil)
		say(d, x.Str("id"), "Hello")
		d.Call("mcp.list", M{})
		d.Agent().CallAs("agent", "mcp.list", M{})
		d.Call("mcp.delete", M{"id": id})
		c.CallAs("missing", "mcp.delete", M{"id": "missing"})
		d.Stop()
		w.Record("driver", "codex protocol", w.FakeSessions("codex"))
	})

	add("usage/summary", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		d.Call("usage.summary", M{"from": "2020-01-01T00:00:00Z", "to": "2099-01-01T00:00:00Z"})
		_, p := repoProject(w, d, "alpha")
		a := providerThread(d, "claude", "sonnet", "Costs", M{"projectId": p.Str("id"), "worktreeMode": "checkout"})
		b := providerThread(d, "codex", "gpt-6-codex", "Tokens", nil)
		for range 2 {
			say(d, a.Str("id"), "Spend")
			say(d, b.Str("id"), "Spend")
		}
		c.CallAs("both", "usage.summary", M{"from": "2020-01-01T00:00:00Z", "to": "2099-01-01T00:00:00Z"})
		c.CallAs("project", "usage.summary", M{"projectId": p.Str("id"), "from": "2020-01-01T00:00:00Z", "to": "2099-01-01T00:00:00Z"})
		c.CallAs("long ago", "usage.summary", M{"from": "2020-01-01T00:00:00Z", "to": "2020-02-01T00:00:00Z"})
		c.CallAs("default range", "usage.summary", M{})
		d.Agent().CallAs("agent", "usage.thread", M{"id": b.Str("id")})
		d.Agent().CallAs("agent", "usage.summary", M{})
		c.CallAs("missing", "usage.thread", M{"id": "missing"})
	})

	add("providers/catalog", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("providers", "subscribe.events", nil)
		d.Call("provider.probe", M{})
		c.CallAs("one", "provider.probe", M{"providerId": "codex"})
		c.CallAs("unknown", "provider.probe", M{"providerId": "nope"})
		d.Call("provider.list", nil)
		d.Call("provider.models", M{"providerId": "claude"})
		c.CallAs("all", "provider.models", M{})
		c.CallAs("unknown", "provider.models", M{"providerId": "nope"})
		d.Call("provider.capabilities", M{})
		d.Agent().CallAs("agent", "provider.capabilities", M{"refresh": true})
		d.Call("provider.setModelFlags", M{"providerId": "claude", "modelId": "claude-opus-5-6", "enabled": false, "favorite": true})
		c.CallAs("unknown model", "provider.setModelFlags", M{"providerId": "claude", "modelId": "nope", "enabled": false})
		c.CallAs("unknown provider", "provider.setModelFlags", M{"providerId": "nope", "modelId": "x"})
		c.CallAs("with flags", "provider.models", M{"providerId": "claude"})
		d.Call("provider.prewarm", M{"providerId": "claude"})
		c.CallAs("unknown", "provider.prewarm", M{"providerId": "nope"})
		d.Poll(8*second, func() bool {
			r := d.Peek("provider.rateLimits", M{})
			raw, _ := json.Marshal(r.Get("providers"))
			return r.Unknown() || strings.Count(string(raw), "usedPercent") >= 4
		})
		d.Call("provider.rateLimits", M{})
		c.CallAs("one, refreshed", "provider.rateLimits", M{"providerId": "codex", "refresh": true})
		c.CallAs("unknown", "provider.rateLimits", M{"providerId": "nope"})
		d.Agent().CallAs("agent", "provider.list", nil)
		w.MustWrite("claude-logged-out", "")
		c.CallAs("logged out", "provider.probe", M{"providerId": "claude"})
		// The probes at start may report limits before anyone listens, so make
		// both providers report a change.
		w.Remove("claude-logged-out")
		for _, p := range providers[:2] {
			t := providerThread(d, p.id, p.model, "Spends", nil)
			say(d, t.Str("id"), "[usage] report it")
		}
		for _, p := range providers[:2] {
			ev.Until(5*second, func(items []any) bool { return harness.HasRateLimits(items, p.id) })
		}
		w.Record("files", "caches", d.Files("provider-models-cache.json", "provider-rate-limits.json"))
		ev.Quiet(100 * ms).RecordWith(func(items []any) any { return harness.ProviderEvents(items) })
	})

	add("providers/updates", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		c.CallAs("offline", "provider.checkUpdates", M{"force": true}).Loose("ok.updates.0.error", "ok.updates.1.error", "ok.updates.2.error", "ok.updates.0.checked", "ok.updates.1.checked", "ok.updates.2.checked")
		c.CallAs("nothing to run", "provider.updateCLI", M{"provider": "claude"}).Loose("err.message", "ok.error", "ok.output", "ok.status.error")
		c.CallAs("unknown", "provider.updateCLI", M{"provider": "nope"})
		c.CallAs("empty", "provider.updateCLI", M{})
	})

	add("providers/missing", func(w *World) {
		for _, f := range []string{"claude", "codex", "agy"} {
			w.Remove("bin/" + f)
		}
		d := w.Daemon("data")
		c := d.Full()
		d.Call("provider.list", nil)
		d.Call("provider.capabilities", nil)
		t := providerThread(d, "claude", "sonnet", "Nobody home", nil)
		c.CallAs("no CLI", "message.send", M{"threadId": t.Str("id"), "text": "Hi"})
		settle(d, t.Str("id"))
		messages(d, t.Str("id"), "failed")
		c.CallAs("failed", "thread.get", M{"id": t.Str("id")})
	})

	add("import/sessions", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		c.CallAs("nothing", "import.scan", M{})
		dir, p := repoProject(w, d, "alpha")
		line := func(v M) string { raw, _ := json.Marshal(v); return string(raw) + "\n" }
		w.MustWrite("home/.claude/projects/-work-alpha/s1.jsonl",
			line(M{"type": "summary", "summary": "Old chat"})+
				line(M{"type": "user", "uuid": "u-1", "sessionId": "s1", "cwd": dir, "gitBranch": "main", "timestamp": "2020-01-01T00:00:00Z", "message": M{"role": "user", "content": "Please help"}})+
				line(M{"type": "assistant", "uuid": "u-2", "sessionId": "s1", "timestamp": "2020-01-01T00:00:05Z", "message": M{"role": "assistant", "model": "claude-sonnet-5-6", "usage": M{"input_tokens": 5, "output_tokens": 7}, "content": L{M{"type": "thinking", "thinking": "Hm"}, M{"type": "text", "text": "Sure"}, M{"type": "tool_use", "id": "t1", "name": "Bash", "input": M{"command": "ls"}}}}})+
				line(M{"type": "user", "uuid": "u-3", "sessionId": "s1", "timestamp": "2020-01-01T00:00:06Z", "message": M{"role": "user", "content": L{M{"type": "tool_result", "tool_use_id": "t1", "content": "file.txt"}}}})+
				"not json\n")
		w.MustWrite("home/.claude/projects/-work-alpha/empty.jsonl", "")
		w.MustWrite("home/.codex/sessions/2020/01/02/rollout-x.jsonl",
			line(M{"type": "session_meta", "timestamp": "2020-01-02T00:00:00Z", "payload": M{"id": "cx1", "cwd": dir, "model": "gpt-6-codex", "git": M{"branch": "dev"}}})+
				line(M{"type": "response_item", "timestamp": "2020-01-02T00:00:01Z", "payload": M{"type": "message", "id": "m1", "role": "user", "content": L{M{"type": "input_text", "text": "Codex question"}}}})+
				line(M{"type": "response_item", "timestamp": "2020-01-02T00:00:02Z", "payload": M{"type": "reasoning", "summary": L{M{"type": "summary_text", "text": "Thinking"}}}})+
				line(M{"type": "response_item", "timestamp": "2020-01-02T00:00:03Z", "payload": M{"type": "function_call", "name": "shell", "call_id": "c1", "arguments": `{"command":["ls"]}`}})+
				line(M{"type": "response_item", "timestamp": "2020-01-02T00:00:04Z", "payload": M{"type": "function_call_output", "call_id": "c1", "output": "file.txt"}})+
				line(M{"type": "response_item", "timestamp": "2020-01-02T00:00:05Z", "payload": M{"type": "message", "id": "m2", "role": "assistant", "content": L{M{"type": "output_text", "text": "Codex answer"}}}}))
		s := d.Call("import.scan", M{})
		c.CallAs("codex only", "import.scan", M{"sources": L{"codex"}})
		c.CallAs("unknown source", "import.scan", M{"sources": L{"nope"}})
		r := d.Call("import.run", M{"candidateIds": L{s.Str("candidates.0.id"), s.Str("candidates.1.id")}})
		for i := range r.Len("threadIds") {
			id := r.Str("threadIds." + string(rune('0'+i)))
			c.CallAs("imported", "thread.get", M{"id": id})
			messages(d, id, "imported")
		}
		c.CallAs("again", "import.run", M{"candidateIds": L{s.Str("candidates.0.id")}, "projectId": p.Str("id")})
		c.CallAs("unknown", "import.run", M{"candidateIds": L{"missing"}})
		c.CallAs("after import", "import.scan", M{})
		d.Agent().CallAs("agent", "import.scan", M{})
	})

	add("pool/accounts", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("pool", "subscribe.events", M{"tables": L{"account_pool"}})
		d.Call("pool.status", nil)
		d.Call("pool.config.get", nil)
		d.Call("pool.config.set", M{"routingMode": "load-balance", "switchThreshold": 0.5})
		c.CallAs("bad mode", "pool.config.set", M{"routingMode": "random"})
		c.CallAs("bad threshold", "pool.config.set", M{"switchThreshold": 2})
		c.CallAs("bad url", "pool.config.set", M{"anthropicUpstreamBaseUrl": "ftp://x"})
		a := d.Call("pool.account.add", M{"provider": "claude", "sourceKind": "api-key", "apiKey": "sk-ant-aaaaaaaaaaaaaaaaaaaa", "label": "One"})
		b := c.CallAs("with priority", "pool.account.add", M{"provider": "claude", "sourceKind": "api-key", "apiKey": "sk-ant-bbbbbbbbbbbbbbbbbbbb", "label": "Two", "priority": 5})
		c.CallAs("codex", "pool.account.add", M{"provider": "codex", "sourceKind": "api-key", "apiKey": "sk-cccccccccccccccccccc"})
		c.CallAs("no key", "pool.account.add", M{"provider": "claude", "sourceKind": "api-key"})
		c.CallAs("bad provider", "pool.account.add", M{"provider": "gemini", "sourceKind": "api-key", "apiKey": "x"})
		c.CallAs("bad source", "pool.account.add", M{"provider": "claude", "sourceKind": "stolen"})
		d.Call("pool.account.list", nil)
		id := a.Str("account.id")
		d.Call("pool.account.disable", M{"id": id})
		d.Call("pool.account.enable", M{"id": id})
		d.Call("pool.account.setPriority", M{"accountId": id, "priority": 9})
		d.Call("pool.account.reorder", M{"provider": "claude", "accountIds": L{b.Str("account.id"), id}})
		c.CallAs("incomplete", "pool.account.reorder", M{"provider": "claude", "accountIds": L{id}})
		d.Call("pool.account.refreshUsage", M{"id": id}).Loose("err.message", "ok.error")
		for _, m := range []string{"disable", "enable", "refreshUsage", "remove"} {
			c.CallAs("missing", "pool.account."+m, M{"id": "missing"})
		}
		c.CallAs("missing", "pool.account.setPriority", M{"accountId": "missing", "priority": 1})
		d.Call("pool.routing.set", M{"provider": "claude", "enabled": true})
		c.CallAs("bad provider", "pool.routing.set", M{"provider": "gemini", "enabled": true})
		t := providerThread(d, "claude", "sonnet", "Pooled", nil)
		tid := t.Str("id")
		d.Call("pool.bypass.get", M{"threadId": tid})
		say(d, tid, "Through the pool")
		w.Hide(poolToken(w), "POOL-TOKEN")
		d.Call("pool.bypass.set", M{"threadId": tid, "bypassed": true})
		c.CallAs("missing thread", "pool.bypass.set", M{"threadId": "missing", "bypassed": true})
		say(d, tid, "Around the pool")
		c.CallAs("full", "pool.status", nil)
		d.Agent().CallAs("agent sees less", "pool.status", nil)
		d.Agent().CallAs("agent", "pool.account.list", nil)
		d.Call("pool.token.rotate", M{"hostId": "local"})
		c.CallAs("unknown host", "pool.token.rotate", M{"hostId": "missing"})
		d.Call("pool.account.remove", M{"id": b.Str("account.id")})
		w.Record("files", "pool secrets", d.Files("account-pool-secrets.json", "pool-secrets.json", "account-pool"))
		ev.Quiet(100 * ms).Record()
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
	})

	add("pool/login", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		s := d.Call("pool.login.claudeStart", nil).Loose("ok.authorizeUrl")
		sid, _ := s.Get("sessionId").(string)
		c.CallAs("offline", "pool.login.claudeComplete", M{"sessionId": sid, "pasted": "code#state"}).Loose("err.message")
		c.CallAs("unknown session", "pool.login.claudeComplete", M{"sessionId": "missing", "pasted": "x"})
		c.CallAs("offline", "pool.login.codexStart", nil).Loose("err.message")
		c.CallAs("unknown session", "pool.login.codexPoll", M{"sessionId": "missing"})
		c.CallAs("unknown session", "pool.login.codexCancel", M{"sessionId": "missing"})
		d.Agent().CallAs("agent", "pool.login.claudeStart", nil)
	})

	add("pool/proxy", func(w *World) {
		var mu sync.Mutex
		var seen []any
		mode := "ok"
		up := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			h := M{}
			for _, k := range []string{"X-Api-Key", "Authorization", "Anthropic-Version", "Cookie", "X-Nova-Token", "Content-Type"} {
				if v := r.Header.Get(k); v != "" {
					h[k] = v
				}
			}
			seen = append(seen, M{"method": r.Method, "path": r.URL.String(), "headers": h, "body": string(body)})
			m := mode
			mu.Unlock()
			rw.Header().Set("Content-Type", "application/json")
			rw.Header().Set("Request-Id", "req_up")
			switch m {
			case "limited":
				if strings.HasSuffix(r.Header.Get("X-Api-Key"), "a") {
					rw.Header().Set("Anthropic-Ratelimit-Unified-Status", "rejected")
					rw.Header().Set("Anthropic-Ratelimit-Unified-Reset", "4070908800")
					rw.Header().Set("Retry-After", "3600")
					rw.WriteHeader(http.StatusTooManyRequests)
					_, _ = io.WriteString(rw, `{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`)
					return
				}
			case "broken":
				rw.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(rw, `{"type":"error","error":{"type":"invalid_request_error","message":"bad body"}}`)
				return
			case "stream":
				rw.Header().Set("Content-Type", "text/event-stream")
				for _, e := range []string{"message_start", "message_stop"} {
					_, _ = io.WriteString(rw, "event: "+e+"\ndata: {\"type\":\""+e+"\"}\n\n")
					rw.(http.Flusher).Flush()
				}
				return
			}
			_, _ = io.WriteString(rw, `{"ok":true}`)
		})
		url := w.Serve("UPSTREAM", up)
		set := func(m string) { mu.Lock(); mode = m; mu.Unlock() }
		d := w.Daemon("data")
		c := d.Full()
		d.Call("pool.config.set", M{"anthropicUpstreamBaseUrl": url, "codexUpstreamBaseUrl": url + "/codex"})
		post := func(label, path, token, body string) {
			h := map[string]string{"Content-Type": "application/json", "Anthropic-Version": "2023-06-01", "Cookie": "secret=1"}
			d.HTTP("POST /api/pool"+path, "/api/pool"+path, harness.HTTPOpts{Label: label, Token: token, Header: h, Body: body, Headers: []string{"Request-Id", "Retry-After"}})
		}
		d.HTTP("HEAD /api/pool/api/hello", "/api/pool/api/hello", harness.HTTPOpts{})
		post("no token", "/v1/messages", "", "{}")
		post("daemon token", "/v1/messages", d.Token(false), "{}")
		d.HTTP("GET /api/pool/availability", "/api/pool/availability", harness.HTTPOpts{Label: "no token"})
		// The pool's own bearer token only reaches provider processes.
		t := providerThread(d, "claude", "sonnet", "Token carrier", nil)
		d.Call("pool.account.add", M{"provider": "claude", "sourceKind": "api-key", "apiKey": "sk-ant-aaaaaaaaaaaaaaaaaaaa", "label": "A"})
		d.Call("pool.account.add", M{"provider": "claude", "sourceKind": "api-key", "apiKey": "sk-ant-bbbbbbbbbbbbbbbbbbbb", "label": "B"})
		d.Call("pool.routing.set", M{"provider": "claude", "enabled": true})
		say(d, t.Str("id"), "Carry the token")
		token := poolToken(w)
		w.Hide(token, "POOL-TOKEN")
		d.HTTP("GET /api/pool/availability", "/api/pool/availability", harness.HTTPOpts{Label: "claude only", Token: token})
		msg := `{"model":"claude-sonnet-5-6","messages":[{"role":"user","content":"hi"}],"metadata":{"user_id":"u1"}}`
		post("first account", "/v1/messages", token, msg)
		post("count tokens", "/v1/messages/count_tokens", token, msg)
		set("stream")
		post("stream", "/v1/messages", token, msg)
		set("limited")
		post("switches accounts when limited", "/v1/messages", token, msg)
		set("broken")
		post("upstream error", "/v1/messages", token, msg)
		set("ok")
		post("no codex account", "/v1/responses", token, "{}")
		// Codex accounts need a device login, which needs the network, so the
		// Codex routes only answer that there is no account.
		for _, p := range []string{"/v1/responses", "/v1/images/generations", "/v1/images/edits", "/v1/alpha/search"} {
			post("codex", p, token, `{"model":"gpt-6-codex","input":"hi"}`)
		}
		d.HTTP("GET /api/pool/v1/models", "/api/pool/v1/models?client_version=1", harness.HTTPOpts{Token: token})
		d.HTTP("GET /api/pool/relay", "/api/pool/relay", harness.HTTPOpts{Label: "no token"})
		d.HTTP("GET /api/pool/relay", "/api/pool/relay", harness.HTTPOpts{Label: "agent", Token: d.Token(true)})
		d.HTTP("GET /api/pool/relay", "/api/pool/relay", harness.HTTPOpts{Label: "not a websocket", Token: d.Token(false)})
		c.CallAs("after traffic", "pool.status", nil)
		mu.Lock()
		w.Record("upstream", "requests that reached the providers", append([]any(nil), seen...))
		mu.Unlock()
	})
}

// poolToken digs the pool's bearer token out of what the fake CLI was given.
func poolToken(w *World) string {
	raw, _ := json.Marshal(w.FakeSessions("claude"))
	var list []struct {
		Start struct {
			Env map[string]string `json:"env"`
		} `json:"start"`
	}
	_ = json.Unmarshal(raw, &list)
	for _, s := range list {
		for _, k := range []string{"ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY"} {
			if v := s.Start.Env[k]; v != "" {
				return v
			}
		}
	}
	return "no-pool-token"
}

func parseJSON(s string) any {
	var v any
	if json.Unmarshal([]byte(s), &v) != nil {
		return s
	}
	return v
}
