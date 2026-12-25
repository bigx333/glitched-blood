package harness

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
)

const callTimeout = 20 * time.Second

// missingMark stands for a value an earlier step should have returned. Steps
// that would send it are reported as blocked instead of being run.
const missingMark = "\x00missing:"

// Res is a result the scenario can read values from.
type Res struct {
	w    *World
	step *Step
	val  any
	errv any
}

// Get follows a dotted path; list elements are numbers.
func (r *Res) Get(path string) any {
	v := r.val
	for _, p := range strings.Split(path, ".") {
		switch t := v.(type) {
		case map[string]any:
			v = t[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i >= len(t) {
				return nil
			}
			v = t[i]
		default:
			return nil
		}
	}
	return v
}

// Str returns the string at path, or a mark that blocks the steps using it.
func (r *Res) Str(path string) string {
	if s, ok := r.Get(path).(string); ok && s != "" {
		return s
	}
	key := "unrecorded call"
	if r.step != nil {
		key = r.step.Key
	}
	return missingMark + key + " " + path + "\x00"
}

// Int returns the number at path, or 0.
func (r *Res) Int(path string) int64 {
	n, _ := r.Get(path).(json.Number)
	f, _ := n.Float64()
	return int64(f)
}

// Len returns the length of the list at path.
func (r *Res) Len(path string) int {
	l, _ := r.Get(path).([]any)
	return len(l)
}

// Text is the whole answer or error as JSON, for looking for something in it.
func (r *Res) Text() string { return compact([]any{r.val, r.errv}) }

// Err returns the error code, or "".
func (r *Res) Err() string {
	m, _ := r.errv.(map[string]any)
	s, _ := m["code"].(string)
	return s
}

// Unknown reports that the daemon has no such method, or no daemon runs.
func (r *Res) Unknown() bool {
	m, _ := r.errv.(map[string]any)
	s, _ := m["message"].(string)
	return strings.Contains(s, "unknown RPC method") || r.Err() == "harness"
}

// Closed reports that the connection ended before an answer came.
func (r *Res) Closed() bool {
	m, _ := r.errv.(map[string]any)
	return r.Err() == "harness" && m["message"] == "connection closed"
}

// Loose compares the given result paths by presence only, for values such as
// operating system error texts that no port has to reproduce.
func (r *Res) Loose(paths ...string) *Res {
	if r.step != nil {
		r.step.loose = append(r.step.loose, paths...)
	}
	return r
}

// Conn is a WebSocket connection to the daemon.
type Conn struct {
	d    *Daemon
	ws   *websocket.Conn
	mu   sync.Mutex
	next uint64
	wait map[uint64]chan json.RawMessage
	err  error
	done chan struct{}
}

// Dial opens a connection with a bearer token.
func (d *Daemon) Dial(token string) *Conn {
	h := http.Header{}
	if token != "" {
		h.Set("Authorization", "Bearer "+token)
	}
	c, _ := d.DialWith("/ws", h, nil)
	return c
}

// DialWith opens a connection with full control over the handshake and
// returns the HTTP response.
func (d *Daemon) DialWith(path string, h http.Header, protocols []string) (*Conn, *http.Response) {
	c := &Conn{d: d, wait: map[uint64]chan json.RawMessage{}, done: make(chan struct{})}
	if d.err != nil {
		c.err = d.err
		close(c.done)
		return c, nil
	}
	ctx, cancel := ctxFor(10 * time.Second)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(d.URL, "http")+path, &websocket.DialOptions{HTTPHeader: h, Subprotocols: protocols})
	if err != nil {
		c.err = err
		close(c.done)
		return c, resp
	}
	ws.SetReadLimit(256 << 20)
	c.ws = ws
	go c.read()
	return c, resp
}

func (c *Conn) read() {
	defer close(c.done)
	for {
		ctx, cancel := ctxFor(10 * time.Minute)
		_, data, err := c.ws.Read(ctx)
		cancel()
		if err != nil {
			c.mu.Lock()
			c.err = err
			c.mu.Unlock()
			return
		}
		for _, line := range bytes.Split(data, []byte("\n")) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var head struct {
				ID uint64 `json:"id"`
			}
			_ = json.Unmarshal(line, &head)
			c.mu.Lock()
			ch := c.wait[head.ID]
			c.mu.Unlock()
			if ch != nil {
				ch <- append(json.RawMessage(nil), line...)
			}
		}
	}
}

