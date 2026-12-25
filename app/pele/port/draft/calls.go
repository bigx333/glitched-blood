package main

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
)

type rule func(p *printer, a []ast.Expr) out

// meth writes f(x, y) as x.name(y).
func meth(name string) rule { // the receiver may be a constant
	return func(p *printer, a []ast.Expr) out {
		var rest []string
		for _, e := range a[1:] {
			rest = append(rest, p.str(e))
		}
		on := p.pst(a[0])
		if _, cut := ast.Unparen(a[0]).(*ast.SliceExpr); cut && isString(p.typeOf(a[0])) {
			on += ".clone()" // a trait's method can't take a view it might return
		}
		if isFloat(p.typeOf(a[0])) && p.f.info().Types[a[0]].Value != nil && !hasNamed(a[0]) {
			on = "(" + strings.Trim(on, "()") + "f64)"
			if on[1] != '-' {
				on = on[1 : len(on)-1]
			}
		}
		return out{on + "." + name + "(" + strings.Join(rest, ", ") + ")", post}
	}
}

// free writes f(x, y) as name(x, y), name being in nova.pele.
func free(name string) rule {
	return func(p *printer, a []ast.Expr) out {
		var rest []string
		for _, e := range a {
			rest = append(rest, p.str(e))
		}
		return out{qualify(p.ns, module+"internal/text", name) + "(" + strings.Join(rest, ", ") + ")", post}
	}
}

func lit(s string) rule { return func(*printer, []ast.Expr) out { return out{s, post} } }

func count(m string) rule {
	return func(p *printer, a []ast.Expr) out {
		o := meth(m)(p, a)
		return out{o.s + ".to_i64()", post}
	}
}

func sliced(e ast.Expr) (*ast.SliceExpr, bool) {
	s, ok := ast.Unparen(e).(*ast.SliceExpr)
	return s, ok && s.Low != nil && s.High == nil
}

var rules map[string]rule

