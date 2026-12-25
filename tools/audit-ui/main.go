// Command audit-ui lists what the original's UI has that the port may lack. It judges nothing: the
// verdicts are in docs/audit-ui.md. `tools/audit` does the same for the backend.
//
//	go run tools/audit-ui/main.go -src ORIGINAL -port .                       # every file, one line each
//	go run tools/audit-ui/main.go -src ORIGINAL -port . -only internal/ui/shell -texts
//	go run tools/audit-ui/main.go -src ORIGINAL -port . -only internal/ui/shell -funcs
//	go run tools/audit-ui/main.go -src ORIGINAL -port . -only internal/ui/shell -acts
//	go run tools/audit-ui/main.go -src ORIGINAL -port . -only internal/ui/shell -tests
//
// -texts: texts of the original, with what they are for (tooltip, toast, placeholder, icon, ...), that no
// source of the port has. A text with verbs counts as found when each piece between them is.
// -funcs: functions without a namesake whose texts, if any, are missing too.
// -acts: what no picture shows, by kind and line: keys, menus, tooltips, hover and pressed looks, focus,
// animations, dragging, timers, and what is saved.
// -tests: tests by name, with the port's test that shares most words, to find those with no equivalent.
//
// To audit a commit instead of files being edited, point -port at a copy of it (`git archive`).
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

type text struct {
	s, role string
	line    int
	found   bool
}

type fn struct {
	name, file  string
	line, lines int
	texts       []text
	named       bool
}

type act struct {
	kind, where string
	line        int
}

var (
	src    = flag.String("src", "", "the original's directory")
	port   = flag.String("port", ".", "the port's directory")
	only   = flag.String("only", "", "only Go files whose path starts with this")
	fTexts = flag.Bool("texts", false, "list missing texts")
	fFuncs = flag.Bool("funcs", false, "list functions that look unported")
	fActs  = flag.Bool("acts", false, "list interactions")
	fTests = flag.Bool("tests", false, "list tests")
	fAll   = flag.Bool("all", false, "with -texts or -funcs: also what was found")

	verbs  = regexp.MustCompile(`%[-+#0-9.*\[\]]*[a-zA-Z%]`)
	fnDecl = regexp.MustCompile(`(?m)^\s*(?:pub |priv |shareable |extern )*(?:fn|layer|struct|enum|const|service)\s+([A-Za-z0-9_.]+)`)
	tstDec = regexp.MustCompile(`(?m)^\s*test\s+"((?:[^"\\]|\\.)*)"`)
	uni    = regexp.MustCompile(`\\u\{([0-9a-fA-F]+)\}`)
	word   = regexp.MustCompile(`[a-z0-9]+`)
	// Keys of elements, colors and drawings, which nobody reads
	noise  = regexp.MustCompile(`^-?[a-z0-9%]+([-_:@][a-z0-9%.]*)+$|^#[0-9a-fA-F]{3,8}$|^#(%02x)+$|^<|^M-?[0-9.]+ |^-[a-z-]+$|^package main`)
	icon   = regexp.MustCompile(`^[a-z0-9]+(\.[a-z0-9]+)+$|^[a-z]+$`)
)

// Where the UI's counterparts are. The gallery and the fixture hold labels that scripts click.
var roots = []string{"app/ui", "app/theme", "app/richtext", "app/nova", "app/browse", "app/exteditor", "app/webvisual", "app/visual", "app/client", "app/cliupdate"}

func inPort(p string) bool {
	if strings.HasSuffix(p, "_tests.blood") || strings.Contains(p, "/fixture/") {
		return false
	}
	return strings.HasSuffix(p, ".blood") || strings.HasSuffix(p, ".m") || strings.HasSuffix(p, ".js")
}

// Calls whose texts are not for the user.
var quiet = map[string]string{
	"Key": "key", "Printf": "log", "Println": "log", "Print": "log", "MustCompile": "code", "HasPrefix": "code", "HasSuffix": "code",
	"TrimPrefix": "code", "TrimSuffix": "code", "Contains": "code", "Split": "code", "Join": "code", "ReplaceAll": "code", "Replace": "code",
	"Index": "code", "LastIndex": "code", "SplitN": "code", "Cut": "code", "ContainsAny": "code", "Trim": "code", "TrimLeft": "code", "TrimRight": "code",
	"Getenv": "code", "EqualFold": "code", "Count": "code", "RegisterName": "code", "GetClass": "code", "Fields": "code", "Format": "date", "Parse": "date",
	"NewShader": "code", "Fatal": "log", "panic": "log",
}

