package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"strconv"
	"strings"
)

// Precedence levels of Blood's operators; post is a postfix expression.
const (
	post   = 100
	unary  = 90
	mul    = 80
	add    = 70
	shiftP = 60
	band   = 55
	bxor   = 52
	bor    = 50
	rel    = 40
	eq     = 35
	land   = 20
	lor    = 10
	coal   = 5
	low    = 0
)

var opPrec = map[token.Token]int{
	token.MUL: mul, token.QUO: mul, token.REM: mul, token.ADD: add, token.SUB: add, token.SHL: shiftP, token.SHR: shiftP,
	token.AND: band, token.XOR: bxor, token.OR: bor, token.LSS: rel, token.LEQ: rel, token.GTR: rel, token.GEQ: rel,
	token.EQL: eq, token.NEQ: eq, token.LAND: land, token.LOR: lor, token.AND_NOT: band,
}

type out struct {
	s string
	p int
}

func (o out) at(min int) string {
	if o.p < min {
		return "(" + o.s + ")"
	}
	return o.s
}

func (p *printer) str(e ast.Expr) string { return p.expr(e).s }
func (p *printer) pst(e ast.Expr) string { return p.expr(e).at(post) }

func (p *printer) typeOf(e ast.Expr) types.Type { return p.f.info().TypeOf(e) }

func (p *printer) typ(t types.Type) string {
	switch namedPath(t) {
	case "strings.Builder":
		return "str"
	case module + "internal/jsobj.Object":
		return qualify(p.ns, module+"internal/jsobj", "Object")
	case module + "internal/diagrams/common.Src":
		return "Vec<u16>"
	case module + "internal/perr.Code":
		return qualify(p.ns, module+"internal/perr", "ErrorCode")
	case "context.Context":
		return "()"
	}
	if n, ok := types.Unalias(t).(*types.Named); ok && n.Obj().Pkg() != nil {
		if strings.HasSuffix(n.Obj().Pkg().Path(), "/omap") {
			k := p.typ(n.TypeArgs().At(0))
			if n.Obj().Name() == "Set" {
				return "Set<" + k + ">"
			}
			return "Map<" + k + ", " + p.typ(n.TypeArgs().At(1)) + ">"
		}
		if _, isStruct := under(t).(*types.Struct); !isStruct {
			if _, isAny := under(t).(*types.Interface); !isAny || n.Obj().Name() == "Measurer" {
				if n.Obj().Name() != "Measurer" {
					return p.typ(under(t))
				}
			}
		}
		name := camel(n.Obj().Name())
		if n.Obj().Parent() != nil && n.Obj().Parent() != n.Obj().Pkg().Scope() {
			return name
		}
		return qualify(p.ns, n.Obj().Pkg().Path(), name)
	}
	switch u := types.Unalias(t).(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Bool, types.UntypedBool:
			return "bool"
		case types.String, types.UntypedString:
			return "str"
		case types.Uint8:
			return "u8"
		case types.Uint16:
			return "u16"
		case types.Uint32:
			return "u32"
		case types.Uint64, types.Uint, types.Uintptr:
			return "u64"
		case types.Int8:
			return "i8"
		case types.Int16:
			return "i16"
		case types.Int32:
			if u.Name() == "rune" {
				return "i64"
			}
			return "i32"
		case types.Float64, types.UntypedFloat:
			return "f64"
		}
		return "i64"
	case *types.Pointer:
		if isNullable(t) {
			return "Option<" + p.typ(u.Elem()) + ">"
		}
		return p.typ(u.Elem())
	case *types.Slice:
		return "Vec<" + p.typ(u.Elem()) + ">"
	case *types.Array:
		return fmt.Sprintf("[%s; %d]", p.typ(u.Elem()), u.Len())
	case *types.Map:
		if b, ok := under(u.Elem()).(*types.Basic); ok && b.Kind() == types.Bool {
			return "Set<" + p.typ(u.Key()) + ">"
		}
		if s, ok := under(u.Elem()).(*types.Struct); ok && s.NumFields() == 0 {
			return "Set<" + p.typ(u.Key()) + ">"
		}
		return "Map<" + p.typ(u.Key()) + ", " + p.typ(u.Elem()) + ">"
	case *types.Interface:
		return qualify(p.ns, module+"internal/jsobj", "Value")
	case *types.TypeParam:
		return u.Obj().Name()
	case *types.Signature:
		var in []string
		for i := 0; i < u.Params().Len(); i++ {
			in = append(in, p.typ(u.Params().At(i).Type()))
		}
		s := "(" + strings.Join(in, ", ") + ")"
		if len(in) == 1 {
			s = in[0]
		}
		return s + " -> " + p.result(u.Results())
	case *types.Struct:
		return "TODO_struct"
	}
	return "TODO_type"
}

