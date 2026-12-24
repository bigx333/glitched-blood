// The original's side of compare.py: the same steps as main.blood.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"glitched-nova/internal/client"
	"glitched-nova/internal/daemon/hosts"
	"glitched-nova/internal/daemon/runtime/git"
	"glitched-nova/internal/daemon/store"
	"glitched-nova/internal/protocol"
)

func say(name string, v any, err error) {
	if err != nil {
		fmt.Printf("%s! %s\n", name, strings.ReplaceAll(err.Error(), "\n", "\\n"))
		return
	}
	raw, _ := json.Marshal(v)
	fmt.Printf("%s %s\n", name, raw)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	dir, url, token, peer := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	ctx := context.Background()
	st, err := store.Open(ctx, store.Options{DataDir: filepath.Join(dir, "data")})
	must(err)
	defer st.Close()
	runner := git.NewRunner()
	var mu sync.Mutex
	seen := map[string]bool{}
	m, err := hosts.NewManager(hosts.Config{
		LocalHostID: "hub-1", LocalHostName: "Hub", Version: "0.2", Store: st, LocalGit: runner,
		LocalWorktrees: git.NewWorktreeManager(runner, filepath.Join(dir, "data"), ""),
		EventSink: func(ev protocol.RealtimeEvent) {
			mu.Lock()
			defer mu.Unlock()
			if ev.Hint != nil {
				seen[fmt.Sprintf("%s %s %s", ev.Hint.Table, ev.Hint.Op, ev.Hint.Scopes.HostID)] = true
			}
		},
		PeerSession: func(ctx context.Context, h protocol.Host, _ *client.Client, ready func()) { ready(); <-ctx.Done() },
	})
	must(err)
	defer m.Close()

	host := func(name string) func(protocol.Host, error) {
		return func(h protocol.Host, err error) { say(name, h, err) }
	}
	list := func(name string) {
		all, err := m.ListHosts(ctx, protocol.HostListParams{IncludeDisabled: true})
		if len(all) > 0 {
			all = all[1:]
		}
		say(name, all, err)
	}
	try := func(name string, p protocol.HostTestParams) {
		r, _ := m.TestHost(ctx, p)
		r.Providers = nil
		say(name, r, nil)
	}
	relay := func(name, method, params string) string {
		raw, err := m.ProxyRPC(ctx, peer, method, json.RawMessage(params))
		say(name, raw, err)
		return string(raw)
	}
	move := func(name string, p protocol.ThreadMoveHostParams) protocol.ThreadMoveHostResult {
		r, err := hosts.MoveThreadToHost(ctx, st, runner, m, p)
		say(name, r, err)
		return r
	}
	tree := func(name, at string) {
		var out []string
		for _, f := range []string{"README.md", "added.txt", "old.txt", "name.txt", "renamed.txt", "loose.txt"} {
			raw, err := os.ReadFile(filepath.Join(at, f))
			if err != nil {
				raw = []byte("(none)")
			}
			out = append(out, string(raw))
		}
		say(name, out, nil)
	}

	host("add")(m.AddHost(ctx, protocol.HostAddParams{ID: peer, Name: "Peer", Transport: "direct", HTTPURL: url, Token: token, ExtraHeaders: map[string]string{"X-Extra": "1"}}))
	try("try", protocol.HostTestParams{ID: peer})
	try("try bad", protocol.HostTestParams{Address: strings.TrimPrefix(url, "http://"), Token: "nope"})
	host("add found")(m.AddHost(ctx, protocol.HostAddParams{Name: "Found", Address: url}))
	host("connect")(m.Connect(ctx, peer))
	list("list")
	host("get")(m.GetHost(ctx, protocol.HostGetParams{Name: "FOUND"}))
	relay("projects", "project.create", fmt.Sprintf(`{"name":"Shared","rootPath":%q}`, dir+"/peer"))
	relay("odd method", "no.such", "{}")
	relay("bad params", "thread.get", `{"id":"nope"}`)

	project, err := st.CreateProject(ctx, protocol.ProjectCreateParams{Name: "Shared", RootPath: dir + "/mine"})
	must(err)
	at, err := runner.CheckoutIdentity(ctx, dir+"/mine")
	must(err)
	must(st.TouchProject(ctx, project.ID, at.RepoIdentity))
	t, err := st.CreateThread(ctx, protocol.ThreadCreateParams{ProjectID: project.ID, Title: "Handoff", WorktreeMode: "checkout", WorktreePath: dir + "/mine", BaseBranch: "main", ProviderID: "mock", ModelID: "mock-1"})
	must(err)
	must(st.UpdateThreadTodos(ctx, t.ID, []protocol.TodoItem{{ID: "1", Title: "Ship it", Status: "in_progress"}}))
	for i, text := range []string{"first <é>", " ", strings.Repeat("long ", 7000), "last"} {
		role := protocol.RoleUser
		if i%2 == 1 {
			role = protocol.RoleAssistant
		}
		_, err := st.CreateMessage(ctx, protocol.Message{ThreadID: t.ID, Role: role, Status: "complete", Text: text})
		must(err)
	}
	r := move("move there", protocol.ThreadMoveHostParams{ThreadID: t.ID, TargetHostID: peer, IncludeDirtyPatch: true})
	tree("peer tree", dir+"/peer")
	var told protocol.MessageListResult
	raw, err := m.ProxyRPC(ctx, peer, "message.list", protocol.MessageListParams{ThreadID: r.TargetThread.ID, Limit: 1})
	must(err)
	must(json.Unmarshal(raw, &told))
	all, err := m.ProxyRPC(ctx, peer, "message.list", protocol.MessageListParams{ThreadID: r.TargetThread.ID, Limit: 100})
	must(err)
	must(json.Unmarshal(all, &told))
	say("told", []string{string(told.Messages[0].Role), told.Messages[0].Text}, nil)
	move("move back", protocol.ThreadMoveHostParams{ThreadID: r.TargetThread.ID, TargetHostID: "local", TargetPath: dir + "/third", IncludeDirtyPatch: true, ForceStop: true, ArchiveSource: true})
	tree("third tree", dir+"/third")
	must(os.WriteFile(dir+"/peer/README.md", []byte("completely different\n"), 0o644))
	move("conflict there", protocol.ThreadMoveHostParams{ThreadID: t.ID, TargetHostID: peer, IncludeDirtyPatch: true})
	must(os.WriteFile(dir+"/third/README.md", []byte("completely different\n"), 0o644))
	move("conflict here", protocol.ThreadMoveHostParams{ThreadID: t.ID, TargetHostID: "local", TargetPath: dir + "/third", IncludeDirtyPatch: true, ArchiveSource: true})
	move("new worktree", protocol.ThreadMoveHostParams{ThreadID: t.ID, TargetHostID: "local", WorktreeMode: "worktree"})
	move("nowhere", protocol.ThreadMoveHostParams{ThreadID: t.ID, TargetHostID: "nope"})
	move("nothing", protocol.ThreadMoveHostParams{ThreadID: "nope", TargetHostID: "local"})

	var code protocol.HostPairCode
	raw, err = m.ProxyRPC(ctx, peer, "host.pairCreate", protocol.HostPairCreateParams{Label: "x", TTLSeconds: 300})
	must(err)
	must(json.Unmarshal(raw, &code))
	d, err := m.DiscoverTailscale(ctx, protocol.HostDiscoverTailscaleParams{PairingOnly: true, Port: port(url)})
	say("tailscale pairing", d, err)
	h, err := m.ProbeHostHealth(ctx, peer)
	say("probe", []any{h.Ready, h.HostID, h.PairingMode}, err)
	host("disconnect")(m.Disconnect(ctx, peer))
	name := "Off"
	off := false
	host("disable")(m.UpdateHost(ctx, protocol.HostUpdateParams{ID: peer, Name: &name, Enabled: &off}))
	host("connect disabled")(m.Connect(ctx, peer))
	say("remove", true, m.RemoveHost(ctx, peer))
	host("get removed")(m.GetHost(ctx, protocol.HostGetParams{ID: peer}))

	paired, minted, err := m.PairRedeem(ctx, url, strings.ToLower(code.Code), "")
	say("pair", paired, err)
	say("minted", len(minted) > 20, nil)
	_, _, err = m.PairRedeem(ctx, url, code.Code, "")
	say("pair again", true, err)
	host("connect paired")(m.Connect(ctx, paired.ID))
	d, err = m.DiscoverTailscale(ctx, protocol.HostDiscoverTailscaleParams{NovaOnly: true, Port: port(url)})
	say("tailscale", d, err)
	say("remove", true, m.RemoveHost(ctx, peer))

	ssh := &protocol.HostSSHConfig{Target: "dev@peer", RemotePort: port(url), KeepRemoteAlive: true}
	try("try ssh", protocol.HostTestParams{Transport: "ssh", SSH: ssh, Token: token})
	host("add ssh")(m.AddHost(ctx, protocol.HostAddParams{ID: peer, Name: "Over ssh", Transport: "ssh", SSH: ssh, Token: token}))
	host("connect ssh")(m.Connect(ctx, peer))
	relay("over ssh", "thread.get", `{"id":"nope"}`)
	host("disconnect ssh")(m.Disconnect(ctx, peer))
	host("bad ssh")(m.UpdateHost(ctx, protocol.HostUpdateParams{ID: peer, SSH: &protocol.HostSSHConfig{Target: "-oProxyCommand=id"}}))
	host("dead ssh")(m.AddHost(ctx, protocol.HostAddParams{ID: "dead", Name: "Dead", Transport: "ssh", SSH: &protocol.HostSSHConfig{Target: "die@box", Port: 2222, IdentityFile: "/tmp/id"}}))
	host("connect dead")(m.Connect(ctx, "dead"))
	list("list at the end")
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	var events []string
	for e := range seen {
		events = append(events, e)
	}
	mu.Unlock()
	sort.Strings(events)
	say("events", events, nil)
}

func port(url string) int {
	var n int
	fmt.Sscanf(url[strings.LastIndex(url, ":")+1:], "%d", &n)
	return n
}
