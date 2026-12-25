// Command draft writes a first draft in Blood of a package of pele-go, one .blood file per Go
// file, to be finished by hand. It knows the types, so it can turn sums of strings into
// interpolations, closures into functions that take what they capture, panics into failures
// and Go's shared pointers into places; what it can't decide it marks TODO, which does not
// compile.
//
//	go run ./cmd/draft -o out ./diagrams/pie
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

// constKinds decides whether an untyped numeric constant is an i64 or an f64: what most of
// its uses want.
type constKinds struct {
	ints, floats map[types.Object]int
}

func (c *constKinds) kind(o *types.Const) string {
	if b, ok := under(o.Type()).(*types.Basic); ok && b.Info()&types.IsUntyped == 0 {
		switch b.Kind() {
		case types.Uint8:
			return "u8"
		case types.Uint16:
			return "u16"
		case types.Int32:
			return "i32"
		case types.Float64:
			return "f64"
		case types.String:
			return "str"
		}
		return "i64"
	}
	if b := o.Type().(*types.Basic); b.Kind() == types.UntypedFloat {
		return "f64"
	}
	if c.floats[o] > c.ints[o] {
		return "f64"
	}
	return "i64"
}

func countConsts(pkgs []*packages.Package) *constKinds {
	c := &constKinds{map[types.Object]int{}, map[types.Object]int{}}
	for _, p := range pkgs {
		for _, file := range p.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				e, ok := n.(ast.Expr)
				if !ok {
					return true
				}
				tv := p.TypesInfo.Types[e]
				if tv.Value == nil {
					return true
				}
				ast.Inspect(e, func(n ast.Node) bool {
					id, ok := n.(*ast.Ident)
					if !ok {
						return true
					}
					if k, ok := p.TypesInfo.Uses[id].(*types.Const); ok {
						if isFloat(tv.Type) {
							c.floats[k]++
						} else if isInt(tv.Type) {
							c.ints[k]++
						}
					}
					return true
				})
				return false
			})
		}
	}
	return c
}

func main() {
	dir := flag.String("o", "draft-out", "directory to write to")
	flag.Parse()
	fset := token.NewFileSet()
	pkgs, err := packages.Load(&packages.Config{Fset: fset, Mode: packages.NeedName | packages.NeedSyntax | packages.NeedTypes |
		packages.NeedTypesInfo | packages.NeedDeps | packages.NeedImports | packages.NeedFiles | packages.NeedCompiledGoFiles}, "./...")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var own []*packages.Package
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			fmt.Fprintln(os.Stderr, p.PkgPath, p.Errors)
		}
		if p.Name != "main" {
			own = append(own, p)
		}
	}
	w := analyze(own)
	consts := countConsts(own)
	for _, arg := range flag.Args() {
		want := module + strings.TrimPrefix(filepath.Clean(arg), "./")
		for _, p := range own {
			if p.PkgPath != want {
				continue
			}
			for i, file := range p.Syntax {
				name := strings.TrimSuffix(filepath.Base(p.CompiledGoFiles[i]), ".go") + ".blood"
				to := filepath.Join(*dir, filepath.Base(p.PkgPath))
				_ = os.MkdirAll(to, 0o755)
				if err := os.WriteFile(filepath.Join(to, name), []byte(compact(drafted(w, consts, p, file, fset))), 0o644); err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
			}
		}
	}
}

func drafted(w *world, consts *constKinds, pkg *packages.Package, file *ast.File, fset *token.FileSet) string {
	cs := &comments{fset: fset, words: map[string]string{}}
	for _, g := range file.Comments {
		cs.list = append(cs.list, g.List...)
	}
	for _, n := range pkg.Types.Scope().Names() {
		switch o := pkg.Types.Scope().Lookup(n).(type) {
		case *types.Func:
			cs.words[n] = snake(n)
		case *types.Const, *types.Var:
			if strings.ToLower(n) != n {
				cs.words[n] = upperSnake(n)
			}
			_ = o
		}
	}
	for _, f := range w.order {
		if f.recv != nil && f.pkg == pkg {
			if n := f.decl.Name.Name; strings.ToLower(n[1:]) != n[1:] {
				cs.words[n] = snake(n)
			}
		}
	}
	ns := namespace(pkg.PkgPath)
	p := &printer{world: w, consts: consts, ns: ns, comments: cs, f: &fn{pkg: pkg}}
	if file.Doc != nil {
		p.doc(file.Doc)
	}
	p.b.WriteString("namespace " + ns + "\n")
	for _, d := range file.Decls {
		p.b.WriteString("\n")
		switch d := d.(type) {
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				s := p.b.String()
				p.b.Reset()
				p.b.WriteString(strings.TrimSuffix(s, "\n"))
				cs.skipTo(d.End())
				continue
			}
			p.decl(d)
		case *ast.FuncDecl:
			p.fnDecl(d)
		}
		cs.skipTo(d.End())
	}
	return p.b.String()
}

