package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Difference is one value that the port answers otherwise than the original,
// on purpose. It holds both values in full: the golden must have exactly
// Original there, and the port must answer exactly Port.
type Difference struct {
	// Bug is the number in docs/original-bugs.md. Where the port only says the
	// same in other words, Wording explains it instead.
	Bug      int    `json:"bug,omitempty"`
	Wording  string `json:"wording,omitempty"`
	Scenario string `json:"scenario"`
	// Step is a step's key, "database" or "files".
	Step string `json:"step"`
	// At leads to the value: keys and positions, from the outside in. In the
	// database it starts with the table. Empty means the whole answer.
	At []any `json:"at,omitempty"`
	// A side that is left out has no such key.
	Original json.RawMessage `json:"original,omitempty"`
	Port     json.RawMessage `json:"port,omitempty"`
}

func (d Difference) reason() string {
	if d.Bug > 0 {
		return fmt.Sprintf("bug %d of docs/original-bugs.md", d.Bug)
	}
	return "the wording: " + d.Wording
}

func (d Difference) String() string {
	s := d.Scenario + ": " + d.Step
	if len(d.At) > 0 {
		s += " " + compact(d.At)
	}
	return s
}

// Differences is the list of a port's deliberate differences.
type Differences []Difference

var bugRE = regexp.MustCompile(`(?m)^### (\d+)\. `)

// LoadDifferences reads the list and checks every entry against the goldens
// and the numbered bugs, so that one that no longer applies is an error even
// when its scenario doesn't run.
func LoadDifferences(path, bugs, golden string) (Differences, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list Differences
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(&list); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	text, err := os.ReadFile(bugs)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, m := range bugRE.FindAllStringSubmatch(string(text), -1) {
		known[m[1]] = true
	}
	var problems []error
	scenarios := map[string]bool{}
	for _, d := range list {
		scenarios[d.Scenario] = true
		switch {
		case (d.Bug > 0) == (d.Wording != ""):
			problems = append(problems, fmt.Errorf("%s: give either a bug or a wording", d))
		case d.Bug > 0 && !known[fmt.Sprint(d.Bug)]:
			problems = append(problems, fmt.Errorf("%s: %s has no number %d", d, bugs, d.Bug))
		}
	}
	for s := range scenarios {
		g, err := LoadGolden(golden, s)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", s, err))
			continue
		}
		if err := list.Apply(g); err != nil {
			problems = append(problems, err)
		}
	}
	if len(problems) > 0 {
		sort.Slice(problems, func(a, b int) bool { return problems[a].Error() < problems[b].Error() })
		return nil, fmt.Errorf("%s has entries that don't apply:\n%w", path, errors.Join(problems...))
	}
	return list, nil
}

// Apply turns the original's golden into what the port should answer.
func (list Differences) Apply(g *Transcript) error {
	var problems []error
	for _, d := range list {
		if d.Scenario != g.Scenario {
			continue
		}
		if err := d.apply(g); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", d, err))
		}
	}
	return errors.Join(problems...)
}

// absent stands for a key that isn't there.
type absentValue struct{}

var absent = absentValue{}

func side(raw json.RawMessage) any {
	if raw == nil {
		return absent
	}
	return decode(raw)
}

func (d Difference) apply(g *Transcript) error {
	want, port := side(d.Original), side(d.Port)
	if same(want, port) {
		return errors.New("both sides are the same")
	}
	if err := exact(want, port); err != nil {
		return err
	}
	at := make([]string, len(d.At))
	for i, p := range d.At {
		at[i] = fmt.Sprint(p)
	}
	switch d.Step {
	case "database":
		if len(at) == 0 {
			return errors.New("name the table")
		}
		root := map[string]any{}
		for n, rows := range g.Databases {
			root[n] = []any(rows)
		}
		v, err := replace(root, at, want, port)
		if err != nil {
			return err
		}
		g.Databases = map[string][]any{}
		for n, rows := range v.(map[string]any) {
			g.Databases[n], _ = rows.([]any)
		}
		return nil
	case "files":
		if len(at) != 1 {
			return errors.New("name one file")
		}
		root, _ := anyMap(g.Files).(M)
		v, err := replace(map[string]any(root), at, want, port)
		if err != nil {
			return err
		}
		g.Files = map[string]string{}
		for n, mode := range v.(map[string]any) {
			g.Files[n], _ = mode.(string)
		}
		return nil
	}
	for _, s := range g.Steps {
		if s.Key == d.Step {
			v, err := replace(s.Result, at, want, port)
			if err == nil {
				s.Result = v
			}
			return err
		}
	}
	return errors.New("the golden has no such step")
}

