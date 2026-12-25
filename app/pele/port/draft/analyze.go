package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// fn is a declared function, or a closure held in a local variable, which Blood needs as a
// function of its own taking what it captures.
type fn struct {
	pkg      *packages.Package
	decl     *ast.FuncDecl
	lit      *ast.FuncLit
	outer    *fn
	name     string // for a closure
	params   []*types.Var
	recv     *types.Var
	captures []*types.Var
	throws   bool
	mut      map[*types.Var]bool
	assigned map[*types.Var]bool // reassigned as a whole
	alias    map[*types.Var]ast.Expr
	closures map[*types.Var]*fn
	results  *types.Tuple
	// indexes an alias depends on that may change under it, kept in a local of their own
	hoisted map[*types.Var][]hoist
	// the locals its closures share, when they are kept in a struct of their own
	state map[*types.Var]bool
	stand map[ast.Expr]string
}

type hoist struct {
	name string
	expr ast.Expr
}

func (f *fn) body() *ast.BlockStmt {
	if f.lit != nil {
		return f.lit.Body
	}
	return f.decl.Body
}

func (f *fn) info() *types.Info { return f.pkg.TypesInfo }

type world struct {
	// keys are the types some map has as its key.
	keys  map[string]bool
	fns   map[types.Object]*fn
	order []*fn
}

func under(t types.Type) types.Type {
	if t == nil {
		return types.Typ[types.Invalid]
	}
	return t.Underlying()
}

func isPtr(t types.Type) bool { _, ok := under(t).(*types.Pointer); return ok }

func elemOf(t types.Type) types.Type {
	if p, ok := under(t).(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// refLike reports whether a copy of a value of the type shares what it holds.
func refLike(t types.Type) bool {
	switch under(t).(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	}
	return false
}

func namedPath(t types.Type) string {
	if n, ok := types.Unalias(elemOf(t)).(*types.Named); ok && n.Obj().Pkg() != nil {
		return n.Obj().Pkg().Path() + "." + n.Obj().Name()
	}
	return ""
}

func objOf(info *types.Info, e ast.Expr) *types.Var {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := info.ObjectOf(id).(*types.Var)
	return v
}

func collect(pkgs []*packages.Package) *world {
	w := &world{fns: map[types.Object]*fn{}}
	for _, p := range pkgs {
		for _, file := range p.Syntax {
			for _, d := range file.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				obj := p.TypesInfo.Defs[fd.Name].(*types.Func)
				sig := obj.Type().(*types.Signature)
				f := newFn(p, sig)
				f.decl = fd
				f.recv = sig.Recv()
				w.fns[obj.Origin()] = f
				w.order = append(w.order, f)
				w.closures(f)
			}
		}
	}
	return w
}

func (f *fn) top() *fn {
	for f.outer != nil {
		f = f.outer
	}
	return f
}

// share decides whether the locals that f's closures capture go into a struct.
func (w *world) share(f *fn) {
	var all []*fn
	var walk func(*fn)
	walk = func(g *fn) {
		for _, c := range g.closures {
			all = append(all, c)
			walk(c)
		}
	}
	walk(f)
	if len(all) < 4 {
		return
	}
	loopVars := map[*types.Var]bool{}
	note := func(g *fn, s ast.Stmt) {
		if a, ok := s.(*ast.AssignStmt); ok && a.Tok == token.DEFINE {
			for _, l := range a.Lhs {
				if v := objOf(g.info(), l); v != nil {
					loopVars[v] = true
				}
			}
		}
	}
	ast.Inspect(f.body(), func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ForStmt:
			note(f, n.Init)
		case *ast.IfStmt:
			note(f, n.Init)
		case *ast.SwitchStmt:
			note(f, n.Init)
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if e != nil {
					if v := objOf(f.info(), e); v != nil {
						loopVars[v] = true
					}
				}
			}
		}
		return true
	})
	isParam := map[*types.Var]bool{}
	for _, g := range append(all, f) {
		for _, q := range g.params {
			isParam[q] = true
		}
		if g.recv != nil {
			isParam[g.recv] = true
		}
	}
	state := map[*types.Var]bool{}
	mutable := 0
	for _, c := range all {
		for _, v := range c.captures {
			if isParam[v] || loopVars[v] || state[v] || f.alias[v] != nil {
				continue
			}
			changes := f.mut[v] || f.assigned[v]
			for _, d := range all {
				changes = changes || d.mut[v] || d.assigned[v]
			}
			if !changes && !isCopy(v.Type()) {
				continue
			}
			state[v] = true
			if changes {
				mutable++
			}
		}
	}
	if mutable < 2 {
		return
	}
	f.state = state
}

