package scenarios

import (
	"fmt"
	"strings"

	"nova-conformance/internal/harness"
)

func init() {
	add("drive/volumes", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("drive", "subscribe.events", M{"tables": L{"drive_volumes", "drive_entries", "drive_versions"}})
		d.Call("drive.volumeList", M{})
		v := d.Call("drive.volumeCreate", M{"scope": "user", "name": "Notes"})
		id := v.Str("id")
		c.CallAs("bad scope", "drive.volumeCreate", M{"scope": "galaxy", "name": "x"})
		c.CallAs("no name", "drive.volumeCreate", M{"scope": "user"})
		c.CallAs("same name", "drive.volumeCreate", M{"scope": "user", "name": "Notes"})
		d.Call("drive.write", M{"volumeId": id, "path": "a/one.md", "content": "one", "message": "Start"})
		d.Agent().CallAs("agent", "drive.write", M{"volumeId": id, "path": "a/two.md", "content": "two"})
		c.CallAs("overwrite", "drive.write", M{"volumeId": id, "path": "a/one.md", "content": "one changed"})
		c.CallAs("escape", "drive.write", M{"volumeId": id, "path": "../x", "content": "x"})
		c.CallAs("absolute", "drive.write", M{"volumeId": id, "path": "/etc/x", "content": "x"})
		c.CallAs("missing volume", "drive.write", M{"volumeId": "missing", "path": "x", "content": "x"})
		d.Call("drive.tree", M{"volumeId": id})
		c.CallAs("prefix", "drive.tree", M{"volumeId": id, "prefix": "a/t"})
		d.Call("drive.read", M{"volumeId": id, "path": "a/one.md"})
		c.CallAs("old version", "drive.read", M{"volumeId": id, "path": "a/one.md", "version": 1})
		c.CallAs("missing version", "drive.read", M{"volumeId": id, "path": "a/one.md", "version": 99})
		c.CallAs("missing path", "drive.read", M{"volumeId": id, "path": "nope"})
		d.Call("drive.delete", M{"volumeId": id, "path": "a/two.md", "message": "Gone"})
		c.CallAs("missing path", "drive.delete", M{"volumeId": id, "path": "nope"})
		d.Call("drive.versions", M{"id": id})
		d.Call("drive.restore", M{"volumeId": id, "version": 2})
		c.CallAs("missing version", "drive.restore", M{"volumeId": id, "version": 99})
		c.CallAs("after restore", "drive.tree", M{"volumeId": id})
		c.CallAs("user scope", "drive.volumeList", M{"scope": "user"})
		d.Agent().CallAs("agent", "drive.restore", M{"volumeId": id, "version": 1})
		ev.Quiet(150 * ms).Record()
	})

	add("drive/mount", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		t := d.Call("thread.create", M{"title": "Mounts", "projectId": p.Str("id"), "worktreeMode": "worktree"})
		id := t.Str("id")
		d.Call("drive.syncMount", M{"threadId": id})
		m := c.CallAs("mount", "drive.syncMount", M{"threadId": id, "action": "mount"})
		v := c.CallAs("project volumes", "drive.volumeList", M{"scope": "project", "scopeId": p.Str("id")})
		if vid, ok := v.Get("volumes.0.id").(string); ok {
			d.Call("drive.write", M{"volumeId": vid, "path": "from-hub.md", "content": "hub"})
		}
		if path, ok := m.Get("path").(string); ok {
			w.MustWrite(rel(w, path)+"/project/from-disk.md", "disk")
		}
		c.CallAs("sync", "drive.syncMount", M{"threadId": id, "action": "sync"})
		c.CallAs("all volumes", "drive.volumeList", M{})
		d.Agent().CallAs("agent flush", "drive.syncMount", M{"threadId": id, "action": "flush"})
		c.CallAs("bad action", "drive.syncMount", M{"threadId": id, "action": "explode"})
		c.CallAs("missing thread", "drive.syncMount", M{"threadId": "missing"})
	})

	add("memory/topics", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		a := d.Call("memory.save", M{"scope": "user", "file": "style.md", "title": "Style", "description": "How to write", "body": "Short."})
		id := a.Str("id")
		d.Agent().CallAs("agent", "memory.save", M{"scope": "project", "projectId": p.Str("id"), "file": "arch.md", "title": "Architecture", "body": "Layers."})
		c.CallAs("update", "memory.save", M{"id": id, "scope": "user", "file": "style.md", "title": "Style 2", "body": "Shorter."})
		c.CallAs("bad file", "memory.save", M{"scope": "user", "file": "../x.md", "title": "x", "body": "x"})
		c.CallAs("no title", "memory.save", M{"scope": "user", "file": "x.md", "body": "x"})
		c.CallAs("bad scope", "memory.save", M{"scope": "galaxy", "file": "x.md", "title": "x", "body": "x"})
		c.CallAs("project scope without project", "memory.save", M{"scope": "project", "file": "y.md", "title": "y", "body": "y"})
		d.Call("memory.list", M{})
		c.CallAs("scope", "memory.list", M{"scope": "project", "projectId": p.Str("id")})
		c.CallAs("query", "memory.list", M{"query": "layers"})
		d.Call("memory.get", M{"id": id})
		c.CallAs("missing", "memory.get", M{"id": "missing"})
		d.Call("memory.forget", M{"id": id})
		c.CallAs("missing", "memory.forget", M{"id": "missing"})
		c.CallAs("without forgotten", "memory.list", M{"scope": "user"})
		c.CallAs("with forgotten", "memory.list", M{"scope": "user", "includeForgotten": true})
		d.Call("memory.restore", M{"id": id})
		d.Agent().CallAs("agent", "memory.restore", M{"id": id})
		// Saving a new topic under a used file name replaces the old topic.
		c.CallAs("same file", "memory.save", M{"scope": "user", "file": "style.md", "title": "Other", "body": "Other."})
		c.CallAs("replaced", "memory.get", M{"id": id})
	})

	add("attachments/http", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := providerThread(d, "claude", "sonnet", "Files", nil)
		up := func(label, token, field, name, mime string, data []byte) *harness.Res {
			body, ct := harness.Upload(field, name, mime, data, map[string]string{"threadId": t.Str("id")})
			return d.HTTP("POST /api/attachments", "/api/attachments", harness.HTTPOpts{Label: label, Token: token, Header: map[string]string{"Content-Type": ct}, Body: body})
		}
		get := func(label, token, id string) {
			d.HTTP("GET /api/attachments/{id}", "/api/attachments/"+id, harness.HTTPOpts{Label: label, Token: token, Raw: true,
				Headers: []string{"Content-Length", "Content-Disposition", "X-Content-Type-Options", "Content-Security-Policy"}})
		}
		a := up("text", d.Token(false), "file", "note.txt", "text/plain", []byte("hello file"))
		img := up("image", d.Token(true), "file", "pixel.png", "", pngPixel)
		html := up("html", d.Token(false), "file", "../../evil \"name\".html", "text/html", []byte("<script>1</script>"))
		up("no token", "", "file", "x.txt", "text/plain", []byte("x"))
		up("wrong field", d.Token(false), "upload", "x.txt", "text/plain", []byte("x"))
		up("empty", d.Token(false), "file", "empty.txt", "", nil)
		d.HTTP("POST /api/attachments", "/api/attachments", harness.HTTPOpts{Label: "not multipart", Token: d.Token(false), Body: "x"})
		get("text", d.Token(false), a.Str("id"))
		get("image", d.Token(true), img.Str("id"))
		get("html is never inline", d.Token(false), html.Str("id"))
		get("no token", "", a.Str("id"))
		get("missing", d.Token(false), "missing")
		c.CallAs("with files", "message.send", M{"threadId": t.Str("id"), "text": "Look at these", "attachmentIds": L{a.Str("id"), img.Str("id")}})
		settle(d, t.Str("id"))
		messages(d, t.Str("id"), "with files")
		d.Stop()
		w.Record("driver", "claude protocol", w.FakeSessions("claude"))
	})

	add("artifacts/library", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		_, p := repoProject(w, d, "alpha")
		t := d.Call("thread.create", M{"title": "Shots", "projectId": p.Str("id"), "worktreeMode": "worktree"})
		id := t.Str("id")
		a := d.Call("artifact.save", M{"threadId": id, "fileName": "pixel.png", "contentBase64": b64(string(pngPixel)), "kind": "screenshot"})
		c.CallAs("same content", "artifact.save", M{"threadId": id, "fileName": "again.png", "contentBase64": b64(string(pngPixel))})
		w.MustWrite(rel(w, t.Str("worktreePath"))+"/report.txt", "all good")
		c.CallAs("from a path", "artifact.save", M{"threadId": id, "path": "report.txt"})
		c.CallAs("outside", "artifact.save", M{"threadId": id, "path": "/etc/hosts"})
		c.CallAs("nothing", "artifact.save", M{"threadId": id})
		c.CallAs("bad base64", "artifact.save", M{"threadId": id, "fileName": "x.png", "contentBase64": "@@"}).Loose("err.message")
		c.CallAs("missing thread", "artifact.save", M{"threadId": "missing", "fileName": "x", "contentBase64": b64("x")})
		w.MustWrite(rel(w, t.Str("worktreePath"))+"/.nova/artifacts/"+id+"/dropped.png", string(pngPixel)+"x")
		d.Call("artifact.scan", M{"threadId": id})
		d.Call("artifact.list", M{"threadId": id})
		d.Agent().CallAs("agent", "artifact.list", M{"projectId": p.Str("id"), "kind": "screenshot"})
		d.Call("artifact.get", M{"id": a.Str("artifact.id")})
		c.CallAs("missing", "artifact.get", M{"id": "missing"})
		get := func(label, token, path string) {
			d.HTTP("GET /api/artifacts/{threadId}/{sha256}", path, harness.HTTPOpts{Label: label, Token: token, Raw: true, Headers: []string{"Content-Length", "Content-Disposition", "X-Content-Type-Options", "Content-Security-Policy", "Cache-Control"}})
		}
		get("image", d.Token(false), a.Str("artifact.apiUrl"))
		get("no token", "", a.Str("artifact.apiUrl"))
		get("unknown hash", d.Token(false), "/api/artifacts/"+id+"/"+strings.Repeat("0", 64))
		get("bad hash", d.Token(false), "/api/artifacts/"+id+"/..%2f..%2fipc-token")
		c.CallAs("logged out", "artifact.attachPR", M{"threadId": id, "prNumber": 7, "artifactIds": L{a.Str("artifact.id")}}).Loose("err.message")
		d.Call("artifact.delete", M{"id": a.Str("artifact.id")})
		c.CallAs("missing", "artifact.delete", M{"id": "missing"})
		d.Agent().CallAs("agent", "artifact.delete", M{"id": a.Str("artifact.id")})
		c.CallAs("scan after delete", "artifact.scan", M{"threadId": id})
	})

	add("visuals/publish", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := d.Call("thread.create", M{"title": "Charts"})
		id := t.Str("id")
		ev := c.Stream("visuals", "subscribe.events", M{"tables": L{"visual_artifacts"}})
		h := d.Agent().CallAs("agent html", "visual.publish", M{"threadId": id, "kind": "html", "title": "Page", "width": 640, "height": 400, "contentBase64": b64("<h1>Hi</h1>")})
		c.CallAs("new version", "visual.publish", M{"id": h.Str("artifact.id"), "threadId": id, "kind": "html", "title": "Page 2", "contentBase64": b64("<h1>Hi again</h1>")})
		img := c.CallAs("image", "visual.publish", M{"threadId": id, "kind": "image", "title": "Dot", "contentBase64": b64(string(pngPixel))})
		c.CallAs("widget", "visual.publish", M{"threadId": id, "kind": "widget", "title": "KPI", "contentBase64": b64(kpiWidget)}).Loose("err.message")
		c.CallAs("bad widget", "visual.publish", M{"threadId": id, "kind": "widget", "contentBase64": b64(`{"type":"nope"}`)}).Loose("err.message")
		c.CallAs("bad kind", "visual.publish", M{"threadId": id, "kind": "smell", "contentBase64": b64("x")})
		c.CallAs("empty", "visual.publish", M{"threadId": id, "kind": "html", "contentBase64": ""})
		c.CallAs("missing thread", "visual.publish", M{"threadId": "missing", "kind": "html", "contentBase64": b64("x")})
		d.Call("visual.list", M{"threadId": id})
		d.Call("visual.get", M{"id": h.Str("artifact.id")})
		c.CallAs("content", "visual.get", M{"id": h.Str("artifact.id"), "includeContent": true})
		c.CallAs("missing", "visual.get", M{"id": "missing"})
		d.Call("visual.updateState", M{"id": h.Str("artifact.id"), "uiStateJson": `{"tab":2}`})
		c.CallAs("not json", "visual.updateState", M{"id": h.Str("artifact.id"), "uiStateJson": "{"}).Loose("err.message")
		c.CallAs("missing", "visual.updateState", M{"id": "missing", "uiStateJson": "{}"})
		for _, v := range [][2]string{{"html", h.Str("artifact.id")}, {"image", img.Str("artifact.id")}, {"missing", "missing"}} {
			d.HTTP("GET /api/visuals/{id}", "/api/visuals/"+v[1], harness.HTTPOpts{Label: v[0], Token: d.Token(false), Raw: true, Headers: []string{"Content-Length", "Content-Disposition", "X-Content-Type-Options", "Content-Security-Policy", "Cache-Control"}})
		}
		d.HTTP("GET /api/visuals/{id}", "/api/visuals/"+h.Str("artifact.id"), harness.HTTPOpts{Label: "no token"})
		d.Agent().CallAs("agent", "visual.list", M{"threadId": id})
		ev.Quiet(150 * ms).Record()
	})

	add("terminals/session", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		ev := c.Stream("terminal events", "subscribe.events", nil)
		d.Call("terminal.list", M{})
		t := d.Call("terminal.create", M{"cwd": w.Path("work"), "title": "Shell", "shell": "/bin/sh", "cols": 100, "rows": 30, "env": M{"PS1": "", "ENV": "", "MARK": "m1"}})
		id := t.Str("id")
		s := c.Stream("attached", "terminal.attach", M{"terminalId": id})
		send := func(text string, seq int) {
			d.Full().CallAs(strings.TrimSpace(strings.ReplaceAll(text, "\n", " ")), "terminal.write", M{"terminalId": id, "dataBase64": b64(text), "clientId": "c1", "inputSeq": seq})
		}
		send("stty -echo; echo ready-$MARK\n", 1)
		s.Until(5*second, func(it []any) bool { return strings.Contains(output(it), "ready-m1") })
		send("pwd; echo done-one\n", 2)
		s.Until(5*second, func(it []any) bool { return strings.Contains(output(it), "done-one") })
		send("pwd; echo repeated\n", 2)
		d.Call("terminal.resize", M{"terminalId": id, "cols": 120, "rows": 40, "clientId": "c1"})
		send("stty size; echo done-two\n", 3)
		s.Until(5*second, func(it []any) bool { return strings.Contains(output(it), "done-two") })
		w.Record("terminal output", "after the commands", M{"path": strings.Contains(output(s.Items()), w.Path("work")), "size": strings.Contains(output(s.Items()), "40 120"), "repeatedInput": strings.Contains(output(s.Items()), "repeated")})
		// Characters written one frame at a time must keep their order.
		for i := range 40 {
			_ = c.Write(fmt.Sprintf(`{"id":%d,"method":"terminal.write","params":{"terminalId":%q,"dataBase64":%q}}`, 900000+i, id, b64(string(rune('a'+i%26)))))
		}
		_ = c.Write(fmt.Sprintf(`{"id":900100,"method":"terminal.write","params":{"terminalId":%q,"dataBase64":%q}}`, id, b64("\n")))
		s.Until(5*second, func(it []any) bool { return strings.Contains(output(it), "not found") })
		w.Record("terminal output", "typed quickly", strings.Contains(output(s.Items()), "abcdefghijklmnopqrstuvwxyzabcdefghijklmn"))
		again := c.Stream("replayed", "terminal.attach", M{"terminalId": id, "afterSeq": 0})
		again.Until(5*second, func(it []any) bool { return strings.Contains(output(it), "done-two") })
		w.Record("terminal output", "replay", strings.Contains(output(again.Items()), "ready-m1"))
		again.Cancel()
		d.Call("terminal.list", M{})
		send("exit 3\n", 4)
		s.Until(5*second, func([]any) bool { return s.Ended() })
		s.RecordWith(func(it []any) any {
			if len(it) == 0 {
				return nil
			}
			m, _ := it[len(it)-1].(M)
			delete(m, "seq")
			return M{"firstShape": shape(it[0]), "last": m}
		})
		c.CallAs("after exit", "terminal.write", M{"terminalId": id, "dataBase64": b64("x")}).Loose("err.message")
		c.CallAs("after exit", "terminal.list", M{})
		d.Call("terminal.close", M{"id": id})
		c.CallAs("missing", "terminal.close", M{"id": "missing"})
		c.CallAs("missing", "terminal.write", M{"terminalId": "missing", "dataBase64": ""})
		c.CallAs("missing", "terminal.resize", M{"terminalId": "missing", "cols": 1, "rows": 1})
		c.Stream("missing", "terminal.attach", M{"terminalId": "missing"}).Quiet(50 * ms).Record()
		c.CallAs("bad directory", "terminal.create", M{"cwd": w.Path("nope")}).Loose("err.message")
		c.CallAs("bad shell", "terminal.create", M{"shell": "/bin/nope"}).Loose("err.message")
		d.Agent().CallAs("agent", "terminal.create", M{})
		_ = ev
	})

	add("terminals/backpressure", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		t := d.Call("terminal.create", M{"cwd": w.Path("work"), "shell": "/bin/sh", "env": M{"PS1": "", "ENV": ""}})
		id := t.Str("id")
		s := c.StreamNoAck("no credit", "terminal.attach", M{"terminalId": id})
		d.Call("terminal.write", M{"terminalId": id, "dataBase64": b64("stty -echo; i=0; while [ $i -lt 40 ]; do echo line-$i; i=$((i+1)); sleep 0.01; done; echo finished\n")})
		sleep(900)
		n := len(s.Items())
		w.Record("terminal output", "without credit", M{"atMostEightChunks": n <= 8, "finished": strings.Contains(output(s.Items()), "\r\nfinished")})
		// Credit for as long as the shell prints, however slow the machine is.
		d.Poll(8*second, func() bool { s.Ack(8); return strings.Contains(output(s.Items()), "\r\nfinished") })
		w.Record("terminal output", "with credit", strings.Contains(output(s.Items()), "line-39"))
		d.Call("terminal.close", M{"id": id})
	})
}

