// Package scenarios holds the conversations the harness has with a daemon.
// A scenario only makes calls; what the answers should be is in golden/.
package scenarios

import (
	"sort"
	"strings"

	"nova-conformance/internal/harness"
)

type (
	// World is one scenario's private machine.
	World = harness.World
	// M is a JSON object.
	M = harness.M
	// L is a JSON array.
	L = harness.L
)

// Scenario is one independent conversation.
type Scenario struct {
	Name string // "group/name"
	Run  func(w *World)
	// Bin restricts the scenario to "nova" or "novad"; empty runs with both.
	Bin string
	// Slow scenarios start first so that they don't extend the run.
	Slow bool
}

// Group is the part of the name before the slash.
func (s Scenario) Group() string { g, _, _ := strings.Cut(s.Name, "/"); return g }

var all []Scenario

func add(name string, run func(w *World)) { all = append(all, Scenario{Name: name, Run: run}) }

func addSlow(name string, run func(w *World)) {
	all = append(all, Scenario{Name: name, Run: run, Slow: true})
}

func addFor(bin, name string, run func(w *World)) {
	all = append(all, Scenario{Name: name, Run: run, Bin: bin})
}

// All returns every scenario by name.
func All() []Scenario {
	out := append([]Scenario(nil), all...)
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}
