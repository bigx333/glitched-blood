package scenarios

import (
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
)

func init() {
	add("fs/files", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, _ := repoProject(w, d, "alpha")
		w.MustWrite("work/alpha/src/main.go", "package main\n// changed\n")
		w.MustWrite("work/alpha/new.txt", "new\n")
		w.MustWrite("work/alpha/.gitignore", "ignored/\n")
		w.MustWrite("work/alpha/ignored/x", "x")
		_ = os.WriteFile(dir+"/blob.bin", []byte{0, 1, 2, 255}, 0o600)
		_ = os.WriteFile(dir+"/pixel.png", pngPixel, 0o644)
		w.MustWrite("secret.txt", "outside")
		_ = os.Symlink(w.Path("secret.txt"), dir+"/link.txt")
		at := func(m M) M { m["rootPath"] = dir; return m }
		d.Call("fs.list", at(M{}))
		c.CallAs("deep", "fs.list", at(M{"depth": 3}))
		c.CallAs("subdirectory", "fs.list", at(M{"relPath": "src"}))
		c.CallAs("missing", "fs.list", at(M{"relPath": "nope"}))
		c.CallAs("escape", "fs.list", at(M{"relPath": "../.."}))
		c.CallAs("no root", "fs.list", M{})
		c.CallAs("data directory", "fs.list", M{"rootPath": d.DataDir})
		d.Call("fs.read", at(M{"relPath": "README.md"}))
		c.CallAs("truncated", "fs.read", at(M{"relPath": "README.md", "maxBytes": 5}))
		c.CallAs("binary", "fs.read", at(M{"relPath": "blob.bin"}))
		c.CallAs("image", "fs.read", at(M{"relPath": "pixel.png"}))
		c.CallAs("missing", "fs.read", at(M{"relPath": "nope"}))
		c.CallAs("directory", "fs.read", at(M{"relPath": "src"}))
		c.CallAs("escape", "fs.read", at(M{"relPath": "../../secret.txt"}))
		c.CallAs("absolute", "fs.read", at(M{"relPath": w.Path("secret.txt")}))
		c.CallAs("symlink out", "fs.read", at(M{"relPath": "link.txt"}))
		c.CallAs("token file", "fs.read", M{"rootPath": d.DataDir, "relPath": "ipc-token"})
		s := d.Call("fs.write", at(M{"relPath": "docs/a.md", "content": "one\n"}))
		c.CallAs("expected hash", "fs.write", at(M{"relPath": "docs/a.md", "content": "two\n", "expectedSha": s.Str("sha256")}))
		c.CallAs("stale hash", "fs.write", at(M{"relPath": "docs/a.md", "content": "three\n", "expectedSha": s.Str("sha256")}))
		c.CallAs("escape", "fs.write", at(M{"relPath": "../x", "content": ""}))
		c.CallAs("over a directory", "fs.write", at(M{"relPath": "src", "content": ""})).Loose("err.message")
		d.Call("fs.mkdir", at(M{"relPath": "a/b/c"}))
		c.CallAs("exists", "fs.mkdir", at(M{"relPath": "a/b/c"}))
		d.Call("fs.rename", at(M{"fromPath": "docs/a.md", "toPath": "docs/b.md"}))
		c.CallAs("missing", "fs.rename", at(M{"fromPath": "nope", "toPath": "x"}))
		c.CallAs("onto an existing file", "fs.rename", at(M{"fromPath": "docs/b.md", "toPath": "README.md"}))
		c.CallAs("escape", "fs.rename", at(M{"fromPath": "README.md", "toPath": "../x"}))
		d.Call("fs.stat", at(M{"relPath": "README.md"}))
		c.CallAs("directory", "fs.stat", at(M{"relPath": "src"}))
		c.CallAs("missing", "fs.stat", at(M{"relPath": "nope"}))
		d.Call("fs.delete", at(M{"relPath": "new.txt"}))
		c.CallAs("directory", "fs.delete", at(M{"relPath": "a"}))
		c.CallAs("missing", "fs.delete", at(M{"relPath": "nope"}))
		c.CallAs("root", "fs.delete", at(M{"relPath": "."}))
		w.Record("files", "after edits", M{"a": exists(dir + "/a"), "readme": exists(dir + "/README.md"), "outside": readFile(w.Path("secret.txt"))})
		d.Agent().CallAs("agent", "fs.read", at(M{"relPath": "README.md"}))
	})

	add("fs/watch", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, _ := repoProject(w, d, "alpha")
		s := c.Stream("files", "subscribe.fs", M{"rootPath": dir})
		g := c.Stream("git", "subscribe.git", M{"worktreePath": dir})
		c.Stream("no root", "subscribe.fs", M{}).Quiet(50 * ms).Record()
		c.Stream("no path", "subscribe.git", M{}).Quiet(50 * ms).Record()
		d.Agent().Stream("agent", "subscribe.fs", M{"rootPath": dir}).Quiet(50 * ms).Record()
		// The watcher needs a moment before it reports changes.
		sleep(400)
		d.Call("fs.write", M{"rootPath": dir, "relPath": "watched.txt", "content": "x\n"})
		s.Until(6*second, func(items []any) bool { return len(items) > 0 })
		g.Until(6*second, func(items []any) bool { return len(items) > 0 })
		d.Call("git.commit", M{"worktreePath": dir, "message": "Watched", "paths": L{"watched.txt"}})
		sleep(600)
		s.RecordWith(pathsSeen)
		g.RecordWith(lastGitChange)
		s.Cancel()
		g.Cancel()
	})

	add("search/files", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		dir, p := repoProject(w, d, "alpha")
		w.MustWrite("work/alpha/docs/guide.md", "Hello world\nhello again, HELLO\nfoo(bar)\n")
		w.MustWrite("work/alpha/src/untracked.go", "// hello from untracked\n")
		w.MustWrite("work/alpha/.gitignore", "build/\n")
		w.MustWrite("work/alpha/build/out.txt", "hello ignored\n")
		at := func(m M) M { m["rootPath"] = dir; return m }
		d.Call("search.files", at(M{"query": "main"}))
		c.CallAs("fuzzy", "search.files", at(M{"query": "dgmd"}))
		c.CallAs("limit", "search.files", at(M{"query": "", "limit": 2}))
		c.CallAs("none", "search.files", at(M{"query": "zzzz"}))
		c.CallAs("no root", "search.files", M{"query": "x"})
		c.CallAs("missing root", "search.files", M{"rootPath": w.Path("nope"), "query": "x"})
		sorted := func(label string, m M) { c.CallAs(label, "search.content", at(m)) }
		sorted("plain", M{"query": "hello"})
		sorted("case sensitive", M{"query": "HELLO", "caseSensitive": true})
		sorted("regex", M{"query": "foo\\(.*\\)", "regex": true})
		sorted("literal parenthesis", M{"query": "foo("})
		sorted("bad regex", M{"query": "foo(", "regex": true})
		sorted("globs", M{"query": "hello", "globs": L{"*.md"}})
		sorted("limit", M{"query": "hello", "limit": 1})
		sorted("empty", M{"query": ""})
		d.Agent().CallAs("agent", "search.content", at(M{"query": "util"}))
		d.Call("thread.create", M{"title": "Find the needle", "projectId": p.Str("id"), "worktreeMode": "checkout"})
		d.Call("issue.create", M{"title": "Needle is lost"})
		d.Call("captain.create", M{"title": "Needle Captain", "projectId": p.Str("id"), "meta": M{"alias": "needle"}})
		d.Call("automation.create", M{"name": "Needle nightly", "prompt": "look", "enabled": false})
		d.Call("search.global", M{"query": "needle"})
		c.CallAs("project", "search.global", M{"query": "alph"})
		c.CallAs("empty", "search.global", M{"query": ""})
		c.CallAs("limit", "search.global", M{"query": "needle", "limit": 1})
	})

	add("ports/list", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		url := w.Serve("LISTENER", http.NotFoundHandler())
		_, ps, _ := net.SplitHostPort(strings.TrimPrefix(url, "http://"))
		port, _ := strconv.Atoi(ps)
		only := func(label string, params M) {
			r := d.Peek("ports.list", params)
			var got any
			for i := range r.Len("ports") {
				if r.Int("ports."+strconv.Itoa(i)+".port") == int64(port) {
					got = r.Get("ports." + strconv.Itoa(i))
				}
			}
			if m, ok := got.(M); ok {
				m["command"] = "<harness>"
			}
			w.Record("rpc:ports.list", label, M{"listener": got, "error": r.Err()})
		}
		only("all", M{})
		only("other worktree", M{"worktreePath": w.Path("work")})
		d.Call("ports.probe", M{"port": port})
		c.CallAs("closed", "ports.probe", M{"port": 1})
		c.CallAs("bad port", "ports.probe", M{"port": 0})
		c.CallAs("too high", "ports.probe", M{"port": 70000})
	})
}