// fieldType is the type of a struct's field, where a function may be missing.
func (p *printer) fieldType(t types.Type) string {
	sig, ok := under(t).(*types.Signature)
	if !ok {
		return p.typ(t)
	}
	var in []string
	for i := 0; i < sig.Params().Len(); i++ {
		s := p.typ(sig.Params().At(i).Type())
		if ptr, isPtr := sig.Params().At(i).Type().(*types.Pointer); isPtr && !isNullable(ptr) {
			s = "mut " + s
		}
		in = append(in, s)
	}
	return "Option<fn(" + strings.Join(in, ", ") + ") -> " + p.result(sig.Results()) + ">"
}

func (p *printer) result(t *types.Tuple) string {
	switch t.Len() {
	case 0:
		return "()"
	case 1:
		return p.typ(t.At(0).Type())
	}
	var s []string
	for i := 0; i < t.Len(); i++ {
		s = append(s, p.typ(t.At(i).Type()))
	}
	return "(" + strings.Join(s, ", ") + ")"
}

func (p *printer) zero(t types.Type) string {
	if isBuilder(t) {
		return `""`
	}
	switch u := under(t).(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsBoolean != 0:
			return "false"
		case u.Info()&types.IsString != 0:
			return `""`
		case u.Info()&types.IsFloat != 0:
			return "0.0"
		}
		return "0"
	case *types.Slice:
		return "[]"
	case *types.Map:
		if isSetType(t) {
			return "Set.new()"
		}
		return "Map.new()"
	case *types.Array:
		return fmt.Sprintf("[%s; %d]", p.zero(u.Elem()), u.Len())
	case *types.Signature:
		return ".None"
	case *types.Interface:
		if n, ok := types.Unalias(t).(*types.Named); ok && n.Obj().Name() == "Measurer" {
			return ".Arial"
		}
		return ".Null"
	case *types.Pointer:
		if isNullable(t) {
			return ".None"
		}
		return p.zero(u.Elem())
	case *types.Struct:
		if n, ok := types.Unalias(t).(*types.Named); ok && n.Obj().Pkg() != nil && strings.HasSuffix(n.Obj().Pkg().Path(), "/omap") {
			return n.Obj().Name() + ".new()"
		}
		return p.typ(t) + " {}"
	}
	return "TODO_zero"
}

// needsNote reports whether a let of e has to name its type.
func needsNote(info *types.Info, e ast.Expr) bool {
	e = ast.Unparen(e)
	if tv := info.Types[e]; tv.Value != nil {
		return !isString(tv.Type) && under(tv.Type) != types.Typ[types.Bool] && under(tv.Type) != types.Typ[types.UntypedBool]
	}
	switch x := e.(type) {
	case *ast.CompositeLit:
		_, isStruct := under(info.TypeOf(x)).(*types.Struct)
		return !isStruct
	case *ast.CallExpr:
		if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok && id.Name == "make" {
			return true
		}
		return false
	}
	return false
}

func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	writeQuoted(&b, s)
	b.WriteByte('"')
	return b.String()
}

