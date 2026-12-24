package scenarios

import (
	"net/http"
	"time"

	"nova-conformance/internal/harness"
)

const day = 24 * time.Hour

func init() {
	add("daemon/info", func(w *World) {
		d := w.Daemon("data")
		d.HTTP("GET /healthz", "/healthz", harness.HTTPOpts{Label: "without a token"})
		d.HTTP("GET /healthz", "/healthz", harness.HTTPOpts{Label: "wrong verb"})
		d.Call("daemon.info", nil)
		d.Call("daemon.info", M{})
		d.Call("daemon.health", nil)
		d.Agent().CallAs("agent", "daemon.health", nil)
		d.Agent().CallAs("agent", "daemon.info", nil)
		d.Full().CallAs("unknown method", "daemon.nope", nil)
		d.Agent().CallAs("unknown method as agent", "daemon.nope", nil)
		w.Record("schema", "database schema", d.Schema())
	})

	add("daemon/frames", func(w *World) {
		d := w.Daemon("data")
		c := d.Full()
		raw := func(label, frame string) {
			w.Record("frame", label, c.RawFrame(frame))
		}
		raw("not json", "{nope")
		raw("number as a frame", "42")
		raw("no method", `{"id":0}`)
		raw("params of the wrong type", `{"id":0,"method":"tag.create","params":[1]}`)
		raw("string where a number belongs", `{"id":0,"method":"thread.list","params":{"limit":"ten"}}`)
		raw("null params", `{"id":0,"method":"tag.list","params":null}`)
		raw("unknown field", `{"id":0,"method":"tag.create","params":{"name":"a","bogus":1}}`)
		raw("command id is accepted", `{"id":0,"method":"tag.list","commandId":"c1"}`)
		raw("escapes", `{"id":0,"method":"tag.create","params":{"name":"<b>&\u2028\ud83d\ude00"}}`)
		w.Record("frame", "two requests in one message", c.RawFrames("{\"id\":0,\"method\":\"daemon.shutdownx\"}\n\n{\"id\":0,\"method\":\"tag.nope\"}\n", 2))
		// A cancel or ack for nothing is ignored.
		_ = c.Write(`{"id":99,"cancel":true}`)
		_ = c.Write(`{"id":99,"ack":4}`)
		c.CallAs("after stray cancel and ack", "tag.list", nil)
	})

	add("daemon/auth", func(w *World) {
		d := w.Daemon("data")
		dial := func(label, path string, h http.Header, protocols ...string) {
			c, resp := d.DialWith(path, h, protocols)
			res := M{"connected": resp != nil && resp.StatusCode == http.StatusSwitchingProtocols}
			if resp != nil {
				res["status"] = resp.StatusCode
				res["protocol"] = resp.Header.Get("Sec-WebSocket-Protocol")
			}
			w.Record("http:GET /ws", label, res)
			c.Close()
		}
		bearer := func(t string) http.Header { return http.Header{"Authorization": {"Bearer " + t}} }
		dial("full token", "/ws", bearer(d.Token(false)))
		dial("agent token", "/ws", bearer(d.Token(true)))
		dial("no token", "/ws", nil)
		dial("wrong token", "/ws", bearer("nope"))
		dial("lower case scheme", "/ws", http.Header{"Authorization": {"bearer " + d.Token(false)}})
		dial("bare token", "/ws", http.Header{"Authorization": {d.Token(false)}})
		dial("X-Nova-Token", "/ws", http.Header{"X-Nova-Token": {d.Token(false)}})
		dial("subprotocol bearer", "/ws", nil, "nova-bearer."+d.Token(false))
		dial("wrong subprotocol", "/ws", nil, "nova-bearer.nope")
		for _, o := range []string{"http://localhost:3000", "http://127.0.0.1", "http://[::1]:80", "mygo://app", "nova://x", "https://evil.example", "null", "file://"} {
			h := bearer(d.Token(false))
			h.Set("Origin", o)
			dial("origin "+o, "/ws", h)
		}
		tk := func(token string) string {
			r := d.HTTP("POST /api/ws-ticket", "/api/ws-ticket", harness.HTTPOpts{Token: token})
			w.Hide(r.Str("ticket"), "TICKET")
			return r.Str("ticket")
		}
		t := tk(d.Token(false))
		dial("ticket", "/ws?ticket="+t, nil)
		dial("ticket again", "/ws?ticket="+t, nil)
		dial("ticket subprotocol", "/ws", nil, "nova-ticket."+tk(d.Token(true)))
		tk("")
		d.HTTP("POST /api/ws-ticket", "/api/ws-ticket", harness.HTTPOpts{Label: "nova token header", Header: map[string]string{"X-Nova-Token": d.Token(true)}})
		d.HTTP("GET /ws", "/nothing", harness.HTTPOpts{Label: "unknown route"})
	})

	add("daemon/shutdown", func(w *World) {
		d := w.Daemon("data")
		d.HTTP("POST /api/shutdown", "/api/shutdown", harness.HTTPOpts{Label: "no token"})
		d.HTTP("POST /api/shutdown", "/api/shutdown", harness.HTTPOpts{Label: "agent", Token: d.Token(true)})
		d.Agent().CallAs("agent", "daemon.shutdown", nil)
		d.HTTP("POST /api/shutdown", "/api/shutdown", harness.HTTPOpts{Label: "full", Token: d.Token(false)})
		w.Record("daemon exit", "after HTTP shutdown", M{"exited": d.WaitExit(10 * time.Second), "files": d.Files("daemon.json", "ipc-token", "host-id", "daemon.lock")})
		d.Launch()
		// The connection may close before the answer is written.
		r := d.Peek("daemon.shutdown", M{"force": true})
		w.Record("rpc:daemon.shutdown", "answered or closed", r.Get("ok") == true || r.Closed())
		w.Record("daemon exit", "after RPC shutdown", M{"exited": d.WaitExit(10 * time.Second)})
	})

	add("tags/crud", func(w *World) {
		d := w.Daemon("data")
		ev := d.Full().Stream("tags and folders", "subscribe.events", M{"tables": L{"tags", "thread_tags"}})
		d.Call("tag.list", nil)
		a := d.Call("tag.create", M{"name": "urgent", "color": "#ff0000"})
		b := d.Call("tag.create", M{"name": "  later  "})
		d.Full().CallAs("duplicate name", "tag.create", M{"name": "urgent"})
		d.Full().CallAs("empty name", "tag.create", M{"name": " "})
		d.Call("tag.update", M{"id": a.Str("id"), "name": "now"})
		d.Call("tag.update", M{"id": a.Str("id"), "color": ""})
		d.Full().CallAs("not found", "tag.update", M{"id": "missing", "name": "x"})
		t := d.Call("thread.create", M{"title": "Tagged"})
		d.Call("tag.assign", M{"tagId": a.Str("id"), "threadId": t.Str("id")})
		d.Full().CallAs("twice", "tag.assign", M{"tagId": a.Str("id"), "threadId": t.Str("id")})
		d.Full().CallAs("missing tag", "tag.assign", M{"tagId": "missing", "threadId": t.Str("id")})
		d.Full().CallAs("missing thread", "tag.assign", M{"tagId": a.Str("id"), "threadId": "missing"})
		d.Full().CallAs("by tag", "thread.list", M{"tagId": a.Str("id")})
		d.Call("tag.unassign", M{"tagId": a.Str("id"), "threadId": t.Str("id")})
		d.Full().CallAs("not assigned", "tag.unassign", M{"tagId": b.Str("id"), "threadId": t.Str("id")})
		d.Call("tag.assign", M{"tagId": b.Str("id"), "threadId": t.Str("id")})
		d.Call("tag.delete", M{"id": b.Str("id")})
		d.Full().CallAs("not found", "tag.delete", M{"id": "missing"})
		d.Call("thread.get", M{"id": t.Str("id")})
		d.Call("tag.list", nil)
		d.Agent().CallAs("agent", "tag.list", nil)
		ev.UntilHint("tags", "delete")
		ev.Quiet(100 * time.Millisecond).Record()
	})

	add("folders/crud", func(w *World) {
		d := w.Daemon("data")
		ev := d.Full().Stream("folders", "subscribe.events", M{"tables": L{"folders", "folder_items"}})
		d.Call("folder.list", nil)
		a := d.Call("folder.create", M{"name": "Work", "icon": "briefcase", "color": "#123456"})
		b := d.Call("folder.create", M{"name": "Home"})
		c := d.Call("folder.create", M{"name": "Work"})
		d.Full().CallAs("empty name", "folder.create", M{"name": ""})
		d.Call("folder.update", M{"id": a.Str("id"), "name": "Office", "collapsed": true})
		d.Full().CallAs("nothing to change", "folder.update", M{"id": a.Str("id")})
		d.Full().CallAs("not found", "folder.update", M{"id": "missing", "name": "x"})
		d.Call("folder.reorder", M{"folderIds": L{c.Str("id"), a.Str("id"), b.Str("id")}})
		d.Full().CallAs("unknown and missing ids", "folder.reorder", M{"folderIds": L{"missing", b.Str("id")}})
		d.Full().CallAs("empty", "folder.reorder", M{"folderIds": L{}})
		t1 := d.Call("thread.create", M{"title": "One"})
		t2 := d.Call("thread.create", M{"title": "Two", "folderId": a.Str("id")})
		d.Call("folder.assignThread", M{"folderId": a.Str("id"), "threadId": t1.Str("id"), "position": 0})
		d.Full().CallAs("move", "folder.assignThread", M{"folderId": b.Str("id"), "threadId": t1.Str("id"), "position": 5})
		d.Full().CallAs("missing folder", "folder.assignThread", M{"folderId": "missing", "threadId": t1.Str("id")})
		d.Call("folder.list", nil)
		d.Full().CallAs("by folder", "thread.list", M{"folderId": a.Str("id")})
		d.Call("folder.unassignThread", M{"folderId": b.Str("id"), "threadId": t1.Str("id")})
		d.Full().CallAs("not in it", "folder.unassignThread", M{"folderId": b.Str("id"), "threadId": t2.Str("id")})
		d.Call("folder.delete", M{"id": a.Str("id")})
		d.Full().CallAs("not found", "folder.delete", M{"id": "missing"})
		d.Call("thread.get", M{"id": t2.Str("id")})
		d.Call("folder.list", nil)
		ev.UntilHint("folders", "delete")
		ev.Quiet(100 * time.Millisecond).Record()
	})
}
