package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

type printer struct {
	world          *world
	consts         *constKinds
	ns             string
	f              *fn
	b              strings.Builder
	indent         int
	unsigned       map[*types.Var]bool // range variables used only as indexes
	changedThrough map[*types.Var]bool // aliases something is changed through
	shadowed       map[*types.Var]bool // parameters copied into a local
	comments       *comments
	inClosure      bool
	wrapReturn     string
	posts          []string // what a continue has to run first, by loop
	inSwitch       int      // switches entered since the last loop
	localTypes     []*ast.TypeSpec
	closureDocs    map[*fn][]string    // the comments above closures, which move with them
	stand          map[ast.Expr]string // expressions written as a name bound before
	tail           bool                // the branches being written are the function's value
}

type comments struct {
	fset  *token.FileSet
	list  []*ast.Comment
	next  int
	words map[string]string
}

func (c *comments) skipTo(pos token.Pos) {
	for c.next < len(c.list) && c.list[c.next].Pos() < pos {
		c.next++
	}
}

func (c *comments) text(s string) string {
	s = strings.TrimPrefix(s, "//")
	return c.rename(s)
}

// rename writes the Go names in a comment as they are here.
func (c *comments) rename(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && (s[j] == '_' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= '0' && s[j] <= '9') {
			j++
		}
		if j == i {
			b.WriteByte(s[i])
			i++
			continue
		}
		w := s[i:j]
		if r, ok := c.words[w]; ok {
			w = r
		}
		b.WriteString(w)
		i = j
	}
	return b.String()
}

func (p *printer) line(s string) {
	if s == "" {
		return
	}
	p.b.WriteString(strings.Repeat("    ", p.indent) + s + "\n")
}

func (p *printer) flush(pos token.Pos) {
	c := p.comments
	for c.next < len(c.list) && c.list[c.next].Pos() < pos {
		p.line("//" + c.text(c.list[c.next].Text))
		c.next++
	}
}

func (p *printer) block(list []ast.Stmt, tail bool) {
	for i, s := range list {
		if c := p.closureOf(s); c != nil && p.closureDocs != nil {
			cs := p.comments
			for cs.next < len(cs.list) && cs.list[cs.next].Pos() < s.Pos() {
				p.closureDocs[c] = append(p.closureDocs[c], cs.text(cs.list[cs.next].Text))
				cs.next++
			}
			cs.skipTo(s.End())
			continue
		}
		p.flush(s.Pos())
		if tail && i == len(list)-1 {
			if r, ok := s.(*ast.ReturnStmt); ok {
				p.line(p.returned(r))
				continue
			}
			if p.f.results != nil && p.f.results.Len() > 0 && !p.inClosure && allReturn(s) {
				p.tail = true
				p.stmt(s)
				p.tail = false
				continue
			}
		}
		p.stmt(s)
	}
}

// allReturn reports whether s is an if or a switch whose every branch returns, which can
// be written as the function's value.
func allReturn(s ast.Stmt) bool {
	ends := func(list []ast.Stmt) bool {
		if len(list) == 0 {
			return false
		}
		last := list[len(list)-1]
		if _, ok := last.(*ast.ReturnStmt); ok {
			return true
		}
		return allReturn(last)
	}
	switch s := s.(type) {
	case *ast.IfStmt:
		if s.Init != nil || !ends(s.Body.List) {
			return false
		}
		switch e := s.Else.(type) {
		case *ast.BlockStmt:
			return ends(e.List)
		case *ast.IfStmt:
			return allReturn(e)
		}
	case *ast.SwitchStmt:
		def := false
		for _, c := range s.Body.List {
			cc := c.(*ast.CaseClause)
			if cc.List == nil {
				def = true
			}
			if !ends(cc.Body) {
				return false
			}
		}
		return def
	}
	return false
}

func (p *printer) nested(list []ast.Stmt, end token.Pos) {
	p.indent++
	tail := p.tail
	p.tail = false
	p.block(list, tail)
	p.tail = tail
	if end.IsValid() {
		p.flush(end)
	}
	p.indent--
}

func isAppend(info *types.Info, e ast.Expr) *ast.CallExpr {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return nil
	}
	id := identOf(c.Fun)
	if id == nil || id.Name != "append" {
		return nil
	}
	if _, isB := info.Uses[id].(*types.Builtin); !isB {
		return nil
	}
	return c
}

// pushes writes what append adds to the list named into.
func (p *printer) pushes(into string, c *ast.CallExpr, elem types.Type) {
	if c.Ellipsis.IsValid() {
		last := c.Args[len(c.Args)-1]
		if p.isLocalValue(last) {
			p.line(into + ".append_move(" + p.str(last) + ")")
			return
		}
		if _, made := ast.Unparen(last).(*ast.CompositeLit); made {
			p.line(into + ".append_move(" + p.str(last) + ")")
		} else {
			p.line("for x in " + p.str(last) + " { " + into + ".push(" + map[bool]string{true: "x", false: "x.clone()"}[isCopy(elem)] + ") }")
		}
		return
	}
	for _, a := range c.Args[1:] {
		p.line(into + ".push(" + p.kept(a, elem) + ")")
	}
}

func (p *printer) returned(r *ast.ReturnStmt) string {
	res := p.f.results
	if len(r.Results) == 1 && p.wrapReturn == "" {
		if c := isAppend(p.f.info(), r.Results[0]); c != nil {
			into := "out"
			elem := under(p.typeOf(c)).(*types.Slice).Elem()
			if v := objOf(p.f.info(), c.Args[0]); v != nil && !p.isSliceParam(v) {
				into = p.localName(v)
			} else {
				p.line("let out: " + p.typ(p.typeOf(c)) + " = " + p.own(c.Args[0]))
			}
			p.pushes(into, c, elem)
			return into
		}
	}
	if p.wrapReturn != "" {
		return p.wrapReturn + "(" + p.str(r.Results[0]) + ")"
	}
	if len(r.Results) == 0 {
		if res.Len() == 0 {
			return ""
		}
		var s []string
		for i := 0; i < res.Len(); i++ {
			s = append(s, snake(res.At(i).Name()))
		}
		if len(s) == 1 {
			return s[0]
		}
		return "(" + strings.Join(s, ", ") + ")"
	}
	own := func(i int, e ast.Expr) string {
		if i < res.Len() {
			if isNil(p.f.info(), e) {
				return p.zero(res.At(i).Type())
			}
			if isNullable(res.At(i).Type()) {
				if u, isAddr := ast.Unparen(e).(*ast.UnaryExpr); isAddr {
					return ".Some(" + p.own(u.X) + ")"
				}
			}
			if _, isAny := under(res.At(i).Type()).(*types.Interface); isAny {
				return p.value(e)
			}
		}
		return p.own(e)
	}
	if len(r.Results) == 1 {
		return own(0, r.Results[0])
	}
	var s []string
	for i, e := range r.Results {
		s = append(s, own(i, e))
	}
	return "(" + strings.Join(s, ", ") + ")"
}