func init() {
	rules = map[string]rule{
		"math.Abs": meth("abs"), "math.Sqrt": meth("sqrt"), "math.Floor": meth("floor"), "math.Ceil": meth("ceil"),
		"math.Trunc": meth("trunc"), "math.IsNaN": meth("is_nan"), "math.NaN": lit("std.f64.NAN"), "math.Copysign": meth("copysign"),
		"math.FMA": meth("fma"), "math.Pow": free("pow"),
		"math.Float64bits": meth("to_bits"), "math.Float64frombits": func(p *printer, a []ast.Expr) out {
			return out{"std.f64.from_bits(" + p.str(a[0]) + ")", post}
		},
		"math.Mod": func(p *printer, a []ast.Expr) out {
			return out{p.expr(a[0]).at(mul) + " % " + p.expr(a[1]).at(mul+1), mul}
		},
		"math.Inf": func(p *printer, a []ast.Expr) out {
			if strings.HasPrefix(p.str(a[0]), "-") {
				return out{"std.f64.NEG_INFINITY", post}
			}
			return out{"std.f64.INFINITY", post}
		},
		"math.IsInf": func(p *printer, a []ast.Expr) out {
			switch p.str(a[1]) {
			case "0":
				return out{p.pst(a[0]) + ".is_infinite()", post}
			case "1":
				return out{p.expr(a[0]).at(eq+1) + " == std.f64.INFINITY", eq}
			}
			return out{p.expr(a[0]).at(eq+1) + " == std.f64.NEG_INFINITY", eq}
		},

		"strings.HasPrefix": func(p *printer, a []ast.Expr) out {
			if s, ok := sliced(a[0]); ok {
				return out{p.pst(s.X) + ".matches_at(" + p.index(s.Low) + ", " + p.str(a[1]) + ")", post}
			}
			return meth("starts_with")(p, a)
		},
		"strings.HasSuffix": meth("ends_with"), "strings.Contains": meth("contains"), "strings.ReplaceAll": meth("replace"),
		"strings.Split": meth("split"), "strings.Count": count("count"), "strings.EqualFold": meth("eq_fold"),
		"strings.Repeat": func(p *printer, a []ast.Expr) out {
			return out{p.pst(a[0]) + ".repeat(" + p.index(a[1]) + ")", post}
		},
		"strings.Join": func(p *printer, a []ast.Expr) out {
			return out{qualify(p.ns, module+"internal/text", "join") + "(" + p.str(a[0]) + ", " + p.str(a[1]) + ")", post}
		},
		"strings.Index": meth("index_of"), "strings.LastIndex": meth("last_index_of"), "strings.IndexByte": meth("index_byte"),
		"strings.LastIndexByte": meth("last_index_byte"), "strings.ContainsRune": meth("has_char"), "strings.ContainsAny": meth("has_any"),
		"strings.IndexAny": meth("index_any"), "strings.IndexRune": meth("index_char"),
		"strings.ToLower": meth("ascii_lower_str"), "strings.ToUpper": meth("ascii_upper_str"), "strings.TrimSpace": meth("js_trim"),
		"strings.TrimPrefix": meth("without_prefix"), "strings.TrimSuffix": meth("without_suffix"),
		"strings.CutPrefix": meth("cut_prefix"), "strings.CutSuffix": meth("cut_suffix"), "strings.Cut": meth("cut"),
		"strings.TrimLeft": meth("trim_left"), "strings.TrimRight": meth("trim_right"),
		"strings.Replace": func(p *printer, a []ast.Expr) out {
			if p.str(a[3]) == "1" {
				return meth("replace_first")(p, a[:3])
			}
			return meth("replace")(p, a[:3])
		},
		"strconv.Itoa": func(p *printer, a []ast.Expr) out { return out{"\"${" + p.str(a[0]) + "}\"", post} },
		"strconv.FormatInt": func(p *printer, a []ast.Expr) out {
			return out{"\"${" + p.str(a[0]) + "}\"", post}
		},

		"slices.Contains": func(p *printer, a []ast.Expr) out {
			if v := objOf(p.f.info(), a[0]); v != nil && (p.isSliceParam(v) || v.Parent() == v.Pkg().Scope()) {
				return out{p.pst(a[0]) + ".any({ x => x == " + p.str(a[1]) + " })", post}
			}
			return meth("contains")(p, a)
		}, "slices.Reverse": meth("reverse"), "slices.Sort": meth("sort"),
		"slices.Clone": func(p *printer, a []ast.Expr) out {
			if _, ok := ast.Unparen(a[0]).(*ast.SliceExpr); ok {
				return meth("to_vec")(p, a)
			}
			if v := objOf(p.f.info(), a[0]); v != nil && p.isSliceParam(v) {
				return meth("to_vec")(p, a)
			}
			return meth("clone")(p, a)
		}, "slices.Equal": func(p *printer, a []ast.Expr) out {
			return out{p.expr(a[0]).at(eq+1) + " == " + p.expr(a[1]).at(eq+1), eq}
		},
		"slices.ContainsFunc": func(p *printer, a []ast.Expr) out {
			return out{p.pst(a[0]) + ".any(" + p.str(a[1]) + ")", post}
		},
		"slices.Index":   meth("position"),
		"text.indexFrom": meth("index_from"), "preprocess.indexFrom": meth("index_from"), "text.isWordByte": free("is_word_byte"),
		"preprocess.isWordByte": free("is_word_byte"),

		"jsnum.Format": meth("js"), "svg.Num": meth("px"), "jsmath.Round": meth("js_round"),
		"jsstr.Len": meth("utf16_len"), "jsstr.Trim": meth("js_trim"), "jsstr.TrimStart": meth("js_trim_start"),
		"jsstr.TrimEnd": meth("js_trim_end"), "jsstr.Slice": meth("js_slice"), "jsstr.UTF16": meth("utf16"),
		"jsstr.ToLowerCase": free("js_lower"), "jsstr.Canonical": meth("canonical"), "jsstr.WellFormed": meth("well_formed"),
		"jsnum.Parse": free("parse_number"), "jsstr.FromUTF16": free("from_utf16"), "jsmath.Sign": meth("sign"),
		"math.Signbit": func(p *printer, a []ast.Expr) out {
			return out{p.pst(a[0]) + ".to_bits() >> 63 == 1", eq}
		}, "math.Max": meth("maximum"), "math.Min": meth("minimum"),
		"jsobj.Truthy": meth("truthy"), "jsobj.ToString": meth("js"),
		"text.DecodeEntities": meth("decode_entities"),
		"svg.Esc":             meth("esc"), "svg.EscText": meth("esc_text"),
	}
}