func (p *printer) doc(g *ast.CommentGroup) {
	if g == nil {
		return
	}
	for _, c := range g.List {
		p.line("///" + p.comments.text(c.Text))
	}
	p.comments.skipTo(g.End())
}

func visible(name string) string {
	if ast.IsExported(name) {
		return "pub "
	}
	return "priv "
}

func (p *printer) decl(d *ast.GenDecl) {
	info := p.f.info()
	for k, sp := range d.Specs {
		if k > 0 {
			d = &ast.GenDecl{Tok: d.Tok, Specs: d.Specs}
		}
		switch sp := sp.(type) {
		case *ast.TypeSpec:
			t := info.Defs[sp.Name].Type()
			if _, isStruct := sp.Type.(*ast.StructType); !isStruct {
				for _, g := range []*ast.CommentGroup{d.Doc, sp.Doc} {
					if g != nil {
						for _, c := range g.List {
							p.line("//" + p.comments.text(c.Text))
						}
						p.comments.skipTo(g.End())
					}
				}
			} else if sp.Doc != nil {
				p.doc(sp.Doc)
			} else {
				p.doc(d.Doc)
			}
			st, ok := under(t).(*types.Struct)
			if _, lit := sp.Type.(*ast.StructType); !lit {
				ok = false
			}
			if !ok {
				p.line("// " + camel(sp.Name.Name) + " is a " + p.typ(info.TypeOf(sp.Type)) + ".")
				continue
			}
			key := types.Comparable(t) && p.world.isMapKey(t)
			switch {
			case isCopy(t) && key:
				p.line("@derive(Copy, Eq, Hash)")
			case isCopy(t):
				p.line("@derive(Copy)")
			case key:
				p.line("@derive(Eq, Hash)")
			}
			vis := visible(sp.Name.Name)
			if n, named := types.Unalias(t).(*types.Named); named && n.NumMethods() > 0 {
				vis = "pub " // or its methods could only be called from this file
			}
			p.line(vis + "struct " + camel(sp.Name.Name) + " {")
			p.indent++
			i := 0
			for _, f := range sp.Type.(*ast.StructType).Fields.List {
				p.doc(f.Doc)
				p.flush(f.Pos())
				n := max(1, len(f.Names))
				for range n {
					fv := st.Field(i)
					p.line("pub " + snake(fv.Name()) + ": " + p.fieldType(fv.Type()) + " = " + p.zero(fv.Type()))
					i++
				}
				if f.Comment != nil {
					p.comments.skipTo(f.Comment.End())
				}
			}
			p.indent--
			p.line("}")
		case *ast.ValueSpec:
			if d.Tok == token.CONST {
				p.doc(d.Doc)
				p.doc(sp.Doc)
				p.flush(sp.Pos())
				for _, n := range sp.Names {
					if n.Name == "_" {
						continue
					}
					o := info.Defs[n].(*types.Const)
					var ty types.Type = types.Typ[types.Int]
					switch {
					case isString(o.Type()):
						ty = types.Typ[types.String]
					case under(o.Type()) == types.Typ[types.UntypedBool]:
						ty = types.Typ[types.Bool]
					case p.consts.kind(o) == "f64":
						ty = types.Typ[types.Float64]
					case under(o.Type()).(*types.Basic).Info()&types.IsUntyped == 0:
						ty = o.Type()
					}
					p.line(visible(n.Name) + "const " + upperSnake(n.Name) + ": " + p.typ(ty) + " = " + p.constText(o.Val(), ty, n).s)
				}
				continue
			}
			p.doc(d.Doc)
			p.doc(sp.Doc)
			for i, n := range sp.Names {
				if n.Name == "_" {
					continue
				}
				if i < len(sp.Values) {
					p.global(n, sp.Values[i])
				}
			}
		}
	}
}

