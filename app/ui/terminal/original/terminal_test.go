//go:build !android && !ios

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/ui/state"
)

// tconn is a terminal connection that plays bytes and records what is typed.
type tconn struct {
	mu     sync.Mutex
	cond   *sync.Cond
	chunks [][]byte
	eof    bool
	wrote  []byte
	sizes  [][2]int
}

func newTconn() *tconn { c := &tconn{}; c.cond = sync.NewCond(&c.mu); return c }
func (c *tconn) emit(s string) {
	c.mu.Lock()
	c.chunks = append(c.chunks, []byte(s))
	c.cond.Broadcast()
	c.mu.Unlock()
}
func (c *tconn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.chunks) == 0 && !c.eof {
		c.cond.Wait()
	}
	if len(c.chunks) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.chunks[0])
	if n < len(c.chunks[0]) {
		c.chunks[0] = c.chunks[0][n:]
	} else {
		c.chunks = c.chunks[1:]
	}
	return n, nil
}
func (c *tconn) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.wrote = append(c.wrote, p...)
	c.mu.Unlock()
	return len(p), nil
}
func (c *tconn) Close() error {
	c.mu.Lock()
	c.eof = true
	c.cond.Broadcast()
	c.mu.Unlock()
	return nil
}
func (c *tconn) Resize(cols, rows int) error {
	c.mu.Lock()
	c.sizes = append(c.sizes, [2]int{cols, rows})
	c.mu.Unlock()
	return nil
}
func (c *tconn) take() string {
	time.Sleep(15 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	s := string(c.wrote)
	c.wrote = nil
	return s
}

var metaOn bool

func openShell(t *testing.T, dark bool, open func() (io.ReadWriteCloser, error)) *gallery {
	g := newGallery(t, galleryScene{name: "terminal"}, dark)
	g.panes.TerminalOpener = func(context.Context, string, string) (io.ReadWriteCloser, string, error) {
		c, err := open()
		return c, "term-1", err
	}
	g.st.Preferences.OptionAsMeta = metaOn
	openThreadWithPane(chatID(g), state.PaneShell, "Shell")(g)
	g.settle()
	return g
}

func chatID(g *gallery) string { return galleryChatThread }

// termBox is the terminal's own box in the window.
func termBox(g *gallery) ui.Rect {
	for _, a := range g.tt.AccessAll() {
		if a.Name == "Terminal" {
			return a.Bounds
		}
	}
	return ui.Rect{}
}

func TestTerminalPictures(t *testing.T) {
	out := os.Getenv("NOVA_TERM_OUT")
	if out == "" {
		t.Skip("set NOVA_TERM_OUT")
	}
	sample, err := os.ReadFile(os.Getenv("NOVA_TERM_SAMPLE"))
	if err != nil {
		t.Fatal(err)
	}
	// Git may have changed its line breaks.
	sample = []byte(strings.ReplaceAll(strings.ReplaceAll(string(sample), "\r\n", "\n"), "\n", "\r\n"))
	prompt := "$ ls\r\nREADME.md  src  \x1b[34mdocs\x1b[0m\r\n$ "
	var many strings.Builder
	for i := 1; i <= 200; i++ {
		fmt.Fprintf(&many, "line %d: internal/ui/panes/shell.go:%d https://example.com/a/%d\r\n", i, i, i)
	}
	scenes := []struct {
		name string
		feed string
		do   func(g *gallery, c *tconn, b ui.Rect)
	}{
		{"prompt", prompt, nil},
		{"focused", prompt, func(g *gallery, c *tconn, b ui.Rect) { g.tt.ClickAt(ui.Point{X: b.X + 200, Y: b.Y + 200}) }},
		{"sample", string(sample), nil},
		{"selection", prompt, func(g *gallery, c *tconn, b ui.Rect) {
			g.tt.Drag(ui.Point{X: b.X + 20, Y: b.Y + 12}, ui.Point{X: b.X + 90, Y: b.Y + 28})
		}},
		{"scrollback", many.String(), func(g *gallery, c *tconn, b ui.Rect) {
			p := ui.Point{X: b.X + 100, Y: b.Y + 100}
			g.tt.MoveTo(p)
			g.tt.Scroll(p, 0, -400)
		}},
		{"find", many.String(), func(g *gallery, c *tconn, b ui.Rect) {
			if err := g.tt.Click("Find"); err != nil {
				t.Log(err)
			}
			g.settle()
			g.tt.Type("line 19")
		}},
		{"menu", prompt, func(g *gallery, c *tconn, b ui.Rect) { g.tt.RightClickAt(ui.Point{X: b.X + 100, Y: b.Y + 100}) }},
		{"link", many.String(), func(g *gallery, c *tconn, b ui.Rect) {
			g.tt.HoldModifiers(ui.Cmd)
			g.tt.MoveTo(ui.Point{X: b.X + 120, Y: b.Y + 60})
		}},
		{"exited", prompt, func(g *gallery, c *tconn, b ui.Rect) { c.Close() }},
		{"tui", "\x1b[?1049h\x1b[2J\x1b[H\x1b[44;97m  menu  \x1b[K\x1b[0m\r\n\x1b[7m selected \x1b[0m\r\n\x1b[5 qtext", nil},
	}
	for _, dark := range []bool{true, false} {
		mode := map[bool]string{true: "dark", false: "light"}[dark]
		for _, sc := range scenes {
			t.Run(sc.name+"-"+mode, func(t *testing.T) {
				c := newTconn()
				c.emit(sc.feed)
				g := openShell(t, dark, func() (io.ReadWriteCloser, error) { return c, nil })
				defer g.panes.Close()
				b := termBox(g)
				if sc.do != nil {
					sc.do(g, c, b)
				}
				g.settle()
				c.mu.Lock()
				fmt.Println("BOX", sc.name, mode, b, "sizes", c.sizes)
				c.mu.Unlock()
				g.write(filepath.Join(out, sc.name+"-"+mode+".png"))
			})
		}
		t.Run("failed-"+mode, func(t *testing.T) {
			g := openShell(t, dark, func() (io.ReadWriteCloser, error) { return nil, errors.New("not_found: no such folder") })
			defer g.panes.Close()
			g.write(filepath.Join(out, "failed-"+mode+".png"))
		})
	}
}

type keyCase struct {
	Mode  string `json:"mode"`
	Input string `json:"input"`
	Bytes string `json:"bytes"`
}

// TestTerminalInput records the bytes the original sends for keys, text, the mouse and pastes.
func TestTerminalInput(t *testing.T) {
	out := os.Getenv("NOVA_TERM_OUT")
	if out == "" {
		t.Skip("set NOVA_TERM_OUT")
	}
	modes := []struct{ name, set string }{
		{"plain", ""}, {"app-cursor", "\x1b[?1h"}, {"kitty1", "\x1b[>1u"}, {"kitty31", "\x1b[>31u"}, {"modify2", "\x1b[>4;2m"},
	}
	named := map[string]ui.Key{"Enter": ui.KeyEnter, "Escape": ui.KeyEscape, "Tab": ui.KeyTab, "Backspace": ui.KeyBackspace, "Space": ui.KeySpace,
		"Up": ui.KeyUp, "Left": ui.KeyLeft, "Home": ui.KeyHome, "End": ui.KeyEnd, "PageUp": ui.KeyPageUp, "PageDown": ui.KeyPageDown, "Delete": ui.KeyDelete,
		"F1": ui.KeyF1, "F5": ui.KeyF1 + 4, "a": ui.KeyA, "c": ui.KeyA + 2, "i": ui.KeyA + 8, "m": ui.KeyA + 12, "[": ui.KeyBracketLeft, "/": ui.KeySlash, "2": ui.Key0 + 2}
	type mod struct {
		n string
		v ui.Modifiers
	}
	mods := []mod{{"", 0}, {"shift+", ui.Shift}, {"ctrl+", ui.Ctrl}, {"alt+", ui.Alt}, {"ctrl+shift+", ui.Ctrl | ui.Shift}, {"ctrl+alt+", ui.Ctrl | ui.Alt}}
	modes = append(modes, struct{ name, set string }{"plain meta", ""})
	var cases []keyCase
	for _, m := range modes {
		c := newTconn()
		c.emit("$ " + m.set)
		metaOn = strings.HasSuffix(m.name, "meta")
		g := openShell(t, true, func() (io.ReadWriteCloser, error) { return c, nil })
		b := termBox(g)
		g.tt.ClickAt(ui.Point{X: b.X + 200, Y: b.Y + 200})
		g.settle()
		c.take()
		for _, md := range mods {
			mn, mv := md.n, md.v
			for kn, kv := range named {
				g.tt.Key(mv, kv)
				g.tt.Frame()
				cases = append(cases, keyCase{m.name, mn + kn, c.take()})
			}
		}
		for _, s := range []string{"a", "A", "é", "日", "👍🏽", "?"} {
			g.tt.Type(s)
			g.tt.Frame()
			cases = append(cases, keyCase{m.name, "type " + s, c.take()})
		}
		g.panes.Close()
	}
	for _, m := range []struct{ name, set string }{{"none", ""}, {"1000", "\x1b[?1000h\x1b[?1006h"}, {"1002", "\x1b[?1002h\x1b[?1006h"}, {"1003", "\x1b[?1003h\x1b[?1006h"}, {"x10", "\x1b[?1000h"}, {"alt", "\x1b[?1049h"}, {"focus", "\x1b[?1004h"}} {
		c := newTconn()
		c.emit("$ " + m.set)
		g := openShell(t, true, func() (io.ReadWriteCloser, error) { return c, nil })
		b := termBox(g)
		g.settle()
		c.take()
		p := ui.Point{X: b.X + 100, Y: b.Y + 100}
		q := ui.Point{X: b.X + 160, Y: b.Y + 140}
		step := func(n string, f func()) {
			f()
			g.tt.Frame()
			cases = append(cases, keyCase{"mouse " + m.name, n, c.take()})
		}
		step("move", func() { g.tt.MoveTo(p) })
		step("wheel", func() { g.tt.Scroll(p, 0, -40) })
		step("click", func() { g.tt.ClickAt(p) })
		step("drag", func() { g.tt.Drag(p, q) })
		step("middle", func() { g.tt.PressButton(p, 2, 1); g.tt.ReleaseButton(p, 2) })
		step("right", func() { g.tt.RightClickAt(p) })
		g.panes.Close()
	}
	f, err := os.Create(filepath.Join(out, "input.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, c := range cases {
		if err := enc.Encode(c); err != nil {
			t.Fatal(err)
		}
	}
}