func (p *printer) call(x *ast.CallExpr) out {
	info := p.f.info()
	// A conversion.
	if tv := info.Types[x.Fun]; tv.IsType() {
		return p.convert(tv.Type, x.Args[0])
	}
	if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok {
		if _, isB := info.Uses[id].(*types.Builtin); isB {
			return p.builtin(id.Name, x)
		}
	}
	var fo *types.Func
	var recv ast.Expr
	switch fun := ast.Unparen(x.Fun).(type) {
	case *ast.Ident:
		fo, _ = info.Uses[fun].(*types.Func)
	case *ast.SelectorExpr:
		fo, _ = info.Uses[fun.Sel].(*types.Func)
		if s := info.Selections[fun]; s != nil && s.Kind() == types.MethodVal {
			recv = fun.X
		}
	}
	if fo != nil && isPick(fo) && recv == nil {
		return out{"if " + p.str(x.Args[0]) + " { " + p.own(x.Args[1]) + " } else { " + p.own(x.Args[2]) + " }", low}
	}
	if fo != nil && fo.Pkg() != nil {
		last := fo.Pkg().Path()
		last = last[strings.LastIndex(last, "/")+1:]
		if recv == nil {
			if r, ok := rules[last+"."+fo.Name()]; ok {
				return r(p, x.Args)
			}
			switch last + "." + fo.Name() {
			case "fmt.Sprintf":
				return p.sprintf(x.Args)
			case "cmp.Compare":
				if isInt(info.TypeOf(x.Args[0])) {
					return out{p.expr(x.Args[0]).at(add) + " - " + p.expr(x.Args[1]).at(add+1), add}
				}
				return out{qualify(p.ns, module+"internal/jsnum", "compare_numbers") + "(" + p.str(x.Args[0]) + ", " + p.str(x.Args[1]) + ")", post}
			case "slices.SortStableFunc", "slices.SortFunc":
				return p.sortBy(x)
			case "perr.New":
				return out{qualify(p.ns, module+"internal/perr", "new_error") + "(" + p.str(x.Args[0]) + ", " + p.str(x.Args[1]) + ")", post}
			case "jsobj.New":
				return out{qualify(p.ns, module+"internal/jsobj", "Object") + ".new()", post}
			case "layout.checkCancel":
				return out{qualify(p.ns, module+"internal/core", "check_canceled") + "()?", post}
			case "perr.ThrowRange":
				return out{"fail " + qualify(p.ns, module+"internal/perr", "too_deep") + "()", low}
			case "perr.Throw":
				return out{"fail " + p.str(x.Args[0]), low}
			}
		} else if o, ok := p.method(last, fo, recv, x); ok {
			return o
		}
	}

	c := p.world.callee(info, x)
	var args []string
	for i, a := range x.Args {
		if namedPath(info.TypeOf(a)) == "context.Context" {
			continue
		}
		s := ""
		if c != nil && i < len(c.params) {
			q := c.params[i]
			last := i == len(c.params)-1
			variadic := false
			if last {
				if c.decl != nil {
					ps := c.decl.Type.Params.List
					_, variadic = ps[len(ps)-1].Type.(*ast.Ellipsis)
				}
			}
			if variadic && !x.Ellipsis.IsValid() {
				var rest []string
				for _, b := range x.Args[i:] {
					rest = append(rest, p.own(b))
				}
				args = append(args, "["+strings.Join(rest, ", ")+"]")
				break
			}
			s = p.str(a)
			if isNil(info, a) {
				s = p.zero(q.Type())
			}
			if _, isSlice := ast.Unparen(a).(*ast.SliceExpr); isSlice && isString(q.Type()) && len(c.mut) > 0 {
				s += ".clone()"
			}
			if refLike(q.Type()) && c.mut[q] {
				s = "mut " + s
			} else if isNullable(q.Type()) {
				if u, isAddr := ast.Unparen(a).(*ast.UnaryExpr); isAddr {
					s = ".Some(" + p.own(u.X) + ")"
				}
			}
		} else {
			s = p.str(a)
		}
		args = append(args, s)
	}
	if c == nil {
		if recv != nil {
			sel := ast.Unparen(x.Fun).(*ast.SelectorExpr)
			return out{"TODO_call(" + p.pst(sel.X) + "." + snake(sel.Sel.Name) + "(" + strings.Join(args, ", ") + "))", post}
		}
		if fo != nil && fo.Pkg() != nil && !strings.HasPrefix(fo.Pkg().Path(), module) {
			return out{"TODO_" + strings.ReplaceAll(fo.Pkg().Path(), "/", "_") + "_" + fo.Name() + "(" + strings.Join(args, ", ") + ")", post}
		}
		return out{p.pst(x.Fun) + "(" + strings.Join(args, ", ") + ")", post}
	}
	q := ""
	if c.throws || p.passesThrower(x) {
		q = "?"
	}
	if c.lit != nil {
		caps := p.captured(c)
		if uses, changes := p.f.usesState(c); uses {
			args = append([]string{map[bool]string{true: "mut st", false: "st"}[changes]}, args...)
		}
		return out{p.closureName(c) + "(" + strings.Join(append(args, caps...), ", ") + ")" + q, post}
	}
	if recv != nil {
		return out{p.pst(recv) + "." + snake(fo.Name()) + "(" + strings.Join(args, ", ") + ")" + q, post}
	}
	return out{qualify(p.ns, fo.Pkg().Path(), funcName(fo)) + "(" + strings.Join(args, ", ") + ")" + q, post}
}