// global writes a table: an array as a const, a map as a function that looks a key up.
func (p *printer) global(n *ast.Ident, v ast.Expr) {
	info := p.f.info()
	cl, ok := ast.Unparen(v).(*ast.CompositeLit)
	if !ok {
		p.line("// TODO global " + n.Name + " = " + strings.ReplaceAll(p.str(v), "\n", "\n// "))
		return
	}
	t := info.TypeOf(cl)
	switch u := under(t).(type) {
	case *types.Map:
		literals := true
		for _, e := range cl.Elts {
			if _, ok := e.(*ast.KeyValueExpr).Value.(*ast.CompositeLit); !ok {
				literals = false
			}
		}
		if st, ok := under(u.Elem()).(*types.Struct); ok && literals {
			for i := 0; i < st.NumFields(); i++ {
				if _, isFn := under(st.Field(i).Type()).(*types.Signature); isFn {
					p.funcTable(n, cl, st)
					return
				}
			}
		}
		p.line(visible(n.Name) + "fn " + snake(n.Name) + "(key: " + p.typ(u.Key()) + ") -> " +
			map[bool]string{true: "bool", false: "Option<" + p.typ(u.Elem()) + ">"}[isSetType(t)] + " {")
		p.indent++
		p.line("match key {")
		p.indent++
		if isSetType(t) {
			var ks []string
			for _, e := range cl.Elts {
				ks = append(ks, p.str(e.(*ast.KeyValueExpr).Key))
			}
			p.line(strings.Join(ks, " | ") + " => true,")
			p.line("_ => false,")
		} else {
			for _, e := range cl.Elts {
				kv := e.(*ast.KeyValueExpr)
				p.line(p.str(kv.Key) + " => .Some(" + p.str(kv.Value) + "),")
			}
			p.line("_ => .None,")
		}
		p.indent--
		p.line("}")
		p.indent--
		p.line("}")
	case *types.Slice, *types.Array:
		var el types.Type
		if s, ok := u.(*types.Slice); ok {
			el = s.Elem()
		} else {
			el = u.(*types.Array).Elem()
		}
		et := p.typ(el)
		if s, ok := under(el).(*types.Slice); ok {
			et = "[" + p.typ(s.Elem()) + "]"
		}
		p.line(fmt.Sprintf("%sconst %s: [%s; %d] = [", visible(n.Name), upperSnake(n.Name), et, len(cl.Elts)))
		p.indent++
		row := ""
		for _, e := range cl.Elts {
			s := p.str(e) + ","
			if len(row)+len(s) > 105 {
				p.line(row)
				row = ""
			}
			if row != "" {
				row += " "
			}
			row += s
		}
		p.line(row)
		p.indent--
		p.line("]")
	default:
		p.line("// TODO global " + n.Name)
	}
}

func (p *printer) fnDecl(d *ast.FuncDecl) {
	info := p.f.info()
	obj := info.Defs[d.Name].(*types.Func)
	if isPick(obj) {
		return
	}
	f := p.world.fns[obj]
	if f == nil {
		p.line("// TODO no body: " + d.Name.Name)
		return
	}
	was := *p
	p.f = f
	defer func() {
		b := p.b.String()
		*p = was
		p.b = strings.Builder{}
		p.b.WriteString(b)
	}()
	p.doc(d.Doc)
	name := funcName(obj)
	head := visible(d.Name.Name) + "fn " + name
	if f.recv != nil {
		head = "pub fn " + strings.TrimPrefix(p.typ(elemOf(f.recv.Type())), p.ns+".") + "." + name
		if d.Name.Name == "Error" {
			head = "// TODO " + head
		}
	}
	p.function(f, head, d.Body)
}