// Close drops the connection.
func (c *Conn) Close() {
	if c.ws != nil {
		_ = c.ws.CloseNow()
		<-c.done
	}
}

func (c *Conn) open(size int) (uint64, chan json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	ch := make(chan json.RawMessage, size)
	c.wait[c.next] = ch
	return c.next, ch
}

func (c *Conn) drop(id uint64) {
	c.mu.Lock()
	delete(c.wait, id)
	c.mu.Unlock()
}

// Write sends one raw text frame.
func (c *Conn) Write(data string) error {
	c.mu.Lock()
	err := c.err
	c.mu.Unlock()
	if err != nil {
		return err
	}
	ctx, cancel := ctxFor(callTimeout)
	defer cancel()
	return c.ws.Write(ctx, websocket.MessageText, []byte(data))
}

func harnessErr(msg string) M {
	return M{"err": M{"code": "harness", "message": msg}}
}

func (c *Conn) roundTrip(req M) any {
	id, ch := c.open(4)
	defer c.drop(id)
	req["id"] = id
	raw, err := json.Marshal(req)
	if err != nil {
		return harnessErr(err.Error())
	}
	if err := c.Write(string(raw)); err != nil {
		return harnessErr("no connection: " + err.Error())
	}
	return c.await(ch, callTimeout)
}

func (c *Conn) await(ch chan json.RawMessage, max time.Duration) any {
	select {
	case line := <-ch:
		v, _ := decode(line).(map[string]any)
		delete(v, "id")
		return v
	case <-c.done:
		select {
		case line := <-ch:
			v, _ := decode(line).(map[string]any)
			delete(v, "id")
			return v
		default:
		}
		return harnessErr("connection closed")
	case <-time.After(c.d.w.remaining(max)):
		return harnessErr("no answer")
	}
}

func blockedBy(v any) string {
	raw, _ := json.Marshal(v)
	const enc = `\u0000missing:`
	i := bytes.Index(raw, []byte(enc))
	if i < 0 {
		return ""
	}
	rest := string(raw[i+len(enc):])
	rest, _, _ = strings.Cut(rest, `\u0000`)
	return "needs " + rest
}

func (c *Conn) result(step *Step, frame any) *Res {
	r := &Res{w: c.d.w, step: step}
	if m, ok := frame.(map[string]any); ok {
		r.val, r.errv = m["ok"], m["err"]
	}
	return r
}

// Call invokes a unary method and records the answer.
func (c *Conn) Call(method string, params any) *Res { return c.CallAs("", method, params) }

// CallAs is Call with a label that says what the step is about.
func (c *Conn) CallAs(label, method string, params any) *Res {
	return c.Command(label, "", method, params)
}

// Command is CallAs with a command ID, which lets a client repeat a request
// without it running twice.
func (c *Conn) Command(label, id, method string, params any) *Res {
	req := M{"method": method}
	if id != "" {
		req["commandId"] = id
	}
	if params != nil {
		req["params"] = params
	}
	if b := blockedBy(params); b != "" {
		st := c.d.w.add("rpc:"+method, label, roundTrip(params), nil)
		st.blocked = b
		return &Res{w: c.d.w, step: st}
	}
	frame := c.roundTrip(req)
	return c.result(c.d.w.add("rpc:"+method, label, roundTrip(params), frame), frame)
}

// CallAs is Full().CallAs.
func (d *Daemon) CallAs(label, method string, params any) *Res {
	return d.Full().CallAs(label, method, params)
}

// Peek invokes a method without recording it.
func (c *Conn) Peek(method string, params any) *Res {
	if blockedBy(params) != "" {
		return &Res{w: c.d.w, errv: harnessErr("blocked")["err"]}
	}
	req := M{"method": method}
	if params != nil {
		req["params"] = params
	}
	return c.result(nil, c.roundTrip(req))
}