// isPick is whether a function is a package's stand-in for the conditional operator.
func isPick(f *types.Func) bool {
	return f.Name() == "pick" && f.Type().(*types.Signature).Params().Len() == 3
}

// funcName is what a declared function is called here.
func funcName(f *types.Func) string {
	last := f.Pkg().Path()
	last = last[strings.LastIndex(last, "/")+1:]
	switch last + "." + f.Name() {
	case "text.Layout":
		return "layout_label"
	case "common.LineEnd":
		return "src_line_end"
	case "common.skipSpace":
		return "src_skip_space"
	case "text.wordAt":
		return "word_piece_at"
	}
	if f.Name() == "draw" && !merged[strings.TrimPrefix(f.Pkg().Path(), module)] {
		return "draw_" + last
	}
	return snake(f.Name())
}

// captured writes what a closure's function takes besides its parameters.
func (p *printer) captured(c *fn) []string {
	var caps []string
	for _, v := range c.captures {
		if namedPath(v.Type()) == "context.Context" || p.f.top().state[v] {
			continue
		}
		s := p.local(v).s
		if c.mut[v] || c.assigned[v] {
			s = "mut " + s
		}
		caps = append(caps, s)
	}
	return caps
}

func (p *printer) stateArg(c *fn) []string {
	if uses, changes := p.f.usesState(c); uses {
		return []string{map[bool]string{true: "mut st", false: "st"}[changes]}
	}
	return nil
}