func (p *printer) function(f *fn, head string, body *ast.BlockStmt) {
	p.unsigned = map[*types.Var]bool{}
	p.shadowed = map[*types.Var]bool{}
	p.closureDocs = map[*fn][]string{}
	p.changedThrough = map[*types.Var]bool{}
	for g := f; g != nil; g = g.outer {
		for v := range g.alias {
			if p.aliasChanged(g, v) {
				p.changedThrough[v] = true
			}
		}
	}
	var ps, pre []string
	param := func(v *types.Var, captured bool) {
		if namedPath(v.Type()) == "context.Context" {
			return
		}
		name := snake(v.Name())
		if captured {
			name = p.localName(v)
		}
		t := p.typ(v.Type())
		if s, ok := under(v.Type()).(*types.Slice); ok && !isSrc(v.Type()) && !captured {
			t = "[" + p.typ(s.Elem()) + "]"
		}
		changed := f.mut[v]
		if captured {
			changed = changed || f.assigned[v]
			if s, ok := under(v.Type()).(*types.Slice); ok && !f.assigned[v] && !isSrc(v.Type()) {
				t = "[" + p.typ(s.Elem()) + "]"
			}
		}
		if ptr, ok := under(v.Type()).(*types.Pointer); ok && changed {
			t = p.typ(ptr.Elem())
		}
		if changed && (refLike(v.Type()) || captured) {
			ps = append(ps, "mut "+name+": "+t)
		} else {
			ps = append(ps, name+": "+t)
		}
		if !captured && (f.assigned[v] || f.mut[v] && !refLike(v.Type())) {
			p.shadowed[v] = true
			c := ".clone()"
			if isCopy(v.Type()) {
				c = ""
			} else if strings.HasPrefix(t, "[") {
				c = ".to_vec()"
			}
			pre = append(pre, "let "+name+" = "+name+c)
		}
	}
	stateName := camel(strings.TrimPrefix(p.closureName(&fn{outer: f.top(), name: ""}), "_")) + "State"
	stateName = pascal(stateName)
	if f.lit != nil {
		if uses, changes := f.usesState(f); uses {
			ps = append(ps, map[bool]string{true: "mut st: ", false: "st: "}[changes]+stateName)
		}
	}
	if f.recv != nil {
		param(f.recv, false)
	}
	for _, v := range f.params {
		if v.Name() == "_" || v.Name() == "" {
			ps = append(ps, "_: "+p.typ(v.Type()))
			continue
		}
		param(v, false)
	}
	for _, v := range f.captures {
		if !f.top().state[v] {
			param(v, true)
		}
	}
	s := head + "(" + strings.Join(ps, ", ") + ")"
	if f.results.Len() > 0 {
		s += " -> " + p.result(f.results)
	}
	if f.throws {
		s += " fails { " + qualify(p.ns, module+"internal/perr", "Error") + " }"
	}
	p.line(s + " {")
	p.indent++
	for _, l := range pre {
		p.line(l)
	}
	if f.lit == nil && len(f.state) > 0 {
		p.line("let st = " + stateName + " {}")
	}
	if f.results.Len() > 0 && f.results.At(0).Name() != "" {
		for i := 0; i < f.results.Len(); i++ {
			r := f.results.At(i)
			if r.Name() != "_" {
				p.line("let " + snake(r.Name()) + ": " + p.typ(r.Type()) + " = " + p.zero(r.Type()))
			}
		}
	}
	p.block(body.List, true)
	p.flush(body.Rbrace)
	p.indent--
	p.line("}")

	if f.lit == nil && len(f.state) > 0 {
		p.b.WriteString("\n/// What the functions of [[" + p.ns + "." + strings.TrimSuffix(p.closureName(&fn{outer: f, name: ""}), "_") + "]] share.\n")
		p.line("priv struct " + stateName + " {")
		var vs []*types.Var
		for v := range f.state {
			vs = append(vs, v)
		}
		sort.Slice(vs, func(i, j int) bool { return vs[i].Pos() < vs[j].Pos() })
		for _, v := range vs {
			p.line("    pub " + p.localName(v) + ": " + p.typ(v.Type()) + " = " + p.zero(v.Type()))
		}
		p.line("}")
	}
	for _, sp := range p.localTypes {
		p.b.WriteString("\n")
		p.decl(&ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{sp}})
	}
	p.localTypes = nil
	for _, c := range sorted(f.closures) {
		sub := &printer{world: p.world, consts: p.consts, ns: p.ns, f: c, comments: &comments{fset: p.comments.fset, words: p.comments.words, list: within(p.comments.list, c.lit)}}
		p.b.WriteString("\n")
		for _, l := range p.closureDocs[c] {
			sub.line("///" + l)
		}
		sub.function(c, "priv fn "+p.closureName(c), c.lit.Body)
		p.b.WriteString(sub.b.String())
	}
}