// pathsSeen reduces file events to the set of paths: batching depends on timing.
func pathsSeen(items []any) any {
	seen, root := []any{}, any(nil)
	for _, it := range items {
		d, _ := it.(M)["delta"].(M)
		if f, ok := d["fsChange"].(M); ok {
			root = f["rootPath"]
			l, _ := f["paths"].([]any)
			for _, p := range l {
				// The temporary file of an atomic write may or may not be seen.
				if s, _ := p.(string); !strings.Contains(s, ".nova-write-") {
					seen = append(seen, p)
				}
			}
		}
	}
	if len(items) == 0 {
		return nil
	}
	first, _ := items[0].(M)
	return M{"async": []any{M{"kind": "fs_change", "paths": M{"$set": seen}, "root": root, "item": shape(first), "delta": shape(first["delta"])}}}
}

// lastGitChange keeps the shape and final state of git events.
func lastGitChange(items []any) any {
	if len(items) == 0 {
		return nil
	}
	last, _ := items[len(items)-1].(M)["delta"].(M)
	return M{"async": []any{M{"kind": "git_change", "item": shape(items[0]), "last": last["gitChange"]}}}
}

// shape lists the keys of an object.
func shape(v any) any {
	m, ok := v.(M)
	if !ok {
		return nil
	}
	keys := []any{}
	for k := range m {
		keys = append(keys, k)
	}
	return M{"$set": keys}
}
