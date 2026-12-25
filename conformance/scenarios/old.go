package scenarios

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nova-conformance/internal/harness"
)

// migrations are the original's schema migrations 1 to 14, with which these
// scenarios build the databases of its earlier releases.
//
//go:embed old/migrations.json
var migrations []byte

const (
	oldNS   = 1577836800000000000 // 2020-01-01 in nanoseconds
	second9 = 1000000000
)

// oldDatabase writes <name>/nova.sqlite as the release with the given schema
// version would have left it.
func oldDatabase(w *World, name string, version int, rows func(insert func(table string, row M))) {
	var list []struct {
		Version    int
		Name       string
		Statements []string
	}
	if err := json.Unmarshal(migrations, &list); err != nil {
		panic(err)
	}
	stmts := []harness.Statement{{SQL: `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at INTEGER NOT NULL)`}}
	for _, m := range list {
		if m.Version > version {
			break
		}
		for _, s := range m.Statements {
			stmts = append(stmts, harness.Statement{SQL: s})
		}
		stmts = append(stmts, harness.Statement{SQL: `INSERT INTO schema_migrations VALUES (?, ?, ?)`, Args: []any{m.Version, m.Name, int64(oldNS)}})
	}
	rows(func(table string, row M) {
		cols := make([]string, 0, len(row))
		for c := range row {
			cols = append(cols, c)
		}
		sort.Strings(cols)
		st := harness.Statement{SQL: fmt.Sprintf("INSERT INTO %s (%s) VALUES (?%s)", table, strings.Join(cols, ", "), strings.Repeat(", ?", len(cols)-1))}
		for _, c := range cols {
			st.Args = append(st.Args, row[c])
		}
		stmts = append(stmts, st)
	})
	if err := os.MkdirAll(w.Path(name), 0o700); err != nil {
		panic(err)
	}
	if err := harness.Execute(filepath.Join(w.Path(name), "nova.sqlite"), stmts); err != nil {
		panic("old database: " + err.Error())
	}
}

// at is a time in the old databases, n seconds into 2020.
func at(n int) int64 { return oldNS + int64(n)*second9 }

// dated adds the two time columns most tables have.
func dated(n int, row M) M {
	row["created_at"], row["updated_at"] = at(n), at(n)
	return row
}

