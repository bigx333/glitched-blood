package harness

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite" // reads the daemon's database
)

// Transcript is what one scenario observed, after normalisation. Goldens are
// transcripts recorded from the original binary.
type Transcript struct {
	Scenario string  `json:"scenario"`
	Steps    []*Step `json:"steps"`
	// Databases maps "daemon.table" to its rows in a stable order.
	Databases map[string][]any `json:"databases,omitempty"`
	// Files maps paths in each data directory to their modes.
	Files map[string]string `json:"files,omitempty"`
}

// volatileTables hold scheduling state that depends on timing.
var volatileTables = map[string]bool{"sqlite_sequence": true}

// Finish stops the daemons, reads their databases and returns the transcript.
func (w *World) Finish() *Transcript {
	for _, d := range w.daemons {
		if d.err != nil {
			w.Notes = append(w.Notes, "the "+d.Name+" daemon did not run: "+d.err.Error())
		}
		d.WaitEffects()
		if d.err == nil && !d.Stop() {
			w.Notes = append(w.Notes, d.Name+" did not stop on SIGTERM")
		}
	}
	t := &Transcript{Scenario: w.Name, Databases: map[string][]any{}, Files: map[string]string{}}
	w.nameCalls()
	for _, s := range w.steps {
		w.norm.learn(s.Result, s.Key)
	}
	for _, s := range w.steps {
		w.norm.now = s.at
		res := w.norm.value(s.Result)
		for _, l := range s.loose {
			res = loosen(res, strings.Split(l, "."))
		}
		t.Steps = append(t.Steps, &Step{Key: s.Key, ID: s.ID, Request: w.norm.value(s.Request), Result: res, blocked: s.blocked})
	}
	w.norm.now = w.clock.now()
	for _, d := range w.daemons {
		tables, err := readDatabase(filepath.Join(d.DataDir, "nova.sqlite"))
		if err != nil {
			t.Databases[d.Name+".(error)"] = []any{err.Error()}
		}
		w.orderRows(d.Name, tables, t)
		w.listFiles(d, t, len(tables["checkpoints"]) > 0)
	}
	return t
}

// loosen replaces the value at path, when there is one, by a marker: only its
// presence is compared, and goldens don't keep text that belongs to this
// machine.
func loosen(v any, path []string) any {
	if len(path) == 0 {
		if v == nil || v == "" {
			return v
		}
		return "<loose>"
	}
	switch t := v.(type) {
	case map[string]any:
		if e, ok := t[path[0]]; ok {
			t[path[0]] = loosen(e, path[1:])
		}
	case []any:
		if i, err := strconv.Atoi(path[0]); err == nil && i < len(t) {
			t[i] = loosen(t[i], path[1:])
		}
	}
	return v
}

func readDatabase(path string) (map[string][]map[string]any, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("no nova.sqlite")
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=rw&_pragma=busy_timeout(3000)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	names, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var list []string
	for names.Next() {
		var n string
		_ = names.Scan(&n)
		if !volatileTables[n] {
			list = append(list, n)
		}
	}
	_ = names.Close()
	out := map[string][]map[string]any{}
	for _, name := range list {
		rows, err := db.Query(`SELECT * FROM "` + name + `"`)
		if err != nil {
			return out, err
		}
		cols, _ := rows.Columns()
		out[name] = nil
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return out, err
			}
			row := map[string]any{}
			for i, c := range cols {
				row[c] = sqlValue(vals[i])
			}
			out[name] = append(out[name], row)
		}
		_ = rows.Close()
	}
	return out, nil
}