func writeQuoted(b *strings.Builder, s string) {
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '$':
			b.WriteString(`$$`)
		default:
			if r < 0x20 || r >= 0x7f && r <= 0xa0 || r == 0xad || r >= 0x2000 && r <= 0x200f || r == 0xfeff || r == 0x2028 || r == 0x2029 {
				fmt.Fprintf(b, `\u{%x}`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
}

func floatText(v float64) string {
	if math.IsInf(v, 1) {
		return "std.f64.INFINITY"
	}
	a := math.Abs(v)
	var s string
	if a != 0 && (a >= 1e15 || a < 1e-5) {
		s = strconv.FormatFloat(v, 'e', -1, 64)
	} else {
		s = strconv.FormatFloat(v, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
	}
	return s
}

func charText(v int64) (string, bool) {
	switch v {
	case '\n':
		return `'\n'`, true
	case '\r':
		return `'\r'`, true
	case '\t':
		return `'\t'`, true
	case '\'':
		return `'\''`, true
	case '\\':
		return `'\\'`, true
	}
	if v >= 32 && v < 127 {
		return "'" + string(rune(v)) + "'", true
	}
	return fmt.Sprintf("0x%x", v), false
}

func (p *printer) constText(v constant.Value, t types.Type, e ast.Expr) out {
	switch {
	case v.Kind() == constant.Bool:
		return out{fmt.Sprint(constant.BoolVal(v)), post}
	case v.Kind() == constant.String:
		return out{quote(constant.StringVal(v)), post}
	case isFloat(t) || !isInt(t) && v.Kind() == constant.Float:
		f, _ := constant.Float64Val(constant.ToFloat(v))
		s := floatText(f)
		if f < 0 {
			return out{s, unary}
		}
		return out{s, post}
	}
	iv := constant.ToInt(v)
	if lit, ok := ast.Unparen(e).(*ast.BasicLit); ok {
		if lit.Kind == token.CHAR {
			n, _ := constant.Int64Val(iv)
			s, _ := charText(n)
			return out{s, post}
		}
		if lit.Kind == token.INT && !strings.HasPrefix(lit.Value, "0b") && (len(lit.Value) == 1 || lit.Value[0] != '0' || lit.Value[1] == 'x') {
			return out{lit.Value, post}
		}
	}
	s := iv.ExactString()
	if strings.HasPrefix(s, "-") {
		return out{s, unary}
	}
	return out{s, post}
}

// plainConst reports whether a constant expression is made of integers only, so that it can
// be written out as it is.
func (p *printer) plainConst(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		v := p.f.info().Types[x].Value
		if v == nil {
			return false
		}
		return constant.ToInt(v).Kind() == constant.Int
	case *ast.Ident, *ast.SelectorExpr:
		v := p.f.info().Types[x].Value
		return v != nil && constant.ToInt(v).Kind() == constant.Int
	case *ast.BinaryExpr:
		return (x.Op == token.ADD || x.Op == token.SUB || x.Op == token.MUL) && p.plainConst(x.X) && p.plainConst(x.Y)
	case *ast.UnaryExpr:
		return x.Op == token.SUB && p.plainConst(x.X)
	}
	return false
}

func convertName(from, to string) string {
	if from == to {
		return ""
	}
	return ".to_" + to + "()"
}

func (p *printer) num(t types.Type) string {
	b, ok := under(t).(*types.Basic)
	if !ok {
		return "i64"
	}
	return p.typ(types.Default(b))
}

func (p *printer) ident(id *ast.Ident) out {
	info := p.f.info()
	switch id.Name {
	case "true", "false":
		if info.Uses[id] == types.Universe.Lookup(id.Name) {
			return out{id.Name, post}
		}
	case "nil":
		return out{p.zero(info.TypeOf(id)), post}
	}
	obj := info.ObjectOf(id)
	switch o := obj.(type) {
	case *types.Const:
		if namedPath(o.Type()) == module+"internal/perr.Code" {
			return out{"." + o.Name(), post}
		}
		name := p.constName(o)
		declared := p.consts.kind(o)
		used := p.num(info.TypeOf(id))
		if isString(o.Type()) || under(o.Type()) == types.Typ[types.Bool] || declared == used {
			return out{name, post}
		}
		return out{name + ".to_" + used + "()", post}
	case *types.Var:
		if o.Parent() == o.Pkg().Scope() {
			return out{qualify(p.ns, o.Pkg().Path(), upperSnake(o.Name())), post}
		}
		return p.local(o)
	case *types.Func:
		return out{qualify(p.ns, o.Pkg().Path(), snake(o.Name())), post}
	}
	return out{snake(id.Name), post}
}

func (p *printer) constName(o *types.Const) string {
	if o.Parent() == o.Pkg().Scope() {
		return qualify(p.ns, o.Pkg().Path(), upperSnake(o.Name()))
	}
	return upperSnake(o.Name())
}

func (p *printer) local(v *types.Var) out {
	if c := p.world.fns[v]; c != nil && c.lit != nil {
		// A closure passed on: a literal that calls the function it became.
		var a []string
		for i := range c.params {
			a = append(a, string(rune('a'+i)))
		}
		q := ""
		if c.throws {
			q = "?"
		}
		return out{"{ " + strings.Join(a, ", ") + " => " + p.closureName(c) + "(" + strings.Join(append(append(p.stateArg(c), a...), p.captured(c)...), ", ") + ")" + q + " }", post}
	}
	if p.f.top().state[v] {
		return out{"st." + p.localName(v), post}
	}
	for g := p.f; g != nil; g = g.outer {
		for _, q := range g.captures {
			if q == v {
				return out{p.localName(v), post}
			}
		}
		if a, ok := g.alias[v]; ok && p.substitute(g, v) {
			return p.expr(a)
		}
	}
	return out{p.localName(v), post}
}

// substitute reports whether an alias is written as the place it stands for: when it is
// changed through, or is taken by &.
func (p *printer) substitute(g *fn, v *types.Var) bool {
	if g.assigned[v] {
		return false
	}
	if u, ok := g.alias[v].(*ast.UnaryExpr); ok && u.Op == token.AND {
		return true
	}
	return p.changedThrough[v]
}

func (p *printer) localName(v *types.Var) string {
	s := snake(v.Name())
	if strings.ToUpper(v.Name()) == v.Name() && strings.ToLower(v.Name()) != v.Name() && p.taken(v, s) {
		return "all_" + s
	}
	return s
}

func (p *printer) taken(v *types.Var, s string) bool {
	top := p.f
	for top.outer != nil {
		top = top.outer
	}
	found := false
	var in ast.Node = top.lit
	if top.decl != nil {
		in = top.decl
	}
	ast.Inspect(in, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == s {
			if _, isVar := top.info().ObjectOf(id).(*types.Var); isVar {
				found = true
			}
		}
		return !found
	})
	return found
}

func (p *printer) index(e ast.Expr) string {
	if v := p.f.info().Types[e].Value; v != nil && !hasNamed(e) && v.Kind() == constant.Int {
		return v.ExactString()
	}
	for g := p.f; g != nil; g = g.outer {
		if s, ok := g.stand[e]; ok {
			return s
		}
	}
	if tv := p.f.info().Types[e]; tv.Value != nil {
		if hasNamed(e) {
			return p.pst(e) + ".to_u64()"
		}
		return p.str(e)
	}
	if v := objOf(p.f.info(), e); v != nil && p.unsigned[v] {
		return p.str(e)
	}
	if t := p.num(p.typeOf(e)); t == "u8" || t == "u16" || t == "u32" || t == "u64" {
		return p.str(e)
	}
	return p.pst(e) + ".to_u64()"
}

func (p *printer) concat(e ast.Expr, b *strings.Builder) {
	e = ast.Unparen(e)
	if tv := p.f.info().Types[e]; tv.Value != nil {
		_, isBin := e.(*ast.BinaryExpr)
		_, isLit := e.(*ast.BasicLit)
		if isLit || isBin && !hasNamed(e) {
			writeQuoted(b, constant.StringVal(tv.Value))
			return
		}
	}
	if x, ok := e.(*ast.BinaryExpr); ok && x.Op == token.ADD {
		p.concat(x.X, b)
		p.concat(x.Y, b)
		return
	}
	s := p.str(e)
	if c, ok := e.(*ast.CallExpr); ok && strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		if sel, ok := c.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Itoa" || sel.Sel.Name == "FormatInt" || sel.Sel.Name == "Sprintf") {
			b.WriteString(strings.ReplaceAll(s[1:len(s)-1], "\x00", ""))
			return
		}
	}
	b.WriteString("${" + s + "}")
}