func (f *fn) usesState(c *fn) (uses, changes bool) {
	t := f.top()
	for _, v := range c.captures {
		if t.state[v] {
			uses = true
			changes = changes || c.mut[v] || c.assigned[v]
		}
	}
	return
}

func newFn(p *packages.Package, sig *types.Signature) *fn {
	f := &fn{pkg: p, mut: map[*types.Var]bool{}, assigned: map[*types.Var]bool{}, alias: map[*types.Var]ast.Expr{},
		closures: map[*types.Var]*fn{}, results: sig.Results(), hoisted: map[*types.Var][]hoist{}, stand: map[ast.Expr]string{}}
	for i := 0; i < sig.Params().Len(); i++ {
		f.params = append(f.params, sig.Params().At(i))
	}
	return f
}

// closures finds the closures f keeps in variables, and what each captures.
func (w *world) closures(f *fn) {
	info := f.info()
	visit := func(v *types.Var, lit *ast.FuncLit) {
		if v == nil || f.closures[v] != nil {
			return
		}
		c := newFn(f.pkg, info.TypeOf(lit).(*types.Signature))
		c.lit, c.outer, c.name = lit, f, v.Name()
		f.closures[v] = c
		w.fns[v] = c
		w.order = append(w.order, c)
	}
	ast.Inspect(f.body(), func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, r := range n.Rhs {
				if lit, ok := ast.Unparen(r).(*ast.FuncLit); ok && len(n.Lhs) == len(n.Rhs) {
					visit(objOf(info, n.Lhs[i]), lit)
				}
			}
		case *ast.ValueSpec:
			for i, r := range n.Values {
				if lit, ok := ast.Unparen(r).(*ast.FuncLit); ok {
					visit(objOf(info, n.Names[i]), lit)
				}
			}
		case *ast.FuncLit:
			return false
		}
		return true
	})
	for _, c := range f.closures {
		w.closures(c)
	}
}

// capture finds the outer locals a closure uses, those of closures it calls included.
func (w *world) capture() {
	for changed := true; changed; {
		changed = false
		for _, f := range w.order {
			if f.lit == nil {
				continue
			}
			have := map[*types.Var]bool{}
			for _, v := range f.captures {
				have[v] = true
			}
			add := func(v *types.Var) {
				if v == nil || have[v] || v.IsField() || v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
					return
				}
				if v.Pos() >= f.lit.Pos() && v.Pos() < f.lit.End() || w.fns[v] != nil {
					return
				}
				have[v] = true
				f.captures = append(f.captures, v)
				changed = true
			}
			ast.Inspect(f.lit.Body, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				v, _ := f.info().Uses[id].(*types.Var)
				if v == nil {
					return true
				}
				if c := w.fns[v]; c != nil {
					for _, x := range c.captures {
						add(x)
					}
					return true
				}
				add(v)
				return true
			})
		}
	}
}

// callee is the declared function or local closure a call runs, or nil.
func (w *world) callee(info *types.Info, call *ast.CallExpr) *fn {
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		if o := info.Uses[fun]; o != nil {
			if f, ok := o.(*types.Func); ok {
				o = f.Origin()
			}
			return w.fns[o]
		}
	case *ast.SelectorExpr:
		if f, ok := info.Uses[fun.Sel].(*types.Func); ok {
			return w.fns[f.Origin()]
		}
	case *ast.IndexExpr:
		if id, ok := fun.X.(*ast.Ident); ok {
			if f, ok := info.Uses[id].(*types.Func); ok {
				return w.fns[f.Origin()]
			}
		}
	}
	return nil
}

// root is the variable a place expression starts at, looking through aliases.
func (w *world) root(f *fn, e ast.Expr) *types.Var {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			v, _ := f.info().ObjectOf(x).(*types.Var)
			if v == nil {
				return nil
			}
			for g := f; g != nil; g = g.outer {
				for _, q := range g.captures {
					if q == v {
						return v
					}
				}
				if a, ok := g.alias[v]; ok {
					return w.root(g, a)
				}
			}
			return v
		case *ast.SelectorExpr:
			if _, isPkg := f.info().Uses[x.Sel].(*types.Var); !isPkg {
				return nil
			}
			if id, ok := x.X.(*ast.Ident); ok {
				if _, isPkg := f.info().Uses[id].(*types.PkgName); isPkg {
					return nil
				}
			}
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.UnaryExpr:
			if x.Op != token.AND {
				return nil
			}
			e = x.X
		default:
			return nil
		}
	}
}