func within(list []*ast.Comment, n ast.Node) []*ast.Comment {
	var in []*ast.Comment
	for _, c := range list {
		if c.Pos() > n.Pos() && c.End() < n.End() {
			in = append(in, c)
		}
	}
	return in
}

func sorted(m map[*types.Var]*fn) []*fn {
	var fs []*fn
	for _, f := range m {
		fs = append(fs, f)
	}
	for i := range fs {
		for j := i + 1; j < len(fs); j++ {
			if fs[j].lit.Pos() < fs[i].lit.Pos() {
				fs[i], fs[j] = fs[j], fs[i]
			}
		}
	}
	return fs
}

// aliasChanged reports whether something is changed through the alias v.
func (p *printer) aliasChanged(g *fn, v *types.Var) bool {
	saved := g.alias[v]
	delete(g.alias, v)
	defer func() { g.alias[v] = saved }()
	was := p.f
	p.f = g
	defer func() { p.f = was }()
	changed := p.changedIn(g.body(), v)
	for _, c := range g.closures {
		p.f = c
		if p.changedIn(c.body(), v) {
			changed = true
		}
	}
	return changed
}

var optionDefault = regexp.MustCompile(`^let (\w+)(: \w+)? = (.*)\nif ([\w.]+)\.is_some\(\) \{ (\w+) = \(?([\w.]+) \?\? [^}]*\}$`)

// compact puts a block of one short statement on one line.
func compact(s string) string {
	in := strings.Split(s, "\n")
	// A parameter copied only to be given a value takes the value at once.
	for i := 0; i+1 < len(in); i++ {
		l := strings.TrimSpace(in[i])
		name, rest, ok := strings.Cut(strings.TrimPrefix(l, "let "), " = ")
		if !ok || !strings.HasPrefix(l, "let ") || rest != name && strings.TrimSuffix(rest, "\x01") != name+".clone()" && rest != name+".to_vec()" {
			continue
		}
		if next := strings.TrimSpace(in[i+1]); strings.HasPrefix(next, name+" = ") && !strings.HasSuffix(next, "{") {
			in[i] = in[i][:len(in[i])-len(l)] + "let " + next
			in = append(in[:i+1], in[i+2:]...)
		}
	}
	in = chosen(in)
	// An option read over a default takes the default.
	for i := 0; i+1 < len(in); i++ {
		l, n := strings.TrimSpace(in[i]), strings.TrimSpace(in[i+1])
		m := optionDefault.FindStringSubmatch(l + "\n" + n)
		if m == nil && i+3 < len(in) && strings.TrimSpace(in[i+3]) == "}" {
			m = optionDefault.FindStringSubmatch(l + "\n" + n + " " + strings.TrimSpace(in[i+2]) + " }")
			if m != nil {
				in = append(in[:i+2], in[i+3:]...)
			}
		}
		if m != nil && m[1] == m[5] && m[4] == m[6] {
			in[i] = in[i][:len(in[i])-len(l)] + "let " + m[1] + " = " + m[4] + " ?? " + m[3]
			if strings.HasPrefix(m[3], `"`) && strings.Contains(m[4], ".") {
				in[i] = strings.Replace(in[i], m[4]+" ?? "+m[3], "("+m[4]+" ?? "+m[3]+").clone()", 1)
			}
			if strings.HasPrefix(n, "if ") && !strings.HasSuffix(n, "}") {
				in = append(in[:i+1], in[i+3:]...)
			} else {
				in = append(in[:i+1], in[i+2:]...)
			}
		}
	}
	for {
		var out []string
		changed := false
		for i := 0; i < len(in); i++ {
			l := in[i]
			if i+2 < len(in) && strings.HasSuffix(l, "{") {
				lead := l[:len(l)-len(strings.TrimLeft(l, " "))]
				body := strings.TrimSpace(in[i+1])
				head := strings.TrimSpace(l)
				if in[i+2] == lead+"}" && body != "" && !strings.HasPrefix(body, "//") && !strings.HasSuffix(body, "{") &&
					!strings.HasPrefix(head, "}") && !strings.Contains(head, "struct ") && !strings.HasPrefix(head, "match ") &&
					!strings.HasPrefix(head, "for ") && !strings.HasPrefix(head, "while ") && len(l)+len(body)+3 <= 112 &&
					strings.Count(body, "{") == strings.Count(body, "}") && !strings.Contains(body, " => ") {
					out = append(out, l+" "+body+" }")
					i += 2
					changed = true
					continue
				}
			}
			out = append(out, l)
		}
		in = out
		if !changed {
			return strings.ReplaceAll(strings.Join(in, "\n"), "\x01", "")
		}
	}
}