// Start sends a request and returns a function that waits for and records the
// answer, for calls that overlap.
func (c *Conn) Start(label, method string, params any) (cancel func(), finish func() *Res) {
	id, ch := c.open(4)
	raw, _ := json.Marshal(M{"id": id, "method": method, "params": params})
	err := c.Write(string(raw))
	cancel = func() { _ = c.Write(fmt.Sprintf(`{"id":%d,"cancel":true}`, id)) }
	finish = func() *Res {
		defer c.drop(id)
		var frame any
		if err != nil {
			frame = harnessErr(err.Error())
		} else {
			frame = c.await(ch, callTimeout)
		}
		return c.result(c.d.w.add("rpc:"+method, label, roundTrip(params), frame), frame)
	}
	return cancel, finish
}

// Stream is a subscription. Items are collected in the background and
// recorded by Record.
type Stream struct {
	c      *Conn
	id     uint64
	method string
	label  string
	params any
	mu     sync.Mutex
	items  []any
	end    any
	change chan struct{}
	noAck  bool
	block  string
}

// Stream starts a streaming method.
func (c *Conn) Stream(label, method string, params any) *Stream {
	return c.stream(label, method, params, false)
}

// StreamNoAck starts a stream that never grants more output credit.
func (c *Conn) StreamNoAck(label, method string, params any) *Stream {
	return c.stream(label, method, params, true)
}

func (c *Conn) stream(label, method string, params any, noAck bool) *Stream {
	s := &Stream{c: c, method: method, label: label, params: params, change: make(chan struct{}, 1), noAck: noAck}
	if s.block = blockedBy(params); s.block != "" {
		s.end = M{"err": M{"code": "harness", "message": "blocked"}}
		return s
	}
	id, ch := c.open(1 << 16)
	s.id = id
	raw, _ := json.Marshal(M{"id": id, "method": method, "params": params})
	if err := c.Write(string(raw)); err != nil {
		s.end = harnessErr("no connection: " + err.Error())
		return s
	}
	if strings.HasPrefix(method, "subscribe.") && (method != "subscribe.events" || c.d.w.cfg.Original) {
		// The port promises for subscribe.events that later requests see the
		// subscription. The others need a moment to register, and in the
		// original this one too: it answers every request in a goroutine, and
		// leaves out what the store had counted when it got there.
		defer time.Sleep(150 * time.Millisecond)
	}
	go func() {
		for {
			select {
			case line := <-ch:
				v, _ := decode(line).(map[string]any)
				delete(v, "id")
				s.mu.Lock()
				if it, ok := v["item"]; ok && len(v) == 1 {
					s.items = append(s.items, it)
					if method == "terminal.attach" && !noAck {
						_ = c.Write(fmt.Sprintf(`{"id":%d,"ack":1}`, id))
					}
				} else {
					s.end = v
				}
				ended := s.end != nil
				s.mu.Unlock()
				select {
				case s.change <- struct{}{}:
				default:
				}
				if ended {
					return
				}
			case <-c.done:
				s.mu.Lock()
				if s.end == nil {
					s.end = M{"closed": true}
				}
				s.mu.Unlock()
				select {
				case s.change <- struct{}{}:
				default:
				}
				return
			}
		}
	}()
	return s
}

// Items returns a copy of what arrived so far.
func (s *Stream) Items() []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]any(nil), s.items...)
}

// Ended reports whether the stream finished.
func (s *Stream) Ended() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.end != nil
}

// Until waits until the items satisfy fn, the stream ends, or max passes.
func (s *Stream) Until(max time.Duration, fn func(items []any) bool) bool {
	timer := time.NewTimer(s.c.d.w.remaining(max))
	defer timer.Stop()
	for {
		if fn(s.Items()) {
			return true
		}
		if s.Ended() {
			return fn(s.Items())
		}
		select {
		case <-s.change:
		case <-timer.C:
			s.c.d.w.Notes = append(s.c.d.w.Notes, "timed out waiting on "+s.method+" "+s.label)
			return false
		}
	}
}

// UntilDelta waits for the nth delta of a kind (1-based).
func (s *Stream) UntilDelta(kind string, n int) bool {
	return s.Until(10*time.Second, func(items []any) bool {
		c := 0
		for _, it := range items {
			if deltaKind(it) == kind {
				c++
			}
		}
		return c >= n
	})
}

