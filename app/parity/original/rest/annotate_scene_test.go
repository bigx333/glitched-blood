package panes

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/browse"
	"glitched-nova/internal/ui/state"
	"glitched-nova/internal/ui/theme"
)

type blankAnnotate struct{ *annotatePage }

func (blankAnnotate) Show() ui.Element { return ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)) }

func TestZZAnnotate(t *testing.T) {
	if os.Getenv("NOVA_DUMP") == "" {
		t.Skip()
	}
	for _, mode := range []string{"dark", "light"} {
		t.Run(mode, func(t *testing.T) {
			h := &annotateHarness{t: t, st: state.NewAppState(nil), m: NewManager()}
			t.Cleanup(h.m.Close)
			h.m.SetBrowserOpener(func(u string, ev browse.Events) (browse.Page, error) {
				h.page = &annotatePage{events: ev, answers: make(chan any, 1), marks: decode(t, marksAnswer), shotW: func() int { return 1440 }}
				return blankAnnotate{h.page}, nil
			})
			tab := state.PaneTab{ID: "tab-br", Kind: state.PaneBrowser, Path: "http://localhost:3000", Closable: true}
			h.tt = ui.NewTester(func() {
				theme.ApplyTheme(mode == "dark", style.Color{})
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(func() style.Color { return theme.Current().Panel })).Children(func() {
					ui.Column().Style(style.Width(720), style.Height(style.Fill)).Children(func() { h.m.RenderPane(h.st, "t1", tab, "side", true) })
				})
			}, 1440, 900)
			h.tt.SetScale(2)
			h.tt.SetDark(mode == "dark")
			h.tt.Frame()
			h.br = h.m.browserTabForPane("t1", tab.ID, tab.Path)
			h.tt.Frame()
			h.tt.Frame()
			h.click("Annotate")
			h.waitStarted()
			h.mark(annotateRect{100, 50, 200, 40}, 2)
			h.br.annotateComment.Set("Make this bigger")
			h.tt.MoveTo(ui.Point{X: 1200, Y: 600})
			for range 6 {
				h.tt.Frame()
				h.tt.Advance(250 * time.Millisecond)
			}
			h.tt.Frame()
			f, err := os.Create(filepath.Join(os.Getenv("NOVA_DUMP"), "134-browser-annotate-"+mode+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			png.Encode(f, h.tt.Image())
		})
	}
}