// output joins the text of terminal frames.
func output(items []any) string {
	var b strings.Builder
	for _, it := range items {
		m, _ := it.(M)
		s, _ := m["dataBase64"].(string)
		b.WriteString(unb64(s))
	}
	return b.String()
}

// kpiWidget is a small valid widget.
const kpiWidget = `{"version":1,"state":{"env":"prod","showBaseline":true,"budgetMs":120},"root":{"type":"column","gap":12,"children":[{"type":"row","justify":"between","align":"center","wrap":true,"gap":8,"children":[{"type":"tabs","stateKey":"env","options":[{"value":"prod","label":"Production"},{"value":"staging","label":"Staging"}]},{"type":"toggle","stateKey":"showBaseline","label":"Show baseline"}]},{"type":"grid","columns":3,"gap":10,"children":[{"type":"stat","label":"P95 Latency ({{env}})","value":"84 ms","delta":"-12%","deltaTone":"success","when":{"stateKey":"env","equals":"prod"},"sparkline":[112,104,96,91,88,84]},{"type":"stat","label":"P95 Latency ({{env}})","value":"62 ms","delta":"-4%","deltaTone":"success","when":{"stateKey":"env","equals":"staging"},"sparkline":[70,68,66,65,63,62]},{"type":"stat","label":"SLO Budget","tone":"accent","expr":{"stateKey":"budgetMs","multiply":1,"decimals":0,"suffix":" ms"}},{"type":"stat","label":"Error Rate","value":"0.14%","delta":"+0.02%","deltaTone":"warning"}]},{"type":"slider","stateKey":"budgetMs","label":"Latency budget target","min":50,"max":250,"step":10,"unit":"ms"},{"type":"chart","chartKind":"bar","title":"Latency by Endpoint ({{env}})","categories":["auth","search","checkout","sync"],"unit":"ms","height":220,"series":[{"name":"Current","tone":"chart1","values":[42,84,108,65]},{"name":"Baseline","tone":"chart2","values":[49,96,121,74],"visibleWhen":{"stateKey":"showBaseline","equals":true}}]},{"type":"row","gap":8,"children":[{"type":"button","label":"Investigate checkout in {{env}}","tone":"accent","action":{"type":"send_prompt","prompt":"Profile the checkout endpoint latency regression in {{env}} against a {{budgetMs}}ms budget."}},{"type":"button","label":"Copy summary","action":{"type":"copy","text":"Environment={{env}} Budget={{budgetMs}}ms"}}]}]}}`
