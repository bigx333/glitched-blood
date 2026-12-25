package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Any marks a golden value that differed between recordings and is not
// compared.
const Any = "<unstable>"

// Status is the outcome for a step or an inventory entry.
type Status int

const (
	NotCovered Status = iota
	Passed
	Blocked
	NotImplemented
	Failed
)

func (s Status) String() string {
	return [...]string{"not covered", "passed", "blocked", "not implemented", "failed"}[s]
}

// Diff is one difference between golden and candidate.
type Diff struct{ Path, Want, Got string }

// StepResult is the comparison of one step.
type StepResult struct {
	Scenario, Key, ID string
	Status            Status
	Diffs             []Diff
	Reason            string
}

// Save writes the transcript as a golden file.
func (t *Transcript) Save(dir string) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // placeholders look like <this>
	enc.SetIndent("", " ")
	if err := enc.Encode(t); err != nil {
		return err
	}
	path := GoldenPath(dir, t.Scenario)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// GoldenPath is where a scenario's golden lives.
func GoldenPath(dir, scenario string) string { return filepath.Join(dir, scenario+".json") }

// LoadGolden reads a golden file.
func LoadGolden(dir, scenario string) (*Transcript, error) {
	raw, err := os.ReadFile(GoldenPath(dir, scenario))
	if err != nil {
		return nil, err
	}
	var t Transcript
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	// Decode again with exact numbers.
	generic, _ := decode(raw).(map[string]any)
	steps, _ := generic["steps"].([]any)
	for i, s := range steps {
		m, _ := s.(map[string]any)
		t.Steps[i].Request, t.Steps[i].Result = m["request"], m["result"]
	}
	dbs, _ := generic["databases"].(map[string]any)
	for k, v := range dbs {
		t.Databases[k], _ = v.([]any)
	}
	return &t, nil
}

// diff lists where got differs from want.
func diff(want, got any, path string, out *[]Diff) {
	if len(*out) >= 40 {
		return
	}
	if want == Any {
		return
	}
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			*out = append(*out, Diff{path, brief(want), brief(got)})
			return
		}
		keys := map[string]bool{}
		for k := range w {
			keys[k] = true
		}
		for k := range g {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			p := join(path, k)
			wv, wok := w[k]
			gv, gok := g[k]
			switch {
			case wok && !gok:
				if wv != Any {
					*out = append(*out, Diff{p, brief(wv), "(absent)"})
				}
			case !wok && gok:
				*out = append(*out, Diff{p, "(absent)", brief(gv)})
			default:
				diff(wv, gv, p, out)
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok {
			*out = append(*out, Diff{path, brief(want), brief(got)})
			return
		}
		if len(w) != len(g) {
			*out = append(*out, Diff{join(path, "length"), fmt.Sprint(len(w)), fmt.Sprint(len(g))})
		}
		for i := range min(len(w), len(g)) {
			diff(w[i], g[i], join(path, fmt.Sprint(i)), out)
		}
	case json.Number:
		if g, ok := got.(json.Number); ok {
			a, _ := w.Float64()
			b, _ := g.Float64()
			if a == b {
				return
			}
		}
		*out = append(*out, Diff{path, brief(want), brief(got)})
	case string:
		if g, ok := got.(string); !ok || !sameText(w, g) {
			*out = append(*out, Diff{path, brief(want), brief(got)})
		}
	default:
		if want != got {
			*out = append(*out, Diff{path, brief(want), brief(got)})
		}
	}
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "." + b
}