func isNumericBool(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Info()&types.IsBoolean != 0
}

// constAs writes a constant sum or product with every leaf as a t.
func (p *printer) constAs(e ast.Expr, t types.Type) out {
	e = ast.Unparen(e)
	info := p.f.info()
	switch x := e.(type) {
	case *ast.BinaryExpr:
		pr := opPrec[x.Op]
		return out{p.constAs(x.X, t).at(pr) + " " + x.Op.String() + " " + p.constAs(x.Y, t).at(pr+1), pr}
	case *ast.UnaryExpr:
		return out{"-" + p.constAs(x.X, t).at(unary), unary}
	case *ast.Ident, *ast.SelectorExpr:
		id, ok := x.(*ast.Ident)
		if !ok {
			id = x.(*ast.SelectorExpr).Sel
		}
		o, ok := info.Uses[id].(*types.Const)
		if !ok {
			break
		}
		if p.consts.kind(o) == p.num(t) {
			return out{p.constName(o), post}
		}
		return out{p.constName(o) + ".to_" + p.num(t) + "()", post}
	}
	return p.constText(info.Types[e].Value, t, e)
}

func hasNamed(e ast.Expr) bool {
	named := false
	ast.Inspect(e, func(n ast.Node) bool {
		if _, ok := n.(*ast.Ident); ok {
			named = true
		}
		return true
	})
	return named
}

func (p *printer) expr(e ast.Expr) out {
	info := p.f.info()
	e = ast.Unparen(e)
	if s, ok := p.stand[e]; ok {
		return out{s, post}
	}
	tv := info.Types[e]
	if tv.Value != nil && namedPath(tv.Type) != module+"internal/perr.Code" {
		switch x := e.(type) {
		case *ast.BasicLit:
			return p.constText(tv.Value, tv.Type, e)
		case *ast.Ident, *ast.SelectorExpr:
		case *ast.BinaryExpr:
			if isString(tv.Type) {
				if !hasNamed(x) {
					return p.constText(tv.Value, tv.Type, e)
				}
			} else if !p.plainConst(x) {
				return p.constText(tv.Value, tv.Type, e)
			} else if !isNumericBool(tv.Type) {
				return p.constAs(x, tv.Type)
			}
		default:
			return p.constText(tv.Value, tv.Type, e)
		}
	}
	switch x := e.(type) {
	case *ast.Ident:
		return p.ident(x)
	case *ast.BasicLit:
		return p.constText(constant.MakeFromLiteral(x.Value, x.Kind, 0), types.Typ[types.Int], e)
	case *ast.SelectorExpr:
		return p.selector(x)
	case *ast.StarExpr:
		if v := objOf(info, x.X); v != nil && p.f.mut[v] {
			return p.expr(x.X)
		}
		if _, basic := under(tv.Type).(*types.Basic); basic {
			return out{p.expr(x.X).at(coal+1) + " ?? " + p.zero(tv.Type), coal}
		}
		return p.expr(x.X)
	case *ast.UnaryExpr:
		return p.unary(x)
	case *ast.BinaryExpr:
		return p.binary(x)
	case *ast.IndexExpr:
		return p.indexing(x)
	case *ast.SliceExpr:
		lo, hi := "", ""
		if x.Low != nil {
			lo = p.index(x.Low)
		}
		if x.High != nil {
			hi = p.index(x.High)
		}
		return out{p.pst(x.X) + "[" + lo + ".." + hi + "]", post}
	case *ast.CallExpr:
		return p.call(x)
	case *ast.CompositeLit:
		return p.composite(x)
	case *ast.FuncLit:
		return p.closure(x)
	case *ast.TypeAssertExpr:
		if x.Type == nil {
			return p.expr(x.X)
		}
		return out{"TODO_assert(" + p.str(x.X) + ", " + p.typ(info.TypeOf(x.Type)) + ")", post}
	}
	return out{fmt.Sprintf("TODO_%T", e), post}
}