func (p *printer) closureName(c *fn) string {
	outer := c.outer
	for outer.outer != nil {
		outer = outer.outer
	}
	base := "table"
	if outer.decl != nil {
		base = snake(outer.decl.Name.Name)
		if o, ok := outer.info().Defs[outer.decl.Name].(*types.Func); ok && outer.recv == nil {
			base = funcName(o)
		}
	}
	return base + "_" + snake(c.name)
}

func (p *printer) convert(t types.Type, a ast.Expr) out {
	from := p.typeOf(a)
	if isString(t) {
		if isString(from) {
			return p.expr(a)
		}
		if isInt(from) {
			return out{qualify(p.ns, module+"internal/jsstr", "char_text") + "(" + p.str(a) + ")", post}
		}
		return out{"TODO_string(" + p.str(a) + ")", post}
	}
	if _, basic := under(t).(*types.Basic); !basic {
		return p.expr(a)
	}
	to, had := p.num(t), p.num(from)
	if to == had {
		return p.expr(a)
	}
	if v := p.f.info().Types[a].Value; v != nil {
		return p.constText(v, t, a)
	}
	return out{p.pst(a) + ".to_" + to + "()", post}
}

func (p *printer) builtin(name string, x *ast.CallExpr) out {
	info := p.f.info()
	a := x.Args
	switch name {
	case "len", "cap":
		return out{p.pst(a[0]) + ".len().to_i64()", post}
	case "make":
		t := info.TypeOf(a[0])
		s, ok := under(t).(*types.Slice)
		if !ok || len(a) > 2 || len(a) == 1 {
			return out{"[]", post}
		}
		return out{"Vec.filled(" + p.index(a[1]) + ", " + p.typedZero(s.Elem()) + ")", post}
	case "new":
		if !info.Types[a[0]].IsType() {
			if isNullable(info.TypeOf(x)) {
				return out{".Some(" + p.own(a[0]) + ")", post}
			}
			return out{p.own(a[0]), post}
		}
		return out{p.zero(info.TypeOf(a[0])), post}
	case "min", "max":
		t := info.TypeOf(x)
		if isFloat(t) {
			word := name + "imum"
			// The receiver must not be a bare literal.
			first := 0
			for i, e := range a {
				if info.Types[e].Value == nil {
					first = i
					break
				}
			}
			s := p.pst(a[first])
			for i, e := range a {
				if i != first {
					s += "." + word + "(" + p.str(e) + ")"
				}
			}
			return out{s, post}
		}
		s := p.str(a[0])
		for _, e := range a[1:] {
			s = "std.num." + name + "<" + p.num(t) + ">(" + s + ", " + p.str(e) + ")"
		}
		return out{s, post}
	case "append":
		return out{"TODO_append(" + p.str(a[0]) + ")", post}
	case "panic":
		return out{"fail " + p.str(a[0]), low}
	case "copy":
		into, at := a[0], "0"
		if sl, ok := ast.Unparen(a[0]).(*ast.SliceExpr); ok {
			into = sl.X
			if sl.Low != nil {
				at = p.index(sl.Low)
			}
		}
		return out{qualify(p.ns, module+"internal/core", "copy_into") + "(mut " + p.str(into) + ", " + at + ", " + p.str(a[1]) + ")", post}
	case "delete":
		if isSetType(info.TypeOf(a[0])) {
			return out{"let _ = " + p.pst(a[0]) + ".remove(" + p.str(a[1]) + ")", post}
		}
		return out{"let _ = " + p.pst(a[0]) + ".remove(" + p.str(a[1]) + ")", post}
	case "clear":
		if sl, ok := under(info.TypeOf(a[0])).(*types.Slice); ok {
			if part, isPart := ast.Unparen(a[0]).(*ast.SliceExpr); isPart && part.Low == nil {
				return out{"for i in 0.." + p.index(part.High) + " { " + p.pst(part.X) + "[i] = " + p.zero(sl.Elem()) + " }", post}
			}
			return out{"std.slice.fill(mut " + p.str(a[0]) + ", " + p.zero(sl.Elem()) + ")", post}
		}
		return out{p.pst(a[0]) + ".clear()", post}
	}
	return out{"TODO_" + name, post}
}

