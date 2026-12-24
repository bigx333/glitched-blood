package main

import (
	"fmt"
	"io"
	"strings"

	"nova-conformance/internal/harness"
	"nova-conformance/internal/inventory"
)

// row is the outcome for one inventory entry over all its steps.
type row struct {
	ID, Name string
	Status   string
	Passed   int
	Total    int
	Steps    []harness.StepResult `json:",omitempty"`

	status harness.Status
}

type section struct {
	Title  string
	Counts map[string]int
	Rows   []row
}

type report struct {
	Sections []section
	Bad      int // entries that failed, are blocked or not implemented
}

// summarize folds step results into one status per inventory entry: the worst
// one, so an entry passes only when every step that uses it does.
func summarize(inv *inventory.Inventory, results []harness.StepResult, o *options) *report {
	byID := map[string][]harness.StepResult{}
	var dbs, files []harness.StepResult
	for _, r := range results {
		switch {
		case strings.HasPrefix(r.ID, "db:"):
			dbs = append(dbs, r)
		case strings.HasPrefix(r.ID, "files:"):
			files = append(files, r)
		default:
			byID[r.ID] = append(byID[r.ID], r)
		}
	}
	rep := &report{}
	add := func(title string, rows []row) {
		sec := section{Title: title, Counts: map[string]int{}, Rows: rows}
		for i := range rows {
			rows[i].Status = rows[i].status.String()
			sec.Counts[rows[i].Status]++
			if rows[i].status > harness.Passed {
				rep.Bad++
			}
		}
		if len(rows) > 0 {
			rep.Sections = append(rep.Sections, sec)
		}
	}
	partial := o.group != "" || o.scenario != "" || o.method != ""
	known := map[string]bool{}
	for _, sec := range inv.Sections() {
		var rows []row
		for _, e := range sec.Entries {
			known[e.ID] = true
			if e.Unused && len(byID[e.ID]) == 0 {
				continue
			}
			if !o.matches(e.ID) || (partial && len(byID[e.ID]) == 0) {
				continue
			}
			rows = append(rows, fold(e.ID, e.Name, byID[e.ID]))
		}
		add(sec.Title, rows)
	}
	var extra []row
	for _, r := range results {
		if !known[r.ID] && len(byID[r.ID]) > 0 && o.method == "" {
			known[r.ID] = true
			extra = append(extra, fold(r.ID, r.ID, byID[r.ID]))
		}
	}
	add("Behaviour", extra)
	if o.method == "" {
		add("Databases", each(dbs))
		add("Data files", each(files))
	}
	return rep
}

func each(rs []harness.StepResult) []row {
	var out []row
	for _, r := range rs {
		out = append(out, fold(r.ID, r.Scenario, []harness.StepResult{r}))
	}
	return out
}

func fold(id, name string, rs []harness.StepResult) row {
	r := row{ID: id, Name: name, Total: len(rs)}
	missing := 0
	for _, s := range rs {
		switch s.Status {
		case harness.Passed:
			r.Passed++
			r.status = max(r.status, harness.Passed)
			continue
		case harness.NotImplemented:
			missing++
		}
		r.status = max(r.status, s.Status)
		r.Steps = append(r.Steps, s)
	}
	// Some steps expect an error, which a missing method can't tell apart.
	if missing > 0 && r.status == harness.Failed && missing+r.Passed == len(rs) {
		r.status = harness.NotImplemented
	}
	return r
}

func (rep *report) print(w io.Writer, all, verbose bool) {
	columns := []harness.Status{harness.Passed, harness.Failed, harness.NotImplemented, harness.Blocked, harness.NotCovered}
	for _, sec := range rep.Sections {
		for _, r := range sec.Rows {
			if r.status == harness.NotCovered || (r.status == harness.Passed && !all) {
				continue
			}
			fmt.Fprintf(w, "%-16s %-44s %d/%d steps\n", strings.ToUpper(r.Status), r.Name, r.Passed, r.Total)
			for i, s := range r.Steps {
				if !verbose && i == 1 {
					fmt.Fprintf(w, "    … %d more\n", len(r.Steps)-1)
					break
				}
				fmt.Fprintf(w, "    %s: %s: %s\n", s.Scenario, s.Key, s.Status)
				if s.Reason != "" {
					fmt.Fprintf(w, "        %s\n", s.Reason)
				}
				for j, d := range s.Diffs {
					if !verbose && j == 3 {
						fmt.Fprintf(w, "        … %d more\n", len(s.Diffs)-3)
						break
					}
					fmt.Fprintf(w, "        %s: want %s, got %s\n", d.Path, d.Want, d.Got)
				}
			}
		}
	}
	fmt.Fprintf(w, "\n%-18s", "")
	for _, c := range columns {
		fmt.Fprintf(w, "%17s", c)
	}
	fmt.Fprintln(w)
	for _, sec := range rep.Sections {
		fmt.Fprintf(w, "%-18s", sec.Title)
		for _, c := range columns {
			fmt.Fprintf(w, "%17d", sec.Counts[c.String()])
		}
		fmt.Fprintln(w)
	}
}