func (p *printer) selector(x *ast.SelectorExpr) out {
	info := p.f.info()
	if id, ok := x.X.(*ast.Ident); ok {
		if pk, isPkg := info.Uses[id].(*types.PkgName); isPkg {
			switch pk.Imported().Path() + "." + x.Sel.Name {
			case "math.Sqrt2":
				return out{"1.4142135623730951", post}
			case "math.Pi":
				return out{"std.f64.PI", post}
			case "math.MaxInt", "math.MaxInt64":
				return out{"std.i64.MAX", post}
			case "math.MinInt":
				return out{"std.i64.MIN", post}
			case "math.MaxFloat64":
				return out{"std.f64.MAX", post}
			}
			return p.ident(x.Sel)
		}
	}
	if s := info.Selections[x]; s != nil && s.Kind() != types.FieldVal {
		return out{"TODO_method_value(" + p.str(x.X) + "." + snake(x.Sel.Name) + ")", post}
	}
	// A promoted field is reached through what it is embedded in.
	path := ""
	if s := info.Selections[x]; s != nil && len(s.Index()) > 1 {
		t := s.Recv()
		for _, i := range s.Index()[:len(s.Index())-1] {
			fld := under(elemOf(t)).(*types.Struct).Field(i)
			path += "." + snake(fld.Name())
			t = fld.Type()
		}
	}
	if t := info.TypeOf(x.X); t != nil && isNullable(t) {
		return out{"(" + p.expr(x.X).at(coal+1) + " ?? " + p.zero(elemOf(t)) + ")" + path + "." + snake(x.Sel.Name), post}
	}
	return out{p.pst(x.X) + path + "." + snake(x.Sel.Name), post}
}

func (p *printer) unary(x *ast.UnaryExpr) out {
	switch x.Op {
	case token.AND:
		return p.expr(x.X)
	case token.NOT:
		in := ast.Unparen(x.X)
		if b, ok := in.(*ast.BinaryExpr); ok && (b.Op == token.EQL || b.Op == token.NEQ) {
			_ = b
		}
		return out{"!" + p.expr(x.X).at(unary), unary}
	case token.SUB:
		return out{"-" + p.expr(x.X).at(unary), unary}
	case token.XOR:
		return out{"~" + p.expr(x.X).at(unary), unary}
	}
	return p.expr(x.X)
}

func isNil(info *types.Info, e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil" && info.Types[id].IsNil()
}

func (p *printer) binary(x *ast.BinaryExpr) out {
	info := p.f.info()
	t := info.TypeOf(x.X)
	if b, ok := under(info.TypeOf(x)).(*types.Basic); ok && (b.Kind() == types.Uint32 || b.Kind() == types.Int32 && b.Name() != "rune") && info.Types[x].Value == nil {
		if name := map[token.Token]string{token.MUL: "wrapping_mul", token.ADD: "wrapping_add", token.SUB: "wrapping_sub"}[x.Op]; name != "" {
			return out{p.pst(x.X) + "." + name + "(" + p.str(x.Y) + ")", post}
		}
	}
	if x.Op == token.ADD && isString(info.TypeOf(x)) {
		var b strings.Builder
		p.concat(x, &b)
		return out{tidy(b.String()), post}
	}
	if x.Op == token.EQL || x.Op == token.NEQ {
		not := ""
		if x.Op == token.NEQ {
			not = "!"
		}
		if isNil(info, x.Y) {
			switch under(t).(type) {
			case *types.Slice, *types.Map:
				return out{not + p.pst(x.X) + ".is_empty()", unary}
			case *types.Interface:
				return out{not + p.pst(x.X) + ".is_null()", unary}
			}
			if x.Op == token.EQL {
				return out{p.pst(x.X) + ".is_none()", post}
			}
			return out{p.pst(x.X) + ".is_some()", post}
		}
		if _, isAny := under(t).(*types.Interface); isAny {
			if v := info.Types[x.Y].Value; v != nil {
				kind := ".Num"
				switch v.Kind() {
				case constant.String:
					kind = ".Str"
				case constant.Bool:
					kind = ".Bool"
				}
				o := out{p.pst(x.X) + " is " + kind + "(" + p.str(x.Y) + ")", eq}
				if not != "" {
					return out{"!(" + o.s + ")", unary}
				}
				return o
			}
		}
		if isString(t) {
			if v := info.Types[x.Y].Value; v != nil && constant.StringVal(v) == "" {
				return out{not + p.pst(x.X) + ".is_empty()", unary}
			}
		}
	}
	if c, ok := ast.Unparen(x.X).(*ast.CallExpr); ok && len(c.Args) == 1 {
		if id := identOf(c.Fun); id != nil && id.Name == "len" {
			if v := info.Types[x.Y].Value; v != nil && v.ExactString() == "0" {
				switch x.Op {
				case token.EQL:
					return out{p.pst(c.Args[0]) + ".is_empty()", post}
				case token.GTR, token.NEQ:
					return out{"!" + p.pst(c.Args[0]) + ".is_empty()", unary}
				}
			}
		}
	}
	if x.Op == token.AND_NOT {
		return out{p.expr(x.X).at(band) + " & ~" + p.expr(x.Y).at(unary), band}
	}
	pr := opPrec[x.Op]
	l, r := p.expr(x.X).at(pr), p.expr(x.Y).at(pr+1)
	if (x.Op == token.SHL || x.Op == token.SHR) && info.Types[x.Y].Value == nil {
		y := ast.Unparen(x.Y)
		if c, ok := y.(*ast.CallExpr); ok && info.Types[c.Fun].IsType() {
			y = c.Args[0]
		}
		r = p.expr(y).at(pr + 1)
		if from, to := p.num(info.TypeOf(y)), p.num(t); from != to {
			r = p.pst(y) + ".to_" + to + "()"
		}
	}
	if pr == rel || pr == eq {
		l = p.expr(x.X).at(pr + 1)
	}
	return out{l + " " + x.Op.String() + " " + r, pr}
}