// UntilHint waits for a hint on table with op ("" for any).
func (s *Stream) UntilHint(table, op string) bool {
	return s.Until(10*time.Second, func(items []any) bool {
		for _, it := range items {
			if h, ok := dig(it, "hint").(map[string]any); ok && h["table"] == table && (op == "" || h["op"] == op) {
				return true
			}
		}
		return false
	})
}

// Quiet waits until nothing arrived for the given time.
func (s *Stream) Quiet(gap time.Duration) *Stream {
	limit := time.Now().Add(s.c.d.w.remaining(5 * time.Second))
	for time.Now().Before(limit) && !s.Ended() {
		select {
		case <-s.change:
		case <-time.After(gap):
			return s
		}
	}
	return s
}

// Cancel asks the daemon to end the stream.
func (s *Stream) Cancel() { _ = s.c.Write(fmt.Sprintf(`{"id":%d,"cancel":true}`, s.id)) }

// Ack grants output credit.
func (s *Stream) Ack(n int) { _ = s.c.Write(fmt.Sprintf(`{"id":%d,"ack":%d}`, s.id, n)) }

// RecordRaw stores the items exactly in the order they arrived.
func (s *Stream) RecordRaw() *Res { return s.record(func(items []any) any { return items }) }

// Record stores the items as a canonical event summary: hints as a set,
// deltas in order with adjacent text merged.
func (s *Stream) Record() *Res { return s.record(canonicalEvents) }

// RecordUnordered is Record for streams where independent work overlaps, so
// that the order of deltas means nothing.
func (s *Stream) RecordUnordered() *Res {
	return s.record(func(items []any) any {
		ev := canonicalEvents(items).(M)
		all := []any{}
		for _, g := range ev["deltas"].(map[string][]any) {
			all = append(all, g...)
		}
		if a, ok := ev["async"].(M); ok {
			all = append(all, a["$set"].([]any)...)
		}
		ev["async"], ev["deltas"] = Set(all), M{}
		return ev
	})
}

// Canonical is the summary Record stores, for scenarios that filter first.
func Canonical(items []any) any { return canonicalEvents(items) }

// RecordWith stores a custom view of the items.
func (s *Stream) RecordWith(view func(items []any) any) *Res { return s.record(view) }

func (s *Stream) record(view func([]any) any) *Res {
	s.mu.Lock()
	items, end := append([]any(nil), s.items...), s.end
	s.mu.Unlock()
	res := M{"events": roundTrip(view(items))}
	if end != nil {
		res["end"] = roundTrip(end)
	}
	st := s.c.d.w.add("rpc:"+s.method, s.label, roundTrip(s.params), res)
	st.blocked = s.block
	return &Res{w: s.c.d.w, step: st, val: res}
}

// HTTPOpts describes one HTTP request.
type HTTPOpts struct {
	Token   string // sent as a bearer token
	Header  map[string]string
	Body    string
	Label   string
	Headers []string // response headers to record
	// Raw keeps the body as text even when it is JSON.
	Raw bool
}

// HTTP sends a request and records status, chosen headers and body. route is
// the pattern in the inventory, such as "GET /healthz".
func (d *Daemon) HTTP(route, path string, o HTTPOpts) *Res {
	method, _, _ := strings.Cut(route, " ")
	reqView := M{"path": path}
	if len(o.Header) > 0 {
		reqView["header"] = o.Header
	}
	if o.Body != "" && len(o.Body) < 4000 && !strings.Contains(o.Body, "\r\n--") {
		reqView["body"] = o.Body
	}
	if b := blockedBy(path + o.Token + o.Body); b != "" {
		st := d.w.add("http:"+route, o.Label, roundTrip(reqView), nil)
		st.blocked = b
		return &Res{w: d.w, step: st}
	}
	res, val := d.http(method, path, o)
	st := d.w.add("http:"+route, o.Label, roundTrip(reqView), roundTrip(res))
	return &Res{w: d.w, step: st, val: val}
}

