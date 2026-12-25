package main

import (
	"go/types"
	"strings"
	"unicode"
)

const module = "github.com/Broderick-Westrope/pele-go/"

// merged packages share the namespace nova.pele; the rest have their own under it.
var merged = map[string]bool{
	"internal/core": true, "internal/detect": true, "internal/perr": true, "internal/preprocess": true,
	"internal/text": true, "internal/svg": true, "internal/diagrams/common": true, "internal/jsstr": true,
	"internal/jsnum": true, "internal/jsobj": true, "internal/omap": true, "internal/util": true, "internal/jsmath": true,
}

func namespace(pkg string) string {
	rel := strings.TrimPrefix(pkg, module)
	if merged[rel] {
		return "nova.pele"
	}
	last := rel[strings.LastIndex(rel, "/")+1:]
	switch last {
	case "jsjson":
		last = "json"
	case "jsdate":
		last = "date"
	}
	return "nova.pele." + last
}

var reserved = map[string]string{
	"type": "kind", "match": "matched", "move": "moved", "view": "shown", "self": "me", "loop": "looped", "all": "every",
	"scope": "scoped", "test": "probe", "region": "zone", "fn": "func", "const": "fixed", "let": "allow", "mut": "changing",
	"fail": "failed", "try": "attempt", "in": "inside", "is": "same", "as": "like", "str": "text", "where": "place",
	"priv": "hidden", "enum": "kinds", "struct": "record", "race": "contest", "fork": "split", "quote": "quoted",
	"provide": "supply", "buf": "buffer", "copy": "copied", "clone": "cloned", "while": "during", "true": "yes",
	"default": "fallback", "assert": "ensure", "recur": "again", "namespace": "space", "u8": "b8", "bool": "flag", "trait": "quality",
	"impl": "made", "test_": "probe_",
}

func snake(s string) string {
	if s == "_" {
		return s
	}
	r := []rune(s)
	var b strings.Builder
	for i, c := range r {
		if unicode.IsUpper(c) {
			prevLower := i > 0 && (unicode.IsLower(r[i-1]) || unicode.IsDigit(r[i-1]))
			nextLower := i+1 < len(r) && unicode.IsLower(r[i+1])
			if i > 0 && r[i-1] != '_' && (prevLower || nextLower) {
				// IDs, URLs: a plural s does not start a word.
				if !(nextLower && !prevLower && r[i+1] == 's' && (i+2 == len(r) || unicode.IsUpper(r[i+2]))) {
					b.WriteByte('_')
				}
			}
			b.WriteRune(unicode.ToLower(c))
			continue
		}
		b.WriteRune(c)
	}
	out := b.String()
	if x, ok := reserved[out]; ok {
		return x
	}
	return out
}

func upperSnake(s string) string {
	b := snake(s)
	for k, v := range reserved {
		if v == b && snakeRaw(s) == k {
			b = k
		}
	}
	return strings.ToUpper(b)
}

func snakeRaw(s string) string { return strings.ToLower(s) }

func camel(s string) string {
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func qualify(from, pkg, name string) string {
	ns := namespace(pkg)
	if ns == from {
		return name
	}
	return ns + "." + name
}

func isInt(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Info()&types.IsInteger != 0
}

func isFloat(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Info()&types.IsFloat != 0
}

func isString(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

func isBuilder(t types.Type) bool { return namedPath(t) == "strings.Builder" }

func isCopy(t types.Type) bool { return isCopyDepth(t, 0) }

func isCopyDepth(t types.Type, d int) bool {
	if d > 6 {
		return false
	}
	switch namedPath(t) {
	case "strings.Builder", module + "internal/jsobj.Object":
		return false
	}
	switch u := under(t).(type) {
	case *types.Basic:
		return u.Info()&types.IsString == 0
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !isCopyDepth(u.Field(i).Type(), d+1) {
				return false
			}
		}
		return true
	case *types.Array:
		return isCopyDepth(u.Elem(), d+1)
	case *types.Pointer:
		return isCopyDepth(u.Elem(), d+1)
	}
	return false
}

func isSrc(t types.Type) bool { return namedPath(t) == module+"internal/diagrams/common.Src" }

// nullable lists the types whose pointers may be nil, and so become an Option.
var nullable = map[string]bool{
	"internal/jsdate.Date": true, "diagrams/quadrant.quadrantText": true, "diagrams/agentflow.flowText": true,
	"internal/diagrams/flowchart.FlowText": true, "internal/diagrams/flowchart.FlowVariant": true, "internal/text.MathMarkup": true,
	"diagrams/sequence.seqText": true, "diagrams/sequence.seqBoxData": true, "diagrams/sequence.seqNumbering": true,
	"diagrams/wardley.sizeAst": true, "diagrams/wardley.labelAst": true,
}

func isNullable(t types.Type) bool {
	p, ok := under(t).(*types.Pointer)
	if !ok {
		return false
	}
	if _, basic := under(p.Elem()).(*types.Basic); basic {
		return true
	}
	return nullable[strings.TrimPrefix(namedPath(t), module)]
}
