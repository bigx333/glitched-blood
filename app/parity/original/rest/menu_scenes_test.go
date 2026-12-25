//go:build !android && !ios

package main

// Extra scenes of the original with its menus open, for the port's app/ui/menu.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/ui/state"
	"glitched-nova/internal/ui/theme"
)

func kindsMenu(m *ui.Menu) {
	m.Item("Open").Shortcut(ui.Super, ui.KeyO)
	m.Item("Pinned").Checked(true)
	m.Item("Unread").Checked(false).Trailing("12")
	m.Separator()
	m.Item("Local machine").Subtitle("This Mac").Radio(true)
	m.Item("Build server").Subtitle("ssh build.example").Radio(false)
	m.Separator()
	m.Submenu("Move to folder", func(m *ui.Menu) {
		m.Item("Unfiled")
		m.Item("UI polish")
		m.Item("Backend")
	})
	m.Item("Rename thread").Disabled(true)
	m.Item("Delete thread").Danger()
}

func kindsView(dark bool, side ui.Side, align s.Alignment, top, left float32) func() {
	return func() {
		c := ui.Current()
		c.SetMenuPresentation(ui.PopoverMenus)
		theme.ApplyTheme(dark, s.Color{})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top, 0, 0, left), s.Align(s.Start), s.Background(func() s.Color { return theme.Current().Panel })).Children(func() {
			b := theme.Button("kinds", theme.ButtonSpec{Label: "Kinds"})
			b.PopoverMenuButton(kindsMenu, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: side, Align: align}})
		})
	}
}

func TestDumpMenus(t *testing.T) {
	outDir := os.Getenv("NOVA_DUMP")
	if outDir == "" {
		t.Skip("set NOVA_DUMP=<dir>")
	}
	time.Local = time.UTC
	click := func(names ...string) func(*gallery) {
		return func(g *gallery) {
			for _, n := range names {
				if err := g.tt.Click(n); err != nil {
					g.t.Fatalf("click %q: %v", n, err)
				}
				g.settle()
			}
		}
	}
	subKeys := func(g *gallery) {
		click("Kinds")(g)
		for range 6 {
			g.tt.Key(0, ui.KeyDown)
		}
		g.tt.Key(0, ui.KeyRight)
		g.settle()
	}
	for _, mode := range []string{"dark", "light"} {
		dark := mode == "dark"
		scenes := []galleryScene{
			{name: "menu-filter", setup: func(g *gallery) {
				g.st.Navigate(state.Route{Kind: state.RouteThreads})
				g.settle()
				click("Project")(g)
			}},
			{name: "menu-bulk", setup: func(g *gallery) {
				g.st.Navigate(state.Route{Kind: state.RouteThreads})
				g.settle()
				click("Toggle selection", "Move to Folder")(g)
			}},
			{name: "menu-kinds", view: kindsView(dark, ui.SideBottom, s.Start, 60, 80), setup: click("Kinds")},
			{name: "menu-kinds-keys", view: kindsView(dark, ui.SideBottom, s.Start, 60, 80), setup: func(g *gallery) {
				click("Kinds")(g)
				for range 5 {
					g.tt.Key(0, ui.KeyDown)
				}
				g.tt.Key(0, ui.KeyRight)
				g.settle()
			}},
			{name: "menu-submenu", view: kindsView(dark, ui.SideBottom, s.Start, 60, 80), setup: subKeys},
			{name: "menu-submenu-left", view: kindsView(dark, ui.SideBottom, s.Start, 60, 1200), setup: subKeys},
			{name: "menu-kinds-flip", view: kindsView(dark, ui.SideBottom, s.Start, 800, 1330), setup: click("Kinds")},
			{name: "menu-kinds-end", view: kindsView(dark, ui.SideTop, s.End, 600, 700), setup: click("Kinds")},
		}
		for i, sc := range scenes {
			_ = i
			name := fmt.Sprintf("%s-%s", sc.name, mode)
			t.Run(name, func(t *testing.T) {
				g := newGallery(t, sc, dark)
				defer g.panes.Close()
				sc.setup(g)
				g.settle()
				d := dumpScene{Texts: g.tt.DumpTexts(), Boxes: g.tt.DumpBoxes(), Access: []dumpAccess{}}
				for _, a := range g.tt.AccessAll() {
					b := a.Bounds
					if a.Name == "" || b.W <= 0 || b.H <= 0 {
						continue
					}
					d.Access = append(d.Access, dumpAccess{fmt.Sprint(a.Role), a.Name, b.X, b.Y, b.W, b.H})
				}
				js, err := json.Marshal(d)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(outDir, name+".json"), js, 0o644); err != nil {
					t.Fatal(err)
				}
				g.write(filepath.Join(outDir, name+".png"))
			})
		}
	}
}
