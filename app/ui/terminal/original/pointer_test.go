//go:build !android && !ios

package main

import (
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestTerminalPointer prints the shape the original gives the pointer for each name a program may ask for.
func TestTerminalPointer(t *testing.T) {
	if os.Getenv("NOVA_TERM_OUT") == "" {
		t.Skip("set NOVA_TERM_OUT")
	}
	shapes := map[style.CursorShape]string{
		style.CursorDefault: "Default", style.CursorPointer: "Pointer", style.CursorText: "Text", style.CursorGrab: "Grab", style.CursorGrabbing: "Grabbing",
		style.CursorResizeColumn: "ResizeColumn", style.CursorResizeRow: "ResizeRow", style.CursorResizeN: "ResizeN", style.CursorResizeE: "ResizeE",
		style.CursorResizeS: "ResizeS", style.CursorResizeW: "ResizeW", style.CursorResizeEW: "ResizeEW", style.CursorResizeNS: "ResizeNS",
		style.CursorResizeNESW: "ResizeNESW", style.CursorResizeNWSE: "ResizeNWSE",
	}
	c := newTconn()
	c.emit("$ ")
	g := openShell(t, true, func() (io.ReadWriteCloser, error) { return c, nil })
	defer g.panes.Close()
	g.settle()
	b := termBox(g)
	at := ui.Point{X: b.X + 200, Y: b.Y + 200}
	shape := func(feed string) string {
		c.emit(feed)
		g.settle()
		g.tt.MoveTo(at)
		g.settle()
		s := g.tt.Cursor()
		if n, ok := shapes[s]; ok {
			return n
		}
		return fmt.Sprintf("other %d", s)
	}
	ask := func(name string) string { return "\x1b]22;" + name + "\x07" }
	fmt.Printf("POINTER at first: %s\n", shape(""))
	for _, name := range []string{
		"default", "context-menu", "help", "pointer", "progress", "wait", "cell", "crosshair", "text", "vertical-text", "alias", "copy", "move", "no-drop",
		"not-allowed", "grab", "grabbing", "all-scroll", "col-resize", "row-resize", "n-resize", "e-resize", "s-resize", "w-resize", "ne-resize", "nw-resize",
		"se-resize", "sw-resize", "ew-resize", "ns-resize", "nesw-resize", "nwse-resize", "zoom-in", "zoom-out",
		"left_ptr", "arrow", "question_arrow", "hand", "hand1", "hand2", "left_ptr_watch", "watch", "cross", "xterm", "ibeam", "fleur", "dnd-link", "dnd-copy",
		"dnd-move", "dnd-no-drop", "crossed_circle", "right_side", "top_side", "bottom_side", "left_side", "top_right_corner", "top_left_corner",
		"bottom_right_corner", "bottom_left_corner", "sb_h_double_arrow", "sb_v_double_arrow", "fd_double_arrow", "bd_double_arrow", "Pointer", "nonsense", "",
	} {
		// From two shapes, so that a name that changes nothing shows.
		fmt.Printf("POINTER %-20s %s %s\n", name, shape(ask("grab")+ask(name)), shape(ask("text")+ask(name)))
	}
	fmt.Printf("POINTER grab, mouse on:       %s\n", shape(ask("grab")+"\x1b[?1000h"))
	fmt.Printf("POINTER then empty:           %s\n", shape(ask("")))
	fmt.Printf("POINTER then pointer:         %s\n", shape(ask("pointer")))
	fmt.Printf("POINTER other tracking on:    %s\n", shape("\x1b[?1003h"))
	fmt.Printf("POINTER mouse off:            %s\n", shape("\x1b[?1003l\x1b[?1000l"))
	fmt.Printf("POINTER on again:             %s\n", shape("\x1b[?1000h"))
	fmt.Printf("POINTER grab, reset:          %s\n", shape(ask("grab")+"\x1bc"))
}