// tidy writes "${x}" as "$x" where that reads the same.
func tidy(body string) string {
	var b strings.Builder
	for i := 0; i < len(body); {
		if strings.HasPrefix(body[i:], "$$") {
			b.WriteString("$$")
			i += 2
			continue
		}
		if strings.HasPrefix(body[i:], "${") {
			j := i + 2
			for j < len(body) && (body[j] == '_' || body[j] >= 'a' && body[j] <= 'z' || body[j] >= '0' && body[j] <= '9') {
				j++
			}
			if j > i+2 && j < len(body) && body[j] == '}' && (body[i+2] < '0' || body[i+2] > '9') {
				var next byte
				if j+1 < len(body) {
					next = body[j+1]
				}
				if !(next == '_' || next >= 'a' && next <= 'z' || next >= 'A' && next <= 'Z' || next >= '0' && next <= '9' || next >= 0x80) {
					b.WriteString("$" + body[i+2:j])
					i = j + 1
					continue
				}
			}
		}
		b.WriteByte(body[i])
		i++
	}
	return `"` + b.String() + `"`
}

func isSetType(t types.Type) bool {
	m, ok := under(t).(*types.Map)
	if !ok {
		return false
	}
	if b, ok := under(m.Elem()).(*types.Basic); ok && b.Kind() == types.Bool {
		return true
	}
	s, ok := under(m.Elem()).(*types.Struct)
	return ok && s.NumFields() == 0
}

func (p *printer) isTable(e ast.Expr) (string, bool) {
	var id *ast.Ident
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return "", false
	}
	v, ok := p.f.info().Uses[id].(*types.Var)
	if !ok || v.IsField() || v.Parent() != v.Pkg().Scope() {
		return "", false
	}
	return qualify(p.ns, v.Pkg().Path(), snake(v.Name())), true
}

func (p *printer) indexing(x *ast.IndexExpr) out {
	info := p.f.info()
	t := info.TypeOf(x.X)
	if m, ok := under(t).(*types.Map); ok {
		if tab, ok := p.isTable(x.X); ok {
			if isSetType(t) {
				return out{tab + "(" + p.str(x.Index) + ")", post}
			}
			return out{tab + "(" + p.str(x.Index) + ") ?? " + p.zero(m.Elem()), coal}
		}
		if isSetType(t) {
			return out{p.pst(x.X) + ".contains(" + p.str(x.Index) + ")", post}
		}
		return out{p.pst(x.X) + ".get_cloned(" + p.str(x.Index) + ") ?? " + p.zero(m.Elem()), coal}
	}
	if isString(t) {
		return out{p.pst(x.X) + ".byte(" + p.index(x.Index) + ")", post}
	}
	if _, ok := under(t).(*types.Signature); ok {
		return p.expr(x.X)
	}
	return out{p.pst(x.X) + "[" + p.index(x.Index) + "]", post}
}