func (d *Daemon) http(method, path string, o HTTPOpts) (M, any) {
	if d.err != nil {
		return harnessErr(d.err.Error()), nil
	}
	req, err := http.NewRequest(method, d.URL+path, strings.NewReader(o.Body))
	if err != nil {
		return harnessErr(err.Error()), nil
	}
	if o.Token != "" {
		req.Header.Set("Authorization", "Bearer "+o.Token)
	}
	for k, v := range o.Header {
		req.Header.Set(k, v)
	}
	ctx, cancel := ctxFor(callTimeout)
	defer cancel()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		return harnessErr(err.Error()), nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	out := M{"status": resp.StatusCode}
	hs := M{}
	for _, h := range append([]string{"Content-Type"}, o.Headers...) {
		if v := resp.Header.Get(h); v != "" {
			hs[h] = v
		}
	}
	out["headers"] = hs
	val := any(nil)
	if v := parseJSONText(string(body)); v != nil && !o.Raw {
		out["body"], val = v, v
	} else if utf8.Valid(body) && !bytes.ContainsRune(body, 0) {
		out["body"] = string(body)
	} else {
		out["body"] = M{"$bytes": len(body), "sha256": fmt.Sprintf("%x", sha256.Sum256(body))}
	}
	return out, val
}

// Upload builds a multipart body and its content type.
func Upload(field, filename, mime string, data []byte, fields map[string]string) (body, contentType string) {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	_ = mw.SetBoundary("nova-conformance-boundary")
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if field != "" {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, field, filename))
		if mime != "" {
			h.Set("Content-Type", mime)
		}
		p, _ := mw.CreatePart(h)
		_, _ = p.Write(data)
	}
	_ = mw.Close()
	return b.String(), mw.FormDataContentType()
}

// MCP is a stdio MCP session with the binary under test.
type MCP struct {
	w      *World
	in     io.WriteCloser
	lines  chan string
	next   int
	stderr *syncBuffer
	exit   chan error
	kind   string // "mcp" or "browser"
	prefix string
}

// MCP starts `nova mcp` for a thread.
func (d *Daemon) MCP(thread, project string, env map[string]string) *MCP {
	args := []string{"mcp", "--data-dir", d.DataDir}
	if thread != "" {
		args = append(args, "--thread", thread)
	}
	if project != "" {
		args = append(args, "--project", project)
	}
	return d.w.MCPProcess("mcp", env, args...)
}

