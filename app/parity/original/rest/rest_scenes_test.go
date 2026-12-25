//go:build !android && !ios

package main

// The scenes of the port's gallery that had no picture of the original. TestRest writes them to NOVA_DUMP.

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/protocol"
	"glitched-nova/internal/ui/markdown"
	"glitched-nova/internal/ui/pages"
	"glitched-nova/internal/ui/state"
	"glitched-nova/internal/ui/theme"
	"glitched-nova/internal/ui/thread"
)

type restScene struct {
	name  string
	view  func(g *gallery, dark bool) func() // nil: the app
	setup func(g *gallery)
	still bool
	back  state.Backend
	empty bool
}

func root(dark bool, pad, gap float32, bg func() s.Color, kids func()) func() {
	return func() {
		ui.Current().SetMenuPresentation(ui.PopoverMenus)
		theme.ApplyTheme(dark, s.Color{})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(pad), s.Gap(gap), s.Align(s.Start), s.Background(bg)).Children(kids)
	}
}

func panel() s.Color { return theme.Current().Panel }

// sheet is a text at a place, as the port's Rich scenes have it.
type sheet struct {
	x, y, w float32
	src     string
	page    bool
	front   bool
	stream  bool
}

func rich(sheets ...sheet) func(*gallery, bool) func() {
	return func(g *gallery, dark bool) func() {
		return root(dark, 0, 0, panel, func() {
			c := ui.Current()
			for i, sh := range sheets {
				o := *thread.ZZChatMarkdown(g.st, galleryChatThread, theme.Current(), c)
				if sh.page {
					o = *pages.ZZMarkdown(g.pg, g.st)
				}
				if sh.front {
					o.EnableFrontmatter()
					o.InlineLink = func(dest, text string) (func(), bool) {
						return func() { theme.ActionPill("zz", theme.ActionPillSpec{Label: text}) }, strings.HasPrefix(dest, "action:")
					}
					o.LoadImage = func(string) (ui.ImageSource, error) { return ui.NewBitmap(ramp()), nil }
				}
				o.OnTask = func(int, bool) {}
				ui.Box().Key(fmt.Sprint("sheet", i)).Style(s.Position(s.Absolute), s.Left(sh.x), s.Top(sh.y), s.Width(sh.w)).Children(func() {
					markdown.View(sh.src, &o).Key(fmt.Sprint("md", i)).Style(s.Width(s.Fill))
				})
			}
		})
	}
}

// longBackend answers as galleryBackend does, with more than fits.
type longBackend struct{ galleryBackend }

const long = "a name that goes on and on, well past any room there could be for it on a page of this width or the next"

func (b longBackend) Call(ctx context.Context, m string, p any, result any) error {
	switch out := result.(type) {
	case *protocol.DriveTreeResult:
		for i := range 10_000 {
			e := protocol.DriveEntry{Path: fmt.Sprintf("notes/file-%d.md", 10_000+i), Size: 1000}
			if i == 2 {
				e.Path = "notes/" + long + ".md"
			}
			out.Entries = append(out.Entries, e)
		}
		return nil
	case *protocol.DriveVersionsResult:
		for i := range 500 {
			v := protocol.DriveVersion{Version: 500 - i, Message: "Update", FileCount: 10_000, CreatedAt: time.Unix(1_000_000, 0).UTC()}
			if i%3 == 0 {
				v.Message = long
			}
			out.Versions = append(out.Versions, v)
		}
		return nil
	}
	return b.galleryBackend.Call(ctx, m, p, result)
}

func fill(st *state.AppState) {
	st.DriveVolumes[1].Name = long
	st.MCPServers[0].Tools = nil
	for i := range 24 {
		st.MCPServers[0].Tools = append(st.MCPServers[0].Tools, protocol.MCPTool{Name: fmt.Sprintf("tool_number_%d", i)})
	}
	st.MCPServers[1].Name = long
	st.MCPServers[2].LastError = long + "; " + long + "; " + long
	st.MemoryTopics[0].Title = long
	for i := range 400 {
		st.MemoryTopics = append(st.MemoryTopics, protocol.MemoryTopic{ID: fmt.Sprintf("more-%d", i), Scope: protocol.MemoryScopeProject, File: fmt.Sprintf("more-%d.md", i), Title: fmt.Sprintf("Topic %d", i), Description: long})
	}
}