func (p *printer) composite(x *ast.CompositeLit) out {
	info := p.f.info()
	t := info.TypeOf(x)
	switch u := under(elemOf(t)).(type) {
	case *types.Struct:
		var fs []string
		for i, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				name := snake(kv.Key.(*ast.Ident).Name)
				v := p.own(kv.Value)
				for k := 0; k < u.NumFields(); k++ {
					if u.Field(k).Name() == kv.Key.(*ast.Ident).Name {
						v = p.kept(kv.Value, u.Field(k).Type())
					}
				}
				if v == name {
					fs = append(fs, name)
				} else {
					fs = append(fs, name+": "+v)
				}
				continue
			}
			name := snake(u.Field(i).Name())
			v := p.kept(el, u.Field(i).Type())
			if v == name {
				fs = append(fs, name)
			} else {
				fs = append(fs, name+": "+v)
			}
		}
		if len(fs) == 0 {
			return out{p.zero(elemOf(t)), post}
		}
		one := p.typ(elemOf(t)) + " { " + strings.Join(fs, ", ") + " }"
		if len(one)+4*p.indent > 112 && !strings.Contains(one, "\n") {
			in := "\n" + strings.Repeat("    ", p.indent+1)
			return out{p.typ(elemOf(t)) + " {" + in + strings.Join(fs, ","+in) + ",\n" + strings.Repeat("    ", p.indent) + "}", post}
		}
		return out{one, post}
	case *types.Slice, *types.Array:
		var fs []string
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
				fs = append(fs, "TODO_key "+p.own(el))
				continue
			}
			fs = append(fs, p.own(el))
		}
		one := "[" + strings.Join(fs, ", ") + "]"
		if len(one)+4*p.indent > 112 && !strings.Contains(one, "\n") {
			in := "\n" + strings.Repeat("    ", p.indent+1)
			return out{"[" + in + strings.Join(fs, ","+in) + ",\n" + strings.Repeat("    ", p.indent) + "]", post}
		}
		return out{one, post}
	case *types.Map:
		if len(x.Elts) == 0 {
			return out{"[]", post}
		}
		return out{"TODO_map_literal", post}
	}
	return out{"TODO_composite", post}
}

func (p *printer) closure(x *ast.FuncLit) out {
	var ps []string
	for _, f := range x.Type.Params.List {
		for _, n := range f.Names {
			ps = append(ps, snake(n.Name))
		}
		if len(f.Names) == 0 {
			ps = append(ps, "_")
		}
	}
	head := strings.Join(ps, ", ")
	if len(x.Body.List) == 1 {
		if r, ok := x.Body.List[0].(*ast.ReturnStmt); ok && len(r.Results) == 1 {
			return out{"{ " + head + " => " + p.own(r.Results[0]) + " }", post}
		}
	}
	f := p.f
	if f.decl == nil && f.lit == nil {
		f = p.global1(x)
	}
	sub := &printer{world: p.world, consts: p.consts, ns: p.ns, f: f, indent: p.indent + 1, unsigned: p.unsigned, changedThrough: p.changedThrough, comments: p.comments, inClosure: true}
	if sub.unsigned == nil {
		sub.unsigned, sub.changedThrough = map[*types.Var]bool{}, map[*types.Var]bool{}
	}
	sub.block(x.Body.List, true)
	return out{"{ " + head + " =>\n" + sub.b.String() + strings.Repeat("    ", p.indent) + "}", post}
}

// own writes e where its value is kept: a place that is used again has to be cloned.
func (p *printer) own(e ast.Expr) string {
	info := p.f.info()
	x := ast.Unparen(e)
	t := info.TypeOf(x)
	s := p.str(x)
	if info.Types[x].Value != nil || t == nil || isNil(info, x) {
		return s
	}
	if sl, ok := x.(*ast.SliceExpr); ok {
		if isString(t) {
			return s + ".clone()"
		}
		if _, isSlice := under(t).(*types.Slice); isSlice {
			_ = sl
			return s + ".to_vec()"
		}
	}
	if c, ok := x.(*ast.CallExpr); ok && info.Types[c.Fun].IsType() && isString(t) && isString(info.TypeOf(c.Args[0])) {
		return p.own(c.Args[0])
	}
	if !isPlace(x) || isCopy(t) {
		return s
	}
	if ix, ok := x.(*ast.IndexExpr); ok {
		if _, isMap := under(info.TypeOf(ix.X)).(*types.Map); isMap {
			return s
		}
	}
	if v := objOf(info, x); v != nil {
		if v.Parent() == v.Pkg().Scope() {
			return s
		}
		if p.isSliceParam(v) {
			return s + ".to_vec()"
		}
		if p.lastUse(v, x) {
			return s
		}
	}
	if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND {
		if v := objOf(info, u.X); v != nil && p.lastUse(v, u.X) {
			return s
		}
	}
	if _, isSlice := under(t).(*types.Slice); isSlice {
		return p.pst(x) + ".clone()\x01"
	}
	return p.pst(x) + ".clone()"
}

func (p *printer) isSliceParam(v *types.Var) bool {
	if _, ok := under(v.Type()).(*types.Slice); !ok || isSrc(v.Type()) || p.shadowed[v] {
		return false
	}
	for _, q := range p.f.params {
		if q == v {
			return true
		}
	}
	return false
}