func (p *printer) typedZero(t types.Type) string {
	z := p.zero(t)
	if b, ok := under(t).(*types.Basic); ok && b.Info()&types.IsNumeric != 0 {
		return z + p.num(t)
	}
	if z == "[]" {
		return p.typ(t)[:3] + ".new" + strings.TrimPrefix(strings.TrimPrefix(p.typ(t), "Vec"), "Map") + "()"
	}
	return z
}

func (p *printer) method(pkg string, fo *types.Func, recv ast.Expr, x *ast.CallExpr) (out, bool) {
	a := x.Args
	r := func() string { return p.pst(recv) }
	if fo.Name() == "Width" && strings.HasSuffix(namedPath(p.typeOf(recv)), ".Measurer") {
		return out{r() + ".width(" + p.str(a[0]) + ", " + p.str(a[1]) + ", " + p.str(a[2]) + ")", post}, true
	}
	switch pkg {
	case "strings":
		if !isBuilder(p.typeOf(recv)) {
			return out{}, false
		}
		switch fo.Name() {
		case "WriteString":
			return out{r() + ".push(" + p.str(a[0]) + ")", post}, true
		case "WriteByte":
			if v := p.f.info().Types[a[0]].Value; v != nil {
				n, _ := constant.Int64Val(constant.ToInt(v))
				return out{r() + ".push(" + quote(string(rune(n))) + ")", post}, true
			}
			if ix, ok := ast.Unparen(a[0]).(*ast.IndexExpr); ok && isString(p.typeOf(ix.X)) {
				return out{r() + ".push(" + qualify(p.ns, module+"internal/jsstr", "char_at") + "(" + p.str(ix.X) + ", " + p.str(ix.Index) + "))", post}, true
			}
			return out{r() + ".push_byte(" + p.str(a[0]) + ")", post}, true
		case "WriteRune":
			return out{r() + ".push(" + qualify(p.ns, module+"internal/jsstr", "char_text") + "(" + p.str(a[0]) + "))", post}, true
		case "String":
			return out{p.own(recv), post}, true
		case "Reset":
			return out{r() + " = \"\"", low}, true
		case "Len":
			return out{r() + ".len().to_i64()", post}, true
		case "Grow":
			return out{"", post}, true
		}
	case "omap":
		set := strings.Contains(p.typ(p.typeOf(recv)), "Set<")
		switch fo.Name() {
		case "Get":
			return out{r() + ".get_cloned(" + p.str(a[0]) + ")", post}, true
		case "Has":
			return out{r() + ".contains(" + p.str(a[0]) + ")", post}, true
		case "Set":
			return out{r() + ".insert(" + p.own(a[0]) + ", " + p.own(a[1]) + ")", post}, true
		case "Add":
			return out{"let _ = " + r() + ".insert(" + p.own(a[0]) + ")", post}, true
		case "Delete":
			return out{"let _ = " + r() + ".shift_remove(" + p.str(a[0]) + ")", post}, true
		case "Len":
			return out{r() + ".len().to_i64()", post}, true
		}
		_ = set
	case "core":
		if fo.Name() == "Measurer" {
			return out{r() + ".options.measurer", post}, true
		}
		if fo.Name() == "CheckCanceled" {
			return out{qualify(p.ns, module+"internal/core", "check_canceled") + "()?", post}, true
		}
	case "jsobj":
		switch fo.Name() {
		case "Get":
			return out{r() + ".get(" + p.str(a[0]) + ")", post}, true
		case "Set":
			return out{r() + ".set(" + p.own(a[0]) + ", " + p.value(a[1]) + ")", post}, true
		case "Len":
			return out{r() + ".len().to_i64()", post}, true
		}
	}
	return out{}, false
}