func init() {
	// The first release's database, with a row in most tables.
	add("upgrade/first-schema", func(w *World) {
		dir := w.Repo("alpha")
		oldDatabase(w, "data", 1, func(in func(string, M)) {
			in("projects", dated(1, M{"id": "p1", "name": "alpha", "code": "ALP", "description": "Old", "root_path": dir, "default_branch": "main", "icon": "ship", "color": "#111111", "last_touched_at": at(9)}))
			in("projects", dated(2, M{"id": "p2", "name": "gone", "root_path": "/nowhere", "archived_at": at(3)}))
			in("project_repos", M{"id": "r1", "project_id": "p1", "name": "alpha", "local_path": dir, "base_branch": "main"})
			in("project_setups", M{"project_id": "p1", "version": 3, "install_script": "true", "hooks_json": `[{"name":"Lint","command":"true"}]`, "updated_at": at(1)})
			in("env_vars", dated(1, M{"id": "e1", "scope": "global", "key": "A", "value": "1"}))
			in("folders", dated(1, M{"id": "f1", "name": "Folder", "position": 0}))
			in("tags", dated(1, M{"id": "g1", "name": "tag", "color": "#222222"}))
			ctx := func(limit string) string {
				return `{"usedTokens":900000` + limit + `,"percentUsed":0}`
			}
			in("threads", dated(10, M{"id": "t1", "title": "Finished", "title_custom": 1, "project_id": "p1", "folder_id": "f1", "provider_id": "claude", "model_id": "sonnet", "worktree_path": dir, "worktree_mode": "checkout", "branch": "main", "last_message_at": at(12), "context_usage_json": ctx("")}))
			in("threads", dated(11, M{"id": "t2", "title": "With a limit", "provider_id": "claude", "model_id": "sonnet", "context_usage_json": ctx(`,"limitTokens":1000000`), "pinned": 1}))
			in("threads", dated(12, M{"id": "t3", "title": "Codex without a limit", "provider_id": "codex", "model_id": "gpt-6-codex", "context_usage_json": ctx(""), "archived": 1, "archived_at": at(13)}))
			in("threads", dated(13, M{"id": "t4", "title": "Broken usage", "provider_id": "claude", "model_id": "sonnet", "context_usage_json": "{not json"}))
			in("threads", dated(14, M{"id": "t5", "title": "Died at work", "provider_id": "claude", "model_id": "sonnet", "status": "working", "active_run_id": "run5"}))
			in("folder_items", M{"folder_id": "f1", "thread_id": "t1", "position": 0})
			in("thread_tags", M{"thread_id": "t1", "tag_id": "g1", "created_at": at(10)})
			in("runs", M{"id": "run1", "thread_id": "t1", "ordinal": 1, "provider_id": "claude", "provider_session_id": "claude-session-old", "model_id": "sonnet", "status": "completed", "started_at": at(10), "completed_at": at(12)})
			in("runs", M{"id": "run5", "thread_id": "t5", "ordinal": 1, "provider_id": "claude", "model_id": "sonnet", "status": "running", "started_at": at(14)})
			in("messages", dated(10, M{"id": "m1", "thread_id": "t1", "run_id": "run1", "role": "user", "text": "Old question", "model_id": "sonnet"}))
			in("messages", dated(11, M{"id": "m2", "thread_id": "t1", "run_id": "run1", "role": "assistant", "text": "Old answer", "reasoning": "Hm", "model_id": "sonnet"}))
			in("messages", dated(14, M{"id": "m5", "thread_id": "t5", "run_id": "run5", "role": "user", "text": "Unanswered", "model_id": "sonnet"}))
			in("turn_items", dated(11, M{"id": "i1", "thread_id": "t1", "run_id": "run1", "message_id": "m2", "ordinal": 1, "kind": "command", "phase": "completed", "tool_name": "Bash", "title": "ls", "output_preview": "README.md", "exit_code": 0, "duration_ms": 12}))
			in("runtime_requests", M{"id": "q1", "thread_id": "t5", "run_id": "run5", "kind": "approval", "title": "May I?", "command": "ls", "created_at": at(14)})
			in("issue_states", M{"id": "state_todo", "name": "To do", "category": "unstarted", "position": 1, "is_default": 1})
			in("issue_labels", M{"id": "l1", "name": "bug", "color": "#f00000"})
			in("issues", dated(1, M{"id": "is1", "code": "ALP-1", "number": 1, "project_id": "p1", "title": "Old issue", "state_id": "state_todo", "priority": 2}))
			in("issue_label_assignments", M{"issue_id": "is1", "label_id": "l1"})
			in("automations", dated(1, M{"id": "a1", "name": "Old job", "prompt": "Run", "cron_expr": "0 3 * * *", "timezone": "UTC", "enabled": 0}))
			in("memory_topics", dated(1, M{"id": "mt1", "scope": "user", "file": "a.md", "title": "A", "body": "Remember."}))
			in("mcp_servers", dated(1, M{"id": "mc1", "name": "old", "command": "true", "enabled": 0}))
			in("usage_ledger", M{"id": "u1", "thread_id": "t1", "run_id": "run1", "project_id": "p1", "provider_id": "claude", "model_id": "sonnet", "input_tokens": 10, "output_tokens": 5, "total_tokens": 15, "recorded_at": at(12)})
			in("notifications", M{"id": "n1", "title": "Old news", "thread_id": "t1", "created_at": at(12)})
			in("drive_volumes", dated(1, M{"id": "v1", "scope": "user", "name": "Notes", "current_version": 1, "file_count": 1, "total_bytes": 3}))
			in("drive_entries", M{"volume_id": "v1", "path": "a.md", "size": 3, "mime_type": "text/markdown", "content": []byte("one"), "updated_at": at(1)})
			in("drive_versions", M{"id": "dv1", "volume_id": "v1", "version": 1, "message": "Start", "file_count": 1, "created_at": at(1)})
		})
		d := w.Daemon("data")
		c := d.Full()
		w.Record("schema", "after the upgrade", d.Schema())
		for _, r := range []struct {
			method string
			params any
		}{
			{"project.list", M{"includeArchived": true}}, {"project.setupGet", M{"id": "p1"}}, {"thread.list", M{"includeArchived": true}}, {"message.list", M{"threadId": "t1"}}, {"message.list", M{"threadId": "t5"}},
			{"request.list", M{"threadId": "t5"}}, {"folder.list", nil}, {"tag.list", nil}, {"issue.list", M{}}, {"issue.stateList", nil}, {"automation.list", M{}}, {"memory.list", M{}}, {"mcp.list", M{}},
			{"usage.thread", M{"id": "t1"}}, {"settings.notificationList", M{}}, {"drive.tree", M{"volumeId": "v1"}}, {"drive.read", M{"volumeId": "v1", "path": "a.md"}}, {"project.envList", M{"scope": "global"}},
		} {
			// The first events after the start may or may not have been written.
			d.Call(r.method, r.params).Loose("ok.highSeq")
		}
		say(d, "t1", "New question")
		messages(d, "t1", "continued")
		say(d, "t5", "Still there?")
		c.CallAs("new next to old", "issue.create", M{"title": "New issue", "projectId": "p1"})
		c.CallAs("same folder", "project.create", M{"name": "again", "rootPath": dir})
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
	})

	// The last release before subagents got their own tables: existing trees
	// are adopted.
	add("upgrade/subagent-trees", func(w *World) {
		dir := w.Repo("alpha")
		wt := w.Path("work/alpha-child")
		w.Git(dir, "worktree", "add", "-q", "-b", "child", wt)
		oldDatabase(w, "data", 14, func(in func(string, M)) {
			in("projects", dated(1, M{"id": "p1", "name": "alpha", "root_path": dir, "default_branch": "main"}))
			in("project_repos", M{"id": "r1", "project_id": "p1", "name": "alpha", "local_path": dir, "repo_full_name": "octo/alpha", "base_branch": "main"})
			thread := func(n int, id, kind, title string, extra M) {
				row := dated(n, M{"id": id, "kind": kind, "title": title, "project_id": "p1", "provider_id": "claude", "model_id": "sonnet", "worktree_path": dir, "worktree_mode": "checkout"})
				for k, v := range extra {
					row[k] = v
				}
				in("threads", row)
			}
			thread(1, "boss", "thread", "Boss", nil)
			thread(2, "kid-b", "subagent", "Second in its own worktree", M{"parent_thread_id": "boss", "worktree_path": wt, "worktree_mode": "worktree", "branch": "child"})
			thread(2, "kid-a", "subagent", "First, same time", M{"parent_thread_id": "boss"})
			thread(3, "kid-c", "subagent", "Third, failed", M{"parent_thread_id": "boss"})
			thread(4, "grandkid", "subagent", "Below the second", M{"parent_thread_id": "kid-b"})
			thread(5, "cap", "captain", "Captain", nil)
			thread(6, "crew", "subagent", "Below a captain", M{"parent_thread_id": "cap", "captain_id": "cap"})
			in("worktrees", dated(2, M{"id": "w1", "project_id": "p1", "thread_id": "kid-b", "name": "child", "path": wt, "repo_path": dir, "branch": "child", "base_branch": "main"}))
			for i, r := range []struct{ thread, status string }{{"boss", "completed"}, {"kid-a", "completed"}, {"kid-b", "completed"}, {"kid-c", "failed"}, {"grandkid", "aborted"}} {
				in("runs", M{"id": "run-" + r.thread, "thread_id": r.thread, "ordinal": 1, "provider_id": "claude", "model_id": "sonnet", "status": r.status, "started_at": at(10 + i), "completed_at": at(20 + i)})
				in("messages", dated(10+i, M{"id": "msg-" + r.thread, "thread_id": r.thread, "run_id": "run-" + r.thread, "role": "user", "text": "Work"}))
			}
		})
		d := w.Daemon("data")
		c := d.Full()
		d.Call("subagent.list", M{"parentThreadId": "boss", "tree": true})
		c.CallAs("with subagents", "thread.list", M{"includeSubagents": true})
		c.CallAs("by its old place", "subagent.read", M{"parentThreadId": "boss", "ref": "2"})
		c.CallAs("nested", "subagent.read", M{"parentThreadId": "boss", "ref": "2.1"})
		d.Call("subagent.message", M{"parentThreadId": "boss", "ref": "2", "text": "[tool] once more"})
		reported(d, "boss", 1)
		c.CallAs("next number", "subagent.draft", M{"parentThreadId": "boss", "title": "Fourth", "prompt": "x"})
		messages(d, "boss", "hears its adopted subagent")
	})

	// Accounts that signed in before, whose sign-in needs the network.
	add("pool/signed-in", func(w *World) {
		up := newPoolUpstream()
		url := w.Serve("UPSTREAM", up)
		d := w.Daemon("data")
		d.Call("pool.config.set", M{"anthropicUpstreamBaseUrl": url, "codexUpstreamBaseUrl": url + "/codex"})
		d.Stop()
		account := func(id, provider, label string, extra M, access string) {
			row := M{"id": id, "provider": provider, "kind": "oauth", "label": label, "email": label + "@example.com", "enabled": 1, "priority": 1, "created_at": 1577836800000}
			for k, v := range extra {
				row[k] = v
			}
			cols, args := []string{}, []any{}
			for _, k := range []string{"id", "provider", "kind", "label", "email", "account_uuid", "codex_account_id", "subscription_type", "rate_limit_tier", "enabled", "priority", "created_at"} {
				cols, args = append(cols, k), append(args, row[k])
			}
			err := harness.Execute(d.DataDir+"/nova.sqlite", []harness.Statement{{SQL: "INSERT INTO pool_accounts (" + strings.Join(cols, ",") + ") VALUES (?,?,?,?,?,?,?,?,?,?,?,?)", Args: args}})
			if err != nil {
				panic(err)
			}
			raw, _ := json.Marshal(M{"kind": "oauth", "accessToken": access, "refreshToken": "refresh-" + id, "expiresAt": 4070908800000})
			_ = os.MkdirAll(d.DataDir+"/account-pool/secrets", 0o700)
			if err := os.WriteFile(d.DataDir+"/account-pool/secrets/account-"+id+".json", raw, 0o600); err != nil {
				panic(err)
			}
		}
		account("11111111-1111-4111-8111-111111111111", "claude", "claude-one", M{"account_uuid": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "subscription_type": "max", "rate_limit_tier": "tier_20x"}, "sk-ant-oat-one")
		account("22222222-2222-4222-8222-222222222222", "claude", "claude-two", M{"account_uuid": "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "subscription_type": "pro", "priority": 2}, "sk-ant-oat-two")
		account("33333333-3333-4333-8333-333333333333", "codex", "codex-one", M{"codex_account_id": "acct-codex-1", "subscription_type": "plus"}, "codex-access-one")
		d.Launch()
		c := d.Full()
		d.Call("pool.account.list", nil).Loose("ok.accounts.0.quota.error", "ok.accounts.1.quota.error", "ok.accounts.2.quota.error")
		d.Call("pool.routing.set", M{"provider": "claude", "enabled": true})
		c.CallAs("codex", "pool.routing.set", M{"provider": "codex", "enabled": true})
		t := providerThread(d, "claude", "sonnet", "Pooled", nil)
		say(d, t.Str("id"), "Carry the token")
		x := providerThread(d, "codex", "gpt-6-codex", "Pooled Codex", nil)
		say(d, x.Str("id"), "Through the pool")
		token := poolToken(w)
		w.Hide(token, "POOL-TOKEN")
		post := func(label, path, body string) *harness.Res {
			return d.HTTP("POST /api/pool"+path, "/api/pool"+path, harness.HTTPOpts{Label: label, Token: token, Body: body,
				Header:  map[string]string{"Content-Type": "application/json", "Anthropic-Version": "2023-06-01", "Anthropic-Beta": "one,oauth-2025-04-20", "Chatgpt-Account-Id": "stale"},
				Headers: []string{"Request-Id", "Retry-After", "Anthropic-Ratelimit-Unified-Status", "X-Codex-Primary-Used-Percent"}})
		}
		claude := func(session string) string {
			user, _ := json.Marshal(M{"device_id": "dev", "account_uuid": "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "session_id": session})
			raw, _ := json.Marshal(M{"model": "claude-sonnet-5-6", "max_tokens": 1, "messages": L{M{"role": "user", "content": "hi"}}, "metadata": M{"user_id": string(user)}})
			return string(raw)
		}
		d.HTTP("GET /api/pool/availability", "/api/pool/availability", harness.HTTPOpts{Label: "both", Token: token})
		post("a conversation", "/v1/messages", claude("dddddddd-dddd-4ddd-8ddd-dddddddddddd"))
		up.limit("sk-ant-oat-one")
		post("its account is used up", "/v1/messages", claude("dddddddd-dddd-4ddd-8ddd-dddddddddddd"))
		post("another conversation", "/v1/messages", claude("eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"))
		post("codex", "/v1/responses", `{"model":"gpt-6-codex","input":"hi","stream":true,"prompt_cache_key":"cache-1"}`)
		for _, p := range []string{"/v1/images/generations", "/v1/images/edits", "/v1/alpha/search"} {
			post("codex", p, `{"model":"gpt-6-codex","input":"hi"}`)
		}
		d.HTTP("GET /api/pool/v1/models", "/api/pool/v1/models?client_version=1", harness.HTTPOpts{Label: "codex", Token: token})
		up.limit("sk-ant-oat-two")
		post("nobody left", "/v1/messages", claude("ffffffff-ffff-4fff-8fff-ffffffffffff")).Loose("headers.Retry-After") // counts down
		c.CallAs("after traffic", "pool.status", nil)
		w.Record("upstream", "requests that reached the providers", up.log())
	})
}
