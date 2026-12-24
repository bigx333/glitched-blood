// Command audit lists what the original's backend has that the port may lack. It judges nothing: the
// verdicts are in docs/audit-backend.md.
//
//	go run tools/audit/main.go -src ORIGINAL -port . > /tmp/audit.txt
//	go run tools/audit/main.go -src ORIGINAL -port . -only internal/daemon/hosts -all
//	go run tools/audit/main.go -src ORIGINAL -port . -files
//	go run tools/audit/main.go -src ORIGINAL -port . -tests
//	go run tools/audit/main.go -src ORIGINAL -port . -limits
//
// For each Go function it looks for the function's texts (messages, SQL, routes, names of files and
// variables) and numbers in the port's sources, and for a function of the same name. A function is
// listed when a text is missing, or when it has no texts and no namesake either.
//
// -files gives a line per Go file, with the port's files that share most texts and names with it.
// -tests does the same as the plain list for tests. -limits lists numbers that the package's
// counterpart doesn't have.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type fn struct {
	name, recv, file string
	line, lines      int
	texts            []string
	uses             map[string]bool
}

var (
	src     = flag.String("src", "", "the original's directory")
	port    = flag.String("port", ".", "the port's directory")
	only    = flag.String("only", "", "only Go files whose path starts with this")
	all     = flag.Bool("all", false, "list every function, also those that look ported")
	limits  = flag.Bool("limits", false, "list named numbers (sizes, times, counts) whose value the port has nowhere")
	tests   = flag.Bool("tests", false, "list the tests instead")
	files   = flag.Bool("files", false, "one line per file, with its counterparts")
	verbs   = regexp.MustCompile(`%[-+#0-9.*\[\]]*[a-zA-Z%]`)
	isSQL   = regexp.MustCompile(`(?i)\b(SELECT .* FROM|FROM \w+( \w+)? WHERE|INSERT (OR \w+ )?INTO|UPDATE \w+ SET|DELETE FROM|ORDER BY|CREATE (TABLE|INDEX)|VALUES ?\()|= ?\?|\bLIMIT \?|LIKE \?`)
	sqlCuts = regexp.MustCompile(`[?,()=]|(?i)\b(AND|OR|WHERE|FROM|SET|VALUES|ORDER BY|LIMIT|SELECT|ON|LEFT JOIN|JOIN|AS|IN|NOT|IS|THEN|WHEN|ELSE|END|CASE|DESC|ASC|EXISTS)\b`)
	spaces  = regexp.MustCompile(`\s+`)
	fnDecl  = regexp.MustCompile(`(?m)^\s*(?:pub |priv |shareable |extern )*(?:fn|test|layer|struct|enum|const|service)\s+"?([A-Za-z0-9_.]+)`)
)

// Only the views are left out: they are audited by eye.
func skipped(p string) bool {
	return strings.HasPrefix(p, "internal/ui/") || strings.HasPrefix(p, "cmd/nova/gui") || strings.HasPrefix(p, "cmd/nova/mobile") || strings.HasPrefix(p, "cmd/nova/ui_gallery")
}

func squeeze(s string) string { return spaces.ReplaceAllString(s, " ") }

func unescape(s string) string {
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\n`, " ", `\t`, " ", `\$`, "$", `\r`, " ").Replace(s)
}

func snake(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if unicode.IsUpper(r) && i > 0 && (unicode.IsLower(rs[i-1]) || i+1 < len(rs) && unicode.IsLower(rs[i+1])) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// pieces are the parts of a text that have to be found as they are.
func pieces(s string) []string {
	var out []string
	if isSQL.MatchString(s) {
		// The port writes values in place, and may order or join clauses in other ways.
		for _, q := range sqlCuts.Split(squeeze(s), -1) {
			if q = strings.TrimSpace(q); len(q) >= 4 && strings.ContainsFunc(q, unicode.IsLetter) {
				out = append(out, q)
			}
		}
		return out
	}
	for _, p := range verbs.Split(s, -1) {
		for _, q := range strings.Split(p, "\n") {
			// What stands around a value is often put together in another way.
			q = strings.Trim(squeeze(q), " :;,.()[]\"'`|=&")
			if len(q) >= 4 && strings.ContainsFunc(q, unicode.IsLetter) {
				out = append(out, q)
			}
		}
	}
	return out
}