func cabinet(w float32, section string, seed func(*state.AppState)) func(*gallery, bool) func() {
	return func(g *gallery, dark bool) func() {
		if seed != nil {
			seed(g.st)
		}
		r := state.Route{Kind: state.RouteDrive, ID: galleryVolumeID, SubPath: "notes/roadmap.md"}
		if section != "" {
			r = state.Route{Kind: state.RouteDrive, Section: section}
		}
		g.st.Navigate(r)
		return func() {
			ui.Current().SetMenuPresentation(ui.PopoverMenus)
			theme.ApplyTheme(dark, s.Color{})
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(func() s.Color { return theme.Current().Chrome })).Children(func() {
				ui.Column().Style(s.Width(w), s.Height(s.Fill), s.NoShrink(true)).Children(func() { g.pg.RenderDrive(g.st, r) })
			})
		}
	}
}

func editorView(draft string) func(*gallery, bool) func() {
	return func(_ *gallery, dark bool) func() {
		return root(dark, 60, 20, panel, func() {
			ui.Column().Style(s.Width(514), s.Background(s.Palette.Surface), s.Radius(theme.CardRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() { thread.ZZEditor(draft) })
		})
	}
}

func areas(_ *gallery, dark bool) func() {
	const install = "set -e\ngo mod download && npm ci\n\tnpm run build -- --flag=x # after a tab, and long enough to wrap in this field\n```not a fence```\n> not a quote\nlast line"
	const rules = "# Rules\n\n- Keep `code` as it is typed.  \n- **Nothing** is styled here.\n\nThe quick brown fox jumps over the lazy dog, again and again, until the line has to wrap."
	return root(dark, 40, 16, panel, func() {
		area := func(i int, text, hint string, o ...s.Attr) *ui.TextAreaElement {
			a := ui.TextArea(ui.NewSignal(text)).Placeholder(hint)
			a.Label(fmt.Sprint("Area ", i)).Key(fmt.Sprint("area", i))
			a.Style(append([]s.Attr{s.Width(520)}, o...)...)
			return a
		}
		area(0, install, "", s.Height(72), s.Font("monospace"))
		area(1, "", "go run ./cmd/server", s.Height(60), s.Font("monospace"))
		area(2, rules, "Write global workspace instructions...", s.Height(150))
		area(3, "Read only: select and copy.", "").ReadOnly(true)
		area(4, "Disabled.", "").Disabled(true)
	})
}

func extras(_ *gallery, dark bool) func() {
	return root(dark, 40, 24, panel, func() {
		row := func(gap float32, kids func()) { ui.Row().Style(s.Gap(gap), s.Align(s.Center)).Children(kids) }
		p := theme.Current()
		row(12, func() {
			theme.AppLogo(48)
			for _, id := range []string{"claude", "codex", "gemini", "grok", "other"} {
				theme.ProviderTile(id, 32)
			}
		})
		row(12, func() {
			for _, n := range []string{"inbox", "clock", "check-circle", "hand", "shield-check", "shield-warning", "undo", "sparkles", "zap", "zap-filled", "no.such.symbol"} {
				if svg := theme.GlitchedSVG(n); svg != nil && n != "no.such.symbol" {
					ui.Image(svg).Style(s.Width(20), s.Height(20), s.TextColor(p.Text))
				} else {
					theme.Icon(n, 20, p.Text)
				}
			}
		})
		row(12, func() {
			theme.ActionPill("a", theme.ActionPillSpec{Label: "Run tests", Tone: theme.ToneAccent})
			theme.ActionPill("b", theme.ActionPillSpec{Label: "Spawn agent", Tone: theme.ToneInfo, Glyph: theme.ActionGlyphSubagent})
			theme.ActionPill("c", theme.ActionPillSpec{Label: "Running", Glyph: theme.ActionGlyphSpinner, Disabled: true})
			theme.ActionPill("d", theme.ActionPillSpec{Label: "Merged", Tone: theme.ToneSuccess, Glyph: theme.ActionGlyphCheck})
			theme.ActionPill("e", theme.ActionPillSpec{Label: "Failed", Tone: theme.ToneDanger, Glyph: theme.ActionGlyphAlert})
			theme.ActionPill("f", theme.ActionPillSpec{Label: "Queued", Tone: theme.ToneWarning, Glyph: theme.ActionGlyphDot})
		})
		row(16, func() {
			theme.RatioMeter(142, 27, 24, theme.ToneSuccess, theme.ToneDanger)
			theme.RatioMeter(1, 900, 24, theme.ToneAccent, theme.ToneNeutral)
			theme.Activity(24, true)
			theme.Activity(24, false)
			theme.Lamp(p.Success)
			theme.ThinkingDots(14, p.Accent)
			theme.Spinner(20, p.Accent)
		})
		ui.Row().Style(s.Width(240)).Children(func() {
			theme.InlineEdit(ui.NewSignal("Rename me"), theme.InlineEditOptions{Label: "Thread name"}).Style(s.Width(s.Fill))
		})
	})
}

func sliders(_ *gallery, dark bool) func() {
	return root(dark, 40, 40, func() s.Color { return theme.Current().Card }, func() {
		ui.Box().Style(s.Width(300), s.Height(20)).Children(func() { ui.Slider(ui.NewSignal(0.6), 0, 1).Label("Slider").Style(s.Width(300)) })
		ui.Box().Style(s.Width(300), s.Height(28)).Children(func() { ui.StepSlider(ui.NewSignal(0.5), 0, 1, 0.1).Label("Steps").Style(s.Width(300)) })
	})
}

func pop(_ *gallery, dark bool) func() {
	return func() {
		ui.Current().SetMenuPresentation(ui.PopoverMenus)
		theme.ApplyTheme(dark, s.Color{})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Start), s.Padding(60, 0, 0, 80), s.Background(panel)).Children(func() {
			ui.Row().Style(s.Gap(240)).Children(func() {
				theme.Button("kinds", theme.ButtonSpec{Label: "Kinds"})
				b := theme.Button("panel", theme.ButtonSpec{Label: "Panel"})
				open := ui.NewSignal(false)
				b.OnClick(func() { open.Set(!open.Peek()) })
				ui.PopoverBase(b, open, func(box ui.Element) {
					box.Style(s.Width(280), s.Padding(12), s.Gap(8), s.Align(s.Start))
					theme.PopoverSurface(box, theme.Palette{})
					box.Children(func() {
						theme.Title.Apply(ui.Text("A popover"))
						theme.Body.Apply(ui.Text("Its contents are the caller's, and it is as high as they are.")).Style(s.Width(s.Fill), s.TextColor(theme.Current().TextSecondary))
						theme.Button("inside", theme.ButtonSpec{Label: "Inside"})
					})
				}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 8})
			})
		})
	}
}

