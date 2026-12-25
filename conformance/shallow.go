package main

import (
	"fmt"
	"sort"
	"strings"

	"nova-conformance/internal/harness"
	"nova-conformance/internal/inventory"
	"nova-conformance/scenarios"
)

// holdsData reports whether a value has anything but nulls, zeros and empty
// texts in it.
func holdsData(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case map[string]any:
		for _, e := range t {
			if holdsData(e) {
				return true
			}
		}
		return false
	case []any:
		for _, e := range t {
			if holdsData(e) {
				return true
			}
		}
		return false
	default:
		return fmt.Sprint(t) != "0"
	}
}

// listShallow names what the goldens touch without showing that it works:
// calls that only fail or answer nothing, tables without a row and columns
// that never hold a value.
func listShallow(inv *inventory.Inventory, golden string) error {
	used, shown := map[string]bool{}, map[string]bool{}
	rows, columns := map[string]int{}, map[string]map[string]bool{}
	for _, s := range scenarios.All() {
		g, err := harness.LoadGolden(golden, s.Name)
		if err != nil {
			return err
		}
		for id := range goldenIDs(g) {
			// Events count as shown when they arrived.
			used[id] = true
			shown[id] = shown[id] || strings.HasPrefix(id, "delta:") || strings.HasPrefix(id, "hint:")
		}
		for _, st := range g.Steps {
			res, _ := st.Result.(map[string]any)
			if _, failed := res["err"]; failed {
				continue
			}
			v := st.Result
			if ok, has := res["ok"]; has {
				v = ok
			}
			shown[st.ID] = shown[st.ID] || holdsData(v)
		}
		for name, list := range g.Databases {
			_, table, _ := strings.Cut(name, ".")
			rows[table] += len(list)
			if columns[table] == nil {
				columns[table] = map[string]bool{}
			}
			for _, r := range list {
				row, _ := r.(map[string]any)
				for c, v := range row {
					columns[table][c] = columns[table][c] || holdsData(v)
				}
			}
		}
	}
	for _, sec := range inv.Sections() {
		for _, e := range sec.Entries {
			if used[e.ID] && !shown[e.ID] {
				fmt.Printf("%s: %s only fails or answers nothing\n", sec.Title, e.Name)
			}
		}
	}
	tables := make([]string, 0, len(rows))
	for t := range rows {
		tables = append(tables, t)
	}
	sort.Strings(tables)
	for _, t := range tables {
		if rows[t] == 0 {
			fmt.Printf("table %s: no rows\n", t)
			continue
		}
		var empty []string
		for c, seen := range columns[t] {
			if !seen {
				empty = append(empty, c)
			}
		}
		if len(empty) > 0 {
			sort.Strings(empty)
			fmt.Printf("table %s: never filled: %s\n", t, strings.Join(empty, ", "))
		}
	}
	return nil
}
