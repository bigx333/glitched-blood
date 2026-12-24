package pele_test

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	pele "github.com/Broderick-Westrope/pele-go"
	"github.com/Broderick-Westrope/pele-go/internal/jsnum"
)

func describe(src string, opts pele.Options) string {
	d, err := pele.Render(context.Background(), src, opts)
	if err != nil {
		var e *pele.Error
		if !errors.As(err, &e) {
			return "error " + err.Error()
		}
		return fmt.Sprintf("error %s [%s %s] %d:%d\n%s\n%s", e.Code, e.Type, e.MermaidType, e.Line, e.Column, e.Message, e.Snippet)
	}
	var links []string
	for _, l := range d.Links {
		links = append(links, fmt.Sprintf("%s %s %v", l.ID, l.Href, l.Internal))
	}
	return fmt.Sprintf("%s %s %s %s\n%s\n%s", d.Type, d.MermaidType, jsnum.Format(d.Width), jsnum.Format(d.Height), strings.Join(links, "\n"), d.SVG)
}

// mutate damages a source the way a half-written diagram is damaged.
func mutate(r *rand.Rand, src string) string {
	b := []rune(src)
	for range 1 + r.IntN(3) {
		if len(b) == 0 {
			break
		}
		i := r.IntN(len(b))
		switch r.IntN(6) {
		case 0:
			b = append(b[:i:i], b[i+1:]...)
		case 1:
			b = b[:i]
		case 2:
			j := min(len(b), i+1+r.IntN(12))
			b = append(b[:i:i], b[j:]...)
		case 3:
			add := []rune("[](){}<>|\"'`;:%#&@-=.~^\\/\n\t *_éß漢😀")
			b = slices.Concat(b[:i], []rune{add[r.IntN(len(add))]}, b[i:])
		case 4:
			j := min(len(b), i+1+r.IntN(20))
			b = slices.Concat(b[:j], b[i:j], b[j:])
		case 5:
			j := r.IntN(len(b))
			b[i], b[j] = b[j], b[i]
		}
	}
	return string(b)
}

// sourcesOf is the corpus's examples of a type, and those in the JSON lists that PELE_EXTRA names.
func sourcesOf(t *testing.T, typ string) []string {
	sources := append(corpusByType(t)[typ], handInputs[typ]...)
	for _, file := range strings.Fields(os.Getenv("PELE_EXTRA")) {
		text, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var more []string
		if err := json.Unmarshal(text, &more); err != nil {
			t.Fatal(file, err)
		}
		sources = append(sources, more...)
	}
	return sources
}

// exportZones are the time zones a type's cases are drawn in.
func exportZones(typ string) []string {
	if zonedTypes[typ] {
		return testZones
	}
	return []string{""}
}

// inZone sets the time zone, and adds it to the options of a case when the type depends on it.
func inZone(t *testing.T, zone string, js map[string]any, opts *pele.Options) map[string]any {
	if zone == "" {
		return js
	}
	opts.Location = location(t, zone)
	out := map[string]any{"zone": zone}
	maps.Copy(out, js)
	return out
}

// digest stands for a drawing in the committed cases; an error is kept as it is.
func digest(want string) string {
	if strings.HasPrefix(want, "error ") {
		return want
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(want)))
}

// TestExportGolden writes the smaller set of cases that is committed: every source by default, some
// with other options, and some damaged.
func TestExportGolden(t *testing.T) {
	typ, to := os.Getenv("PELE_TYPE"), os.Getenv("PELE_GOLDEN")
	if to == "" {
		t.Skip()
	}
	f, _ := os.Create(to)
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	put := func(src string, js map[string]any, opts pele.Options) {
		if hasLoneSurrogate(src) {
			return
		}
		opts.Now = fixedNow
		for _, zone := range exportZones(typ) {
			_ = enc.Encode(map[string]any{"src": src, "options": inZone(t, zone, js, &opts), "want": digest(describe(src, opts))})
		}
	}
	r := rand.New(rand.NewPCG(3, 5))
	for i, src := range sourcesOf(t, typ) {
		put(src, map[string]any{}, pele.Options{})
		set := optionSets[i%len(optionSets)]
		put(src, set.js, set.options(nil))
		put(src, map[string]any{"maxWidth": 320.0}, pele.Options{MaxWidth: ptr(320.0)})
		for range 3 {
			put(mutate(r, src), map[string]any{}, pele.Options{})
		}
	}
}

// TestExportDrawings writes sources of a type, as they are and damaged, with what they render to.
func TestExportDrawings(t *testing.T) {
	typ, to := os.Getenv("PELE_TYPE"), os.Getenv("PELE_OUT")
	if to == "" {
		t.Skip()
	}
	f, _ := os.Create(to)
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	put := func(src string, js map[string]any, opts pele.Options) {
		if hasLoneSurrogate(src) {
			return
		}
		opts.Now = fixedNow
		for _, zone := range exportZones(typ) {
			_ = enc.Encode(map[string]any{"src": src, "options": inZone(t, zone, js, &opts), "want": describe(src, opts)})
		}
	}
	sources := sourcesOf(t, typ)
	for _, src := range sources {
		for _, set := range optionSets {
			for _, length := range []bool{false, true} {
				js := map[string]any{}
				maps.Copy(js, set.js)
				var m pele.TextMeasurer
				if length {
					js["measurer"], m = "length", lengthMeasurer{}
				}
				put(src, js, set.options(m))
			}
		}
		for _, width := range []float64{200, 420, 700} {
			put(src, map[string]any{"maxWidth": width}, pele.Options{MaxWidth: ptr(width)})
		}
	}
	n := 40
	if os.Getenv("PELE_MUTANTS") != "" {
		_, _ = fmt.Sscan(os.Getenv("PELE_MUTANTS"), &n)
	}
	r := rand.New(rand.NewPCG(7, 11))
	for _, src := range sources {
		for range n {
			put(mutate(r, src), map[string]any{}, pele.Options{})
		}
	}
	_ = math.Pi
}