func sqlValue(v any) any {
	switch t := v.(type) {
	case []byte:
		if utf8.Valid(t) {
			return M{"$blob": string(t)}
		}
		return M{"$blob bytes": json.Number(fmt.Sprint(len(t)))}
	case int64:
		return json.Number(fmt.Sprint(t))
	case float64:
		return json.Number(fmt.Sprint(t))
	case nil, string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

// WaitEffects waits until the daemon's outbox is empty: snapshots and other
// follow-up work of a turn run after the thread is idle again.
func (d *Daemon) WaitEffects() {
	limit := time.Now().Add(d.w.remaining(3 * time.Second))
	for d.err == nil && time.Now().Before(limit) && d.pendingEffects() > 0 {
		time.Sleep(20 * time.Millisecond)
	}
}

// WaitCaptured waits until the snapshot after a run is stored. The daemon asks
// for it a moment after it says that the thread is idle again, so WaitEffects
// alone may look too early.
func (d *Daemon) WaitCaptured(runID string) bool {
	return d.Poll(8*time.Second, func() bool {
		db, err := sql.Open("sqlite", "file:"+filepath.Join(d.DataDir, "nova.sqlite")+"?mode=ro&_pragma=busy_timeout(1000)")
		if err != nil {
			return false
		}
		defer db.Close()
		var n int
		err = db.QueryRow(`SELECT count(*) FROM effect_outbox WHERE kind='checkpoint.capture' AND status NOT IN ('pending','claimed') AND instr(payload_json, ?) > 0`, runID).Scan(&n)
		return err == nil && n > 0
	})
}

// WaitProbed waits until a daemon that starts for the first time has looked for
// the agents, which it does beside everything else, and has said so with an
// event. It returns the last event's number: the next one is one higher.
func (d *Daemon) WaitProbed() (seq int64) {
	d.Poll(8*time.Second, func() bool {
		db, err := sql.Open("sqlite", "file:"+filepath.Join(d.DataDir, "nova.sqlite")+"?mode=ro&_pragma=busy_timeout(1000)")
		if err != nil {
			return false
		}
		defer db.Close()
		var n int
		err = db.QueryRow(`SELECT count(*), coalesce(max(seq), 0) FROM events WHERE instr(payload_json, '"table":"providers"') > 0`).Scan(&n, &seq)
		return err == nil && n > 0
	})
	return seq
}

func (d *Daemon) pendingEffects() int {
	path := filepath.Join(d.DataDir, "nova.sqlite")
	if _, err := os.Stat(path); err != nil {
		return 0
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(1000)")
	if err != nil {
		return 0
	}
	defer db.Close()
	var n int
	if db.QueryRow(`SELECT count(*) FROM effect_outbox WHERE status IN ('pending','claimed')`).Scan(&n) != nil {
		return 0
	}
	return n
}

// Schema returns the CREATE statements of a daemon's database with their
// whitespace collapsed.
func (d *Daemon) Schema() any {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(d.DataDir, "nova.sqlite")+"?mode=ro&_pragma=busy_timeout(3000)")
	if err != nil {
		return err.Error()
	}
	defer db.Close()
	rows, err := db.Query(`SELECT type || ' ' || name, coalesce(sql,'') FROM sqlite_master WHERE name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return err.Error()
	}
	defer rows.Close()
	out := M{}
	for rows.Next() {
		var k, v string
		_ = rows.Scan(&k, &v)
		out[k] = strings.Join(strings.Fields(v), " ")
	}
	return out
}

// orderRows sorts each table by the rows' normalised content. Rows that still
// hold unnamed identifiers are sorted without them, then name them.
func (w *World) orderRows(daemon string, tables map[string][]map[string]any, t *Transcript) {
	names := make([]string, 0, len(tables))
	for n := range tables {
		names = append(names, n)
	}
	sort.Strings(names)
	type row struct {
		key string
		raw map[string]any
	}
	sorted := map[string][]row{}
	anon := func(v any) string {
		raw, _ := json.Marshal(w.norm.value(v))
		s := uuidRE.ReplaceAllString(string(raw), "<?>")
		s = shaRE.ReplaceAllString(s, "<?>")
		return hex64RE.ReplaceAllString(s, "<?>")
	}
	live := map[any]bool{}
	for _, r := range tables["threads"] {
		live[r["id"]] = true
	}
	for _, n := range names {
		var rows []row
		for _, r := range tables[n] {
			switch n {
			case "effect_outbox":
				if r["kind"] == "checkpoint.capture" && r["status"] != "completed" && !live[r["thread_id"]] {
					continue // retried for a while after its thread is gone
				}
				r["id"] = "<n>" // effects of different threads interleave
			case "command_receipts":
				r["result_seq"] = "<seq>" // counts background events too
			case "settings":
				if l, ok := parseJSONText(fmt.Sprint(r["value_json"])).([]any); ok && r["key"] == "imported_sessions" {
					r["value_json"] = Set(l) // written from a Go map
				}
			}
			if n == "events" {
				// The order of concurrent events is not part of the contract.
				r["seq"] = "<seq>"
				if p, _ := r["payload_json"].(string); strings.Contains(p, `"table":"providers"`) || strings.Contains(p, "provider_rate_limits") || cancelEcho(parseJSONText(p)) {
					continue
				}
			}
			rows = append(rows, row{anon(r), r})
		}
		sort.SliceStable(rows, func(a, b int) bool { return rows[a].key < rows[b].key })
		sorted[n] = rows
		for i, r := range rows {
			w.norm.learn(map[string]any(r.raw), fmt.Sprintf("%s.%s.%d", daemon, n, i))
		}
	}
	for _, n := range names {
		out := []any{}
		last := ""
		for _, r := range sorted[n] {
			v := w.norm.value(map[string]any(r.raw))
			if s := compact(v); n == "events" && r.raw["event_type"] == "hint" {
				if s == last {
					continue // repeating a hint changes nothing
				}
				last = s
			}
			out = append(out, v)
		}
		if len(out) > 0 {
			t.Databases[daemon+"."+n] = out
		}
	}
}

// listFiles records the modes of everything in the data directory. File names
// that hold identifiers are normalised.
func (w *World) listFiles(d *Daemon, t *Transcript, checkpoints bool) {
	_ = filepath.WalkDir(d.DataDir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(d.DataDir, p)
		base := filepath.Base(p)
		if base == ".git" || strings.HasPrefix(base, "nova.sqlite-") {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "snapshots" && !checkpoints {
			return filepath.SkipDir // left by a capture that found no thread
		}
		// Written when the provider probes finish, which may be after the scenario.
		if base == "provider-rate-limits.json" || base == "provider-models-cache.json" || base == "cli-updates.json" || strings.HasPrefix(base, ".provider-") {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return nil
		}
		if strings.Count(rel, "/") > 5 {
			return filepath.SkipDir
		}
		name := uuidRE.ReplaceAllString(w.norm.text(rel), "<id>")
		name = shaRE.ReplaceAllString(name, "<sha>")
		name = regexp.MustCompile(`-[0-9a-f]{8}\b`).ReplaceAllString(name, "-<random>")
		if strings.HasPrefix(rel, "snapshots/") && strings.Count(rel, "/") >= 2 {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		t.Files[d.Name+"/"+name] = info.Mode().String()
		return nil
	})
}

// FakeSessions returns what the fake CLI received in every process that got a
// prompt, in the order the processes started: arguments, chosen environment
// and frames. It shows whether a driver speaks the provider's protocol.
func (w *World) FakeSessions(name string) []any {
	raw, _ := os.ReadFile(w.Path("fakelog/" + name + ".jsonl"))
	type sess struct {
		start  any
		frames []any
		prompt bool
	}
	byPID := map[string]*sess{}
	var order []*sess
	for _, line := range strings.Split(string(raw), "\n") {
		m, ok := decode([]byte(line)).(map[string]any)
		if !ok || m["pid"] == nil {
			continue
		}
		pid := fmt.Sprint(m["pid"])
		if st, ok := m["start"]; ok {
			s := &sess{start: st}
			byPID[pid] = s
			order = append(order, s)
			continue
		}
		if s := byPID[pid]; s != nil {
			if usageProbe(m["in"]) {
				continue
			}
			if n := len(s.frames); n > 0 && dig(m["in"], "method") == "turn/interrupt" && dig(s.frames[n-1], "method") == "turn/interrupt" {
				continue // a stop may interrupt twice; the second one is a race
			}
			if f, ok := m["in"].(map[string]any); ok {
				if _, isNum := f["id"].(json.Number); isNum {
					f["id"] = "<n>" // counts usage probes too
				}
			}
			s.frames = append(s.frames, m["in"])
			if m["prompt"] == true {
				s.prompt = true
			}
		}
	}
	out := []any{}
	for _, s := range order {
		if !s.prompt {
			continue
		}
		if len(out) > 0 {
			// Later sessions are side jobs, such as prompt suggestions. The
			// next turn cancels them if they still run, which depends on timing.
			kept := s.frames[:0]
			for _, f := range s.frames {
				if dig(f, "method") != "session/cancel" {
					kept = append(kept, f)
				}
			}
			s.frames = kept
		}
		out = append(out, M{"start": s.start, "received": s.frames})
	}
	return out
}

// usageProbe reports requests for quota and context use, which drivers send
// whenever they see fit.
func usageProbe(frame any) bool {
	sub, method := dig(frame, "request", "subtype"), dig(frame, "method")
	return sub == "get_usage" || sub == "get_context_usage" || method == "account/rateLimits/read" || method == "thread/sample"
}

// FakeCalls returns the argument lists a fake was started with, without
// duplicates and in no particular order.
func (w *World) FakeCalls(name string) any {
	raw, _ := os.ReadFile(w.Path("fakelog/" + name + ".jsonl"))
	calls := []any{}
	for _, line := range strings.Split(string(raw), "\n") {
		m, _ := decode([]byte(line)).(map[string]any)
		if argv := dig(m, "start", "argv"); argv != nil {
			calls = append(calls, argv)
		} else if in, ok := m["in"]; ok {
			calls = append(calls, M{"stdin": in})
		}
	}
	return Set(calls)
}

// WaitFake waits until a fake CLI received a frame that contains text.
func (w *World) WaitFake(name, text string) bool {
	limit := time.Now().Add(w.remaining(8 * time.Second))
	for time.Now().Before(limit) {
		raw, _ := os.ReadFile(w.Path("fakelog/" + name + ".jsonl"))
		if strings.Contains(string(raw), text) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	w.Notes = append(w.Notes, name+" never got "+text)
	return false
}

// Statement is one SQL statement with its arguments.
type Statement struct {
	SQL  string
	Args []any
}

// Execute runs statements on a database file, which it creates if needed. It
// prepares files for a daemon that isn't running yet.
func Execute(path string, list []Statement) error {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, s := range list {
		if _, err := db.Exec(s.SQL, s.Args...); err != nil {
			return fmt.Errorf("%.80s: %w", s.SQL, err)
		}
	}
	return nil
}

// nameCalls has a tool call go by the agent's name for it, as in the original. The port gives it an ID
// of its own and keeps that name beside it (original bug 283).
func (w *World) nameCalls() {
	name := func(id, call any) {
		i, _ := id.(string)
		c, _ := call.(string)
		if strings.HasPrefix(i, "ti_") && c != "" && w.norm.replace[i] == "" {
			w.norm.replace[i] = c
			w.norm.dirty = true
		}
	}
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			name(t["id"], t["toolCallId"])
			name(t["itemId"], t["toolCallId"])
			for _, e := range t {
				walk(e)
			}
		case []any:
			for _, e := range t {
				walk(e)
			}
		case string:
			if j := parseJSONText(t); j != nil {
				walk(j)
			}
		}
	}
	for _, s := range w.steps {
		walk(s.Result)
	}
	for _, d := range w.daemons {
		tables, _ := readDatabase(filepath.Join(d.DataDir, "nova.sqlite"))
		for _, r := range tables["turn_items"] {
			name(r["id"], r["tool_call_id"])
		}
	}
}