func brief(v any) string {
	s := compact(v)
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

func compact(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSpace(b.String())
}

func unimplemented(want, got any) bool {
	g := brief(got)
	if want != nil && brief(want) == g {
		return false
	}
	raw, _ := json.Marshal(got)
	s := strings.ToLower(string(raw))
	return strings.Contains(s, "unknown rpc method") || strings.Contains(s, "not implemented") || strings.Contains(s, "unknown tool") ||
		strings.Contains(s, "unknown subcommand") || strings.HasPrefix(s, `{"body":"404 page not found`)
}

// Compare checks a candidate's transcript against the golden one.
func Compare(golden, got *Transcript) []StepResult {
	byKey := map[string]*Step{}
	for _, s := range got.Steps {
		byKey[s.Key] = s
	}
	var out []StepResult
	for _, g := range golden.Steps {
		r := StepResult{Scenario: golden.Scenario, Key: g.Key, ID: g.ID, Status: Passed}
		c := byKey[g.Key]
		switch {
		case c == nil:
			r.Status, r.Reason = Failed, "the scenario did not reach this step"
		case c.blocked != "":
			r.Status, r.Reason = Blocked, c.blocked
		case unimplemented(g.Result, c.Result):
			r.Status, r.Reason = NotImplemented, brief(c.Result)
		default:
			diff(g.Result, c.Result, "", &r.Diffs)
			if len(r.Diffs) > 0 {
				r.Status = Failed
			}
		}
		out = append(out, r)
		out = append(out, eventResults(golden.Scenario, g, c)...)
	}
	db := StepResult{Scenario: golden.Scenario, Key: "database", ID: "db:" + golden.Scenario, Status: Passed}
	diffTables(golden, got, &db.Diffs)
	files := StepResult{Scenario: golden.Scenario, Key: "files", ID: "files:" + golden.Scenario, Status: Passed}
	diff(anyMap(golden.Files), anyMap(got.Files), "", &files.Diffs)
	for _, r := range []*StepResult{&db, &files} {
		if len(r.Diffs) > 0 {
			r.Status = Failed
		}
		out = append(out, *r)
	}
	return out
}

func anyMap(m map[string]string) any {
	out := M{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func diffTables(golden, got *Transcript, out *[]Diff) {
	names := map[string]bool{}
	for n := range golden.Databases {
		names[n] = true
	}
	for n := range got.Databases {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		w, g := golden.Databases[n], got.Databases[n]
		if len(w) == 1 && w[0] == Any {
			continue
		}
		var a, b any = w, g
		if w == nil {
			a = []any{}
		}
		if g == nil {
			b = []any{}
		}
		diff(a, b, n, out)
	}
}

// Events lists the event types in a recorded stream with the canonical events
// of each type.
func Events(result any) map[string][]any {
	out := map[string][]any{}
	ev, _ := dig(result, "events").(map[string]any)
	hints, _ := ev["hints"].([]any)
	for _, h := range hints {
		if t, ok := dig(h, "table").(string); ok {
			out["hint:"+t] = append(out["hint:"+t], h)
		}
	}
	async, _ := ev["async"].([]any)
	for _, d := range async {
		if k, ok := dig(d, "kind").(string); ok {
			out["delta:"+k] = append(out["delta:"+k], d)
		}
	}
	groups, _ := ev["deltas"].(map[string]any)
	names := make([]string, 0, len(groups))
	for g := range groups {
		names = append(names, g)
	}
	sort.Strings(names)
	for _, g := range names {
		list, _ := groups[g].([]any)
		for _, d := range list {
			if k, ok := dig(d, "kind").(string); ok {
				out["delta:"+k] = append(out["delta:"+k], d)
			}
		}
	}
	if raw, ok := dig(result, "events").([]any); ok {
		for _, d := range raw {
			for _, p := range [][]string{{"kind"}, {"delta", "kind"}} {
				if k, ok := dig(d, p...).(string); ok {
					out["delta:"+k] = append(out["delta:"+k], d)
				}
			}
		}
	}
	return out
}

func eventResults(scenario string, g, c *Step) []StepResult {
	want := Events(g.Result)
	got := map[string][]any{}
	if c != nil {
		got = Events(c.Result)
	}
	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []StepResult
	for _, id := range ids {
		r := StepResult{Scenario: scenario, Key: g.Key + " " + id, ID: id, Status: Passed}
		if len(got[id]) == 0 {
			r.Status, r.Reason = NotImplemented, "no such event arrived"
		} else if diff(want[id], got[id], "", &r.Diffs); len(r.Diffs) > 0 {
			r.Status = Failed
		}
		out = append(out, r)
	}
	return out
}

// Mask replaces every part of a that differs in b by Any and returns the paths.
func Mask(a, b *Transcript) []string {
	var paths []string
	note := func(p string) { paths = append(paths, p) }
	for i, s := range a.Steps {
		if i >= len(b.Steps) || b.Steps[i].Key != s.Key {
			note(s.Key + ": steps differ")
			continue
		}
		s.Result = mask(s.Result, b.Steps[i].Result, s.Key, note)
	}
	for n, rows := range a.Databases {
		m := mask([]any(rows), []any(b.Databases[n]), "db "+n, note)
		if l, ok := m.([]any); ok {
			a.Databases[n] = l
		} else {
			a.Databases[n] = []any{Any}
		}
	}
	for n := range b.Databases {
		if a.Databases[n] == nil {
			a.Databases[n] = []any{Any}
			note("db " + n + ": only sometimes has rows")
		}
	}
	for f, m := range b.Files {
		if a.Files[f] != m {
			a.Files[f] = Any
			note("file " + f)
		}
	}
	for f := range a.Files {
		if _, ok := b.Files[f]; !ok && a.Files[f] != Any {
			a.Files[f] = Any
			note("file " + f)
		}
	}
	return paths
}

func mask(a, b any, path string, note func(string)) any {
	if a == Any {
		return Any
	}
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			break
		}
		for k, v := range x {
			if w, ok := y[k]; ok {
				x[k] = mask(v, w, path+"."+k, note)
			} else if v != Any {
				note(path + "." + k + " (sometimes absent)")
				x[k] = Any
			}
		}
		for k := range y {
			if _, ok := x[k]; !ok {
				note(path + "." + k + " (sometimes present)")
				x[k] = Any
			}
		}
		return x
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			break
		}
		for i := range x {
			x[i] = mask(x[i], y[i], fmt.Sprintf("%s.%d", path, i), note)
		}
		return x
	default:
		if brief(a) == brief(b) {
			ra, _ := json.Marshal(a)
			rb, _ := json.Marshal(b)
			if string(ra) == string(rb) {
				return a
			}
		}
	}
	note(path + ": " + brief(a) + " / " + brief(b))
	return Any
}

// Blocked lists the steps that could not run. In a recording that is a
// mistake in the scenario.
func (t *Transcript) Blocked() []string {
	var out []string
	for _, s := range t.Steps {
		if s.blocked != "" {
			out = append(out, s.Key+" did not run: "+s.blocked)
		}
	}
	return out
}