func (p *printer) assigned(v *types.Var) bool { return p.f.assigned[v] || p.f.mut[v] }

func (p *printer) let(id *ast.Ident, rhs ast.Expr) {
	if id.Name == "_" {
		p.line("let _ = " + p.str(rhs))
		return
	}
	v := objOf(p.f.info(), id)
	if c := p.f.closures[v]; c != nil {
		return // written as a function of its own
	}
	if p.f.top().state[v] {
		if tv := p.f.info().Types[rhs]; p.indent == 1 && tv.Value != nil && p.str(rhs) == p.zero(v.Type()) {
			return
		}
		p.line("st." + p.localName(v) + " = " + p.kept(rhs, v.Type()))
		return
	}
	if a, ok := p.f.alias[v]; ok {
		if p.substitute(p.f, v) {
			for _, h := range p.f.hoisted[v] {
				p.line("let " + snake(h.name) + " = " + p.index(h.expr))
			}
			return
		}
		a = rhs
		if p.f.assigned[v] && p.writtenThrough(v) {
			p.line("TODO_shared " + p.localName(v))
		}
		if p.assigned(v) {
			p.line("let " + p.localName(v) + " = " + p.own(rhs))
			return
		}
		p.line("let " + p.localName(v) + " = " + p.str(a))
		return
	}
	name := id.Name
	if v != nil {
		name = p.localName(v)
	}
	s := ""
	t := p.typeOf(id)
	if c := isAppend(p.f.info(), rhs); c != nil {
		p.line("let " + name + ": " + p.typ(t) + " = " + p.own(c.Args[0]))
		p.pushes(name, c, under(t).(*types.Slice).Elem())
		return
	}
	if isStructPlace(p, rhs) && !p.assigned(v) && !p.changedUnder(v, rhs) {
		s = p.str(rhs)
	} else {
		s = p.own(rhs)
	}
	if needsNote(p.f.info(), rhs) {
		p.line("let " + name + ": " + p.typ(t) + " = " + s)
		return
	}
	p.line("let " + name + " = " + s)
}

// isStructPlace reports whether e reads a place, which a local that never changes can borrow.
func isStructPlace(p *printer, e ast.Expr) bool {
	x := ast.Unparen(e)
	switch x.(type) {
	case *ast.SelectorExpr, *ast.IndexExpr:
	default:
		return false
	}
	return isPlace(x) && !isString(p.typeOf(x))
}

// lookup writes v, ok := m[k] and v, ok := o.Get(k), and returns the option looked up.
func (p *printer) lookup(e ast.Expr) (string, types.Type, bool) {
	info := p.f.info()
	switch x := ast.Unparen(e).(type) {
	case *ast.IndexExpr:
		m, ok := under(info.TypeOf(x.X)).(*types.Map)
		if !ok {
			return "", nil, false
		}
		if tab, isTab := p.isTable(x.X); isTab {
			return tab + "(" + p.str(x.Index) + ")", m.Elem(), true
		}
		return p.pst(x.X) + ".get_cloned(" + p.str(x.Index) + ")", m.Elem(), true
	case *ast.CallExpr:
		sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Get" {
			return "", nil, false
		}
		f, _ := info.Uses[sel.Sel].(*types.Func)
		if f == nil || f.Pkg() == nil {
			return "", nil, false
		}
		if strings.HasSuffix(f.Pkg().Path(), "/omap") || strings.HasSuffix(f.Pkg().Path(), "/jsobj") {
			t := info.TypeOf(x).(*types.Tuple).At(0).Type()
			return p.pst(sel.X) + ".get_cloned(" + p.str(x.Args[0]) + ")", t, true
		}
	}
	return "", nil, false
}

func (p *printer) contains(e ast.Expr) string {
	info := p.f.info()
	switch x := ast.Unparen(e).(type) {
	case *ast.IndexExpr:
		if tab, isTab := p.isTable(x.X); isTab {
			if isSetType(info.TypeOf(x.X)) {
				return tab + "(" + p.str(x.Index) + ")"
			}
			return tab + "(" + p.str(x.Index) + ").is_some()"
		}
		return p.pst(x.X) + ".contains(" + p.str(x.Index) + ")"
	case *ast.CallExpr:
		sel := ast.Unparen(x.Fun).(*ast.SelectorExpr)
		return p.pst(sel.X) + ".contains(" + p.str(x.Args[0]) + ")"
	}
	return "TODO_contains"
}

func (p *printer) assign(a *ast.AssignStmt) {
	info := p.f.info()
	define := a.Tok == token.DEFINE
	if len(a.Lhs) > 1 && len(a.Rhs) == 1 {
		p.assignMany(a)
		return
	}
	if len(a.Lhs) > 1 {
		if define {
			for i, l := range a.Lhs {
				p.set(l, a.Rhs[i], true)
			}
			return
		}
		// Every value is read before any is written.
		if p.independent(a) {
			for i, l := range a.Lhs {
				p.set(l, a.Rhs[i], false)
			}
			return
		}
		var names, vals []string
		for i, l := range a.Lhs {
			names = append(names, fmt.Sprintf("next_%d", i))
			vals = append(vals, p.own(a.Rhs[i]))
			_ = l
		}
		for i := range names {
			p.line("let " + names[i] + " = " + vals[i])
		}
		for i, l := range a.Lhs {
			p.line(p.str(l) + " = " + names[i])
		}
		return
	}
	l, r := a.Lhs[0], a.Rhs[0]
	switch a.Tok {
	case token.DEFINE, token.ASSIGN:
		if !define && p.appended(l, r) {
			return
		}
		p.set(l, r, define)
	case token.ADD_ASSIGN:
		if isString(info.TypeOf(l)) {
			if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
				if _, isMap := under(info.TypeOf(ix.X)).(*types.Map); isMap {
					p.line(p.pst(ix.X) + ".insert(" + p.own(ix.Index) + ", TODO)")
					return
				}
			}
			p.line(p.pst(l) + ".push(" + p.str(r) + ")")
			return
		}
		fallthrough
	default:
		if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
			if _, isMap := under(info.TypeOf(ix.X)).(*types.Map); isMap {
				op := strings.TrimSuffix(a.Tok.String(), "=")
				p.line(p.pst(ix.X) + ".insert(" + p.again(ix.Index) + ", (" + p.str(l) + ") " + op + " " + p.expr(r).at(add+1) + ")")
				return
			}
		}
		if a.Tok == token.AND_NOT_ASSIGN {
			p.line(p.str(l) + " &= ~" + p.expr(r).at(unary))
			return
		}
		p.line(p.str(l) + " " + a.Tok.String() + " " + p.str(r))
	}
}

