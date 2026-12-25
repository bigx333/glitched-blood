// A test of the original, not of this repository: ../main.blood says how to run it.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/protocol"
)

// Opens the rich chat, writes what a screen reader finds in it, then walks through it with Tab.
func TestWalk(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("RICH_JSON"))
	if err != nil {
		t.Skip("no RICH_JSON")
	}
	var d struct {
		Messages  []protocol.Message  `json:"messages"`
		TurnItems []protocol.TurnItem `json:"turnItems"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	g := newGallery(t, galleryScene{name: "walk"}, true)
	defer g.panes.Close()
	id := galleryChatThread
	g.st.ActiveMessages[id] = d.Messages
	g.st.ActiveTurnItems[id] = d.TurnItems
	delete(g.st.ActiveRequests, id)
	g.st.OpenOrFocusThread(id)
	g.settle()
	g.settle()
	line := func(a ui.AccessInfo) string {
		s := fmt.Sprintf("%v %q", a.Role, a.Name)
		if a.Value != "" && a.Value != a.Name {
			s += fmt.Sprintf(" = %q", a.Value)
		}
		for _, f := range []struct {
			on   bool
			name string
		}{{a.Expandable && a.Expanded, "expanded"}, {a.Expandable && !a.Expanded, "collapsed"}, {a.Checked, "checked"}, {a.Selected, "selected"}, {a.Disabled, "disabled"}, {a.Offscreen, "offscreen"}, {a.Focusable, "focusable"}} {
			if f.on {
				s += " " + f.name
			}
		}
		if a.Level > 0 {
			s += fmt.Sprintf(" level %d", a.Level)
		}
		return s + fmt.Sprintf(" [%.0f,%.0f %.0fx%.0f]", a.Bounds.X, a.Bounds.Y, a.Bounds.W, a.Bounds.H)
	}
	var out strings.Builder
	tree := func(name string) {
		fmt.Fprintf(&out, "== tree %s\n", name)
		for _, a := range g.tt.AccessAll() {
			fmt.Fprintln(&out, line(a))
		}
	}
	focused := func() string {
		s := "nothing"
		for _, a := range g.tt.AccessAll() {
			if a.Focused {
				s = line(a)
			}
		}
		return s
	}
	tree("at the end")
	walk := func(name string, mods ui.Modifiers, n int) {
		fmt.Fprintf(&out, "== %s\n", name)
		first := ""
		for i := range n {
			g.tt.Key(mods, ui.KeyTab)
			g.tt.Frame()
			s := focused()
			fmt.Fprintf(&out, "%d %s\n", i+1, s)
			if i == 0 {
				first = s
			} else if s == first {
				break
			}
		}
	}
	walk("tab", 0, 160)
	walk("shift+tab", ui.Shift, 160)
	tree("after the walk")
	if err := os.WriteFile(os.Getenv("WALK_OUT"), []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