func snake(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(rs[i-1]) || unicode.IsDigit(rs[i-1]) || (i+1 < len(rs) && unicode.IsLower(rs[i+1]) && unicode.IsUpper(rs[i-1]))) {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func callName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.IndexExpr:
		return callName(x.X)
	case *ast.IndexListExpr:
		return callName(x.X)
	}
	return ""
}

func isWords(s string) bool {
	letters := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= 2
}

// role says what a literal is for, from the calls and fields around it.
func role(stack []ast.Node, lit *ast.BasicLit) string {
	child := ast.Node(lit)
	for i := len(stack) - 1; i >= 0; i-- {
		switch x := stack[i].(type) {
		case *ast.KeyValueExpr:
			if x.Key == child {
				return "key"
			}
			if id, ok := x.Key.(*ast.Ident); ok {
				if id.Name == "ID" || id.Name == "Key" || strings.HasSuffix(id.Name, "ID") {
					return "key"
				}
				return id.Name
			}
		case *ast.CallExpr:
			n := callName(x.Fun)
			if r, ok := quiet[n]; ok {
				return r
			}
			if n == "Sprintf" || n == "Errorf" || n == "New" || n == "string" || n == "TrimSpace" || n == "Sprint" {
				child = x
				if n == "Errorf" || n == "New" {
					return "error"
				}
				continue
			}
			if n == "Icon" || n == "IconButton" || strings.HasSuffix(n, "IconButton") {
				if len(x.Args) > 1 && x.Args[0] == child && n != "Icon" {
					return "key"
				}
			}
			if (strings.HasSuffix(n, "Button") || strings.HasSuffix(n, "Row") || strings.HasSuffix(n, "Card")) && len(x.Args) > 1 && x.Args[0] == child {
				return "key"
			}
			return n
		case *ast.CaseClause:
			for _, e := range x.List {
				if e == child {
					return "case"
				}
			}
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				return "compared"
			}
		case *ast.ReturnStmt:
			return "returned"
		case *ast.ImportSpec:
			return "import"
		case *ast.Field:
			return "code"
		case *ast.AssignStmt:
			return "assigned"
		case *ast.ValueSpec:
			return "const"
		}
		child = stack[i]
	}
	return ""
}

// kinds of what no picture shows, by the method or function that makes it.
var kinds = map[string]string{
	"Tooltip": "tooltip", "ContextMenu": "menu", "OnContextMenu": "menu", "Menu": "menu", "MenuItem": "menu", "DropdownMenu": "menu", "Popover": "popover", "HoverCard": "popover",
	"OnKey": "key", "OnKeyDown": "key", "Shortcut": "key", "OnShortcut": "key", "Hotkey": "key", "KeyHandler": "key",
	"Hover": "hover", "Active": "pressed", "Pressed": "pressed", "OnHover": "hover", "OnPointerEnter": "hover", "OnDoubleClick": "double-click", "OnDoubleTap": "double-click",
	"Focus": "focus", "AutoFocus": "focus", "Autofocus": "focus", "TabIndex": "focus", "FocusVisible": "focus", "OnFocus": "focus", "OnBlur": "focus", "Focusable": "focus",
	"Enter": "animation", "Exit": "animation", "Transition": "animation", "Animate": "animation", "Spring": "animation", "AnimateLayout": "animation", "Layout": "animation", "WorkingGlow": "animation", "ShimmerText": "animation",
	"Drag": "drag", "OnDrop": "drag", "OnDragOver": "drag", "OnFileDrop": "drag", "OnDrag": "drag", "OnDragMove": "drag", "Swipe": "drag",
	"After": "timer", "AfterFunc": "timer", "Every": "timer", "NewTicker": "timer", "Interval": "timer",
	"PushToast": "toast", "PushToastAction": "toast", "Confirm": "question", "ShowConfirm": "question", "Alert": "question",
	"SavePreferences": "saved", "Set": "", "Announce": "screen reader", "Label": "", "Role": "screen reader", "Access": "screen reader",
	"OnMiddleClick": "middle-click", "OnAuxClick": "middle-click", "ScrollIntoView": "scroll", "ScrollTo": "scroll", "ScrollToEnd": "scroll", "Haptic": "haptic", "haptic": "haptic", "hapticBump": "haptic",
}