// independent reports whether assigning one after the other gives the same as at once.
func (p *printer) independent(a *ast.AssignStmt) bool {
	for i, l := range a.Lhs {
		root := p.world.root(p.f, l)
		if root == nil {
			return false
		}
		text := p.str(l)
		for j := i + 1; j < len(a.Rhs); j++ {
			if strings.Contains(p.str(a.Rhs[j]), text) {
				return false
			}
			if _, isIdent := ast.Unparen(l).(*ast.Ident); !isIdent && usesVar(p.f.info(), a.Rhs[j], root) {
				return false
			}
		}
	}
	return true
}

func usesVar(info *types.Info, e ast.Expr, v *types.Var) bool {
	used := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && info.Uses[id] == v {
			used = true
		}
		return true
	})
	return used
}

func (p *printer) set(l, r ast.Expr, define bool) {
	info := p.f.info()
	if id, ok := l.(*ast.Ident); ok {
		if id.Name == "_" {
			p.line("let _ = " + p.str(r))
			return
		}
		if define && info.Defs[id] != nil {
			p.let(id, r)
			return
		}
		if v := objOf(info, id); v != nil && p.f.closures[v] != nil {
			return
		}
	}
	if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
		if m, isMap := under(info.TypeOf(ix.X)).(*types.Map); isMap {
			if isSetType(info.TypeOf(ix.X)) {
				if tv := info.Types[r]; tv.Value != nil && tv.Value.String() == "false" {
					p.line("let _ = " + p.pst(ix.X) + ".remove(" + p.str(ix.Index) + ")")
					return
				}
				p.line("let _ = " + p.pst(ix.X) + ".insert(" + p.own(ix.Index) + ")")
				return
			}
			_ = m
			p.line(p.pst(ix.X) + ".insert(" + p.own(ix.Index) + ", " + p.kept(r, info.TypeOf(l)) + ")")
			return
		}
	}
	if sl, ok := ast.Unparen(r).(*ast.SliceExpr); ok && sl.Low == nil && sl.High != nil && p.str(sl.X) == p.str(l) && !isString(info.TypeOf(l)) {
		p.line(p.pst(l) + ".truncate(" + p.index(sl.High) + ")")
		return
	}
	p.line(p.str(l) + " = " + p.kept(r, info.TypeOf(l)))
}

// kept writes r for a place of type t.
func (p *printer) kept(r ast.Expr, t types.Type) string {
	if isNil(p.f.info(), r) {
		return p.zero(t)
	}
	if t != nil {
		if _, isFn := under(t).(*types.Signature); isFn {
			if f, named := objOfAny(p.f.info(), r).(*types.Func); named {
				_ = f
				return ".Some(" + p.str(r) + ")"
			}
		}
	}
	if _, isAny := under(t).(*types.Interface); isAny {
		if _, already := under(p.typeOf(r)).(*types.Interface); !already {
			return p.value(r)
		}
	}
	if t != nil && isNullable(t) {
		if u, isAddr := ast.Unparen(r).(*ast.UnaryExpr); isAddr {
			return ".Some(" + p.own(u.X) + ")"
		}
	}
	return p.own(r)
}

// appended writes xs = append(xs, ...).
func (p *printer) appended(l, r ast.Expr) bool {
	info := p.f.info()
	c, ok := ast.Unparen(r).(*ast.CallExpr)
	if !ok {
		return false
	}
	id, ok := ast.Unparen(c.Fun).(*ast.Ident)
	if !ok || id.Name != "append" {
		return false
	}
	if _, isB := info.Uses[id].(*types.Builtin); !isB {
		return false
	}
	into := p.str(l)
	v := objOf(info, l)
	if v == nil {
		v = p.world.root(p.f, l)
	}
	if v != nil && into != p.str(c.Args[0]) {
		for _, a := range c.Args[1:] {
			if usesVar(info, a, v) {
				t := info.TypeOf(l)
				p.line("let grown: " + p.typ(t) + " = " + p.own(c.Args[0]))
				p.pushes("grown", c, under(t).(*types.Slice).Elem())
				p.line(into + " = grown")
				return true
			}
		}
	}
	if into != p.str(c.Args[0]) {
		if s, isSlice := ast.Unparen(c.Args[0]).(*ast.SliceExpr); isSlice && s.Low == nil && s.High != nil && p.str(s.X) == into {
			p.line(into + ".truncate(" + p.index(s.High) + ")")
		} else {
			p.line(into + " = " + p.own(c.Args[0]))
		}
	}
	if ix, isIx := ast.Unparen(l).(*ast.IndexExpr); isIx {
		if _, isMap := under(info.TypeOf(ix.X)).(*types.Map); isMap {
			for _, a := range c.Args[1:] {
				p.line(p.pst(ix.X) + ".push_entry(" + p.own(ix.Index) + ", " + p.own(a) + ")")
			}
			if c.Ellipsis.IsValid() {
				p.line("TODO_spread_into_map")
			}
			return true
		}
	}
	into = p.pst(l)
	elem := types.Type(nil)
	if s, isS := under(info.TypeOf(l)).(*types.Slice); isS {
		elem = s.Elem()
	}
	if c.Ellipsis.IsValid() {
		last := c.Args[len(c.Args)-1]
		if isString(p.typeOf(last)) {
			p.line(into + ".push_bytes(" + p.str(last) + ")")
			return true
		}
		if p.isLocalValue(last) {
			p.line(into + ".append_move(" + p.str(last) + ")")
			return true
		}
		if _, made := ast.Unparen(last).(*ast.CompositeLit); made {
			p.line(into + ".append_move(" + p.str(last) + ")")
		} else {
			p.line("for x in " + p.str(last) + " { " + into + ".push(" + map[bool]string{true: "x", false: "x.clone()"}[elem != nil && isCopy(elem)] + ") }")
		}
		return true
	}
	for _, a := range c.Args[1:] {
		p.line(into + ".push(" + p.kept(a, elem) + ")")
	}
	return true
}