// MCPProcess starts any stdio MCP command of the binary.
func (w *World) MCPProcess(kind string, env map[string]string, args ...string) *MCP {
	m := &MCP{w: w, lines: make(chan string, 1024), stderr: &syncBuffer{}, exit: make(chan error, 1), kind: kind}
	cmd := w.command(env, w.cfg.Bin, args...)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = m.stderr
	m.in = in
	if err := cmd.Start(); err != nil {
		m.exit <- err
		close(m.lines)
		return m
	}
	w.cleanups = append(w.cleanups, func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	go func() {
		r := bufio.NewReaderSize(out, 1<<20)
		for {
			line, err := r.ReadString('\n')
			if strings.TrimSpace(line) != "" {
				m.lines <- line
			}
			if err != nil {
				break
			}
		}
		close(m.lines)
		m.exit <- cmd.Wait()
	}()
	return m
}

func (m *MCP) send(line string) any {
	if _, err := io.WriteString(m.in, line+"\n"); err != nil {
		return harnessErr("mcp process: " + err.Error() + " " + m.stderr.String())
	}
	select {
	case l, ok := <-m.lines:
		if !ok {
			return harnessErr("mcp process ended: " + m.stderr.String())
		}
		return decode([]byte(l))
	case <-time.After(m.w.remaining(callTimeout)):
		return harnessErr("no answer")
	}
}

// Raw sends a line and records the answer under the MCP protocol itself.
func (m *MCP) Raw(label, line string) *Res {
	v := m.send(line)
	id := "cli:nova mcp"
	if m.kind == "browser" {
		id = "cli:nova browser-mcp"
	}
	st := m.w.add(id, label, line, v)
	return &Res{w: m.w, step: st, val: v}
}

// Request sends a JSON-RPC request and records the answer.
func (m *MCP) Request(label, method string, params any) *Res {
	m.next++
	raw, _ := json.Marshal(M{"jsonrpc": "2.0", "id": m.next, "method": method, "params": params})
	return m.Raw(label, string(raw))
}

// Tool calls a tool and records the answer. The returned result reads the
// JSON in the first text block.
func (m *MCP) Tool(name string, args any) *Res { return m.ToolAs("", name, args) }

// ToolAs is Tool with a label.
func (m *MCP) ToolAs(label, name string, args any) *Res {
	id := m.kind + ":" + name
	if b := blockedBy(args); b != "" {
		st := m.w.add(id, label, roundTrip(args), nil)
		st.blocked = b
		return &Res{w: m.w, step: st}
	}
	return m.StartTool(label, name, args)()
}

// StartTool calls a tool and returns a function that waits for and records the
// answer, for a tool that waits for something the scenario does meanwhile. No
// other call may be made in this session before that.
func (m *MCP) StartTool(label, name string, args any) (finish func() *Res) {
	m.next++
	raw, _ := json.Marshal(M{"jsonrpc": "2.0", "id": m.next, "method": "tools/call", "params": M{"name": name, "arguments": args}})
	answer := make(chan any, 1)
	go func() { answer <- m.send(string(raw)) }()
	return func() *Res { return m.toolAnswer(label, name, args, <-answer) }
}

func (m *MCP) toolAnswer(label, name string, args, v any) *Res {
	if o, ok := v.(map[string]any); ok {
		delete(o, "id")
		delete(o, "jsonrpc")
	}
	st := m.w.add(m.kind+":"+name, label, roundTrip(args), v)
	res := &Res{w: m.w, step: st}
	if text, ok := dig(v, "result", "content", "0", "text").(string); ok {
		res.val = parseJSONText(text)
	}
	return res
}

// Close ends the session by closing its input and records the exit.
func (m *MCP) Close() error {
	_ = m.in.Close()
	select {
	case err := <-m.exit:
		return err
	case <-time.After(m.w.remaining(5 * time.Second)):
		return errors.New("mcp process did not end")
	}
}

func dig(v any, path ...string) any {
	r := &Res{val: v}
	return r.Get(strings.Join(path, "."))
}

func parseJSONText(s string) any {
	t := strings.TrimSpace(s)
	if len(t) < 2 || (t[0] != '{' && t[0] != '[') || !json.Valid([]byte(t)) {
		return nil
	}
	return decode([]byte(t))
}

// RawFrame sends one text message whose id is 0 and returns the answer.
func (c *Conn) RawFrame(data string) any {
	l, _ := c.RawFrames(data, 1).([]any)
	if len(l) == 1 {
		return l[0]
	}
	return nil
}

// RawFrames sends one text message and returns the next n answers with id 0,
// sorted by content because the daemon answers concurrently.
func (c *Conn) RawFrames(data string, n int) any {
	ch := make(chan json.RawMessage, 16)
	c.mu.Lock()
	c.wait[0] = ch
	c.mu.Unlock()
	defer c.drop(0)
	if err := c.Write(data); err != nil {
		return []any{harnessErr(err.Error())}
	}
	var lines []string
	for range n {
		select {
		case l := <-ch:
			lines = append(lines, string(l))
		case <-c.done:
			lines = append(lines, `{"closed":true}`)
		case <-time.After(c.d.w.remaining(3 * time.Second)):
			lines = append(lines, `{"answer":"none"}`)
		}
	}
	sort.Strings(lines)
	out := []any{}
	for _, l := range lines {
		out = append(out, decode([]byte(l)))
	}
	return out
}

// Files returns the modes of files in the data directory, "" when absent.
func (d *Daemon) Files(names ...string) M {
	out := M{}
	for _, n := range names {
		if st, err := os.Stat(filepath.Join(d.DataDir, n)); err == nil {
			out[n] = st.Mode().String()
		} else {
			out[n] = ""
		}
	}
	return out
}

// Number reads a decoded JSON number, or 0.
func Number(v any) int64 {
	return (&Res{val: M{"n": v}}).Int("n")
}
