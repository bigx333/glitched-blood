//go:build !android && !ios

package main

// Copied into a scratch copy of cmd/nova by dump.sh. It renders every gallery
// scene as TestUIGallery does and writes what each one shows as JSON.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type dumpAccess struct {
	Role string  `json:"role"`
	Name string  `json:"name"`
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
	W    float32 `json:"w"`
	H    float32 `json:"h"`
}

type dumpScene struct {
	Texts  []ui.DumpText `json:"texts"`
	Access []dumpAccess  `json:"access"`
	Boxes  []ui.DumpBox  `json:"boxes"`
}

func TestDumpGallery(t *testing.T) {
	outDir := os.Getenv("NOVA_DUMP")
	if outDir == "" {
		t.Skip("set NOVA_DUMP=<dir>")
	}
	time.Local = time.UTC
	only := os.Getenv("NOVA_DUMP_ONLY")
	shard, shards := 0, 1
	if v := os.Getenv("NOVA_DUMP_SHARD"); v != "" {
		if _, err := fmt.Sscanf(v, "%d/%d", &shard, &shards); err != nil {
			t.Fatal(err)
		}
	}
	for i, sc := range galleryScenes() {
		if i%shards != shard {
			continue
		}
		if only != "" && !strings.Contains(sc.name, only) {
			continue
		}
		for _, mode := range []string{"dark", "light"} {
			name := fmt.Sprintf("%02d-%s-%s", i+1, sc.name, mode)
			t.Run(name, func(t *testing.T) {
				g := newGallery(t, sc, mode == "dark")
				defer g.panes.Close()
				if sc.setup != nil {
					sc.setup(g)
				}
				if !sc.still {
					g.settle()
				}
				d := dumpScene{Texts: g.tt.DumpTexts(), Boxes: g.tt.DumpBoxes(), Access: []dumpAccess{}}
				for _, a := range g.tt.AccessAll() {
					b := a.Bounds
					if a.Name == "" || b.W <= 0 || b.H <= 0 {
						continue
					}
					d.Access = append(d.Access, dumpAccess{fmt.Sprint(a.Role), a.Name, b.X, b.Y, b.W, b.H})
				}
				f, err := os.Create(filepath.Join(outDir, name+".json"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				writeDump(t, f, d)
				if os.Getenv("NOVA_DUMP_PNG") != "" {
					g.write(filepath.Join(outDir, name+".png"))
				}
			})
		}
	}
}

// writeDump writes one element per line, so the files diff well.
func writeDump(t *testing.T, f *os.File, d dumpScene) {
	line := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var s strings.Builder
	section := func(name string, n int, at func(int) any, last bool) {
		fmt.Fprintf(&s, "%q:[", name)
		for i := range n {
			if i > 0 {
				s.WriteString(",")
			}
			s.WriteString("\n" + line(at(i)))
		}
		s.WriteString("]")
		if !last {
			s.WriteString(",\n")
		}
	}
	s.WriteString("{")
	section("texts", len(d.Texts), func(i int) any { return d.Texts[i] }, false)
	section("access", len(d.Access), func(i int) any { return d.Access[i] }, false)
	section("boxes", len(d.Boxes), func(i int) any { return d.Boxes[i] }, true)
	s.WriteString("}\n")
	if _, err := f.WriteString(s.String()); err != nil {
		t.Fatal(err)
	}
}