func (p *printer) isLocalValue(e ast.Expr) bool {
	_, isCall := ast.Unparen(e).(*ast.CallExpr)
	return isCall
}

func (p *printer) assignMany(a *ast.AssignStmt) {
	info := p.f.info()
	define := a.Tok == token.DEFINE
	names := func() []string {
		var s []string
		for _, l := range a.Lhs {
			if id, ok := l.(*ast.Ident); ok {
				if id.Name == "_" {
					s = append(s, "_")
				} else if v := objOf(info, id); v != nil {
					s = append(s, p.localName(v))
				}
			} else {
				s = append(s, "")
			}
		}
		return s
	}()
	fresh := func(i int) bool {
		id, ok := a.Lhs[i].(*ast.Ident)
		if ok && p.f.top().state[objOf(info, id)] {
			return false
		}
		return define && ok && info.Defs[id] != nil
	}
	put := func(i int, s string) {
		if names[i] == "_" {
			return
		}
		if fresh(i) {
			p.line("let " + names[i] + " = " + s)
		} else {
			p.line(p.str(a.Lhs[i]) + " = " + s)
		}
	}
	if opt, t, ok := p.lookup(a.Rhs[0]); ok {
		if names[1] == "_" {
			put(0, opt+" ?? "+p.zero(t))
			return
		}
		if names[0] == "_" {
			put(1, p.contains(a.Rhs[0]))
			return
		}
		p.line("let found = " + opt)
		put(1, "found.is_some()")
		put(0, "found ?? "+p.zero(t))
		return
	}
	if ta, ok := ast.Unparen(a.Rhs[0]).(*ast.TypeAssertExpr); ok {
		t := info.TypeOf(ta.Type)
		as := "TODO_as"
		switch {
		case isString(t):
			as = "as_str"
		case isFloat(t):
			as = "as_num"
		case namedPath(t) == module+"internal/jsobj.Object":
			as = "as_object"
		}
		if b, isB := under(t).(*types.Basic); isB && b.Kind() == types.Bool {
			as = "as_bool"
		}
		if _, isS := under(t).(*types.Slice); isS {
			as = "as_list"
		}
		opt := p.pst(ta.X) + "." + as + "()"
		if names[1] == "_" {
			put(0, opt+" ?? "+p.zero(t))
			return
		}
		if names[0] == "_" {
			put(1, opt+".is_some()")
			return
		}
		p.line("let found = " + opt)
		put(1, "found.is_some()")
		put(0, "found ?? "+p.zero(t))
		return
	}
	allFresh := true
	for i := range a.Lhs {
		if names[i] != "_" && !fresh(i) {
			allFresh = false
		}
	}
	if allFresh {
		p.line("let (" + strings.Join(names, ", ") + ") = " + p.str(a.Rhs[0]))
		return
	}
	var tmp []string
	for i := range a.Lhs {
		if fresh(i) || names[i] == "_" {
			tmp = append(tmp, names[i])
		} else {
			tmp = append(tmp, fmt.Sprintf("next_%d", i))
		}
	}
	p.line("let (" + strings.Join(tmp, ", ") + ") = " + p.str(a.Rhs[0]))
	for i := range a.Lhs {
		if strings.HasPrefix(tmp[i], "next_") {
			p.line(p.str(a.Lhs[i]) + " = " + tmp[i])
		}
	}
}

func (p *printer) stmt(s ast.Stmt) {
	info := p.f.info()
	switch s := s.(type) {
	case *ast.ExprStmt:
		if c, ok := ast.Unparen(s.X).(*ast.CallExpr); ok {
			if sel, isSel := c.Fun.(*ast.SelectorExpr); isSel && len(c.Args) > 0 {
				o := info.Uses[sel.Sel]
				if sl, isSlice := ast.Unparen(c.Args[0]).(*ast.SliceExpr); isSlice && o != nil && o.Pkg() != nil && o.Pkg().Path() == "slices" {
					lo, hi := "0", p.pst(sl.X)+".len()"
					if sl.Low != nil {
						lo = p.index(sl.Low)
					}
					if sl.High != nil {
						hi = p.index(sl.High)
					}
					p.line("let part = " + p.pst(sl.X) + ".slice_mut(" + lo + ", " + hi + ")")
					p.stand = map[ast.Expr]string{ast.Expr(sl): "part"}
					if o.Name() == "Reverse" {
						p.line("nova.pele.reverse(mut part)")
						return
					}
				}
			}
			p.hoistReads(c)
			t := p.str(c)
			if tt := info.TypeOf(c); tt != nil && !strings.HasPrefix(t, "fail ") && !strings.HasPrefix(t, "let _") {
				if tup, isTup := tt.(*types.Tuple); (!isTup || tup.Len() > 0) && p.world.callee(info, c) != nil {
					t = "let _ = " + t
				}
			}
			p.line(t)
			return
		}
		p.line(p.str(s.X))
	case *ast.AssignStmt:
		p.assign(s)
	case *ast.IncDecStmt:
		op := " += "
		if s.Tok == token.DEC {
			op = " -= "
		}
		if ix, ok := ast.Unparen(s.X).(*ast.IndexExpr); ok {
			if _, isMap := under(info.TypeOf(ix.X)).(*types.Map); isMap {
				p.line(p.pst(ix.X) + ".insert(" + p.again(ix.Index) + ", (" + p.str(s.X) + ")" + strings.TrimSuffix(op, "= ") + " 1)")
				return
			}
		}
		one := "1"
		if isFloat(info.TypeOf(s.X)) {
			one = "1.0"
		}
		p.line(p.str(s.X) + op + one)
	case *ast.DeclStmt:
		gd := s.Decl.(*ast.GenDecl)
		for _, sp := range gd.Specs {
			switch sp := sp.(type) {
			case *ast.ValueSpec:
				for i, n := range sp.Names {
					if gd.Tok == token.CONST {
						p.localConst(n)
						continue
					}
					if i < len(sp.Values) && len(sp.Values) == len(sp.Names) {
						p.let(n, sp.Values[i])
						continue
					}
					v := objOf(info, n)
					if p.f.closures[v] != nil {
						continue
					}
					if p.f.top().state[v] {
						if p.indent > 1 {
							p.line("st." + p.localName(v) + " = " + p.zero(v.Type()))
						}
						continue
					}
					p.line("let " + p.localName(v) + ": " + p.typ(v.Type()) + " = " + p.zero(v.Type()))
				}
			case *ast.TypeSpec:
				p.localTypes = append(p.localTypes, sp)
			}
		}
	case *ast.ReturnStmt:
		r := p.returned(s)
		if p.inClosure && p.wrapReturn == "" {
			p.line("return " + r)
			return
		}
		p.line(strings.TrimSpace("return " + r))
	case *ast.BlockStmt:
		p.line("{")
		p.nested(s.List, s.Rbrace)
		p.line("}")
	case *ast.IfStmt:
		p.ifStmt(s, "")
	case *ast.ForStmt:
		p.forStmt(s)
	case *ast.RangeStmt:
		p.rangeStmt(s)
	case *ast.SwitchStmt:
		p.switchStmt(s)
	case *ast.TypeSwitchStmt:
		p.typeSwitch(s)
	case *ast.BranchStmt:
		switch s.Tok {
		case token.CONTINUE:
			if s.Label != nil {
				p.line("TODO_continue_" + s.Label.Name)
				return
			}
			if n := len(p.posts); n > 0 && p.posts[n-1] != "" {
				for _, l := range strings.Split(p.posts[n-1], "\n") {
					p.line(l)
				}
			}
			p.line("continue")
		case token.BREAK:
			if s.Label != nil {
				p.line("TODO_break_" + s.Label.Name)
				return
			}
			if p.inSwitch > 0 {
				p.line("TODO_break_switch")
				return
			}
			p.line("break")
		default:
			p.line("TODO_" + s.Tok.String())
		}
	case *ast.LabeledStmt:
		p.line("// TODO label " + s.Label.Name)
		p.stmt(s.Stmt)
	case *ast.EmptyStmt:
	case *ast.DeferStmt:
		p.line("TODO_defer(" + p.str(s.Call) + ")")
	default:
		p.line(fmt.Sprintf("TODO_%T", s))
	}
}