// replace swaps the value at the end of a path, if it is the expected one.
func replace(v any, at []string, want, port any) (any, error) {
	if len(at) == 0 {
		if !same(v, want) {
			return nil, fmt.Errorf("the golden holds %s there now, not %s", briefSide(v), briefSide(want))
		}
		return port, nil
	}
	switch t := v.(type) {
	case map[string]any:
		old, ok := t[at[0]]
		if !ok {
			old = absent
		}
		if !ok && len(at) > 1 {
			return nil, fmt.Errorf("the golden has no %q", at[0])
		}
		n, err := replace(old, at[1:], want, port)
		if err != nil {
			return nil, err
		}
		if n == absent {
			delete(t, at[0])
		} else {
			t[at[0]] = n
		}
		return t, nil
	case []any:
		for i := range t {
			if fmt.Sprint(i) != at[0] {
				continue
			}
			n, err := replace(t[i], at[1:], want, port)
			if err != nil {
				return nil, err
			}
			if n == absent {
				return nil, errors.New("give the whole list to change its length")
			}
			t[i] = n
			return t, nil
		}
	}
	return nil, fmt.Errorf("the golden has nothing at %q", at[0])
}

// exact refuses markers that match anything, unless the original's side has
// the same one in the same place, which the scenario put there.
func exact(want, port any) error {
	switch p := port.(type) {
	case string:
		if (p == Any || strings.Contains(p, "<loose>")) && want != port {
			return fmt.Errorf("%s would match anything: give the exact answer", p)
		}
	case map[string]any:
		w, _ := want.(map[string]any)
		for k, v := range p {
			if err := exact(w[k], v); err != nil {
				return err
			}
		}
	case []any:
		w, _ := want.([]any)
		for i, v := range p {
			var x any
			if i < len(w) {
				x = w[i]
			}
			if err := exact(x, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func same(a, b any) bool {
	if a == absent || b == absent {
		return a == b
	}
	return compact(a) == compact(b)
}

func briefSide(v any) string {
	if v == absent {
		return "nothing"
	}
	return brief(v)
}

// Explain adds to the results of a port's scenario which deliberate
// difference was expected where it answered something else, and whether that
// was the original's answer. unchanged is the golden without the differences.
func (list Differences) Explain(results []StepResult, unchanged *Transcript, got *Transcript) {
	for i := range results {
		r := &results[i]
		if r.Status <= Passed || r.Reason != "" {
			continue
		}
		seen := map[string]bool{}
		var why []string
		for _, d := range list {
			if d.Scenario == r.Scenario && d.Step == r.Key && !seen[d.reason()] {
				seen[d.reason()] = true
				why = append(why, d.reason())
			}
		}
		if len(why) == 0 {
			continue
		}
		r.Reason = "a difference from the original is expected here (" + strings.Join(why, ", ") + ")"
		for _, o := range Compare(unchanged, got) {
			if o.Key == r.Key && o.ID == r.ID && o.Status == Passed {
				r.Reason += ", but this is the original's answer"
			}
		}
	}
}

// Suggest lists what differs between a golden and a run as entries for the
// list. They are what the program did, not what it should do: read each one.
func Suggest(golden, got *Transcript) Differences {
	var out Differences
	add := func(step string) func([]any, any, any) {
		return func(at []any, w, g any) {
			d := Difference{Scenario: golden.Scenario, Step: step, At: append([]any(nil), at...)}
			if w != absent {
				d.Original = json.RawMessage(compact(w))
			}
			if g != absent {
				d.Port = json.RawMessage(compact(g))
			}
			out = append(out, d)
		}
	}
	byKey := map[string]*Step{}
	for _, s := range got.Steps {
		byKey[s.Key] = s
	}
	for _, s := range golden.Steps {
		if c := byKey[s.Key]; c != nil && c.blocked == "" {
			walk(s.Result, c.Result, nil, add(s.Key))
		}
	}
	names := map[string]bool{}
	for n := range golden.Databases {
		names[n] = true
	}
	for n := range got.Databases {
		names[n] = true
	}
	for _, n := range sortedNames(names) {
		w, wok := golden.Databases[n]
		g, gok := got.Databases[n]
		switch {
		case len(w) == 0 && len(g) == 0:
		case !wok:
			add("database")([]any{n}, absent, []any(g))
		case !gok:
			add("database")([]any{n}, []any(w), absent)
		default:
			walk(append([]any{}, w...), append([]any{}, g...), []any{n}, add("database"))
		}
	}
	walk(map[string]any(anyMap(golden.Files).(M)), map[string]any(anyMap(got.Files).(M)), nil, add("files"))
	return out
}

func walk(want, got any, at []any, add func(at []any, w, g any)) {
	var diffs []Diff
	if diff(want, got, "", &diffs); len(diffs) == 0 {
		return
	}
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			break
		}
		names := map[string]bool{}
		for k := range w {
			names[k] = true
		}
		for k := range g {
			names[k] = true
		}
		// An answer turned into an error, or back, is one change.
		if len(at) == 0 && (w["err"] == nil) != (g["err"] == nil) {
			break
		}
		for _, k := range sortedNames(names) {
			next := append(append([]any(nil), at...), k)
			wv, wok := w[k]
			gv, gok := g[k]
			switch {
			case !wok:
				add(next, absent, gv)
			case !gok:
				if wv != Any {
					add(next, wv, absent)
				}
			default:
				walk(wv, gv, next, add)
			}
		}
		return
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			break
		}
		for i := range w {
			walk(w[i], g[i], append(append([]any(nil), at...), i), add)
		}
		return
	}
	add(at, want, got)
}

func sortedNames(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Write saves the list with one entry per paragraph.
func (list Differences) Write(path string) error {
	if list == nil {
		list = Differences{}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(list); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}
