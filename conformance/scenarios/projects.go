package scenarios

import (
	"path/filepath"

	"nova-conformance/internal/harness"
)

func init() {
	add("projects/crud", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("project tables", "subscribe.events", M{"tables": L{"projects", "project_setups", "project_repos"}})
		d.Call("project.list", nil)
		dir, p := repoProject(w, d, "alpha")
		id := p.Str("id")
		plain := w.Path("work/plain")
		w.MustWrite("work/plain/package.json", `{"name":"plain","scripts":{"dev":"vite"}}`)
		q := d.Call("project.create", M{"name": "Plain", "rootPath": plain, "code": "pl", "description": "No git", "icon": "box", "color": "#00ff00"})
		c.CallAs("same root again", "project.create", M{"name": "again", "rootPath": dir})
		c.CallAs("no root path", "project.create", M{"name": "rootless"})
		c.CallAs("empty name", "project.create", M{"name": "", "rootPath": w.Path("work/x")})
		c.CallAs("missing directory", "project.create", M{"name": "gone", "rootPath": w.Path("work/does-not-exist")})
		c.CallAs("init git", "project.create", M{"name": "fresh", "rootPath": w.Path("work/fresh"), "initGit": true})
		w.Record("files", "after init git", M{"git": exists(w.Path("work/fresh/.git"))})
		d.Call("project.get", M{"id": id})
		d.Agent().CallAs("agent", "project.get", M{"id": id})
		c.CallAs("not found", "project.get", M{"id": "missing"})
		c.CallAs("no id", "project.get", M{})
		d.Call("project.update", M{"id": id, "name": "Alpha 2", "code": "ALP", "description": "Changed", "defaultBranch": "main", "icon": "star", "color": "#112233"})
		c.CallAs("clear a field", "project.update", M{"id": id, "description": ""})
		c.CallAs("empty name", "project.update", M{"id": id, "name": ""})
		c.CallAs("not found", "project.update", M{"id": "missing", "name": "x"})
		d.Agent().CallAs("agent", "project.update", M{"id": id, "name": "x"})
		c.CallAs("thread in project", "thread.create", M{"projectId": id, "title": "In project", "worktreeMode": "checkout"})
		d.Call("project.delete", M{"id": q.Str("id")})
		c.CallAs("twice", "project.delete", M{"id": q.Str("id")})
		c.CallAs("not found", "project.delete", M{"id": "missing"})
		c.CallAs("without archived", "project.list", M{})
		c.CallAs("with archived", "project.list", M{"includeArchived": true})
		d.Call("project.restore", M{"id": q.Str("id")})
		c.CallAs("not found", "project.restore", M{"id": "missing"})
		c.CallAs("unknown host", "project.list", M{"hostId": "nope"})
		d.Call("project.list", M{"hostId": "local"})
		ev.UntilHint("projects", "delete")
		ev.Quiet(100 * ms).Record()
	})

	add("projects/setup", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		id := p.Str("id")
		c.CallAs("none yet", "project.setupGet", M{"id": id})
		c.CallAs("nothing to run", "project.setupRun", M{"projectId": id})
		d.Call("project.setupUpdate", M{"projectId": id, "installScript": "echo installing && echo done > installed.txt", "runScript": "echo run",
			"hooks": L{M{"name": "first", "command": "echo hook $NOVA_X > hook.txt"}, M{"name": "in src", "command": "pwd > where.txt", "cwd": "src", "timeoutSeconds": 5}}})
		d.Call("project.envSet", M{"scope": "project", "scopeId": id, "key": "NOVA_X", "value": "from-env"})
		d.Call("project.setupRun", M{"projectId": id})
		waitSetup(d, id)
		d.Call("project.setupGet", M{"id": id})
		w.Record("files", "after setup", M{"installed": readFile(dir + "/installed.txt"), "hook": readFile(dir + "/hook.txt"), "where": readFile(dir + "/src/where.txt")})
		c.CallAs("failing script", "project.setupUpdate", M{"projectId": id, "installScript": "echo bad >&2; exit 7"})
		d.Call("project.setupRun", M{"projectId": id})
		waitSetup(d, id)
		d.Call("project.setupGet", M{"id": id})
		c.CallAs("not found", "project.setupGet", M{"id": "missing"})
		c.CallAs("not found", "project.setupUpdate", M{"projectId": "missing", "installScript": "x"})
		c.CallAs("not found", "project.setupRun", M{"projectId": "missing"})
	})

	add("projects/env", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		id := p.Str("id")
		d.Call("project.envSet", M{"scope": "global", "key": "PLAIN", "value": "visible"})
		d.Call("project.envSet", M{"scope": "global", "key": "API_KEY", "value": "sk-secret-1234567890", "secret": true})
		d.Call("project.envSet", M{"scope": "project", "scopeId": id, "key": "LOCAL", "value": "1"})
		c.CallAs("overwrite", "project.envSet", M{"scope": "global", "key": "PLAIN", "value": "changed"})
		c.CallAs("bad key", "project.envSet", M{"scope": "global", "key": "NOT VALID", "value": "x"})
		c.CallAs("empty key", "project.envSet", M{"scope": "global", "key": "", "value": "x"})
		c.CallAs("bad scope", "project.envSet", M{"scope": "galaxy", "key": "A", "value": "x"})
		c.CallAs("project scope without id", "project.envSet", M{"scope": "project", "key": "A", "value": "x"})
		c.CallAs("redacted", "project.envList", M{"scope": "global"})
		c.CallAs("revealed", "project.envList", M{"scope": "global", "reveal": true})
		c.CallAs("project", "project.envList", M{"scope": "project", "scopeId": id})
		c.CallAs("no scope", "project.envList", M{})
		d.Agent().CallAs("agent", "project.envList", M{"scope": "global", "reveal": true})
		d.Call("project.envDelete", M{"scope": "global", "key": "PLAIN"})
		c.CallAs("again", "project.envDelete", M{"scope": "global", "key": "PLAIN"})
		c.CallAs("after delete", "project.envList", M{"scope": "global"})
	})

	add("projects/discover", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		a := w.Repo("alpha")
		w.Remote(a, "octo/alpha")
		b := w.Repo("nested/deep/beta")
		w.Git(a, "worktree", "add", "-q", "-b", "side", w.Path("work/alpha-side"))
		w.MustWrite("work/alpha/uncommitted.txt", "x")
		w.MustWrite("work/.hidden/file", "x")
		root := w.Path("work")
		d.Call("project.findCheckouts", M{"searchRoots": L{root}})
		c.CallAs("filter", "project.findCheckouts", M{"searchRoots": L{root}, "repoFilter": "octo/alpha"})
		c.CallAs("shallow", "project.findCheckouts", M{"searchRoots": L{root}, "maxDepth": 1})
		c.CallAs("missing root", "project.findCheckouts", M{"searchRoots": L{w.Path("nope")}})
		d.Call("project.browseDirs", M{"path": root})
		c.CallAs("hidden", "project.browseDirs", M{"path": root, "showHidden": true})
		c.CallAs("home", "project.browseDirs", M{})
		c.CallAs("tilde", "project.browseDirs", M{"path": "~/"})
		c.CallAs("missing", "project.browseDirs", M{"path": w.Path("nope")})
		c.CallAs("a file", "project.browseDirs", M{"path": a + "/README.md"})
		d.Call("project.inspectDir", M{"path": a})
		c.CallAs("subdirectory", "project.inspectDir", M{"path": a + "/src"})
		c.CallAs("missing", "project.inspectDir", M{"path": w.Path("nope")})
		c.CallAs("empty", "project.inspectDir", M{"path": ""})
		stacks := [][2]string{{"node", "package.json"}, {"go", "go.mod"}, {"rust", "Cargo.toml"}, {"python", "pyproject.toml"}, {"ruby", "Gemfile"}, {"pnpm", "pnpm-lock.yaml"}}
		for _, s := range stacks {
			content := ""
			if s[1] == "package.json" {
				content = `{"name":"web","packageManager":"bun@1","scripts":{"dev":"vite","test":"vitest"}}`
			}
			w.MustWrite("work/stacks/"+s[0]+"/"+s[1], content)
			if s[0] == "pnpm" {
				w.MustWrite("work/stacks/pnpm/package.json", `{"scripts":{"start":"node ."}}`)
			}
			c.CallAs(s[0], "project.inspectDir", M{"path": w.Path("work/stacks/" + s[0])})
		}
		_ = b
	})

	add("projects/clone", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		src := w.Repo("seed")
		w.Git(src, "branch", "feature")
		w.Remote(src, "octo/seed")
		ev := c.Stream("setup progress", "subscribe.events", nil)
		base := w.Path("work/clones")
		d.Call("project.clone", M{"remoteUrl": "https://github.com/octo/seed.git", "baseDir": base, "launchId": "launch-1"})
		c.CallAs("again picks another folder or reuses it", "project.clone", M{"remoteUrl": "https://github.com/octo/seed.git", "baseDir": base})
		c.CallAs("branch and target", "project.clone", M{"remoteUrl": "octo/seed", "targetDir": base + "/target", "branch": "feature"})
		c.CallAs("create project", "project.clone", M{"remoteUrl": "git@github.com:octo/seed.git", "targetDir": base + "/proj", "createProject": M{"name": "", "icon": "ship"}})
		c.CallAs("missing repository", "project.clone", M{"remoteUrl": "https://github.com/octo/none.git", "baseDir": base}).Loose("err.message")
		c.CallAs("empty url", "project.clone", M{"remoteUrl": ""})
		c.CallAs("option as url", "project.clone", M{"remoteUrl": "--upload-pack=touch x"})
		w.Record("files", "clones", M{"seed": exists(base + "/seed/README.md"), "target": exists(base + "/target/README.md"), "none": exists(base + "/none")})
		d.Call("project.list", nil)
		ev.UntilDelta("setup_progress", 2)
		ev.Quiet(100 * ms).Record()
	})

	add("projects/github", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		c.CallAs("logged out", "project.searchGitHub", M{"query": "nova"})
		w.MustWrite("gh.json", ghState)
		c.CallAs("recent", "project.searchGitHub", M{})
		c.CallAs("search", "project.searchGitHub", M{"query": "nova", "limit": 5})
		c.CallAs("full name", "project.searchGitHub", M{"query": "octo/alpha"})
		c.CallAs("url", "project.searchGitHub", M{"query": "https://github.com/octo/alpha"})
	})

	add("worktrees/lifecycle", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("worktrees", "subscribe.events", M{"tables": L{"worktrees"}})
		dir, p := repoProject(w, d, "alpha")
		id := p.Str("id")
		d.Call("worktree.list", M{"projectId": id})
		a := d.Call("worktree.ensure", M{"projectId": id, "name": "Feature One", "baseBranch": "main"})
		b := c.CallAs("named branch", "worktree.ensure", M{"projectId": id, "branch": "topic/two"})
		c.CallAs("same branch again", "worktree.ensure", M{"projectId": id, "branch": "topic/two"})
		c.CallAs("unknown base", "worktree.ensure", M{"projectId": id, "baseBranch": "nope"}).Loose("err.message")
		c.CallAs("unknown project", "worktree.ensure", M{"projectId": "missing"})
		w.MustWrite(rel(w, a.Str("path"))+"/dirty.txt", "x\n")
		d.Call("worktree.list", M{"projectId": id})
		c.CallAs("dirty without force", "worktree.delete", M{"id": a.Str("id")}).Loose("err.message")
		d.Call("worktree.archive", M{"id": a.Str("id")})
		w.Record("files", "archived worktree", M{"exists": exists(a.Str("path"))})
		c.CallAs("without archived", "worktree.list", M{"projectId": id})
		c.CallAs("with archived", "worktree.list", M{"projectId": id, "includeArchived": true})
		d.Call("worktree.restore", M{"id": a.Str("id")})
		w.Record("files", "restored worktree", M{"exists": exists(a.Str("path")), "dirty": exists(a.Str("path") + "/dirty.txt")})
		c.CallAs("force and branch", "worktree.delete", M{"id": a.Str("id"), "force": true, "deleteBranch": true})
		d.Call("worktree.delete", M{"id": b.Str("id")})
		w.Record("git", "branches left", w.Git(dir, "branch", "--format=%(refname:short)"))
		for _, m := range []string{"worktree.archive", "worktree.restore", "worktree.delete"} {
			c.CallAs("not found", m, M{"id": "missing"})
		}
		d.Agent().CallAs("agent", "worktree.list", nil)
		c.CallAs("offline", "worktree.installRift", nil).Loose("err.message", "ok.manualCommand")
		ev.Quiet(100 * ms).Record()
	})

	add("worktrees/threads", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		id := p.Str("id")
		t := c.CallAs("worktree", "thread.create", M{"projectId": id, "title": "Add a parser", "worktreeMode": "worktree", "baseBranch": "main"})
		c.CallAs("checkout", "thread.create", M{"projectId": id, "title": "Here", "worktreeMode": "checkout"})
		c.CallAs("existing worktree", "thread.create", M{"projectId": id, "title": "Same tree", "worktreeMode": "existing_worktree", "worktreePath": t.Str("worktreePath")})
		c.CallAs("scratch", "thread.create", M{"projectId": id, "title": "Scratch", "worktreeMode": "scratch"})
		c.CallAs("bad mode", "thread.create", M{"projectId": id, "title": "Bad", "worktreeMode": "sideways"})
		c.CallAs("bad base", "thread.create", M{"projectId": id, "title": "Bad base", "worktreeMode": "worktree", "baseBranch": "nope"}).Loose("err.message")
		d.Call("worktree.list", M{"projectId": id})
		c.CallAs("by project", "thread.list", M{"projectId": id})
		d.Call("git.status", M{"threadId": t.Str("id")})
		d.Call("thread.archive", M{"id": t.Str("id"), "value": true})
		d.Call("thread.delete", M{"id": t.Str("id")})
		w.Record("git", "worktrees after delete", M{"exists": exists(t.Str("worktreePath")), "branches": w.Git(dir, "branch", "--format=%(refname:short)")})
	})
}

func rel(w *World, p string) string {
	r, err := filepath.Rel(w.Root, p)
	if err != nil || len(r) > 1 && r[:2] == ".." {
		return "work/unreachable"
	}
	return r
}

func waitSetup(d *harness.Daemon, id string) {
	d.Poll(8*second, func() bool {
		r := d.Peek("project.setupGet", M{"id": id})
		return r.Unknown() || r.Get("lastStatus") != "running"
	})
}