func isPlace(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return x.Name != "nil" && x.Name != "true" && x.Name != "false"
	case *ast.SelectorExpr:
		return true
	case *ast.IndexExpr:
		return isPlace(x.X)
	case *ast.StarExpr:
		return isPlace(x.X)
	case *ast.UnaryExpr:
		return x.Op == token.AND && isPlace(x.X)
	}
	return false
}

// aliases finds locals that stand for a place holding something they share: e := &edges[i].
func (w *world) aliases(f *fn) {
	info := f.info()
	own := func(n ast.Node) bool {
		for _, c := range f.closures {
			if ast.Node(c.lit) == n {
				return true
			}
		}
		return false
	}
	ast.Inspect(f.body(), func(n ast.Node) bool {
		if own(n) {
			return false
		}
		a, ok := n.(*ast.AssignStmt)
		if !ok || a.Tok != token.DEFINE || len(a.Lhs) != len(a.Rhs) {
			return true
		}
		for i, r := range a.Rhs {
			v := objOf(info, a.Lhs[i])
			if v == nil || !isPlace(r) || !refLike(v.Type()) {
				continue
			}
			if ix, ok := ast.Unparen(r).(*ast.IndexExpr); ok {
				if _, isMap := under(info.TypeOf(ix.X)).(*types.Map); isMap {
					continue
				}
			}
			if id, ok := ast.Unparen(r).(*ast.Ident); ok && info.Uses[id] != nil {
				if _, isVar := info.Uses[id].(*types.Var); !isVar {
					continue
				}
			}
			f.alias[v] = w.steadied(f, v, r)
		}
		return true
	})
	// A ranged pointer element stands for its place in the slice.
	ast.Inspect(f.body(), func(n ast.Node) bool {
		if own(n) {
			return false
		}
		r, ok := n.(*ast.RangeStmt)
		if !ok || r.Value == nil || r.Key == nil {
			return true
		}
		v := objOf(info, r.Value)
		k, kok := r.Key.(*ast.Ident)
		if v == nil || !kok || k.Name == "_" || !isPlace(r.X) || !refLike(v.Type()) {
			return true
		}
		if _, isSlice := under(info.TypeOf(r.X)).(*types.Slice); isSlice {
			f.alias[v] = &ast.IndexExpr{X: r.X, Index: k}
		}
		return true
	})
}

// steadied replaces the indexes in a place that may change while the alias v is in use.
func (w *world) steadied(f *fn, v *types.Var, e ast.Expr) ast.Expr {
	info := f.info()
	switch x := ast.Unparen(e).(type) {
	case *ast.UnaryExpr:
		return &ast.UnaryExpr{OpPos: x.OpPos, Op: x.Op, X: w.steadied(f, v, x.X)}
	case *ast.SelectorExpr:
		in := w.steadied(f, v, x.X)
		if in == x.X {
			return x
		}
		out := &ast.SelectorExpr{X: in, Sel: x.Sel}
		info.Types[out] = info.Types[x]
		if s := info.Selections[x]; s != nil {
			info.Selections[out] = s
		}
		return out
	case *ast.IndexExpr:
		in := w.steadied(f, v, x.X)
		ix := x.Index
		if info.Types[ix].Value == nil && !steadyIndex(f, ix) {
			id := ast.NewIdent(v.Name() + "At")
			for _, h := range f.hoisted[v] {
				if h.name == id.Name {
					id.Name += "2"
				}
			}
			f.hoisted[v] = append(f.hoisted[v], hoist{id.Name, ix})
			f.stand[id] = snake(id.Name)
			ix = id
		}
		if in == x.X && ix == x.Index {
			return x
		}
		out := &ast.IndexExpr{X: in, Lbrack: x.Lbrack, Index: ix}
		info.Types[out] = info.Types[x]
		return out
	}
	return e
}

