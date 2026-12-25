//go:build !android && !ios

package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTerminalPrompt records what an Option+click sends in a shell that marks its prompt (OSC 133): a line of
// JSON for each, `{"name", "feed", "clicks": [[column, row, "what is sent"], ...]}`.
func TestTerminalPrompt(t *testing.T) {
	if os.Getenv("NOVA_TERM_OUT") == "" {
		t.Skip("set NOVA_TERM_OUT")
	}
	f, err := os.Create(os.Getenv("NOVA_TERM_OUT") + "/prompt.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := json.NewEncoder(f)
	out.SetEscapeHTML(false)
	const a, b, cc, d = "\x1b]133;A\x07", "\x1b]133;B\x07", "\x1b]133;C\x07", "\x1b]133;D;0\x07"
	x := strings.Repeat("x", 70)
	for _, s := range []struct{ name, feed string }{
		{"no marks", "$ echo hello"},
		{"a prompt", "out\r\n" + a + "$ " + b + "echo hello"},
		{"cursor inside", "out\r\n" + a + "$ " + b + "echo hello\x1b[4D"},
		{"no input mark", "out\r\n" + a + "$ echo hello"},
		{"input mark only", "out\r\n$ " + b + "echo hello"},
		{"wraps", "out\r\n" + a + "$ " + b + "echo " + x + "\x1b[3D"},
		{"wraps twice", a + "$ " + b + "echo " + x + x + "\x1b[A"},
		{"blanks typed", a + "$ " + b + "ab   "},
		{"two lines of prompt", a + "~/work main\r\n$ " + b + "echo hello"},
		{"a prompt after a prompt", a + "$ " + b + "one" + cc + "\r\nout\r\n" + d + a + "$ " + b + "two words"},
		{"running", a + "$ " + b + "sleep 9" + cc + "\r\nworking"},
		{"running, no output yet", a + "$ " + b + "sleep 9" + cc},
		{"running on a new line", a + "$ " + b + "sleep 9\r\n" + cc},
		{"ended without a prompt", a + "$ " + b + "true" + cc + "\r\n" + d + "$ typed"},
		{"second prompt k=s", a + "$ " + b + "echo \"a\r\n\x1b]133;A;k=s\x07> " + b + "bc"},
		{"second prompt P k=s", a + "$ " + b + "echo \"a\r\n\x1b]133;P;k=s\x07> " + b + "bc"},
		{"second prompt k=c", a + "$ " + b + "echo \"a\r\n\x1b]133;A;k=c\x07> " + b + "bc"},
		{"second prompt unmarked", a + "$ " + b + "echo \"a\r\n> bc"},
		{"P starts one", "out\r\n\x1b]133;P\x07$ " + b + "echo hello"},
		{"P k=i", "out\r\n\x1b]133;P;k=i\x07$ " + b + "echo hello"},
		{"N starts one", "out\r\n\x1b]133;N\x07$ " + b + "echo hello"},
		{"I is input", "out\r\n" + a + "$ \x1b]133;I\x07echo hello"},
		{"A with an id", "out\r\n\x1b]133;A;aid=7;cl=m\x07$ " + b + "echo hello"},
		{"right prompt", a + "$ " + b + "echo hello\x1b[s\x1b[1;50H\x1b]133;P;k=r\x07right\x1b[u"},
		{"input over two lines", a + "$ " + b + "one\r\ntwo\r\n\r\nfour"},
		{"input over two lines, cursor up", a + "$ " + b + "one\r\ntwo\r\n\r\nfour\x1b[2A"},
		{"redrawn in place", a + "$ " + b + "echo hello\r\x1b[K" + a + "$ " + b + "ls"},
		{"cleared screen", a + "$ " + b + "echo\x1b[2J\x1b[H" + a + "$ " + b + "ls"},
		{"cleared under a prompt", a + "$ " + b + "echo hello\x1b[J"},
		{"line erased and typed again", a + "$ " + b + "echo hello\x1b[2K\r$ again"},
		{"wide", a + "$ " + b + "echo 日本語 é x"},
		{"marks", a + "$ " + b + "echo e\u0301a\u0308 x"},
		{"emoji", a + "$ " + b + "echo 👍🏽 👩‍💻 x"},
		{"application keys", "\x1b[?1h" + a + "$ " + b + "echo hello"},
		{"alternate screen", "\x1b[?1049h\x1b[H" + a + "$ " + b + "echo hello"},
		{"mouse taken", "\x1b[?1000h" + a + "$ " + b + "echo hello"},
		{"scrolled off", a + "$ " + b + "echo hello" + cc + strings.Repeat("\r\n", 60) + d + a + "$ " + b + "ls -la"},
	} {
		c := newTconn()
		g := openShell(t, true, func() (io.ReadWriteCloser, error) { return c, nil })
		c.emit(s.feed)
		g.settle()
		box := termBox(g)
		clicks := [][]any{}
		for row := range 5 {
			for _, col := range []int{0, 1, 2, 4, 7, 8, 9, 10, 12, 14, 30, 52, 59} {
				g.settle()
				c.take()
				// The cells are 8.5 by 15.5 points, after 6 and 4.
				p := ui.Point{X: box.X + 6 + (float32(col)+0.5)*8.5, Y: box.Y + 4 + (float32(row)+0.5)*15.5}
				g.tt.Press(p, ui.Alt)
				g.tt.Release(p)
				g.settle()
				if sent := c.take(); sent != "" {
					clicks = append(clicks, []any{col, row, sent})
				}
			}
		}
		if err := out.Encode(map[string]any{"name": s.name, "feed": s.feed, "clicks": clicks}); err != nil {
			t.Fatal(err)
		}
		g.panes.Close()
	}
}

// TestTerminalKitty prints what the original does with Kitty's clipboard sequence (OSC 5522).
func TestTerminalKitty(t *testing.T) {
	if os.Getenv("NOVA_TERM_OUT") == "" {
		t.Skip("set NOVA_TERM_OUT")
	}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	const st = "\x1b\\"
	k := func(meta string, data ...string) string {
		s := "\x1b]5522;" + meta
		if len(data) > 0 {
			s += ";" + data[0]
		}
		return s + st
	}
	plain, html, png := b64("text/plain"), b64("text/html"), b64("image/png")
	f, err := os.Create(os.Getenv("NOVA_TERM_OUT") + "/kitty.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := json.NewEncoder(f)
	out.SetEscapeHTML(false)
	big := strings.Repeat("0123456789abcdef", 1<<16) // 1 MiB
	for _, s := range []struct{ name, feed string }{
		{"copy", k("type=write") + k("type=wdata:mime="+plain, b64("kitty")) + k("type=wdata")},
		{"bel", strings.ReplaceAll(k("type=write")+k("type=wdata:mime="+plain, b64("kitty"))+k("type=wdata"), st, "\x07")},
		{"with an id", k("type=write:id=a.1-b_2+c") + k("type=wdata:mime="+plain, b64("kitty")) + k("type=wdata")},
		{"with a bad id", k("type=write:id=a b!") + k("type=wdata:mime="+plain, b64("kitty")) + k("type=wdata")},
		{"in chunks", k("type=write") + k("type=wdata:mime="+plain, b64("kit")) + k("type=wdata:mime="+plain, b64("ty")) + k("type=wdata")},
		{"chunks cut anywhere", k("type=write") + k("type=wdata:mime="+plain, "a2l0") + k("type=wdata:mime="+plain, "dHk=") + k("type=wdata")},
		{"chunks cut inside a group", k("type=write") + k("type=wdata:mime="+plain, "a2l0dH") + k("type=wdata:mime="+plain, "k=") + k("type=wdata")},
		{"no padding", k("type=write") + k("type=wdata:mime="+plain, "a2l0dHk") + k("type=wdata")},
		{"empty end", k("type=write") + k("type=wdata:mime="+plain, b64("kitty")) + k("type=wdata", "")},
		{"nothing", k("type=write") + k("type=wdata")},
		{"an empty text", k("type=write") + k("type=wdata:mime="+plain, "") + k("type=wdata")},
		{"html only", k("type=write") + k("type=wdata:mime="+html, b64("<b>x</b>")) + k("type=wdata")},
		{"html, then plain", k("type=write") + k("type=wdata:mime="+html, b64("<b>x</b>")) + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata")},
		{"plain, then html", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata:mime="+html, b64("<b>x</b>")) + k("type=wdata")},
		{"plain with a charset", k("type=write") + k("type=wdata:mime="+b64("text/plain;charset=utf-8"), b64("utf")) + k("type=wdata")},
		{"two plains", k("type=write") + k("type=wdata:mime="+plain, b64("one")) + k("type=wdata:mime="+html, b64("h")) + k("type=wdata:mime="+plain, b64("two")) + k("type=wdata")},
		{"a picture", k("type=write") + k("type=wdata:mime="+png, b64("\x89PNG")) + k("type=wdata")},
		{"an alias", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=walias:mime="+plain, b64("UTF8_STRING STRING")) + k("type=wdata")},
		{"an alias as text", k("type=write") + k("type=wdata:mime="+png, b64("x")) + k("type=walias:mime="+png, b64("text/plain")) + k("type=wdata")},
		{"primary", k("type=write:loc=primary") + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata")},
		{"another place", k("type=write:loc=else") + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata")},
		{"no write first", k("type=wdata:mime="+plain, b64("x")) + k("type=wdata")},
		{"a write without an end", k("type=write") + k("type=wdata:mime="+plain, b64("x"))},
		{"a write in a write", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=write") + k("type=wdata:mime="+plain, b64("y")) + k("type=wdata")},
		{"two writes", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata") + k("type=write") + k("type=wdata:mime="+plain, b64("y")) + k("type=wdata")},
		{"bad base64", k("type=write") + k("type=wdata:mime="+plain, "!!!!") + k("type=wdata")},
		{"bad mime", k("type=write") + k("type=wdata:mime=!!", b64("x")) + k("type=wdata")},
		{"data without a mime", k("type=write") + k("type=wdata", b64("x")) + k("type=wdata")},
		{"text on the write", k("type=write", b64("x"))},
		{"not utf-8", k("type=write") + k("type=wdata:mime="+plain, b64("a\xff\xfeb")) + k("type=wdata")},
		{"a password", k("type=write:pw="+b64("p")+":name="+b64("n")) + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata")},
		{"copied by OSC 52 inside", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + "\x1b]52;c;" + b64("osc") + "\x07" + k("type=wdata")},
		{"text inside", k("type=write") + "hello" + k("type=wdata:mime="+plain, b64("x")) + "\r\n" + k("type=wdata")},
		{"reset inside", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + "\x1bc" + k("type=wdata")},
		{"read", k("type=read", plain)},
		{"read with an id", k("type=read:id=7", plain)},
		{"read bel", strings.ReplaceAll(k("type=read:id=7", plain), st, "\x07")},
		{"read what there is", k("type=read", b64("."))},
		{"read nothing", k("type=read", "")},
		{"read without data", k("type=read")},
		{"read primary", k("type=read:loc=primary:id=q", plain)},
		{"read a picture", k("type=read:id=z", png)},
		{"read bad base64", k("type=read:id=z", "!!")},
		{"read with a password", k("type=read:pw="+b64("p")+":name="+b64("n"), plain)},
		{"read inside a write", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=read:id=r", plain) + k("type=wdata")},
		{"chunks with padding each", k("type=write") + k("type=wdata:mime="+plain, b64("ki")) + k("type=wdata:mime="+plain, b64("tty!")) + k("type=wdata")},
		{"an id on the data", k("type=write") + k("type=wdata:id=5:mime="+plain, b64("x")) + k("type=wdata:id=6")},
		{"an id on both", k("type=write:id=1") + k("type=wdata:id=5:mime="+plain, b64("x")) + k("type=wdata:id=6")},
		{"an id with an error", k("type=write:id=1") + k("type=wdata:mime="+plain, "!") + k("type=wdata")},
		{"an error, then another write", k("type=write") + k("type=wdata:mime="+plain, "!!!!") + k("type=write") + k("type=wdata:mime="+plain, b64("y")) + k("type=wdata")},
		{"an alias before its data", k("type=write") + k("type=walias:mime="+png, b64("text/plain")) + k("type=wdata:mime="+png, b64("x")) + k("type=wdata")},
		{"an alias of nothing", k("type=write") + k("type=walias:mime="+png, b64("text/plain")) + k("type=wdata")},
		{"an alias in bad base64", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=walias:mime="+plain, "!!!!") + k("type=wdata")},
		{"an alias of bad base64", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=walias:mime=!!", b64("a/b")) + k("type=wdata")},
		{"an alias without a mime", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=walias", b64("a/b")) + k("type=wdata")},
		{"an alias, then plain", k("type=write") + k("type=wdata:mime="+png, b64("p")) + k("type=walias:mime="+png, b64("text/plain")) + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata")},
		{"plain, then an alias as text", k("type=write") + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata:mime="+png, b64("p")) + k("type=walias:mime="+png, b64("text/plain")) + k("type=wdata")},
		{"a picture for primary", k("type=write:loc=primary") + k("type=wdata:mime="+png, b64("x")) + k("type=wdata")},
		{"nothing for primary", k("type=write:loc=primary") + k("type=wdata")},
		{"mime in capitals", k("type=write") + k("type=wdata:mime="+b64("TEXT/PLAIN"), b64("x")) + k("type=wdata")},
		{"mime empty", k("type=write") + k("type=wdata:mime=", b64("x")) + k("type=wdata")},
		{"mime without padding", k("type=write") + k("type=wdata:mime=dGV4dC9wbGFpbg", b64("x")) + k("type=wdata")},
		{"data without a semicolon", k("type=write") + k("type=wdata:mime="+plain) + k("type=wdata")},
		{"two html", k("type=write") + k("type=wdata:mime="+html, b64("1")) + k("type=wdata:mime="+b64("text/x"), b64("2")) + k("type=wdata")},
		{"type later", k("id=4:type=write") + k("mime="+plain+":type=wdata", b64("x")) + k("type=wdata")},
		{"spaces", k(" type = write : id = 4 ") + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata")},
		{"type in capitals", k("type=WRITE") + k("type=wdata:mime="+plain, b64("x")) + k("type=wdata")},
		{"white space in the data", k("type=write") + k("type=wdata:mime="+plain, "a2l0\ndHk=") + k("type=wdata")},
		{"read with a long id", k("type=read:id="+strings.Repeat("a", 300), plain)},
		{"read with only a password", k("type=read:pw="+b64("p"), plain)},
		{"read with only a name", k("type=read:name="+b64("n"), plain)},
		{"read with an empty mime", k("type=read:id=e", b64(" "))},
		{"no type", k("mime="+plain, b64("x"))},
		{"another type", k("type=other:id=3", b64("x"))},
		{"empty", k("")},
		{"ask for the mode", "\x1b[?5522$p"},
		{"a chunk of 4096", k("type=write") + k("type=wdata:mime="+plain, b64(big[:4096])) + k("type=wdata")},
		{"a chunk of 4098", k("type=write") + k("type=wdata:mime="+plain, b64(big[:4098])) + k("type=wdata")},
		// How large one part and a whole copy may be, with NOVA_KITTY_BIG.
		{"size one 1 MiB", k("type=write") + k("type=wdata:mime="+plain, b64(big)) + k("type=wdata")},
		{"size one 6 MiB", k("type=write") + k("type=wdata:mime="+plain, b64(strings.Repeat(big, 6))) + k("type=wdata")},
		{"size one 7 MiB", k("type=write") + k("type=wdata:mime="+plain, b64(strings.Repeat(big, 7))) + k("type=wdata")},
		{"size one 13 MiB", k("type=write") + k("type=wdata:mime="+plain, b64(strings.Repeat(big, 13))) + k("type=wdata")},
		{"size all 9 MB", k("type=write") + strings.Repeat(k("type=wdata:mime="+plain, b64(big[:1<<20-1])), 9) + k("type=wdata")},
		{"size all 17 MB", k("type=write") + strings.Repeat(k("type=wdata:mime="+plain, b64(big[:1<<20-1])), 17) + k("type=wdata")},
		{"size all 65 MB", k("type=write") + strings.Repeat(k("type=wdata:mime="+plain, b64(big[:1<<20-1])), 65) + k("type=wdata")},
	} {
		if big := os.Getenv("NOVA_KITTY_BIG") != ""; big != strings.HasPrefix(s.name, "size ") {
			continue
		}
		c := newTconn()
		g := openShell(t, true, func() (io.ReadWriteCloser, error) { return c, nil })
		g.tt.SetClipboard("before")
		c.emit("$ ")
		g.settle()
		c.take()
		c.emit(s.feed)
		g.settle()
		got, sent, size := g.tt.Clipboard(), c.take(), 0
		if len(got) > 100 {
			size, got = len(got), fmt.Sprint(got[:16])
		}
		row := map[string]any{"name": s.name, "clipboard": got, "sent": sent, "size": size}
		if len(s.feed) < 10_000 {
			row["feed"] = s.feed
		}
		if err := out.Encode(row); err != nil {
			t.Fatal(err)
		}
		g.panes.Close()
	}
}
