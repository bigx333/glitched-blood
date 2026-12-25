package scenarios

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"nova-conformance/internal/harness"
)

const (
	second = time.Second
	ms     = time.Millisecond
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// pngPixel is a 1x1 PNG.
var pngPixel = func() []byte {
	raw, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
	return raw
}()

// repoProject creates a repository and registers it as a project.
func repoProject(w *World, d *harness.Daemon, name string) (dir string, project *harness.Res) {
	dir = w.Repo(name)
	return dir, d.Call("project.create", M{"name": name, "rootPath": dir})
}

// say sends a prompt and waits until the turn is over.
func say(d *harness.Daemon, thread, text string) *harness.Res {
	r := d.Full().CallAs(strings.TrimSpace(strings.SplitN(text, "\n", 2)[0]), "message.send", M{"threadId": thread, "text": text})
	settle(d, thread)
	return r
}

// settle waits until nothing runs. The thread is named for the reader: the
// wait covers every thread, because one turn's end can start another.
func settle(d *harness.Daemon, thread string) bool {
	_ = thread
	return d.WaitQuiet()
}

// reported waits until n crew or subagent reports reached a thread and the
// turns they start are over. The daemon holds reports back for 350 ms to merge
// them, so a thread that looks idle may still have one coming.
func reported(d *harness.Daemon, thread string, n int) bool {
	ok := d.Poll(6*second, func() bool {
		r := d.Peek("message.list", M{"threadId": thread, "limit": 200})
		return r.Unknown() || r.Err() != "" || reportCount(r) >= n
	})
	settle(d, thread)
	return ok
}

// reportCount counts the reports in a thread's notifications; a merged one
// lists several.
func reportCount(r *harness.Res) int {
	n := 0
	items, _ := r.Get("turnItems").([]any)
	for _, it := range items {
		m, _ := it.(M)
		if m["kind"] != "notification" {
			continue
		}
		s, _ := m["inputSummary"].(string)
		in, _ := parseJSON(s).(M)
		list, _ := in["reports"].([]any)
		n += max(1, len(list))
	}
	return n
}

// scheduling waits until the daemon plans automations: the original answers
// requests a moment before it does, and then leaves out the next run.
func scheduling(w *World, d *harness.Daemon) {
	r := d.Peek("automation.create", M{"name": "probe", "prompt": "x", "cronExpr": "0 0 1 1 *", "timezone": "UTC", "enabled": true})
	id := M{"id": r.Str("id")}
	w.Hide(r.Str("id"), "PROBE")
	if r.Unknown() || r.Err() != "" {
		return
	}
	d.Poll(5*second, func() bool { return d.Peek("automation.get", id).Get("nextRunAt") != nil })
	d.Peek("automation.delete", id)
}

// predicted waits for the side job that predicts the next message after a turn
// of Codex or Antigravity. It runs when the thread is idle again, and the next
// call would end it.
func predicted(d *harness.Daemon, provider, thread string) {
	if provider != "claude" {
		d.Poll(8*second, func() bool {
			return d.Peek("thread.promptSuggestion", M{"id": thread}).Get("suggestion") != nil
		})
	}
}

// soon gives something that only one of the two programs may do a second and a
// half to happen. Where it doesn't, that is no fault of the wait.
func soon(happened func() bool) {
	for range 60 {
		if happened() {
			return
		}
		sleep(25)
	}
}

// openGate lets a turn with the prompt tag [gate:name] finish.
func openGate(w *World, name string) { w.MustWrite("gates/"+name, "") }

// pausedAt waits until a running turn's reply is stored as far as text, after which the agent says
// nothing for now. The original never stores it (bug 139), so it has had plenty of time by the end.
func pausedAt(d *harness.Daemon, thread, text string) {
	for end := time.Now().Add(1500 * time.Millisecond); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if strings.Contains(d.Peek("message.list", M{"threadId": thread}).Text(), text) {
			return
		}
	}
}

// messages records a thread's conversation.
func messages(d *harness.Daemon, thread, label string) *harness.Res {
	return d.Full().CallAs(label, "message.list", M{"threadId": thread})
}

func providerThread(d *harness.Daemon, provider, model, title string, extra M) *harness.Res {
	p := M{"title": title, "providerId": provider, "modelId": model}
	for k, v := range extra {
		p[k] = v
	}
	return d.Call("thread.create", p)
}

// recorder is an HTTP handler that remembers requests.
type recorder struct {
	mux  *http.ServeMux
	seen []any
}

func newRecorder() *recorder { return &recorder{mux: http.NewServeMux()} }

func (r *recorder) on(pattern string, status int, header M, body any) {
	r.mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range header {
			w.Header().Set(k, v.(string))
		}
		if s, ok := body.(string); ok {
			if w.Header().Get("Content-Type") == "" {
				w.Header().Set("Content-Type", "text/plain")
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(s))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	})
}

func readFile(p string) string {
	raw, err := os.ReadFile(p)
	if err != nil {
		return "(missing)"
	}
	return string(raw)
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func unb64(s string) string {
	raw, _ := base64.StdEncoding.DecodeString(s)
	return string(raw)
}
