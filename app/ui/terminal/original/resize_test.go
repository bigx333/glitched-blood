//go:build !android && !ios

package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTerminalResize records what is left of the screen when a shell at its prompt gets another width, before the
// shell draws its prompt again: a line of JSON for each, `{"name", "feed", "from", "to", "text", "cursor"}`, with
// the sizes as [columns, rows], what Select All copies, and what the terminal says of its cursor.
func TestTerminalResize(t *testing.T) {
	if os.Getenv("NOVA_TERM_OUT") == "" {
		t.Skip("set NOVA_TERM_OUT")
	}
	f, err := os.Create(os.Getenv("NOVA_TERM_OUT") + "/resize.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := json.NewEncoder(f)
	out.SetEscapeHTML(false)
	const a, b, cc, d = "\x1b]133;A\x07", "\x1b]133;B\x07", "\x1b]133;C\x07", "\x1b]133;D;0\x07"
	x := strings.Repeat("x", 70)
	right := "\x1b[s\x1b[50Gright\x1b[u"
	for _, s := range []struct {
		name, feed string
		by         float32
		tall       float32
	}{
		{"no marks", "out\r\n$ echo hello", -200, 0},
		{"a prompt", "out\r\n" + a + "$ " + b + "echo hello", -200, 0},
		{"a prompt, wider", "out\r\n" + a + "$ " + b + "echo hello", 200, 0},
		{"a prompt, lower", "out\r\n" + a + "$ " + b + "echo hello", 0, -100},
		{"a prompt, both", "out\r\n" + a + "$ " + b + "echo hello", -200, -100},
		{"redraw=0", "out\r\n\x1b]133;A;redraw=0\x07$ " + b + "echo hello", -200, 0},
		{"redraw=1", "out\r\n\x1b]133;A;redraw=1\x07$ " + b + "echo hello", -200, 0},
		{"redraw=last", "out\r\n\x1b]133;A;redraw=last\x07~/work\r\n$ " + b + "echo hello", -200, 0},
		{"redraw=0, then a plain mark", "\x1b]133;A;redraw=0\x07$ " + b + "ls" + cc + "\r\nout\r\n" + d + a + "$ " + b + "echo hello", -200, 0},
		{"right prompt", "out\r\n" + a + "$ " + right + b + "echo", -200, 0},
		{"two lines of prompt", "out\r\n" + a + "~/work main\r\n$ " + b + "echo hello", -200, 0},
		{"wraps", "out\r\n" + a + "$ " + b + "echo " + x + "\x1b[3D", -200, 0},
		{"output wraps", "0123456789" + x + "\r\n" + a + "$ " + b + "echo hello", -200, 0},
		{"running", "out\r\n" + a + "$ " + b + "sleep 9\r\n" + cc + "working", -200, 0},
		{"ended", "out\r\n" + a + "$ " + b + "true\r\n" + cc + d + "$ typed", -200, 0},
		{"alternate screen", "out\r\n" + a + "$ " + b + "x\x1b[?1049h\x1b[Hfull", -200, 0},
		{"input mark only", "out\r\n$ " + b + "echo hello", -200, 0},
		{"below the prompt", "out\r\n" + a + "$ " + b + "echo hello\r\nmenu one\r\nmenu two\x1b[2A", -200, 0},
		{"cursor of the program kept", "out\x1b7\r\n" + a + "$ " + b + "echo hello", -200, 0},
	} {
		c := newTconn()
		g := openShell(t, true, func() (io.ReadWriteCloser, error) { return c, nil })
		size := func() [2]int { c.take(); c.mu.Lock(); defer c.mu.Unlock(); return c.sizes[len(c.sizes)-1] }
		c.emit(s.feed)
		g.settle()
		from := size()
		w := g.tt.Image().Bounds()
		g.tt.Resize(float32(w.Dx())/2+s.by, float32(w.Dy())/2+s.tall)
		g.settle()
		to := size()
		if s.name == "cursor of the program kept" {
			c.emit("\x1b8")
		}
		c.emit("\x1b[6n")
		g.settle()
		cursor := strings.TrimPrefix(c.take(), "\x1b")
		g.tt.SetClipboard("")
		bx := termBox(g)
		g.tt.ClickAt(ui.Point{X: bx.X + 100, Y: bx.Y + 100})
		g.tt.Key(ui.Cmd, ui.KeyA)
		g.tt.Key(ui.Cmd, ui.KeyC)
		g.settle()
		if err := out.Encode(map[string]any{"name": s.name, "feed": s.feed, "from": from, "to": to, "text": g.tt.Clipboard(), "cursor": cursor}); err != nil {
			t.Fatal(err)
		}
		g.panes.Close()
	}
}