// homes says where a Go package went when the name doesn't.
var homes = map[string][]string{
	"cmd/nova": {"nova", "novad", "ui"}, "cmd/novad": {"novad"}, "internal/daemon/runtime/git": {"git"}, "internal/daemon/runtime/pty": {"ptyhost"},
	"internal/daemon/runtime/workspace": {"workspace"}, "internal/daemon/server": {"server", "rpc"}, "internal/daemon/orchestrator": {"orchestrator", "server/engine"},
	"internal/client": {"client", "rpc"}, "internal/browse/sysweb": {"browse", "webviews"}, "internal/daemon/hosts": {"hosts", "server"},
}

// portOf reads the sources that a Go package became.
func portOf(dir string) string {
	names := homes[dir]
	if names == nil {
		names = []string{filepath.Base(dir)}
	}
	var b strings.Builder
	for _, n := range names {
		_ = filepath.Walk(filepath.Join(*port, "app", n), func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && strings.HasSuffix(p, ".blood") && !strings.HasSuffix(p, "tests.blood") {
				raw, _ := os.ReadFile(p)
				b.Write(raw)
			}
			return nil
		})
	}
	return b.String()
}

func readPort() (corpus string, names map[string]bool, testCorpus string) {
	var b, t strings.Builder
	names = map[string]bool{}
	_ = filepath.Walk(filepath.Join(*port, "app"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(p, ".blood") {
			return nil
		}
		raw, _ := os.ReadFile(p)
		if strings.HasSuffix(p, "tests.blood") {
			t.WriteString(squeeze(unescape(string(raw))))
			return nil
		}
		for _, m := range fnDecl.FindAllStringSubmatch(string(raw), -1) {
			parts := strings.Split(m[1], ".")
			names[strings.ToLower(parts[len(parts)-1])] = true
		}
		b.WriteString(squeeze(unescape(string(raw))))
		b.WriteByte('\n')
		return nil
	})
	return b.String(), names, t.String()
}

func readGo(tests bool) ([]fn, map[string]int) {
	var out []fn
	refs := map[string]int{}
	_ = filepath.Walk(*src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(*src, p)
		if info.IsDir() {
			if rel != "." && rel != "cmd" && rel != "internal" && !strings.HasPrefix(rel, "cmd/") && !strings.HasPrefix(rel, "internal/") {
				return filepath.SkipDir
			}
			return nil
		}
		isTest := strings.HasSuffix(p, "_test.go")
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, p, nil, parser.SkipObjectResolution)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return nil
		}
		if !isTest {
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					refs[id.Name]++
				}
				return true
			})
		}
		if isTest != tests || skipped(rel) || !strings.HasPrefix(rel, *only) {
			return nil
		}
		add := func(name, recv string, n ast.Node) {
			x := fn{name: name, recv: recv, file: rel, line: set.Position(n.Pos()).Line}
			x.lines = set.Position(n.End()).Line - x.line + 1
			ast.Inspect(n, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.Field:
					// Struct tags: only the JSON name.
					if v.Tag != nil {
						tag, _ := strconv.Unquote(v.Tag.Value)
						if m := regexp.MustCompile(`json:"([^",]+)`).FindStringSubmatch(tag); m != nil && m[1] != "-" {
							x.texts = append(x.texts, "\x00"+m[1])
						}
					}
					return true
				case *ast.BasicLit:
					if v.Kind == token.STRING {
						if s, err := strconv.Unquote(v.Value); err == nil && !strings.HasPrefix(s, "json:") {
							x.texts = append(x.texts, s)
						}
					}
				}
				return true
			})
			out = append(out, x)
		}
		for _, d := range f.Decls {
			switch v := d.(type) {
			case *ast.FuncDecl:
				recv := ""
				if v.Recv != nil && len(v.Recv.List) > 0 {
					t := v.Recv.List[0].Type
					if s, ok := t.(*ast.StarExpr); ok {
						t = s.X
					}
					if id, ok := t.(*ast.Ident); ok {
						recv = id.Name
					}
				}
				add(v.Name.Name, recv, v)
			case *ast.GenDecl:
				if v.Tok == token.IMPORT {
					continue
				}
				for _, s := range v.Specs {
					switch w := s.(type) {
					case *ast.TypeSpec:
						add(w.Name.Name, "type", w)
					case *ast.ValueSpec:
						add(w.Names[0].Name, strings.ToLower(v.Tok.String()), w)
					}
				}
			}
		}
		return nil
	})
	return out, refs
}