func click(names ...string) func(*gallery) {
	return func(g *gallery) {
		for _, n := range names {
			if err := g.tt.Click(n); err != nil {
				g.t.Fatalf("click %q: %v; texts %q", n, err, g.tt.Texts())
			}
			g.tt.Frame()
		}
	}
}

func restScenes() []restScene {
	fence := "```"
	reply := "## What is wrong\n\nTwo separate bugs cause what you see:\n\n1. **Tables** split width evenly across columns, so a column with a long code span gets the same share as a one-word column.\n2. **Code blocks** render each block as one `SingleLine` text, so lines never wrap.\n\n## Options\n\n| Option | Tables | Code blocks | Risk |\n| --- | --- | --- | --- |\n| A | Min-width pass | Horizontal scroll only | Low |\n| B | Min-width pass | Wrap, scroll past 200 cols | Medium |\n| C | Full auto layout | Always wrap | High |\n\nI recommend **B**. It fixes clipping without a full layout rewrite.\n\n### First pass at the table fix\n\n```go\nfunc layoutTable(c *ui.Context, t *Table, width float32) []float32 {\n\tminW := measureMinWidths(c, t)\n\tfree := width\n\tfor i, w := range minW {\n\t\tcols[i] = w\n\t\tfree -= w\n\t}\n\tif free > 0 {\n\t\tdistribute(cols, free, t.Weights())\n\t}\n\treturn cols\n}\n```\n\n> [!WARNING]\n> `TestTableLayout` fails with this change because it asserts equal column widths. I will update it once you pick an option.\n"
	everything := "---\ntitle: Notes\ntags: [a, b]\n---\n# Everything else\n\nText with *emphasis*, ***both***, ~~struck~~, <u>underlined</u>, <mark>marked</mark>, H<sub>2</sub>O, a [link](https://example.com/page \"A page\"), @octocat, #12, a note[^1] and `inline code`.\n\n- [x] a finished task\n- [ ] an open one\n  - nested\n    - deeper\n\n> A quote with **strong** text.\n>\n> > Another inside it.\n\n> [!NOTE]\n> One of five kinds.\n\n![A picture](https://example.com/a.png)\n\n$$\n\\int_0^1 x^2\\,dx = \\frac{1}{3}\n$$\n\n---\n\nRun it: [Spawn a reviewer](action:a1) or not.\n\n```sh\ngo test -count=1 ./internal/ui/... ./cmd/nova/... ./internal/daemon/... ./internal/client/... # all\n```\n\n| Name | Count | A long description that takes all of the width it can |\n|:--|--:|:-:|\n| one | 1 | centered |\n| two | 22 | also centered |\n\n[^1]: What the note says.\n"
	flow := fence + "mermaid\nflowchart LR\n  A[Read the issue] --> B{Clear?}\n  B -->|yes| C[Write the test]\n  B -->|no| D[Ask]\n  D --> B\n  C --> E((Done))\n" + fence + "\n"
	line := "Weight *of italics*, `of code` and *`of both`*"
	weights := "# " + line + "\n\n## " + line + "\n\n### " + line + "\n\n" + line + "\n\n**" + line + "**\n\n| " + line + " |\n|---|\n| " + line + " |\n\n1. An item\n   - in *another*\n"
	kinds := []string{
		"sequenceDiagram\n  participant U as User\n  participant N as Nova\n  U->>N: Fix the table\n  activate N\n  N-->>U: Which option?\n  Note over U,N: B is recommended\n  U->>N: B\n  deactivate N",
		"classDiagram\n  class Table {\n    +Column[] columns\n    +layout(width) float\n  }\n  Table *-- Column\n  Column <|-- Fixed",
		"pie title Where the time goes\n  \"Shaping\" : 42\n  \"Breaking lines\" : 31\n  \"Painting\" : 27", "gitGraph\n  commit\n  branch polish\n  commit\n  commit\n  checkout main\n  merge polish",
		"timeline\n  title Port\n  Monday : Model\n  Tuesday : Views : Editor\n  Friday : Diagrams", "mindmap\n  root((Nova))\n    Threads\n      Chat\n      Diffs\n    Drive\n      Memory",
	}
	var diagrams []sheet
	for i, k := range kinds {
		diagrams = append(diagrams, sheet{x: 24 + float32(i%3)*470, y: 24 + float32(i/3)*436, w: 450, src: fence + "mermaid\n" + k + "\n" + fence + "\n"})
	}
	key := func(g *gallery, m ui.Modifiers, ks ...ui.Key) {
		for _, k := range ks {
			g.tt.Key(m, k)
			g.tt.Frame()
		}
	}
	focus := func(g *gallery, n string) {
		if err := g.tt.Focus(n); err != nil {
			g.t.Fatal(err)
		}
		g.tt.Frame()
	}
	return []restScene{
		{name: "90-theme-extras", view: extras},
		{name: "93-sliders", view: sliders},
		{name: "94-slider-held", view: sliders, setup: func(g *gallery) {
			g.tt.PressButton(ui.Point{X: 40 + 0.6*(300-20) + 10, Y: 50}, 0, 1)
			g.tt.Advance(500 * time.Millisecond)
		}, still: true},
		{name: "97-rich-everything", view: rich(sheet{x: 40, y: 24, w: 560, src: everything, front: true}, sheet{x: 660, y: 24, w: 560, src: everything, page: true, front: true}), setup: func(g *gallery) {
			r := ui.Rect{}
			for _, a := range g.tt.AccessAll() {
				if strings.Contains(strings.ToLower(a.Name), "front matter") {
					r = a.Bounds
				}
			}
			g.tt.ClickAt(ui.Point{X: r.X + 20, Y: r.Y + 10})
			g.tt.MoveTo(ui.Point{X: 1400, Y: 20})
		}},
		{name: "98-rich-selected", view: rich(sheet{x: 289, y: 60, w: 564.75, src: reply}), setup: func(g *gallery) {
			g.tt.Drag(ui.Point{X: 320, Y: 112}, ui.Point{X: 540, Y: 690})
		}},
		{name: "99-rich-link", still: true, view: rich(sheet{x: 289, y: 60, w: 564.75, src: "```sh\ngo test ./internal/ui/markdown\n```\n\n```go\nfunc aVeryLongFunctionName(withMany, parameters, thatGo, onAndOn, untilThey, runOff, theEdge string) {}\n```\n"},
			sheet{x: 289, y: 300, w: 260, src: "Read [the guide to how tables are laid out](https://example.com/layout) first, then `table.go`."}), setup: func(g *gallery) {
			click("Copy")(g)
			key(g, 0, ui.KeyTab, ui.KeyTab)
			g.tt.Scroll(ui.Point{X: 400, Y: 190}, 180, 0)
			g.tt.Frame()
			g.tt.MoveTo(ui.Point{X: 400, Y: 190})
			g.tt.Frame()
		}},
		{name: "100-editor-empty", view: editorView(""), setup: func(g *gallery) { focus(g, "Message") }},
		{name: "101-editor-draft", view: editorView("Fix the table layout so that long code spans wrap:\n\n```go\nfunc layoutTable(t *Table, width float32) {\n\tminW := measureMinWidths(t) // first\n}\n```\n\n> Tables in replies clip.\n\nThen add a test."), setup: func(g *gallery) {
			focus(g, "Message")
			key(g, ui.Super, ui.KeyDown)
			key(g, 0, ui.KeyUp, ui.KeyUp)
			key(g, ui.Super, ui.KeyLeft)
			key(g, ui.Shift|ui.Alt, ui.KeyRight, ui.KeyRight)
		}},
		{name: "102-editor-typed", view: editorView(""), setup: func(g *gallery) {
			focus(g, "Message")
			g.tt.Type("Look at this:")
			key(g, ui.Shift, ui.KeyEnter)
			g.tt.Type("```sh")
			key(g, ui.Shift, ui.KeyEnter)
			g.tt.Type("for f in *.go; do")
			key(g, 0, ui.KeyEnter, ui.KeyTab)
			g.tt.Type("gofmt -l \"$f\"")
			key(g, 0, ui.KeyEnter)
			key(g, ui.Shift, ui.KeyTab)
			g.tt.Type("done")
			key(g, 0, ui.KeyDown)
			g.tt.Type("thanks — ")
			g.tt.Compose("にほんご", 4)
		}},
		{name: "103-editor-scrolled", view: editorView("one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\neleven\ntwelve\nthirteen"), setup: func(g *gallery) {
			focus(g, "Message")
			key(g, ui.Super, ui.KeyA, ui.KeyC)
			key(g, 0, ui.KeyDown)
			key(g, ui.Super, ui.KeyV, ui.KeyZ)
			g.tt.Drag(ui.Point{X: 100, Y: 200}, ui.Point{X: 130, Y: 250})
		}},
		{name: "104-rich-diagram", view: rich(sheet{x: 40, y: 40, w: 640, src: flow}, sheet{x: 720, y: 40, w: 640, src: flow}, sheet{x: 40, y: 420, w: 640, src: fence + "mermaid\nflowchart LR\n  A[[[ -->\n" + fence + "\n"},
			sheet{x: 720, y: 420, w: 640, src: fence + "mermaid\nsequenceDiagram\n  A->>B: hi\n" + fence + "\n"}), setup: func(g *gallery) {
			time.Sleep(3 * time.Second)
			g.settle()
			for _, a := range g.tt.AccessAll() {
				if a.Name == "Show code" && a.Bounds.X > 720 && a.Bounds.Y < 100 {
					g.tt.ClickAt(ui.Point{X: a.Bounds.X + 5, Y: a.Bounds.Y + 5})
					break
				}
			}
			g.tt.MoveTo(ui.Point{X: 1400, Y: 880})
		}},
		{name: "110-popover", view: pop, setup: click("Panel")},
		{name: "130-area-script", view: areas, setup: func(g *gallery) {
			focus(g, "Area 0")
			key(g, 0, ui.KeyUp)
			key(g, ui.Shift|ui.Super, ui.KeyLeft)
			key(g, ui.Shift, ui.KeyUp)
		}},
		{name: "131-area-prompt", view: areas, setup: func(g *gallery) {
			focus(g, "Area 2")
			key(g, ui.Super, ui.KeyDown)
			g.tt.Type(" Then ")
			g.tt.Compose("にほんご", 4)
		}},
		{name: "132-rich-diagrams", view: rich(diagrams...), setup: func(g *gallery) { time.Sleep(3 * time.Second); g.settle() }},
		{name: "135-rich-weights", view: rich(sheet{x: 40, y: 40, w: 640, src: weights}, sheet{x: 740, y: 40, w: 640, src: weights, page: true})},
		{name: "193-empty-lean", empty: true, setup: func(g *gallery) {
			g.st.Navigate(state.Route{Kind: state.RouteThreads})
			g.settle()
			g.tt.Advance(4 * time.Second)
			g.tt.MoveTo(ui.Point{X: 888, Y: 398.89})
			g.tt.Advance(4 * time.Second)
		}},
		{name: "236-drive-long", back: longBackend{}, view: cabinet(1166, "", fill)},
		{name: "237-drive-mcp-long", back: longBackend{}, view: cabinet(700, "mcp", fill)},
		{name: "238-drive-memory-long", back: longBackend{}, view: cabinet(760, "memory", fill)},
		{name: "239-drive-memory-none", view: cabinet(1166, "memory", func(st *state.AppState) { st.MemoryTopics = nil })},
	}
}