func (p *printer) localConst(n *ast.Ident) {
	o := p.f.info().Defs[n].(*types.Const)
	k := p.consts.kind(o)
	t := types.Typ[types.Int]
	if k == "f64" {
		t = types.Typ[types.Float64]
	}
	ty := types.Type(t)
	if isString(o.Type()) {
		ty = types.Typ[types.String]
	} else if b, ok := under(o.Type()).(*types.Basic); ok && b.Info()&types.IsUntyped == 0 {
		ty = o.Type()
	}
	p.line("let " + upperSnake(o.Name()) + ": " + p.typ(ty) + " = " + p.constText(o.Val(), ty, n).s)
}

// ifStmt writes an if; pre is what stands before its "if", as in "} else ".
func (p *printer) ifStmt(s *ast.IfStmt, pre string) {
	info := p.f.info()
	cond := ""
	if s.Init != nil {
		if a, ok := s.Init.(*ast.AssignStmt); ok && a.Tok == token.DEFINE && len(a.Lhs) == 2 && len(a.Rhs) == 1 {
			cond = p.ifLookup(a, s.Cond)
		}
		if cond == "" {
			if pre != "" {
				p.line(pre + "{")
				p.indent++
				p.stmt(s.Init)
				c := *s
				c.Init = nil
				p.ifStmt(&c, "")
				p.indent--
				p.line("}")
				return
			}
			if p.wouldShadow(s) {
				p.line("{")
				p.indent++
				p.stmt(s.Init)
				c := *s
				c.Init = nil
				p.ifStmt(&c, "")
				p.indent--
				p.line("}")
				return
			}
			p.stmt(s.Init)
		}
	}
	if cond == "" {
		cond = p.str(s.Cond)
	}
	_ = info
	p.line(pre + "if " + cond + " {")
	p.nested(s.Body.List, s.Body.Rbrace)
	switch e := s.Else.(type) {
	case nil:
		p.line("}")
	case *ast.BlockStmt:
		p.line("} else {")
		p.nested(e.List, e.Rbrace)
		p.line("}")
	case *ast.IfStmt:
		p.ifStmt(e, "} else ")
	}
}

// wouldShadow reports whether a name an if declares is also a name used after it.
func (p *printer) wouldShadow(s *ast.IfStmt) bool {
	a, ok := s.Init.(*ast.AssignStmt)
	if !ok || a.Tok != token.DEFINE {
		return false
	}
	names := map[string]bool{}
	for _, l := range a.Lhs {
		if id, ok := l.(*ast.Ident); ok && p.f.info().Defs[id] != nil {
			names[id.Name] = true
		}
	}
	clash := false
	ast.Inspect(p.f.body(), func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && names[id.Name] {
			if v, isVar := p.f.info().Uses[id].(*types.Var); isVar && !v.IsField() && v.Pos() < s.Pos() && id.Pos() > s.Pos() {
				clash = true
			}
		}
		return true
	})
	return clash
}

// ifLookup writes `if v, ok := m[k]; ok && ...` as a pattern.
func (p *printer) ifLookup(a *ast.AssignStmt, cond ast.Expr) string {
	info := p.f.info()
	okID, _ := a.Lhs[1].(*ast.Ident)
	vID, _ := a.Lhs[0].(*ast.Ident)
	if okID == nil || vID == nil || okID.Name == "_" {
		return ""
	}
	okVar := info.Defs[okID]
	var opt string
	if o, _, ok := p.lookup(a.Rhs[0]); ok {
		opt = o
	} else if ta, ok := ast.Unparen(a.Rhs[0]).(*ast.TypeAssertExpr); ok && ta.Type != nil {
		t := info.TypeOf(ta.Type)
		switch {
		case isString(t):
			opt = p.pst(ta.X) + ".as_str()"
		case isFloat(t):
			opt = p.pst(ta.X) + ".as_num()"
		case namedPath(t) == module+"internal/jsobj.Object":
			opt = p.pst(ta.X) + ".as_object()"
		default:
			return ""
		}
	} else {
		return ""
	}
	isOK := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && info.Uses[id] == okVar
	}
	uses := 0
	ast.Inspect(cond, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && info.Uses[id] == okVar {
			uses++
		}
		return true
	})
	if uses != 1 {
		return ""
	}
	pat := opt + " is .Some(" + snake(vID.Name) + ")"
	has := opt + ".is_some()"
	if vID.Name == "_" {
		if _, _, isLook := p.lookup(a.Rhs[0]); isLook {
			has = p.contains(a.Rhs[0])
		}
		pat = has
	}
	if isOK(cond) {
		return pat
	}
	if u, ok := ast.Unparen(cond).(*ast.UnaryExpr); ok && u.Op == token.NOT && isOK(u.X) && vID.Name == "_" {
		return "!" + has
	}
	if b, ok := ast.Unparen(cond).(*ast.BinaryExpr); ok && b.Op == token.LAND && isOK(b.X) {
		return pat + " && " + p.expr(b.Y).at(land+1)
	}
	return ""
}

