package scenarios

import (
	"encoding/json"
	"fmt"
	"sort"

	"nova-conformance/internal/harness"
	"nova-conformance/internal/inventory"
)

// noParams are methods that don't look at their params, so nothing is wrong with a list.
var noParams = map[string]bool{
	"daemon.shutdown":        true,
	"captain.list":           true,
	"daemon.health":          true,
	"daemon.info":            true,
	"folder.list":            true,
	"host.pairRevoke":        true,
	"issue.labelList":        true,
	"issue.stateList":        true,
	"launch.list":            true,
	"pool.account.list":      true,
	"pool.config.get":        true,
	"pool.login.claudeStart": true,
	"pool.login.codexStart":  true,
	"pool.status":            true,
	"sandbox.providers":      true,
	"settings.get":           true,
	"settings.themeList":     true,
	"tag.list":               true,
}

func init() {
	// Agents read these messages, and correct their calls by them.
	add("daemon/wrong-types", func(w *World) {
		d := w.Daemon("data")
		inv, err := inventory.Load()
		if err != nil {
			panic(err)
		}
		c := d.Full()
		raw := func(label, method, params string) {
			w.Record("frame", label, c.RawFrame(`{"id":0,"method":"`+method+`","params":`+params+`}`))
		}
		// The message names the type a method reads.
		for _, m := range inv.Methods {
			if !noParams[m.Name] {
				raw(m.Name, m.Name, `[]`)
			}
		}
		for _, x := range [][3]string{
			{"a plain field", "thread.get", `{"id":5}`},
			{"another case", "thread.get", `{"ID":{}}`},
			{"a number with a fraction", "message.list", `{"limit":1.5}`},
			{"a number too large", "message.list", `{"limit":1e30}`},
			{"a named type", "thread.create", `{"title":"a","kind":3}`},
			{"a pointer", "thread.update", `{"id":"a","title":5}`},
			{"a pointer to a flag", "thread.update", `{"id":"a","titleCustom":"yes"}`},
			{"a list", "issue.create", `{"title":"a","labelIds":"x"}`},
			{"a list's element", "issue.create", `{"title":"a","labelIds":["x",5]}`},
			{"a nested struct", "captain.create", `{"title":"a","meta":[]}`},
			{"a field of a nested struct", "captain.create", `{"title":"a","meta":{"alias":5}}`},
			{"a map", "terminal.create", `{"env":[]}`},
			{"a map's value", "terminal.create", `{"env":{"a/b~c":5}}`},
			{"a list of structs", "project.setupUpdate", `{"hooks":{}}`},
			{"a field of a list's struct", "project.setupUpdate", `{"hooks":[{},{"name":5}]}`},
			{"a struct that is a list's element", "project.setupUpdate", `{"hooks":[5]}`},
			{"a time", "issue.create", `{"title":"a","dueDate":5}`},
			{"a text that is no time", "issue.create", `{"title":"a","dueDate":"tomorrow"}`},
			{"a day that isn't", "issue.create", `{"title":"a","dueDate":"2026-02-30T01:02:03Z"}`},
			{"an anonymous struct", "host.pairRedeem", `{"code":5}`},
			{"the first of two", "thread.get", `{"x":1,"id":true,"ID":[]}`},
		} {
			raw(x[0], x[1], x[2])
		}
		for _, x := range [][2]string{
			{"redeem: a list", `[]`}, {"redeem: a number", `{"code":5}`}, {"redeem: nothing", ``}, {"redeem: half a value", `{"code":"a"`},
			{"redeem: a value and more", `{"label":5} x`},
		} {
			d.HTTP("POST /api/pair/redeem", "/api/pair/redeem", harness.HTTPOpts{Label: x[0], Header: map[string]string{"Content-Type": "application/json"}, Body: x[1]})
		}
	})

	addSlow("mcptools/wrong-types", func(w *World) {
		d := w.Daemon("data")
		_, p := repoProject(w, d, "alpha")
		t := d.Call("thread.create", M{"title": "Tools", "projectId": p.Str("id"), "worktreeMode": "checkout"})
		m := d.MCP(t.Str("id"), p.Str("id"), expose)
		list := m.Request("every tool", "tools/list", nil)
		var tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties map[string]struct {
					Type string `json:"type"`
				} `json:"properties"`
			} `json:"inputSchema"`
		}
		text, _ := json.Marshal(list.Get("result.tools"))
		if err := json.Unmarshal(text, &tools); err != nil {
			w.Record("harness", "tools", M{"harnessError": err.Error()})
		}
		sort.Slice(tools, func(a, b int) bool { return tools[a].Name < tools[b].Name })
		for _, tool := range tools {
			var names []string
			for name := range tool.InputSchema.Properties {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				wrong := []string{`5`}
				switch tool.InputSchema.Properties[name].Type {
				case "integer":
					wrong = []string{`"x"`, `1.5`}
				case "number", "boolean":
					wrong = []string{`"x"`}
				case "array":
					wrong = []string{`{}`, `[5]`}
				}
				for _, v := range wrong {
					m.Raw(fmt.Sprintf("%s %s: %s", tool.Name, name, v),
						`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+tool.Name+`","arguments":{"`+name+`":`+v+`}}}`)
				}
			}
		}
		for _, x := range [][3]string{
			{"a field of a list's struct", "todos_set", `{"todos":[{"title":"a"},{"title":5}]}`},
			{"a list in a list's struct", "clarify_questions", `{"questions":[{"question":"a","options":{}}]}`},
			{"a field of an unnamed struct", "reply_actions", `{"actions":[{"label":5}]}`},
			{"a flag in a list's struct", "request_credentials", `{"fields":[{"name":"a","required":"x"}]}`},
		} {
			m.Raw(x[0], `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+x[1]+`","arguments":`+x[2]+`}}`)
		}
		m.Raw("params that are a list", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":[]}`)
		m.Raw("a name that is a number", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":5}}`)
		m.Raw("a method that is a number", `{"jsonrpc":"2.0","id":1,"method":5}`)
		m.Raw("a message that is a list", `[]`)
	})
}