// lastUse reports whether v, a local of the function, is not used after e, and e is in no
// loop that v outlives.
func (p *printer) lastUse(v *types.Var, e ast.Expr) bool {
	f := p.f
	if p.inClosure {
		return false
	}
	for _, q := range f.params {
		if q == v && !p.shadowed[v] {
			return false
		}
	}
	if f.recv == v {
		return false
	}
	for _, q := range f.captures {
		if q == v {
			return false
		}
	}
	if f.top().state[v] {
		return false
	}
	if _, aliased := f.alias[v]; aliased {
		return false
	}
	last := true
	ast.Inspect(f.body(), func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if n.Pos() > e.Pos() && f.info().Uses[n] == v {
				last = false
			}
			if c := p.world.fns[f.info().Uses[n]]; c != nil && n.Pos() > e.Pos() {
				for _, q := range c.captures {
					if q == v {
						last = false
					}
				}
			}
		case *ast.ForStmt:
			if n.Pos() < e.Pos() && e.Pos() < n.End() && !(v.Pos() > n.Body.Pos() && v.Pos() < n.End()) {
				last = false
			}
		case *ast.RangeStmt:
			if n.Pos() < e.Pos() && e.Pos() < n.End() && !(v.Pos() > n.Body.Pos() && v.Pos() < n.End()) {
				last = false
			}
		}
		return true
	})
	return last
}

// global1 is the function a closure outside any function is.
func (p *printer) global1(x *ast.FuncLit) *fn {
	f := newFn(p.f.pkg, p.f.info().TypeOf(x).(*types.Signature))
	f.lit = x
	p.world.closures(f)
	p.world.aliases(f)
	p.world.capture()
	for p.world.pass(f) {
	}
	return f
}

// funcTable writes a map of structs that hold functions as one function for each of them.
func (p *printer) funcTable(n *ast.Ident, cl *ast.CompositeLit, st *types.Struct) {
	info := p.f.info()
	for i := 0; i < st.NumFields(); i++ {
		fld := st.Field(i)
		sig, isFn := under(fld.Type()).(*types.Signature)
		type row struct{ key, val ast.Expr }
		var rows []row
		for _, e := range cl.Elts {
			kv := e.(*ast.KeyValueExpr)
			for _, f := range kv.Value.(*ast.CompositeLit).Elts {
				if fkv, ok := f.(*ast.KeyValueExpr); ok && fkv.Key.(*ast.Ident).Name == fld.Name() {
					rows = append(rows, row{kv.Key, fkv.Value})
				}
			}
		}
		name := snake(n.Name) + "_" + snake(fld.Name())
		if !isFn {
			p.line("priv fn " + name + "(key: str) -> " + p.typ(fld.Type()) + " {")
			p.indent++
			p.line("match key {")
			for _, r := range rows {
				p.line("    " + p.str(r.key) + " => " + p.str(r.val) + ",")
			}
			p.line("    _ => " + p.zero(fld.Type()) + ",")
			p.line("}")
			p.indent--
			p.line("}")
			continue
		}
		names := make([]string, sig.Params().Len())
		for _, r := range rows {
			if l, ok := r.val.(*ast.FuncLit); ok {
				k := 0
				for _, g := range l.Type.Params.List {
					for _, m := range g.Names {
						if m.Name != "_" && names[k] == "" {
							names[k] = snake(m.Name)
						}
						k++
					}
				}
			}
		}
		var ps []string
		for k := range names {
			if names[k] == "" {
				names[k] = fmt.Sprintf("arg_%d", k)
			}
			ps = append(ps, names[k]+": "+p.typ(sig.Params().At(k).Type()))
		}
		p.line("priv fn " + name + "(key: str, " + strings.Join(ps, ", ") + ") -> " + p.result(sig.Results()) + " {")
		p.indent++
		p.line("match key {")
		p.indent++
		for _, r := range rows {
			l, ok := r.val.(*ast.FuncLit)
			if !ok {
				v := ast.Unparen(r.val)
				if c, isCall := v.(*ast.CallExpr); isCall {
					var a []string
					for _, e := range c.Args {
						a = append(a, p.str(e))
					}
					p.line(p.str(r.key) + " => " + p.str(c.Fun) + "(" + strings.Join(append(a, names...), ", ") + "),")
				} else {
					p.line(p.str(r.key) + " => " + p.str(v) + "(" + strings.Join(names, ", ") + "),")
				}
				continue
			}
			f := p.global1(l)
			sub := &printer{world: p.world, consts: p.consts, ns: p.ns, f: f, indent: p.indent + 1, unsigned: map[*types.Var]bool{}, changedThrough: map[*types.Var]bool{}, comments: &comments{fset: p.comments.fset, words: p.comments.words, list: within(p.comments.list, l)}}
			if len(l.Body.List) == 1 {
				if ret, isRet := l.Body.List[0].(*ast.ReturnStmt); isRet {
					p.line(p.str(r.key) + " => " + sub.returned(ret) + ",")
					continue
				}
			}
			p.line(p.str(r.key) + " => {")
			sub.block(l.Body.List, true)
			p.b.WriteString(sub.b.String())
			p.line("}")
		}
		p.line("_ => TODO,")
		p.indent--
		p.line("}")
		p.indent--
		p.line("}")
	}
	_ = info
}