// steadyIndex reports whether an index is a variable that changes only as a loop steps.
func steadyIndex(f *fn, e ast.Expr) bool {
	v := objOf(f.info(), e)
	if v == nil {
		return false
	}
	steady := true
	var inPost []ast.Stmt
	ast.Inspect(f.body(), func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ForStmt:
			if n.Post != nil {
				inPost = append(inPost, n.Post)
			}
		case *ast.AssignStmt:
			for _, p := range inPost {
				if ast.Stmt(n) == p {
					return true
				}
			}
			for _, l := range n.Lhs {
				if objOf(f.info(), l) == v && f.info().Defs[identOf(l)] == nil {
					steady = false
				}
			}
		case *ast.IncDecStmt:
			for _, p := range inPost {
				if ast.Stmt(n) == p {
					return true
				}
			}
			if objOf(f.info(), n.X) == v {
				steady = false
			}
		}
		return true
	})
	return steady
}

var builderMutators = map[string]bool{"WriteString": true, "WriteByte": true, "WriteRune": true, "Reset": true, "Grow": true, "Write": true}

// pass records what f changes and whether it can fail, and reports whether it learned anything.
func (w *world) pass(f *fn) bool {
	info := f.info()
	learned := false
	mark := func(m map[*types.Var]bool, v *types.Var) {
		if v != nil && !m[v] {
			m[v] = true
			learned = true
		}
	}
	throw := func() {
		if !f.throws {
			f.throws = true
			learned = true
		}
	}
	lvalue := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			v, _ := info.ObjectOf(id).(*types.Var)
			mark(f.assigned, v)
			return
		}
		mark(f.mut, w.root(f, e))
	}
	ast.Inspect(f.body(), func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			// A closure in a variable is a function of its own; what it changes comes back
			// through its captures at its calls.
			for _, c := range f.closures {
				if c.lit == n {
					return false
				}
			}
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				for _, l := range n.Lhs {
					lvalue(l)
				}
			} else {
				for _, l := range n.Lhs {
					if id, ok := l.(*ast.Ident); ok && info.Defs[id] == nil && id.Name != "_" {
						lvalue(l)
					}
				}
			}
		case *ast.IncDecStmt:
			lvalue(n.X)
		case *ast.CallExpr:
			if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
				if _, isB := info.Uses[id].(*types.Builtin); isB && (id.Name == "copy" || id.Name == "delete" || id.Name == "clear") {
					mark(f.mut, w.root(f, n.Args[0]))
				} else if isB && id.Name == "panic" {
					throw()
				}
			}
			if sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok {
				if o := info.Uses[sel.Sel]; o != nil && o.Pkg() != nil {
					if o.Pkg().Path() == "slices" && (strings.HasPrefix(o.Name(), "Sort") || o.Name() == "Reverse") {
						mark(f.mut, w.root(f, n.Args[0]))
					}
					if o.Pkg().Path() == "strings" && builderMutators[o.Name()] && namedPath(info.TypeOf(sel.X)) == "strings.Builder" {
						mark(f.mut, w.root(f, sel.X))
					}
					if strings.HasSuffix(o.Pkg().Path(), "/perr") && strings.HasPrefix(o.Name(), "Throw") {
						throw()
					}
				}
			}
			if w.passesThrower(info, n) {
				throw()
			}
			c := w.callee(info, n)
			if c == nil {
				return true
			}
			if c.throws {
				throw()
			}
			for i, a := range n.Args {
				if i < len(c.params) && (c.mut[c.params[i]] && refLike(c.params[i].Type())) {
					mark(f.mut, w.root(f, a))
				}
			}
			if c.recv != nil && c.mut[c.recv] && isPtr(c.recv.Type()) {
				if sel, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr); ok {
					mark(f.mut, w.root(f, sel.X))
				}
			}
			for _, v := range c.captures {
				if c.mut[v] || c.assigned[v] {
					target := v
					held := false
					for _, q := range f.captures {
						held = held || q == v
					}
					if a, ok := f.alias[v]; ok && !held {
						target = w.root(f, a)
						mark(f.mut, v)
					}
					mark(f.mut, target)
				}
			}
		}
		return true
	})
	return learned
}

func analyze(pkgs []*packages.Package) *world {
	w := collect(pkgs)
	w.capture()
	for _, f := range w.order {
		w.aliases(f)
	}
	for again := true; again; {
		again = false
		for _, f := range w.order {
			if w.pass(f) {
				again = true
			}
		}
	}
	for _, f := range w.order {
		if f.decl != nil {
			w.share(f)
		}
	}
	return w
}
