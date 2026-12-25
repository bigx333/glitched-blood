package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testGolden = `{"scenario":"a/b","steps":[
 {"key":"x#1","id":"rpc:x","result":{"ok":{"n":1,"list":["p","q"],"free":"<loose>"}}},
 {"key":"y#1","id":"rpc:y","result":{"err":{"code":"bad"}}}],
 "databases":{"data.t":[{"id":"1","v":"old"}]},"files":{"data/f":"-rw-------"}}`

// check loads a list against the test golden.
func loadTest(t *testing.T, list string) (Differences, string, error) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"golden/a/b.json": testGolden, "bugs.md": "### 7. Seven\n", "list.json": list} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d, err := LoadDifferences(filepath.Join(dir, "list.json"), filepath.Join(dir, "bugs.md"), filepath.Join(dir, "golden"))
	return d, filepath.Join(dir, "golden"), err
}

func TestDifferencesThatDontApply(t *testing.T) {
	for name, c := range map[string][2]string{
		"no such bug":         {`{"bug":8,"scenario":"a/b","step":"x#1","at":["ok","n"],"original":1,"port":2}`, "no number 8"},
		"neither":             {`{"scenario":"a/b","step":"x#1","at":["ok","n"],"original":1,"port":2}`, "either a bug or a wording"},
		"both":                {`{"bug":7,"wording":"w","scenario":"a/b","step":"x#1","at":["ok","n"],"original":1,"port":2}`, "either a bug or a wording"},
		"no scenario":         {`{"bug":7,"scenario":"a/c","step":"x#1","original":1,"port":2}`, "a/c"},
		"no step":             {`{"bug":7,"scenario":"a/b","step":"x#2","original":1,"port":2}`, "no such step"},
		"golden has changed":  {`{"bug":7,"scenario":"a/b","step":"x#1","at":["ok","n"],"original":3,"port":2}`, "holds 1 there now"},
		"nothing there":       {`{"bug":7,"scenario":"a/b","step":"x#1","at":["ok","m","n"],"original":3,"port":2}`, "no \"m\""},
		"past the end":        {`{"bug":7,"scenario":"a/b","step":"x#1","at":["ok","list",2],"port":"r"}`, "nothing at \"2\""},
		"no difference":       {`{"bug":7,"scenario":"a/b","step":"x#1","at":["ok","n"],"original":1,"port":1}`, "both sides are the same"},
		"matches anything":    {`{"bug":7,"scenario":"a/b","step":"x#1","at":["ok","n"],"original":1,"port":"<unstable>"}`, "would match anything"},
		"presence only":       {`{"bug":7,"scenario":"a/b","step":"x#1","at":["ok"],"original":{"n":1,"list":["p","q"],"free":"<loose>"},"port":{"n":"<loose>"}}`, "would match anything"},
		"twice":               {`{"bug":7,"scenario":"a/b","step":"x#1","at":["ok","n"],"original":1,"port":2},{"bug":7,"scenario":"a/b","step":"x#1","at":["ok","n"],"original":1,"port":2}`, "holds 2 there now"},
		"misspelled":          {`{"bug":7,"scenario":"a/b","stepp":"x#1","original":1,"port":2}`, "unknown field"},
		"a pattern as a step": {`{"bug":7,"scenario":"a/b","step":"*","original":1,"port":2}`, "no such step"},
	} {
		if _, _, err := loadTest(t, "["+c[0]+"]"); err == nil || !strings.Contains(err.Error(), c[1]) {
			t.Errorf("%s: got %v, want %q", name, err, c[1])
		}
	}
}

func TestDifferencesAreExact(t *testing.T) {
	list, dir, err := loadTest(t, `[
 {"bug":7,"scenario":"a/b","step":"x#1","at":["ok","list"],"original":["p","q"],"port":["p"]},
 {"bug":7,"scenario":"a/b","step":"x#1","at":["ok","more"],"port":true},
 {"bug":7,"scenario":"a/b","step":"y#1","original":{"err":{"code":"bad"}},"port":{"ok":{"id":"1"}}},
 {"bug":7,"scenario":"a/b","step":"database","at":["data.t",0,"v"],"original":"old","port":"new"},
 {"bug":7,"scenario":"a/b","step":"files","at":["data/f"],"original":"-rw-------"}]`)
	if err != nil {
		t.Fatal(err)
	}
	// run compares an answer with the golden and the list, as check does.
	run := func(change func(*Transcript)) []StepResult {
		golden, _ := LoadGolden(dir, "a/b")
		unchanged, _ := LoadGolden(dir, "a/b")
		got, _ := LoadGolden(dir, "a/b")
		if err := list.Apply(golden); err != nil {
			t.Fatal(err)
		}
		change(got)
		out := Compare(golden, got)
		list.Explain(out, unchanged, got)
		return out
	}
	port := func(g *Transcript) {
		if err := list.Apply(g); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range run(port) {
		if r.Status != Passed {
			t.Errorf("the expected answer: %s is %s: %v", r.Key, r.Status, r.Diffs)
		}
	}
	for _, r := range run(func(*Transcript) {}) {
		if r.Status != Failed || !strings.Contains(r.Reason, "this is the original's answer") || !strings.Contains(r.Reason, "bug 7") {
			t.Errorf("the original's answer: %s is %s, %q", r.Key, r.Status, r.Reason)
		}
	}
	// Something else beside a deliberate difference still shows.
	for _, r := range run(func(g *Transcript) {
		port(g)
		g.Steps[0].Result.(map[string]any)["ok"].(map[string]any)["n"] = "9"
	}) {
		if (r.Key == "x#1") != (r.Status == Failed) {
			t.Errorf("another change: %s is %s", r.Key, r.Status)
		}
	}
	// What check -suggest writes says the same again.
	golden, _ := LoadGolden(dir, "a/b")
	got, _ := LoadGolden(dir, "a/b")
	port(got)
	again := Suggest(golden, got)
	for i := range again {
		again[i].Bug = 7
	}
	fresh, _ := LoadGolden(dir, "a/b")
	if err := again.Apply(fresh); err != nil {
		t.Fatal(err)
	}
	for _, r := range Compare(fresh, got) {
		if r.Status != Passed {
			t.Errorf("suggested entries: %s is %s: %v", r.Key, r.Status, r.Diffs)
		}
	}
}