func (p *printer) loop(head string, body []ast.Stmt, end token.Pos, before, after string) {
	p.line(head + " {")
	p.indent++
	if before != "" {
		for _, l := range strings.Split(before, "\n") {
			p.line(l)
		}
	}
	p.posts = append(p.posts, after)
	was := p.inSwitch
	p.inSwitch = 0
	p.block(body, false)
	p.flush(end)
	p.inSwitch = was
	p.posts = p.posts[:len(p.posts)-1]
	if after != "" && !endsAway(body) {
		for _, l := range strings.Split(after, "\n") {
			p.line(l)
		}
	}
	p.indent--
	p.line("}")
}

func endsAway(body []ast.Stmt) bool {
	if len(body) == 0 {
		return false
	}
	switch s := body[len(body)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return s.Tok == token.CONTINUE || s.Tok == token.BREAK
	}
	return false
}

func (p *printer) changedIn(n ast.Node, v *types.Var) bool {
	info := p.f.info()
	changed := false
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				if p.world.root(p.f, l) == v && (n.Tok != token.DEFINE || info.Defs[identOf(l)] == nil) {
					changed = true
				}
			}
		case *ast.IncDecStmt:
			if p.world.root(p.f, n.X) == v {
				changed = true
			}
		case *ast.CallExpr:
			if sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok {
				if o := info.Uses[sel.Sel]; o != nil && o.Pkg() != nil {
					if o.Pkg().Path() == "slices" && (strings.HasPrefix(o.Name(), "Sort") || o.Name() == "Reverse") && p.world.root(p.f, n.Args[0]) == v {
						changed = true
					}
					if o.Pkg().Path() == "strings" && builderMutators[o.Name()] && isBuilder(info.TypeOf(sel.X)) && p.world.root(p.f, sel.X) == v {
						changed = true
					}
				}
			}
			if id := identOf(n.Fun); id != nil && (id.Name == "copy" || id.Name == "delete") {
				if _, isB := info.Uses[id].(*types.Builtin); isB && p.world.root(p.f, n.Args[0]) == v {
					changed = true
				}
			}
			if c := p.world.callee(info, n); c != nil {
				for _, q := range c.captures {
					if q == v && (c.mut[q] || c.assigned[q]) {
						changed = true
					}
				}
				if c.recv != nil && c.mut[c.recv] {
					if sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok && p.world.root(p.f, sel.X) == v {
						changed = true
					}
				}
				for i, a := range n.Args {
					if i < len(c.params) && c.mut[c.params[i]] && p.world.root(p.f, a) == v {
						changed = true
					}
				}
			}
		}
		return !changed
	})
	return changed
}

func identOf(e ast.Expr) *ast.Ident {
	id, _ := ast.Unparen(e).(*ast.Ident)
	return id
}

func (p *printer) steady(body ast.Node, e ast.Expr) bool {
	ok := true
	ast.Inspect(e, func(n ast.Node) bool {
		if id, isID := n.(*ast.Ident); isID {
			if v, isVar := p.f.info().Uses[id].(*types.Var); isVar && !v.IsField() && p.changedIn(body, v) {
				ok = false
			}
		}
		if c, isCall := n.(*ast.CallExpr); isCall {
			if id := identOf(c.Fun); id == nil || id.Name != "len" && id.Name != "min" && id.Name != "max" {
				ok = false
			}
		}
		return true
	})
	return ok
}

// onlyIndexes reports whether v is used in the body as an index and nothing else.
func (p *printer) onlyIndexes(body ast.Node, v *types.Var) bool {
	info := p.f.info()
	total, asIndex := 0, 0
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if info.Uses[n] == v {
				total++
			}
			if c := p.world.fns[info.Uses[n]]; c != nil {
				for _, q := range c.captures {
					if q == v {
						total++
					}
				}
			}
		case *ast.IndexExpr:
			if objOf(info, n.Index) == v {
				if _, isMap := under(info.TypeOf(n.X)).(*types.Map); !isMap {
					asIndex++
				}
			}
		}
		return true
	})
	// Aliases built on v are written out where they are used, still as indexes.
	return total == asIndex
}

func (p *printer) forStmt(s *ast.ForStmt) {
	info := p.f.info()
	if s.Init == nil && s.Post == nil {
		if s.Cond == nil {
			p.loop("loop", s.Body.List, s.Body.Rbrace, "", "")
			return
		}
		p.loop("while "+p.str(s.Cond), s.Body.List, s.Body.Rbrace, "", "")
		return
	}
	// for i := a; i < b; i++ with i left alone is a range.
	if a, ok := s.Init.(*ast.AssignStmt); ok && a.Tok == token.DEFINE && len(a.Lhs) == 1 && s.Cond != nil && s.Post != nil {
		v := objOf(info, a.Lhs[0])
		c, isCmp := s.Cond.(*ast.BinaryExpr)
		inc, isInc := s.Post.(*ast.IncDecStmt)
		if v != nil && isCmp && isInc && inc.Tok == token.INC && objOf(info, inc.X) == v && objOf(info, c.X) == v &&
			(c.Op == token.LSS || c.Op == token.LEQ) && !p.changedIn(s.Body, v) && p.steady(s.Body, c.Y) && isInt(v.Type()) && !usesVar(info, c.Y, v) {
			op := ".."
			if c.Op == token.LEQ {
				op = "..="
			}
			lo, hi := p.expr(a.Rhs[0]).at(add), p.expr(c.Y).at(add)
			if p.onlyIndexes(s.Body, v) {
				p.unsigned[v] = true
				lo, hi = p.index(a.Rhs[0]), p.unsignedBound(c.Y)
			}
			if !p.unsigned[v] && info.Types[a.Rhs[0]].Value != nil && info.Types[c.Y].Value != nil {
				lo += "i64"
			}
			p.loop("for "+p.localName(v)+" in "+lo+op+hi, s.Body.List, s.Body.Rbrace, "", "")
			return
		}
	}
	if s.Init != nil {
		p.stmt(s.Init)
	}
	after := ""
	if s.Post != nil {
		sub := *p
		sub.b = strings.Builder{}
		sub.indent = 0
		sub.stmt(s.Post)
		after = strings.TrimSuffix(sub.b.String(), "\n")
	}
	head := "loop"
	if s.Cond != nil {
		head = "while " + p.str(s.Cond)
	}
	p.loop(head, s.Body.List, s.Body.Rbrace, "", after)
}

