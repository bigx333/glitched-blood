//go:build !android && !ios

package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"glitched-nova/internal/ui/state"
)

// TestTerminalClipboard prints what the original does with programs' uses of the clipboard.
func TestTerminalClipboard(t *testing.T) {
	if os.Getenv("NOVA_TERM_OUT") == "" {
		t.Skip("set NOVA_TERM_OUT")
	}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	const st, bel = "\x1b\\", "\x07"
	try := func(name, feed string, focus, hidden bool) {
		c := newTconn()
		c.emit("$ ")
		g := openShell(t, true, func() (io.ReadWriteCloser, error) { return c, nil })
		defer g.panes.Close()
		set := func(s string) { g.tt.SetClipboard(s) }
		set("before")
		if focus {
			b := termBox(g)
			g.tt.ClickAt(ui.Point{X: b.X + 200, Y: b.Y + 200})
		}
		if hidden {
			g.st.OpenPaneTab(chatID(g), "", state.PaneTab{Kind: state.PaneOverview, Title: "Overview", Closable: true})
		}
		g.settle()
		c.take()
		c.emit(feed)
		g.settle()
		got, sent := g.tt.Clipboard(), c.take()
		if len(got) > 60 {
			got = fmt.Sprintf("%d bytes, %q…", len(got), got[:8])
		} else {
			got = fmt.Sprintf("%q", got)
		}
		more := ""
		if hidden {
			g.st.StageShellCommand(chatID(g), "x")
			g.settle()
			more = fmt.Sprintf(" shown again: %q", g.tt.Clipboard())
		}
		fmt.Printf("CLIP %-22s clipboard %s sent %q%s\n", name, got, sent, more)
	}
	w := func(target, s, end string) string { return "\x1b]52;" + target + ";" + b64(s) + end }
	if os.Getenv("NOVA_CLIP_SIZES") == "" {
		try("unfocused", w("c", "hi", bel), false, false)
		try("focused", w("c", "hi", st), true, false)
		try("hidden", w("c", "hi", bel), false, true)
		for _, target := range []string{"", "p", "s", "q", "0", "7", "cp", "pc", "xyz"} {
			try("target "+target, w(target, "hi", bel), false, false)
		}
		try("empty", "\x1b]52;c;"+bel, false, false)
		try("not base64", "\x1b]52;c;!!!!"+bel, false, false)
		try("no padding", "\x1b]52;c;aGk"+bel, false, false)
		try("line break inside", "\x1b]52;c;aG\nk="+bel, false, false)
		try("not utf-8", w("c", "a\xff\xfeb", bel), false, false)
		try("nul", w("c", "a\x00b", bel), false, false)
		try("escape and return", w("c", "a\x1b[31m\r\nb", bel), false, false)
		try("read", "\x1b]52;c;?"+bel, true, false)
		try("read st", "\x1b]52;p;?"+st, true, false)
		try("read no target", "\x1b]52;;?"+bel, true, false)
		try("read 5522", "\x1b]5522;type=read;"+b64("text/plain")+st, true, false)
		try("write 5522", "\x1b]5522;type=write"+st+"\x1b]5522;type=wdata:mime="+b64("text/plain")+";"+b64("kitty")+st+"\x1b]5522;type=wdata"+st, true, false)
		try("iterm2 copy", "\x1b]1337;Copy=:"+b64("iterm")+bel, true, false)
		try("two writes", w("c", "one", bel)+w("c", "two", bel), false, false)
		try("long title", "\x1b]0;"+strings.Repeat("t", 20000)+bel, false, false)
	}
	if os.Getenv("NOVA_CLIP_SIZES") == "" {
		return
	}
	for _, n := range []int{6_291_447, 6_291_453, 6_291_459, 7_864_317, 7_864_323, 12_582_903, 12_582_915} {
		try(fmt.Sprint(n, " bytes"), w("c", strings.Repeat("x", n), bel), false, false)
	}
}