func main() {
	flag.Parse()
	if *src == "" {
		fmt.Fprintln(os.Stderr, "audit-ui: -src is required")
		os.Exit(2)
	}
	var all strings.Builder
	names := map[string]bool{}
	var portTests []string
	for _, r := range roots {
		filepath.Walk(filepath.Join(*port, r), func(p string, i os.FileInfo, err error) error {
			if err != nil || i.IsDir() {
				return nil
			}
			if strings.HasSuffix(p, ".blood") {
				b, _ := os.ReadFile(p)
				for _, m := range tstDec.FindAllStringSubmatch(string(b), -1) {
					portTests = append(portTests, strings.TrimPrefix(p, *port+"/")+": "+m[1])
				}
			}
			if !inPort(p) {
				return nil
			}
			b, _ := os.ReadFile(p)
			s := uni.ReplaceAllStringFunc(string(b), func(m string) string {
				n, _ := strconv.ParseInt(uni.FindStringSubmatch(m)[1], 16, 32)
				return string(rune(n))
			})
			s = strings.NewReplacer(`\"`, `"`, `\$`, `$`, `\n`, "\n", `\t`, "\t", `\\`, `\`).Replace(s)
			all.WriteString(s)
			all.WriteByte('\n')
			for _, m := range fnDecl.FindAllStringSubmatch(string(b), -1) {
				n := m[1]
				names[strings.ToLower(strings.ReplaceAll(n[strings.LastIndex(n, ".")+1:], "_", ""))] = true
			}
			return nil
		})
	}
	hay := all.String()
	has := func(s string) bool {
		pieces := verbs.Split(s, -1)
		some := false
		for _, p := range pieces {
			p = strings.TrimSpace(p)
			if !isWords(p) {
				continue
			}
			some = true
			if !strings.Contains(hay, p) {
				return false
			}
		}
		return some || strings.Contains(hay, s)
	}

	var files []string
	add := func(dir string) {
		filepath.Walk(filepath.Join(*src, dir), func(p string, i os.FileInfo, err error) error {
			if err == nil && !i.IsDir() && strings.HasSuffix(p, ".go") && !strings.Contains(p, "/mobile/") {
				files = append(files, p)
			}
			return nil
		})
	}
	add("internal/ui")
	files = append(files, filepath.Join(*src, "cmd/nova/gui.go"))
	sort.Strings(files)

	fset := token.NewFileSet()
	for _, p := range files {
		rel, _ := filepath.Rel(*src, p)
		if *only != "" && !strings.HasPrefix(rel, *only) {
			continue
		}
		isTest := strings.HasSuffix(p, "_test.go")
		if isTest != *fTests {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		if *fTests {
			listTests(fset, f, rel, portTests)
			continue
		}
		fns, acts := scan(fset, f, rel)
		missing, texts, unnamed := 0, 0, 0
		for i := range fns {
			fn := &fns[i]
			base := fn.name[strings.LastIndex(fn.name, ".")+1:]
			fn.named = names[strings.ToLower(base)]
			none := true
			for j := range fn.texts {
				t := &fn.texts[j]
				t.found = has(t.s)
				texts++
				if t.found {
					none = false
				} else {
					missing++
				}
			}
			if !fn.named && none {
				unnamed++
			}
		}
		fmt.Printf("%s: %d functions, %d without a trace; %d texts, %d missing; %d acts\n", rel, len(fns), unnamed, texts, missing, len(acts))
		if *fTexts {
			for _, fn := range fns {
				for _, t := range fn.texts {
					if !t.found || *fAll {
						fmt.Printf("  %d %s [%s] %q\n", t.line, fn.name, t.role, t.s)
					}
				}
			}
		}
		if *fFuncs {
			for _, fn := range fns {
				some := false
				for _, t := range fn.texts {
					some = some || t.found
				}
				if *fAll || !fn.named && !some {
					fmt.Printf("  %d %s, %d lines\n", fn.line, fn.name, fn.lines)
				}
			}
		}
		if *fActs {
			for _, a := range acts {
				fmt.Printf("  %d %s %s\n", a.line, a.kind, a.where)
			}
		}
	}
}

func scan(fset *token.FileSet, f *ast.File, rel string) (fns []fn, acts []act) {
	for _, d := range f.Decls {
		var body ast.Node = d
		cur := fn{file: rel, line: fset.Position(d.Pos()).Line, lines: fset.Position(d.End()).Line - fset.Position(d.Pos()).Line + 1}
		if fd, ok := d.(*ast.FuncDecl); ok {
			cur.name = fd.Name.Name
			if fd.Recv != nil && len(fd.Recv.List) > 0 {
				t := fd.Recv.List[0].Type
				if s, ok := t.(*ast.StarExpr); ok {
					t = s.X
				}
				cur.name = callName(t) + "." + cur.name
			}
		} else if g, ok := d.(*ast.GenDecl); ok {
			if g.Tok == token.IMPORT {
				continue
			}
			cur.name = "(" + g.Tok.String() + ")"
		}
		var stack []ast.Node
		seen := map[string]bool{}
		ast.Inspect(body, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			switch x := n.(type) {
			case *ast.BasicLit:
				if x.Kind == token.STRING {
					s, err := strconv.Unquote(x.Value)
					if err == nil && len(s) > 1 && isWords(s) && !noise.MatchString(s) && !seen[s] {
						r := role(stack, x)
						ok := r != "key" && r != "log" && r != "code" && r != "import" && r != "case" && r != "compared" && r != "date"
						// A bare lower-case word is an identifier, unless it names an icon or is shown.
						if ok && icon.MatchString(s) && !strings.Contains(s, " ") && !strings.Contains(strings.ToLower(r), "icon") && !strings.Contains(s, ".") {
							ok = r == "Text" || r == "Label" || r == "Tooltip" || r == "Title"
						}
						if ok {
							seen[s] = true
							cur.texts = append(cur.texts, text{s: s, role: r, line: fset.Position(x.Pos()).Line})
						}
					}
				}
			case *ast.CallExpr:
				if k := kinds[callName(x.Fun)]; k != "" {
					acts = append(acts, act{kind: k, where: cur.name + " " + callName(x.Fun) + brief(x), line: fset.Position(x.Pos()).Line})
				}
			}
			stack = append(stack, n)
			return true
		})
		if _, ok := d.(*ast.FuncDecl); ok || len(cur.texts) > 0 {
			fns = append(fns, cur)
		}
	}
	return
}

// brief shows a call's first arguments.
func brief(c *ast.CallExpr) string {
	var out []string
	for _, a := range c.Args {
		switch x := a.(type) {
		case *ast.BasicLit:
			out = append(out, x.Value)
		case *ast.SelectorExpr, *ast.Ident:
			out = append(out, callName(x.(ast.Expr)))
		case *ast.CallExpr:
			out = append(out, callName(x.Fun)+"()")
		}
	}
	return "(" + strings.Join(out, ", ") + ")"
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range word.FindAllString(strings.ToLower(s), -1) {
		if len(w) > 2 && w != "test" && w != "the" && w != "and" && w != "its" {
			m[strings.TrimSuffix(w, "s")] = true
		}
	}
	return m
}

func listTests(fset *token.FileSet, f *ast.File, rel string, port []string) {
	fmt.Println(rel)
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || !strings.HasPrefix(fd.Name.Name, "Test") {
			continue
		}
		mine := words(strings.ReplaceAll(snake(strings.TrimPrefix(fd.Name.Name, "Test")), "_", " "))
		best, score := "", 0.0
		for _, p := range port {
			other := words(p[strings.Index(p, ": ")+2:])
			n := 0
			for w := range mine {
				if other[w] {
					n++
				}
			}
			if s := float64(n) / float64(len(mine)+1); n > 1 && s > score {
				best, score = p, s
			}
		}
		fmt.Printf("  %d %s -> %.0f%% %s\n", fset.Position(fd.Pos()).Line, fd.Name.Name, score*100, best)
	}
}