func ramp() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 1120, 280))
	for y := range 280 {
		for x := range 1120 {
			img.Set(x, y, color.NRGBA{uint8(x * 255 / 1120), uint8(y * 255 / 280), 160, 255})
		}
	}
	return img
}

func TestRest(t *testing.T) {
	out := os.Getenv("NOVA_DUMP")
	if out == "" {
		t.Skip()
	}
	time.Local = time.UTC
	for _, sc := range restScenes() {
		for _, mode := range []string{"dark", "light"} {
			t.Run(sc.name+"-"+mode, func(t *testing.T) {
				g := newGallery(t, galleryScene{empty: sc.empty}, mode == "dark")
				defer g.panes.Close()
				if sc.view != nil {
					if sc.back != nil {
						g.st = state.NewAppState(sc.back)
						g.st.DarkMode, g.st.ThemeMode = mode == "dark", mode
						seedGalleryState(g.st)
						g.pg = pages.NewPages()
					}
					g.tt = ui.NewTester(sc.view(g, mode == "dark"), 1440, 900)
					g.tt.SetScale(2)
					g.tt.SetDark(mode == "dark")
					g.settle()
				}
				if sc.setup != nil {
					sc.setup(g)
				}
				if !sc.still {
					g.settle()
				}
				g.write(filepath.Join(out, sc.name+"-"+mode+".png"))
			})
		}
	}
}
