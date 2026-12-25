package panes_test

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/browse"
	"glitched-nova/internal/ui/state"
	"glitched-nova/internal/ui/theme"
)

type blankPage struct{ *fakeBrowsePage }

func (blankPage) Show() ui.Element { return ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)) }

func shoot(t *testing.T, tt *ui.Tester, name string) {
	for range 6 {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
		tt.Advance(250 * time.Millisecond)
	}
	tt.Frame()
	f, err := os.Create(filepath.Join(os.Getenv("NOVA_DUMP"), name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

func TestZZBrowser(t *testing.T) {
	if os.Getenv("NOVA_DUMP") == "" {
		t.Skip()
	}
	for _, mode := range []string{"dark", "light"} {
		for _, name := range []string{"130-browser-pane", "131-browser-float", "132-browser-user-float", "133-browser-failed"} {
			t.Run(name+"-"+mode, func(t *testing.T) {
				r := newBrowserRig(t, nil)
				r.st.DarkMode, r.st.ThemeMode = mode == "dark", mode
				r.mgr.SetBrowserOpener(func(u string, ev browse.Events) (browse.Page, error) {
					if name == "133-browser-failed" {
						return nil, errors.New("no engine")
					}
					return blankPage{newFakeBrowsePage(u, ev)}, nil
				})
				tab := state.PaneTab{ID: "b1", Kind: state.PaneBrowser, Title: "Browser", Path: "http://localhost:3000", Closable: true}
				r.st.Navigate(state.Route{Kind: state.RouteThread, ID: threadA})
				if name == "131-browser-float" {
					r.mustCall(t, threadA, "browser_navigate", map[string]any{"url": "http://localhost:3000"})
					r.closeBrowserPane(t, threadA)
				}
				pane := name == "130-browser-pane" || name == "133-browser-failed"
				tt := ui.NewTester(func() {
					theme.ApplyTheme(mode == "dark", s.Color{})
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(func() s.Color { return theme.Current().Panel })).Children(func() {
						if pane {
							ui.Column().Style(s.Width(720), s.Height(s.Fill)).Children(func() { r.mgr.RenderPane(r.st, threadA, tab, "side", true) })
						}
						r.mgr.RenderFloatingBrowser(r.st)
					})
				}, 1440, 900)
				tt.SetScale(2)
				tt.SetDark(mode == "dark")
				tt.Frame()
				if name == "132-browser-user-float" {
					_, open := r.mgr.BrowserToggle(r.st, threadA)
					open()
				}
				shoot(t, tt, name+"-"+mode)
			})
		}
	}
}
