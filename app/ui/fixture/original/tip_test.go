//go:build !android && !ios

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"glitched-nova/internal/ui/theme"
	"glitched-nova/internal/ui/state"
)

func TestTipLong(t *testing.T) {
	if os.Getenv("TIP_OUT") == "" {
		t.Skip()
	}
	long := "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor"
	g := newGallery(t, galleryScene{name: "long", view: func() {
		theme.ApplyTheme(true, s.Color{})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			theme.IconButton("xmark", long, false)
		})
	}}, true)
	r, _ := g.tt.Find(long)
	t.Logf("button %+v", r)
	g.tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	g.tt.Frame()
	g.tt.Advance(700 * time.Millisecond)
	g.tt.Frame()
	for _, a := range g.tt.AccessAll() {
		t.Logf("%q %v %+v", a.Name, a.Role, a)
	}
	g.write(filepath.Join(os.Getenv("TIP_OUT"), "99-tip-long-dark.png"))
	g.panes.Close()
}

func TestTipPictures(t *testing.T) {
	out := os.Getenv("TIP_OUT")
	if out == "" {
		t.Skip()
	}
	time.Local = time.UTC
	for _, dark := range []bool{true, false} {
		mode := map[bool]string{true: "dark", false: "light"}[dark]
		for _, sc := range []struct{ name, label string }{{"97-tip-below", "New Tab (⌘T)"}, {"98-tip-above", "New Captain"}} {
			g := newGallery(t, galleryScene{name: sc.name}, dark)
			g.st.Navigate(state.Route{Kind: state.RouteThreads})
			g.settle()
			for _, a := range g.tt.AccessAll() {
				if a.Name == sc.label {
					t.Logf("%s: %+v", sc.label, a.Bounds)
				}
			}
			r, ok := g.tt.Find(sc.label)
			if !ok {
				for _, a := range g.tt.AccessAll() {
					t.Logf("%q", a.Name)
				}
				t.Fatalf("no %q", sc.label)
			}
			g.tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			g.tt.Frame()
			g.tt.Advance(700 * time.Millisecond)
			g.tt.Frame()
			for _, l := range []string{sc.label} {
				if b, ok := g.tt.Find(l); ok {
					t.Logf("found %q at %+v", l, b)
				}
			}
			g.write(filepath.Join(out, sc.name+"-"+mode+".png"))
			g.panes.Close()
		}
	}
}