// value writes e as a Value, the type any becomes.
func (p *printer) value(e ast.Expr) string {
	t := p.typeOf(e)
	if isNil(p.f.info(), e) {
		return ".Null"
	}
	switch {
	case isString(t):
		return ".Str(" + p.own(e) + ")"
	case isFloat(t) || isInt(t):
		return ".Num(" + p.str(e) + ")"
	case namedPath(t) == module+"internal/jsobj.Object":
		return ".Object(" + p.own(e) + ")"
	}
	if b, ok := under(t).(*types.Basic); ok && b.Info()&types.IsBoolean != 0 {
		return ".Bool(" + p.str(e) + ")"
	}
	if _, ok := under(t).(*types.Slice); ok {
		return ".List(" + p.own(e) + ")"
	}
	return p.own(e)
}

func (p *printer) sprintf(a []ast.Expr) out {
	f := constant.StringVal(p.f.info().Types[a[0]].Value)
	var b strings.Builder
	n := 1
	for i := 0; i < len(f); i++ {
		if f[i] == '%' && i+1 < len(f) {
			i++
			switch f[i] {
			case '%':
				b.WriteByte('%')
			case 's', 'd', 'v':
				b.WriteString("${" + p.str(a[n]) + "}")
				n++
			default:
				b.WriteString("TODO_%" + string(f[i]))
			}
			continue
		}
		j := i + 1
		for j < len(f) && f[j] != '%' {
			j++
		}
		writeQuoted(&b, f[i:j])
		i = j - 1
	}
	return out{tidy(b.String()), post}
}

func (p *printer) sortBy(x *ast.CallExpr) out {
	info := p.f.info()
	order := qualify(p.ns, module+"internal/jsnum", "ordering")
	switch f := ast.Unparen(x.Args[1]).(type) {
	case *ast.FuncLit:
		var ps []string
		for _, fl := range f.Type.Params.List {
			for _, n := range fl.Names {
				ps = append(ps, snake(n.Name))
			}
		}
		if len(f.Body.List) == 1 {
			if r, ok := f.Body.List[0].(*ast.ReturnStmt); ok {
				return out{p.pst(x.Args[0]) + ".sort_by { " + strings.Join(ps, ", ") + " => " + order + "(" + p.str(r.Results[0]) + ") }", post}
			}
		}
		sub := &printer{world: p.world, consts: p.consts, ns: p.ns, f: p.f, indent: p.indent + 1, unsigned: p.unsigned, changedThrough: p.changedThrough, comments: p.comments, inClosure: true, wrapReturn: order}
		sub.block(f.Body.List, true)
		return out{p.pst(x.Args[0]) + ".sort_by { " + strings.Join(ps, ", ") + " =>\n" + sub.b.String() + strings.Repeat("    ", p.indent) + "}", post}
	case *ast.Ident:
		if c := p.world.fns[info.Uses[f]]; c != nil {
			var caps []string
			if c.lit != nil {
				caps = p.captured(c)
				return out{p.pst(x.Args[0]) + ".sort_by { a, b => " + order + "(" + p.closureName(c) + "(" + strings.Join(append([]string{"a", "b"}, caps...), ", ") + ")) }", post}
			}
		}
	}
	return out{p.pst(x.Args[0]) + ".sort_by { a, b => " + order + "(" + p.pst(x.Args[1]) + "(a, b)) }", post}
}

// passesThrower reports whether a call is given a closure that can fail, whose failures it
// forwards.
func (p *printer) passesThrower(x *ast.CallExpr) bool { return p.world.passesThrower(p.f.info(), x) }

func (w *world) passesThrower(info *types.Info, x *ast.CallExpr) bool {
	for _, a := range x.Args {
		switch a := ast.Unparen(a).(type) {
		case *ast.Ident:
			if c := w.fns[info.Uses[a]]; c != nil && c.lit != nil && c.throws {
				return true
			}
		case *ast.FuncLit:
			found := false
			ast.Inspect(a.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if c := w.callee(info, call); c != nil && c.throws {
						found = true
					}
				}
				return true
			})
			if found {
				return true
			}
		}
	}
	return false
}