// unsignedBound is a bound of an unsigned range.
func (p *printer) unsignedBound(e ast.Expr) string {
	s := p.index(e)
	return strings.TrimSuffix(s, ".to_i64().to_u64()") + map[bool]string{true: "", false: ""}[true]
}

func (p *printer) rangeStmt(s *ast.RangeStmt) {
	info := p.f.info()
	t := info.TypeOf(s.X)
	key, val := objOf(info, orBlank(s.Key)), objOf(info, orBlank(s.Value))
	if identOf(orBlank(s.Key)).Name == "_" {
		key = nil
	}
	if identOf(orBlank(s.Value)).Name == "_" {
		val = nil
	}
	name := func(v *types.Var) string {
		if v == nil {
			return "_"
		}
		return p.localName(v)
	}
	copied := func(v *types.Var) string {
		// A value changed in the body is a copy of its own.
		if v != nil && p.assigned(v) && !p.substitute(p.f, v) {
			return "let " + name(v) + " = " + name(v) + map[bool]string{true: "", false: ".clone()"}[isCopy(v.Type())]
		}
		return ""
	}
	if isInt(t) {
		hi := p.expr(s.X).at(add)
		if key != nil && p.onlyIndexes(s.Body, key) {
			p.unsigned[key] = true
			hi = p.unsignedBound(s.X)
		}
		zero := "0"
		if key != nil && !p.unsigned[key] && info.Types[s.X].Value != nil {
			zero = "0i64"
		}
		p.loop("for "+name(key)+" in "+zero+".."+hi, s.Body.List, s.Body.Rbrace, copied(key), "")
		return
	}
	if isString(t) {
		if val == nil {
			p.line("TODO_range_string")
		}
		pre := "let " + name(val) + " = " + name(val) + ".to_i64()"
		if key != nil {
			p.line("TODO_range_string_index")
		}
		p.loop("for "+name(val)+" in "+p.pst(s.X)+".chars()", s.Body.List, s.Body.Rbrace, pre, "")
		return
	}
	switch under(t).(type) {
	case *types.Slice, *types.Array, *types.Pointer:
		if key == nil {
			pre := copied(val)
			head := "for " + name(val) + " in " + p.str(s.X)
			if val != nil && refLike(val.Type()) && p.f.mut[val] {
				head = "for " + name(val) + " in mut " + p.str(s.X)
				pre = ""
			}
			if r := p.world.root(p.f, s.X); r != nil && !strings.HasPrefix(head, "for "+name(val)+" in mut ") && isPlace(s.X) && p.changedIn(s.Body, r) {
				head += ".clone()"
			}
			p.loop(head, s.Body.List, s.Body.Rbrace, pre, "")
			return
		}
		hi := p.pst(s.X) + ".len().to_i64()"
		if p.onlyIndexes(s.Body, key) {
			p.unsigned[key] = true
			hi = p.pst(s.X) + ".len()"
		}
		pre := ""
		if val != nil && !p.substitute(p.f, val) {
			ix := &ast.IndexExpr{X: s.X, Index: s.Key}
			pre = "let " + name(val) + " = " + p.pst(s.X) + "[" + p.index(ix.Index) + "]"
			if (p.assigned(val) || isString(val.Type())) && !isCopy(val.Type()) {
				pre += ".clone()"
			}
		}
		p.loop("for "+name(key)+" in 0.."+hi, s.Body.List, s.Body.Rbrace, pre, "")
		return
	case *types.Signature:
		if c, ok := ast.Unparen(s.X).(*ast.CallExpr); ok {
			if sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr); ok && (sel.Sel.Name == "All" || sel.Sel.Name == "Keys") {
				m := p.pst(sel.X)
				pre := []string{}
				isSet := strings.HasPrefix(p.typ(info.TypeOf(sel.X)), "Set<")
				view := m + ".keys_view()"
				if isSet {
					view = m + ".items_view()"
				}
				if val == nil {
					p.loop("for "+name(key)+" in "+view, s.Body.List, s.Body.Rbrace, copied(key), "")
					return
				}
				if key == nil {
					p.loop("for "+name(val)+" in "+m+".values_view()", s.Body.List, s.Body.Rbrace, copied(val), "")
					return
				}
				if key != nil {
					pre = append(pre, "let "+name(key)+" = "+view+"[at]")
				}
				if val != nil {
					pre = append(pre, "let "+name(val)+" = "+m+".values_view()[at]")
				}
				p.loop("for at in 0.."+m+".len()", s.Body.List, s.Body.Rbrace, strings.Join(pre, "\n"), "")
				return
			}
		}
	case *types.Map:
		p.line("// TODO range over a Go map: " + p.str(s.X))
	}
	p.loop("for TODO_"+name(key)+"_"+name(val)+" in "+p.str(s.X), s.Body.List, s.Body.Rbrace, "", "")
}

func orBlank(e ast.Expr) ast.Expr {
	if e == nil {
		return ast.NewIdent("_")
	}
	return e
}

func (p *printer) arm(head string, body []ast.Stmt, end token.Pos) {
	p.line(head + " {")
	p.inSwitch++
	p.nested(body, end)
	p.inSwitch--
}

