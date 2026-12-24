package scenarios

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"strings"
	"time"

	"nova-conformance/internal/harness"
)

type opts = harness.CLIOpts

func init() {
	for _, bin := range []string{"nova", "novad"} {
		addFor(bin, "cli/"+bin+"-basics", func(w *World) {
			id := func(c string) string { return bin + " " + c }
			hideVersion(w)
			w.CLI(id("help"), opts{}, "help")
			w.CLI(id("help"), opts{Label: "flag"}, "--help")
			w.CLI(id("help"), opts{Label: "short"}, "-h")
			w.CLI(id("version"), opts{}, "version")
			w.CLI(id("version"), opts{Label: "flag"}, "--version")
			w.CLI(id("version"), opts{Label: "short"}, "-v")
			if bin == "novad" {
				w.CLI(id("help"), opts{Label: "unknown command"}, "frobnicate")
			}
			data := w.Path("data")
			w.CLI(id("status"), opts{Label: "nothing runs"}, "status", "--data-dir", data)
			w.CLI(id("status"), opts{Label: "nothing runs, json"}, "status", "--data-dir", data, "--json")
			w.CLI(id("status"), opts{Label: "bad flag"}, "status", "--nope")
			w.CLI(id("status"), opts{Label: "help"}, "status", "--help")
			w.CLI(id("stop"), opts{Label: "nothing runs"}, "stop", "--data-dir", data)
			w.CLI(id("pair"), opts{Label: "nothing runs"}, "pair", "--data-dir", data)
			w.CLI(id("mcp"), opts{Label: "nothing runs"}, "mcp", "--data-dir", data, "--thread", "t")
			w.CLI(id("browser-mcp"), opts{Label: "no directory"}, "browser-mcp")
			w.CLI(id("daemon"), opts{Label: "bad flag"}, "daemon", "--nope")
			w.CLI(id("daemon"), opts{Label: "open address without a token"}, "daemon", "--data-dir", data, "--listen", "0.0.0.0:0")
			w.CLI(id("daemon"), opts{Label: "dev build on prod data"}, "daemon", "--dev", "--data-dir", w.Path("home/.glitched-nova"))
			if bin == "nova" {
				w.CLI(id("daemon"), opts{Label: "check sqlite"}, "daemon", "--check-sqlite", w.Path("work/check.sqlite"))
			}

			d := w.Daemon("data")
			d.Poll(3*second, func() bool { return strings.Contains(d.Output(), "\n") })
			w.Record("cli:"+id("daemon"), "first line", strings.SplitN(d.Output(), "\n", 2)[0])
			w.CLI(id("status"), opts{Label: "running"}, "status", "--data-dir", data)
			w.CLI(id("status"), opts{Label: "running, json"}, "status", "--data-dir", data, "--json")
			w.CLI(id("status"), opts{Label: "data directory from the environment", Env: map[string]string{"NOVA_DATA_DIR": data}}, "status")
			w.CLI(id("daemon"), opts{Label: "second daemon"}, "daemon", "--data-dir", data, "--port", "0")
			w.CLI(id("pair"), opts{}, "pair", "--data-dir", data, "--ttl", "5m", "--label", "x")
			w.CLI(id("pair"), opts{Label: "json"}, "pair", "--data-dir", data, "--json")
			w.CLI(id("pair"), opts{Label: "ttl too long"}, "pair", "--data-dir", data, "--ttl", "1000h")
			w.CLI(id("pair"), opts{Label: "bad ttl"}, "pair", "--data-dir", data, "--ttl", "soon")
			w.CLI(id("stop"), opts{}, "stop", "--data-dir", data)
			w.Record("daemon exit", "after stop", M{"exited": d.WaitExit(10 * time.Second), "files": d.Files("daemon.lock")})
			// The original often dies before it removes this file.
			w.Remove("data/daemon.json")
			w.CLI(id("status"), opts{Label: "after stop"}, "status", "--data-dir", data)

			// A token file that does not exist is not an error: the daemon
			// starts with its own tokens.
			missing := w.Daemon("notoken", "--remote-token-file", w.Path("nope"))
			missing.CallAs("missing token file", "tag.list", nil)
			w.MustWrite("token", "a-static-remote-token-of-some-length\n")
			_ = os.Chmod(w.Path("token"), 0o600)
			r := w.Daemon("remote", "--remote-token-file", w.Path("token"))
			c := r.Dial("a-static-remote-token-of-some-length")
			c.CallAs("static token", "tag.list", nil)
			c.Close()
			e := w.DaemonEnv("fromenv", map[string]string{"MY_TOKEN": "another-static-remote-token-value"}, "--remote-token-env", "MY_TOKEN")
			c = e.Dial("another-static-remote-token-value")
			c.CallAs("static token from the environment", "tag.list", nil)
			c.Close()
		})

		addFor(bin, "cli/"+bin+"-pool", func(w *World) {
			hideVersion(w)
			d := w.Daemon("data")
			run := func(id, label string, o opts, args ...string) *harness.Res {
				o.Label = label
				return w.CLI(id, o, append([]string{"pool"}, append(args, "--data-dir", d.DataDir)...)...)
			}
			w.CLI(bin+" pool", opts{Label: "help"}, "pool", "--help")
			w.CLI(bin+" pool", opts{Label: "nothing"}, "pool")
			w.CLI(bin+" pool", opts{Label: "unknown"}, "pool", "dance")
			w.CLI(bin+" pool", opts{Label: "no daemon"}, "pool", "status", "--data-dir", w.Path("nope"))
			run("pool status", "empty", opts{}, "status")
			run("pool status", "json", opts{}, "status", "--json")
			run("pool account list", "empty", opts{}, "account", "list")
			a := run("pool account add", "json", opts{}, "account", "add", "--provider", "claude", "--api-key", "sk-ant-aaaaaaaaaaaaaaaaaaaa", "--label", "One", "--json")
			id := a.Str("account.id")
			run("pool account add", "from stdin", opts{Stdin: "sk-ant-bbbbbbbbbbbbbbbbbbbb\n"}, "account", "add", "--provider", "claude", "--api-key-stdin", "--label", "Two", "--priority", "4")
			run("pool account add", "no source", opts{}, "account", "add", "--provider", "claude")
			run("pool account add", "bad provider", opts{}, "account", "add", "--provider", "gemini", "--api-key", "x")
			run("pool account add", "login needs the network", opts{Loose: []string{"stderr"}}, "account", "add", "--provider", "codex", "--login")
			run("pool account list", "two", opts{}, "account", "list")
			l := run("pool account ls", "json", opts{}, "account", "ls", "--json")
			run("pool account disable", "", opts{}, "account", "disable", id)
			run("pool account enable", "", opts{}, "account", "enable", id, "--json")
			run("pool account priority", "", opts{}, "account", "priority", id, "7")
			run("pool account priority", "not a number", opts{}, "account", "priority", id, "high")
			run("pool account reorder", "", opts{}, "account", "reorder", "claude", l.Str("accounts.1.id"), l.Str("accounts.0.id"))
			run("pool account refresh", "", opts{Loose: []string{"stdout", "stderr"}}, "account", "refresh", id)
			run("pool account login-complete", "unknown session", opts{}, "account", "login-complete", "--session", "nope", "--code", "x")
			run("pool account login-complete", "code from stdin", opts{Stdin: "x\n"}, "account", "login-complete", "--session", "nope", "--code-stdin")
			run("pool account login-poll", "unknown session", opts{}, "account", "login-poll", "--session", "nope")
			run("pool routing", "show", opts{}, "routing", "claude")
			run("pool routing", "on", opts{}, "routing", "claude", "--on")
			run("pool routing", "off", opts{}, "routing", "claude", "--off", "--json")
			run("pool routing", "both", opts{}, "routing", "claude", "--on", "--off")
			run("pool config", "", opts{}, "config")
			run("pool config set", "", opts{}, "config", "set", "routingMode", "weekly-reset")
			run("pool config set", "number", opts{}, "config", "set", "switchThreshold", "0.7", "--json")
			run("pool config set", "bad key", opts{}, "config", "set", "colour", "red")
			t := d.Call("thread.create", M{"title": "Bypass"})
			run("pool bypass", "", opts{}, "bypass", t.Str("id"))
			run("pool bypass", "off", opts{}, "bypass", t.Str("id"), "--off")
			run("pool token rotate", "", opts{}, "token", "rotate")
			run("pool token rotate", "unknown host", opts{}, "token", "rotate", "nope")
			run("pool status", "with accounts", opts{}, "status")
			run("pool account remove", "", opts{}, "account", "remove", id)
			run("pool account rm", "missing", opts{}, "account", "rm", "nope")
			run("pool account remove", "no id", opts{}, "account", "remove")
			run("pool status", "unknown flag", opts{}, "status", "--shiny")
		})
	}

	addFor("nova", "cli/nova-hub", func(w *World) {
		hideVersion(w)
		d := w.Daemon("remote")
		data := w.Path("client")
		run := func(id, label string, o opts, args ...string) *harness.Res {
			o.Label = label
			return w.CLI("nova hub"+id, o, append([]string{"hub"}, args...)...)
		}
		run("", "help", opts{}, "help")
		run("", "nothing", opts{})
		run("", "unknown", opts{}, "dance")
		run(" list", "fresh", opts{}, "list", "--data-dir", data)
		run(" list", "fresh, json", opts{}, "ls", "--data-dir", data, "--json")
		code := d.Call("host.pairCreate", M{})
		run(" add", "pair", opts{}, "add", d.URL, "--pair", code.Str("code"), "--name", "Far hub", "--data-dir", data)
		w.MustWrite("token", d.Token(false)+"\n")
		_ = os.Chmod(w.Path("token"), 0o600)
		run(" add", "token file, json", opts{}, "add", "--address", d.URL, "--token-file", w.Path("token"), "--use", "--data-dir", data, "--json")
		run(" add", "token from the environment", opts{Env: map[string]string{"TOK": d.Token(false)}}, "add", d.URL, "--token-env", "TOK", "--data-dir", w.Path("client2"))
		run(" add", "empty variable", opts{}, "add", d.URL, "--token-env", "NOT_SET", "--data-dir", data)
		run(" add", "no token", opts{}, "add", d.URL, "--data-dir", data)
		run(" add", "wrong token", opts{Env: map[string]string{"NOVA_HUB_TOKEN": "wrong"}}, "add", d.URL, "--data-dir", data)
		run(" add", "bad code", opts{}, "add", d.URL, "--pair", "NOVA-AAAA-AAAA", "--data-dir", data)
		run(" add", "bad address", opts{}, "add", "::::", "--data-dir", data)
		run(" add", "nobody there", opts{Loose: []string{"stderr"}}, "add", "http://127.0.0.1:1", "--pair", "NOVA-AAAA-AAAA", "--data-dir", data)
		run(" list", "two", opts{}, "list", "--data-dir", data)
		run(" list", "two, json", opts{}, "list", "--json", "--data-dir", data)
		run(" use", "local", opts{}, "use", "local", "--data-dir", data)
		run(" use", "by name", opts{}, "switch", "Far hub", "--json", "--data-dir", data)
		run(" use", "missing", opts{}, "use", "nope", "--data-dir", data)
		run(" use", "nothing", opts{}, "use", "--data-dir", data)
		run(" remove", "", opts{}, "remove", "Far hub", "--data-dir", data)
		run(" remove", "missing", opts{}, "rm", "nope", "--data-dir", data)
		run(" remove", "local", opts{}, "delete", "local", "--data-dir", data)
		run(" list", "at the end", opts{}, "list", "--data-dir", data)
		w.Record("files", "client directory", w.Modes("client"))
	})

	add("browser/mcp", func(w *World) {
		// No app: every tool explains that.
		_ = os.Mkdir(w.Path("app"), 0o700)
		m := w.MCPProcess("browser", nil, "browser-mcp", "-dir", w.Path("app"), "-thread", "thr_x")
		m.Request("initialize", "initialize", M{"protocolVersion": "2025-03-26", "capabilities": M{}, "clientInfo": M{"name": "c", "version": "1"}})
		m.Request("old protocol", "initialize", M{"protocolVersion": "1999-01-01"})
		m.Request("ping", "ping", nil)
		m.Request("tools", "tools/list", nil)
		m.Request("unknown method", "resources/list", nil)
		m.Request("unknown tool", "tools/call", M{"name": "browser_dance"})
		m.ToolAs("no app", "browser_tabs", M{})
		// A stand-in for the app's end of the socket.
		ln, err := net.Listen("unix", w.Path("app/browser.sock"))
		if err != nil {
			panic(err)
		}
		defer ln.Close()
		_ = os.Chmod(w.Path("app/browser.sock"), 0o600)
		w.MustWrite("app/browser.token", "bridge-token")
		_ = os.Chmod(w.Path("app/browser.token"), 0o600)
		calls := make(chan any, 32)
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				line, _ := bufio.NewReader(c).ReadString('\n')
				var req M
				_ = json.Unmarshal([]byte(line), &req)
				calls <- req
				res := M{"text": "did " + req["tool"].(string)}
				switch req["tool"] {
				case "browser_screenshot":
					res = M{"image": pngPixel, "mimeType": "image/png", "text": "shot"}
				case "browser_select":
					res = M{"error": "no such option"}
				}
				raw, _ := json.Marshal(res)
				_, _ = c.Write(append(raw, '\n'))
				_ = c.Close()
			}
		}()
		for _, t := range []struct {
			name string
			args M
		}{
			{"browser_tabs", M{"action": "list"}}, {"browser_navigate", M{"url": "https://example.com"}}, {"browser_snapshot", M{}}, {"browser_screenshot", M{}},
			{"browser_click", M{"ref": "e1"}}, {"browser_type", M{"ref": "e1", "text": "hi"}}, {"browser_select", M{"ref": "e1", "values": L{"a"}}},
			{"browser_scroll", M{"direction": "down"}}, {"browser_wait_for", M{"text": "x"}},
		} {
			m.Tool(t.name, t.args)
		}
		var seen []any
		for len(calls) > 0 {
			seen = append(seen, <-calls)
		}
		w.Record("browser bridge", "what the app received", seen)
		w.Record("cli:nova browser-mcp", "exit when input ends", M{"clean": m.Close() == nil})
	})
}

// hideVersion hides the build ID, which is a hash of the binary.
func hideVersion(w *World) {
	out := w.Output("version")
	if b := between(out, "(build ", ","); b != "" {
		w.Hide(b, "BUILD")
	}
}