// chosen writes a run of `let x = a.clone()` before an if that only gives each x another value as
// `let x = if c { b } else { a }`, which copies nothing.
func chosen(in []string) []string {
	var out []string
	for i := 0; i < len(in); i++ {
		j := i
		type pick struct{ name, first, second string }
		var ps []pick
		for j < len(in) {
			l := strings.TrimSpace(in[j])
			name, rest, ok := strings.Cut(strings.TrimPrefix(l, "let "), " = ")
			if !ok || !strings.HasPrefix(l, "let ") || strings.HasSuffix(l, "{") || strings.Contains(name, " ") {
				break
			}
			ps = append(ps, pick{name: name, first: rest})
			j++
		}
		done := false
		for start := 0; start < len(ps) && !done; start++ {
			run := ps[start:]
			if j+len(run)+1 >= len(in) {
				break
			}
			head := strings.TrimSpace(in[j])
			if !strings.HasPrefix(head, "if ") || !strings.HasSuffix(head, "{") || strings.TrimSpace(in[j+len(run)+1]) != "}" {
				continue
			}
			clones := false
			ok := true
			for k := range run {
				l := strings.TrimSpace(in[j+1+k])
				rest, is := strings.CutPrefix(l, run[k].name+" = ")
				if !is {
					ok = false
					break
				}
				run[k].second = rest
				clones = clones || strings.HasSuffix(rest, ".clone()\x01") || strings.HasSuffix(rest, ".to_vec()")
			}
			for _, r := range run {
				if regexp.MustCompile(`\b` + r.name + `\b`).MatchString(head) {
					ok = false
				}
			}
			if !ok || !clones {
				continue
			}
			lead := in[j][:len(in[j])-len(head)]
			cond := strings.TrimSuffix(strings.TrimPrefix(head, "if "), " {")
			view := func(s string) string {
				if a, is := strings.CutSuffix(s, ".clone()\x01"); is {
					return a + "[..]"
				}
				if a, is := strings.CutSuffix(s, ".to_vec()"); is {
					return a
				}
				return s
			}
			out = append(out, in[i:i+start]...)
			for _, r := range run {
				out = append(out, lead+"let "+r.name+" = if "+cond+" { "+view(r.second)+" } else { "+view(r.first)+" }")
			}
			i = j + len(run) + 1
			done = true
		}
		if !done {
			out = append(out, in[i])
		}
	}
	return out
}

func pascal(s string) string {
	var b strings.Builder
	for _, w := range strings.Split(s, "_") {
		if w != "" {
			b.WriteString(camel(w))
		}
	}
	return b.String()
}

// isMapKey is whether a type is the key of some map.
func (w *world) isMapKey(t types.Type) bool {
	if w.keys == nil {
		w.keys = map[string]bool{}
		for _, f := range w.fns {
			for _, tv := range f.info().Types {
				if m, ok := tv.Type.(*types.Map); ok {
					w.keys[types.TypeString(m.Key(), nil)] = true
				}
				if n, ok := types.Unalias(tv.Type).(*types.Named); ok && n.TypeArgs().Len() > 0 && n.Obj().Pkg() != nil && strings.HasSuffix(n.Obj().Pkg().Path(), "/omap") {
					w.keys[types.TypeString(n.TypeArgs().At(0), nil)] = true
				}
			}
		}
	}
	return w.keys[types.TypeString(t, nil)]
}