func (p *printer) switchStmt(s *ast.SwitchStmt) {
	info := p.f.info()
	if s.Init != nil {
		p.stmt(s.Init)
	}
	var clauses []*ast.CaseClause
	var def *ast.CaseClause
	constant := s.Tag != nil
	named := false
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			def = cc
			continue
		}
		clauses = append(clauses, cc)
		for _, e := range cc.List {
			if info.Types[e].Value == nil {
				constant = false
			} else if isString(info.TypeOf(e)) && hasNamed(e) {
				named = true
			}
		}
	}
	end := func(cc *ast.CaseClause) token.Pos { return cc.End() }
	if constant && !named {
		p.line("match " + p.str(s.Tag) + " {")
		p.indent++
		for _, cc := range clauses {
			var pats []string
			for _, e := range cc.List {
				pats = append(pats, p.str(e))
			}
			p.flush(cc.Pos())
			p.arm(strings.Join(pats, " | ")+" =>", cc.Body, end(cc))
			p.line("}")
		}
		if def != nil {
			p.arm("_ =>", def.Body, end(def))
			p.line("}")
		} else {
			p.line("_ => {}")
		}
		p.indent--
		p.line("}")
		return
	}
	pre := ""
	for _, cc := range clauses {
		var tests []string
		for _, e := range cc.List {
			if s.Tag != nil {
				tests = append(tests, p.expr(s.Tag).at(eq+1)+" == "+p.expr(e).at(eq+1))
			} else if len(cc.List) > 1 {
				tests = append(tests, p.expr(e).at(lor))
			} else {
				tests = append(tests, p.str(e))
			}
		}
		p.arm(pre+"if "+strings.Join(tests, " || "), cc.Body, end(cc))
		pre = "} else "
	}
	if def != nil {
		if pre == "" {
			p.block(def.Body, false)
			return
		}
		p.arm("} else", def.Body, end(def))
	}
	p.line("}")
}

func (p *printer) typeSwitch(s *ast.TypeSwitchStmt) {
	info := p.f.info()
	var on ast.Expr
	name := "_"
	switch a := s.Assign.(type) {
	case *ast.AssignStmt:
		on = a.Rhs[0].(*ast.TypeAssertExpr).X
		name = snake(a.Lhs[0].(*ast.Ident).Name)
	case *ast.ExprStmt:
		on = a.X.(*ast.TypeAssertExpr).X
	}
	p.line("match " + p.str(on) + " {")
	p.indent++
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		var pats []string
		for _, e := range cc.List {
			t := info.TypeOf(e)
			switch {
			case info.Types[e].IsNil():
				pats = append(pats, ".Null")
			case isString(t):
				pats = append(pats, ".Str("+name+")")
			case isFloat(t):
				pats = append(pats, ".Num("+name+")")
			case namedPath(t) == module+"internal/jsobj.Object":
				pats = append(pats, ".Object("+name+")")
			default:
				if _, ok := under(t).(*types.Slice); ok {
					pats = append(pats, ".List("+name+")")
				} else if b, ok := under(t).(*types.Basic); ok && b.Kind() == types.Bool {
					pats = append(pats, ".Bool("+name+")")
				} else {
					pats = append(pats, "TODO_"+p.typ(t))
				}
			}
		}
		if cc.List == nil {
			pats = []string{"_"}
		}
		p.arm(strings.Join(pats, " | ")+" =>", cc.Body, cc.End())
		p.line("}")
	}
	p.indent--
	p.line("}")
}

// writtenThrough reports whether something v holds is changed, not just v itself.
func (p *printer) writtenThrough(v *types.Var) bool {
	info := p.f.info()
	written := false
	ast.Inspect(p.f.body(), func(n ast.Node) bool {
		var places []ast.Expr
		switch n := n.(type) {
		case *ast.AssignStmt:
			places = n.Lhs
		case *ast.IncDecStmt:
			places = []ast.Expr{n.X}
		}
		for _, e := range places {
			if ix, ok := ast.Unparen(e).(*ast.IndexExpr); ok && objOf(info, ix.X) == v {
				written = true
			}
		}
		return true
	})
	return written
}

// again writes a key that is read once more in the same statement.
func (p *printer) again(e ast.Expr) string {
	s := p.str(e)
	if isPlace(e) && !isCopy(p.typeOf(e)) && p.f.info().Types[e].Value == nil {
		return s + ".clone()"
	}
	return s
}

// changedUnder reports whether what a borrowing local reads is changed while it is in use.
func (p *printer) changedUnder(v *types.Var, rhs ast.Expr) bool {
	root := p.world.root(p.f, rhs)
	if root == nil || v == nil || isCopy(v.Type()) {
		return false
	}
	info := p.f.info()
	last := rhs.End()
	ast.Inspect(p.f.body(), func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && info.Uses[id] == v && id.Pos() > last {
			last = id.Pos()
		}
		return true
	})
	changed := false
	ast.Inspect(p.f.body(), func(n ast.Node) bool {
		s, ok := n.(ast.Stmt)
		if !ok || s.Pos() <= rhs.End() || s.Pos() > last {
			return true
		}
		switch s.(type) {
		case *ast.AssignStmt, *ast.IncDecStmt, *ast.ExprStmt:
			if p.changedIn(s, root) {
				changed = true
			}
		}
		return true
	})
	return changed
}

// hoistReads takes out of a call the arguments that read what another argument lends to be
// changed.
func (p *printer) hoistReads(c *ast.CallExpr) {
	info := p.f.info()
	f := p.world.callee(info, c)
	if f == nil {
		return
	}
	for i, a := range c.Args {
		if i >= len(f.params) || !(refLike(f.params[i].Type()) && f.mut[f.params[i]]) {
			continue
		}
		v := p.world.root(p.f, a)
		if v == nil {
			continue
		}
		for j, b := range c.Args {
			if j == i || j >= len(f.params) || isPlace(b) || !usesVar(info, b, v) || info.Types[b].Value != nil {
				continue
			}
			name := snake(f.params[j].Name()) + "_arg"
			p.line("let " + name + " = " + p.own(b))
			if p.stand == nil {
				p.stand = map[ast.Expr]string{}
			}
			p.stand[ast.Unparen(b)] = name
		}
	}
}

// closureOf is the closure a statement does nothing but define.
func (p *printer) closureOf(s ast.Stmt) *fn {
	a, ok := s.(*ast.AssignStmt)
	if !ok || len(a.Lhs) != 1 || p.f == nil || p.f.closures == nil {
		return nil
	}
	return p.f.closures[objOf(p.f.info(), a.Lhs[0])]
}

// objOfAny is what a name or a qualified name refers to.
func objOfAny(info *types.Info, e ast.Expr) types.Object {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return info.Uses[x]
	case *ast.SelectorExpr:
		return info.Uses[x.Sel]
	}
	return nil
}