func main() {
	flag.Parse()
	if *src == "" {
		fmt.Fprintln(os.Stderr, "-src is required")
		os.Exit(2)
	}
	corpus, names, testCorpus := readPort()
	if s := *src; strings.HasSuffix(s, "/") {
		*src = strings.TrimRight(s, "/")
	}
	if *limits {
		printLimits()
		return
	}
	fns, refs := readGo(*tests)
	if *files {
		printFiles(fns)
		return
	}
	if *tests {
		corpus += testCorpus
	}
	sort.SliceStable(fns, func(i, j int) bool { return fns[i].file < fns[j].file })
	file, listed, total := "", 0, 0
	for _, f := range fns {
		if *tests && !strings.HasPrefix(f.name, "Test") && !strings.HasPrefix(f.name, "Fuzz") && !strings.HasPrefix(f.name, "Benchmark") {
			continue
		}
		total++
		var missing []string
		n := 0
		seen := map[string]bool{}
		for _, t := range f.texts {
			if strings.HasPrefix(t, "\x00") { // a JSON name
				k := t[1:]
				n++
				if !names[k] && !strings.Contains(corpus, snake(k)+":") && !strings.Contains(corpus, `"`+k+`"`) && !seen[k] {
					seen[k] = true
					missing = append(missing, "json:"+k)
				}
				continue
			}
			for _, p := range pieces(t) {
				n++
				if !seen[p] && !strings.Contains(corpus, p) {
					seen[p] = true
					missing = append(missing, p)
				}
			}
		}
		same := names[snake(f.name)] || names[strings.ToLower(f.name)]
		if !*all && len(missing) == 0 && (n > 0 || same || f.lines < 4) {
			continue
		}
		listed++
		if f.file != file {
			file = f.file
			fmt.Printf("\n## %s\n", file)
		}
		who := f.name
		if f.recv != "" {
			who = f.recv + "." + f.name
		}
		notes := []string{fmt.Sprintf("%d lines", f.lines)}
		if same {
			notes = append(notes, "namesake")
		}
		if !*tests && refs[f.name] <= 1 {
			notes = append(notes, "unused in Go")
		}
		fmt.Printf("%d %s (%s) %d of %d texts missing\n", f.line, who, strings.Join(notes, ", "), len(missing), n)
		for _, m := range missing {
			if r := []rune(m); len(r) > 160 {
				m = string(r[:160]) + "…"
			}
			fmt.Printf("    - %s\n", m)
		}
	}
	fmt.Printf("\n%d of %d listed\n", listed, total)
}

var units = map[string]float64{"Nanosecond": 1, "Microsecond": 1e3, "Millisecond": 1e6, "Second": 1e9, "Minute": 6e10, "Hour": 3.6e12}

// value works out a constant expression; ok is false for anything but numbers and time units.
func value(e ast.Expr) (v float64, isTime, ok bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.INT && x.Kind != token.FLOAT {
			return 0, false, false
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(x.Value, "_", ""), 64)
		if err != nil {
			i, err2 := strconv.ParseInt(strings.ReplaceAll(x.Value, "_", ""), 0, 64)
			return float64(i), false, err2 == nil
		}
		return n, false, true
	case *ast.ParenExpr:
		return value(x.X)
	case *ast.SelectorExpr:
		if id, isID := x.X.(*ast.Ident); isID && id.Name == "time" {
			u, known := units[x.Sel.Name]
			return u, true, known
		}
	case *ast.BinaryExpr:
		a, at, aok := value(x.X)
		b, bt, bok := value(x.Y)
		if !aok || !bok {
			return 0, false, false
		}
		switch x.Op {
		case token.MUL:
			return a * b, at || bt, true
		case token.ADD:
			return a + b, at || bt, true
		case token.SUB:
			return a - b, at || bt, true
		case token.SHL:
			return a * float64(int64(1)<<uint(b)), false, true
		}
	}
	return 0, false, false
}

