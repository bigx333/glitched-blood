package pele_test

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"strings"
	"testing"

	pele "github.com/Broderick-Westrope/pele-go"
	"github.com/Broderick-Westrope/pele-go/fontmeasure"
	"github.com/Broderick-Westrope/pele-go/internal/util"
)

// TestExportFixtures writes what the helpers give: safe addresses with all kinds of hosts, and widths.
func TestExportFixtures(t *testing.T) {
	to := os.Getenv("PELE_FIXTURES")
	if to == "" {
		t.Skip()
	}
	f, _ := os.Open("internal/util/testdata/idna.json.gz")
	z, _ := gzip.NewReader(f)
	var hosts struct{ Hosts [][2]*string }
	if err := json.NewDecoder(z).Decode(&hosts); err != nil {
		t.Fatal(err)
	}
	var few, all [][]any
	for i, h := range hosts.Hosts {
		url := "http://" + *h[0] + "/"
		c := []any{"sanitizeUrl", url, util.SanitizeURL(url)}
		all = append(all, c)
		if i < 300 || i%60 == 0 {
			few = append(few, c)
		}
	}
	read := func(name string) []byte {
		b, err := os.ReadFile("fontmeasure/testdata/DejaVuSans" + name + ".ttf")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	m, err := fontmeasure.New(read(""), read("-Bold"), read("-Oblique"), read("-BoldOblique"))
	if err != nil {
		t.Fatal(err)
	}
	texts := []string{"Hello, World", "AVATAR Wave To Ty", "italic text", "mono bit", "日本語", "", "\uFFFD", "emoji 😀", "soft\u00adhyphen", "tab\tand\nline", "Ünïcödé ß", "P.A.T.H. L’Y “q”", "Привет, мир", "Ελληνικά", "a\u0301b", "fi ffl 1/2 -> => ==", strings.Repeat("Wo", 200)}
	for _, s := range corpusByType(t)["flowchart"] {
		for _, line := range strings.Split(s, "\n") {
			if len(line) > 12 && len(texts) < 160 {
				texts = append(texts, line)
			}
		}
	}
	for _, s := range texts {
		for _, size := range []float64{12, 16, 13.5} {
			for style := range 8 {
				few = append(few, []any{"width", []any{s, size, style}, m.Width(s, size, pele.Style(style))})
			}
		}
	}
	for name, v := range map[string]any{"few": few, "all": all} {
		out, _ := os.Create(to + "/" + name + ".json")
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		_ = out.Close()
	}
}
