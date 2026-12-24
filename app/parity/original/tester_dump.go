//go:build !android && !ios

package ui

// This file is copied into a scratch copy of MyGo's ui package by dump.sh.
// It exposes what the last frame of a Tester shows, for the parity tools.

import (
	"fmt"
	"os"

	"github.com/egoist/mygo/internal/scene"
)

// DumpLine is one laid-out line of a text run, in window DIPs.
type DumpLine struct {
	Text     string  `json:"t"`
	X        float32 `json:"x"`
	W        float32 `json:"w"`
	Baseline float32 `json:"b"`
}

// DumpText is one text element: its box, its lines and its type.
type DumpText struct {
	X        float32    `json:"x"`
	Y        float32    `json:"y"`
	W        float32    `json:"w"`
	H        float32    `json:"h"`
	Size     float32    `json:"size"`
	Weight   int        `json:"weight"`
	Tracking float32    `json:"tracking,omitempty"`
	Family   string     `json:"family,omitempty"`
	Features string     `json:"features,omitempty"`
	Color    string     `json:"color"`
	Lines    []DumpLine `json:"lines"`
}

// DumpBox is one filled or bordered rounded rectangle, in paint order.
type DumpBox struct {
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	W      float32 `json:"w"`
	H      float32 `json:"h"`
	Radius float32 `json:"r,omitempty"`
	Fill   string  `json:"fill,omitempty"`
	Border string  `json:"border,omitempty"`
	BW     float32 `json:"bw,omitempty"`
}

func dumpHex(r, g, b, a uint8) string {
	if a == 0 {
		return ""
	}
	if a == 255 {
		return fmt.Sprintf("#%02x%02x%02x", r, g, b)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", r, g, b, a)
}

// DumpTexts returns the text elements that intersect the window.
func (t *Tester) DumpTexts() []DumpText {
	out := []DumpText{}
	e := t.e
	ww, wh, _ := e.windowSize()
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting) != 0 {
			return
		}
		if x := e.ext[id]; x != nil {
			if ed, ok := x.widget.(*textEdit); ok && !ed.multi {
				out = append(out, dumpField(e, id, ed))
			}
		}
		if n.kind == kindText {
			box := e.windowRect(e.shownBox(id))
			if box.X < ww && box.Y < wh && box.X+box.W > 0 && box.Y+box.H > 0 {
				r := e.absRect(id)
				l, tp, rr, _ := e.style(id).edges()
				if lay := e.shape(id, max(r.W-l-rr, 0)); lay != nil {
					ts := e.textStyleOf(id)
					c := e.theme.Resolve(ts.color)
					d := DumpText{X: box.X, Y: box.Y, W: box.W, H: box.H, Size: ts.ts.Size, Weight: ts.ts.Weight,
						Tracking: ts.ts.LetterSpacing, Family: ts.ts.Family, Features: ts.ts.Features, Color: dumpHex(c.R, c.G, c.B, c.A)}
					for _, ln := range lay.Lines {
						d.Lines = append(d.Lines, DumpLine{Text: string(lay.Runes[ln.Start:ln.End]), X: box.X + l + ln.X, W: ln.Width, Baseline: box.Y + tp + ln.Baseline})
					}
					out = append(out, d)
				}
			}
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(e.root)
	for _, l := range e.layers {
		walk(l.root)
	}
	return out
}

// dumpField describes the text of a single-line input: its value, or else its
// placeholder, centered on the input's height as it is painted.
func dumpField(e *engine, id nodeID, ed *textEdit) DumpText {
	box := e.windowRect(e.shownBox(id))
	l, _, _, _ := e.style(id).edges()
	s := ed.shown()
	if s == "" {
		s = ed.placeholder
	}
	ts := e.textStyleOf(id)
	asc, desc, lh := e.text.Metrics(ts.ts)
	base := box.Y + (box.H-lh)/2 + (lh-asc-desc)/2 + asc
	return DumpText{X: box.X, Y: box.Y, W: box.W, H: box.H, Size: ts.ts.Size, Weight: ts.ts.Weight, Family: ts.ts.Family,
		Lines: []DumpLine{{Text: s, X: box.X + l, Baseline: base}}}
}

// DumpBoxes returns the solid fills and borders of the last frame.
func (t *Tester) DumpBoxes() []DumpBox {
	out := []DumpBox{}
	s := t.h.last
	if s == nil {
		return out
	}
	_, _, scale := t.e.windowSize()
	for _, op := range s.Ops {
		if op.Kind != scene.OpFill || op.Rect.W <= 0 || op.Rect.H <= 0 {
			continue
		}
		b := DumpBox{X: op.Rect.X / scale, Y: op.Rect.Y / scale, W: op.Rect.W / scale, H: op.Rect.H / scale, Radius: op.Radii[0] / scale,
			Fill: dumpHex(op.Color.R, op.Color.G, op.Color.B, op.Color.A)}
		if op.Border[0]+op.Border[1]+op.Border[2]+op.Border[3] > 0 {
			b.Border, b.BW = dumpHex(op.BorderColor.R, op.BorderColor.G, op.BorderColor.B, op.BorderColor.A), max(op.Border[0], op.Border[1], op.Border[2], op.Border[3])/scale
		}
		if b.W <= 4 && b.H <= 4 && os.Getenv("NOVA_DUMP_PARTICLES") == "" || b.Fill == "" && b.Border == "" {
			continue
		}
		out = append(out, b)
	}
	return out
}