// printLimits lists constants, and the times written into calls such as WithTimeout.
func printLimits() {
	have, dir := map[string]bool{}, ""
	numbers := regexp.MustCompile(`\b[0-9][0-9_]*\b`)
	found := func(v float64, isTime bool) bool {
		forms := []float64{v}
		if isTime {
			forms = []float64{v, v / 1e6, v / 1e9, v / 6e10, v / 3.6e12, v / 1e3}
		} else {
			forms = append(forms, v/1024, v/1048576)
		}
		for i, f := range forms {
			// Small counts of minutes or MiB are everywhere, so they prove nothing.
			if f != float64(int64(f)) || i > 0 && f < 100 {
				continue
			}
			if have[strconv.FormatInt(int64(f), 10)] {
				return true
			}
		}
		return false
	}
	file := ""
	_ = filepath.Walk(*src, func(p string, info os.FileInfo, err error) error {
		rel, _ := filepath.Rel(*src, p)
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || skipped(rel) || !strings.HasPrefix(rel, *only) || !strings.HasPrefix(rel, "internal/") && !strings.HasPrefix(rel, "cmd/") {
			return nil
		}
		if d := filepath.Dir(rel); d != dir {
			dir, have = d, map[string]bool{}
			for _, n := range numbers.FindAllString(portOf(d), -1) {
				have[strings.ReplaceAll(n, "_", "")] = true
			}
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		show := func(n ast.Node, name string, v float64, isTime bool) {
			if found(v, isTime) {
				return
			}
			if rel != file {
				file = rel
				fmt.Printf("\n## %s\n", file)
			}
			unit := ""
			if isTime {
				v, unit = v/1e6, " ms"
			}
			fmt.Printf("%d %s = %v%s\n", set.Position(n.Pos()).Line, name, strconv.FormatFloat(v, 'f', -1, 64), unit)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				for i, e := range x.Values {
					if v, t, ok := value(e); ok && i < len(x.Names) && (t || v >= 8) {
						show(x, x.Names[i].Name, v, t)
					}
				}
				return false
			case *ast.BinaryExpr:
				if v, t, ok := value(x); ok && t {
					show(x, "(in place)", v, t)
					return false
				}
			}
			return true
		})
		return nil
	})
}

// printFiles finds each Go file's counterparts: the port's files that have its texts and names. A text
// that many files have says little about each.
func printFiles(fns []fn) {
	type source struct {
		path, text string
		names      map[string]bool
	}
	var all []source
	_ = filepath.Walk(filepath.Join(*port, "app"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".blood") || strings.HasSuffix(p, "tests.blood") {
			return nil
		}
		raw, _ := os.ReadFile(p)
		rel, _ := filepath.Rel(*port, p)
		s := source{path: rel, text: squeeze(unescape(string(raw))), names: map[string]bool{}}
		for _, m := range fnDecl.FindAllStringSubmatch(string(raw), -1) {
			parts := strings.Split(m[1], ".")
			s.names[strings.ToLower(parts[len(parts)-1])] = true
		}
		all = append(all, s)
		return nil
	})
	var order []string
	byFile := map[string][]fn{}
	for _, f := range fns {
		if byFile[f.file] == nil {
			order = append(order, f.file)
		}
		byFile[f.file] = append(byFile[f.file], f)
	}
	sort.Strings(order)
	for _, file := range order {
		votes := make([]float64, len(all))
		vote := func(has func(source) bool) {
			var who []int
			for i, s := range all {
				if has(s) {
					who = append(who, i)
				}
			}
			for _, i := range who {
				votes[i] += 1 / float64(len(who)*len(who))
			}
		}
		lines, asked := 0, map[string]bool{}
		for _, f := range byFile[file] {
			lines += f.lines
			if n := snake(f.name); len(n) >= 6 {
				vote(func(s source) bool { return s.names[n] })
			}
			for _, t := range f.texts {
				if strings.HasPrefix(t, "\x00") {
					continue
				}
				for _, p := range pieces(t) {
					if len(p) >= 10 && !asked[p] {
						asked[p] = true
						vote(func(s source) bool { return strings.Contains(s.text, p) })
					}
				}
			}
		}
		best := make([]int, len(all))
		sum := 0.0
		for i := range best {
			best[i] = i
			sum += votes[i]
		}
		sort.SliceStable(best, func(a, b int) bool { return votes[best[a]] > votes[best[b]] })
		var out []string
		for _, i := range best {
			if len(out) == 4 || votes[i] < sum/12 || votes[i] == 0 {
				break
			}
			out = append(out, fmt.Sprintf("%s %.0f%%", all[i].path, 100*votes[i]/sum))
		}
		fmt.Printf("%s | %d functions and types, %d lines | %s\n", file, len(byFile[file]), lines, strings.Join(out, ", "))
	}
}
