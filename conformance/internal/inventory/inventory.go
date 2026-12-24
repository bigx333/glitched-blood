// Package inventory lists everything a Nova daemon exposes: RPC methods, HTTP
// routes, event types, CLI commands and MCP tools. Generate reads the list
// from the original Go source; Load reads the checked-in copy.
package inventory

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Entry is one thing a client can call or receive.
type Entry struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Scope string `json:"scope,omitempty"` // least authority that may use it: none, agent, full
	// Stream marks RPC methods that answer with a stream of items.
	Stream bool `json:"stream,omitempty"`
	// Exposure says which threads see an MCP tool in tools/list.
	Exposure string   `json:"exposure,omitempty"`
	Flags    []string `json:"flags,omitempty"`
	Aliases  []string `json:"aliases,omitempty"`
	// Unused marks event types that the original declares but never sends.
	Unused bool   `json:"unused,omitempty"`
	Source string `json:"source"`
}

// Inventory groups entries by kind.
type Inventory struct {
	Commit  string  `json:"commit"`
	Methods []Entry `json:"methods"`
	Routes  []Entry `json:"routes"`
	Deltas  []Entry `json:"deltaEvents"`
	Hints   []Entry `json:"hintTables"`
	CLI     []Entry `json:"cli"`
	MCP     []Entry `json:"mcpTools"`
	Browser []Entry `json:"browserMcpTools"`
}

// Sections returns the entry lists with their display names, in table order.
func (i *Inventory) Sections() []Section {
	return []Section{
		{"RPC methods", i.Methods}, {"HTTP routes", i.Routes}, {"Delta events", i.Deltas},
		{"Hint tables", i.Hints}, {"CLI commands", i.CLI}, {"MCP tools", i.MCP}, {"Browser MCP tools", i.Browser},
	}
}

// Section is a titled list of entries.
type Section struct {
	Title   string
	Entries []Entry
}

//go:embed inventory.json
var embedded []byte

// Load returns the checked-in inventory.
func Load() (*Inventory, error) {
	var inv Inventory
	if err := json.Unmarshal(embedded, &inv); err != nil {
		return nil, fmt.Errorf("inventory.json: %w", err)
	}
	return &inv, nil
}

type source struct {
	root   string
	fset   *token.FileSet
	files  map[string]*ast.File
	consts map[string]string
}

// Generate reads the inventory out of the original source tree.
func Generate(root, commit string) (*Inventory, error) {
	s := &source{root: root, fset: token.NewFileSet(), files: map[string]*ast.File{}, consts: map[string]string{}}
	for _, dir := range []string{
		"internal/protocol", "internal/daemon/server", "internal/daemon/accountpool", "internal/daemon/mcp",
		"internal/browsermcp", "internal/poolcli", "internal/daemon/lifecycle", "cmd/nova", "cmd/novad",
	} {
		if err := s.parseDir(dir); err != nil {
			return nil, err
		}
	}
	inv := &Inventory{Commit: commit}
	agent := s.stringSet("internal/protocol/methods.go", "agentAllowedMethods")
	streams := s.caseStrings("internal/daemon/server/server.go", "isStreamingMethod")
	s.eachConst(func(name, val, pos string) {
		switch {
		case (strings.HasPrefix(name, "Method") && strings.HasPrefix(pos, "internal/protocol/")) || name == "methodSubagentPeer":
			scope := "full"
			if agent[val] {
				scope = "agent"
			}
			inv.Methods = append(inv.Methods, Entry{ID: "rpc:" + val, Name: val, Scope: scope, Stream: streams[val], Source: pos})
		case strings.HasPrefix(name, "Table") && strings.HasPrefix(pos, "internal/protocol/events.go"):
			inv.Hints = append(inv.Hints, Entry{ID: "hint:" + val, Name: val, Scope: "full", Source: pos})
		}
	})
	inv.Deltas = s.typedConsts("internal/protocol/events.go", "DeltaKind", "delta:")
	sent, err := s.sentEvents()
	if err != nil {
		return nil, err
	}
	for _, list := range [][]Entry{inv.Hints, inv.Deltas} {
		for i := range list {
			list[i].Unused = !sent[list[i].Name]
		}
	}
	inv.Routes = s.routes()
	inv.CLI = s.cli()
	inv.MCP = s.mcpTools()
	inv.Browser = s.browserTools()
	for _, sec := range inv.Sections() {
		if len(sec.Entries) == 0 {
			return nil, fmt.Errorf("found no %s in %s", sec.Title, root)
		}
		sort.Slice(sec.Entries, func(a, b int) bool { return sec.Entries[a].ID < sec.Entries[b].ID })
	}
	return inv, nil
}

func (s *source) parseDir(dir string) error {
	names, err := filepath.Glob(filepath.Join(s.root, dir, "*.go"))
	if err != nil || len(names) == 0 {
		return fmt.Errorf("no Go files in %s", filepath.Join(s.root, dir))
	}
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(s.fset, n, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(s.root, n)
		s.files[rel] = f
	}
	s.eachConst(func(name, val, _ string) { s.consts[name] = val })
	return nil
}

func (s *source) sortedFiles() []string {
	var out []string
	for n := range s.files {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (s *source) pos(n ast.Node) string {
	p := s.fset.Position(n.Pos())
	rel, _ := filepath.Rel(s.root, p.Filename)
	return rel + ":" + strconv.Itoa(p.Line)
}

func (s *source) eachConst(fn func(name, val, pos string)) {
	for _, file := range s.sortedFiles() {
		for _, d := range s.files[file].Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, sp := range g.Specs {
				v := sp.(*ast.ValueSpec)
				for i, n := range v.Names {
					if i < len(v.Values) {
						if val, ok := s.str(v.Values[i]); ok {
							fn(n.Name, val, s.pos(n))
						}
					}
				}
			}
		}
	}
}

func (s *source) typedConsts(file, typ, prefix string) []Entry {
	var out []Entry
	for _, d := range s.files[file].Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, sp := range g.Specs {
			v := sp.(*ast.ValueSpec)
			if id, ok := v.Type.(*ast.Ident); ok && id.Name == typ {
				val, _ := s.str(v.Values[0])
				out = append(out, Entry{ID: prefix + val, Name: val, Scope: "full", Source: s.pos(v)})
			}
		}
	}
	return out
}

// str evaluates a constant string expression: a literal, a named constant or
// a concatenation of those.
func (s *source) str(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			v, err := strconv.Unquote(e.Value)
			return v, err == nil
		}
	case *ast.Ident:
		v, ok := s.consts[e.Name]
		return v, ok
	case *ast.SelectorExpr:
		v, ok := s.consts[e.Sel.Name]
		return v, ok
	case *ast.BinaryExpr:
		a, ok1 := s.str(e.X)
		b, ok2 := s.str(e.Y)
		return a + b, ok1 && ok2 && e.Op == token.ADD
	}
	return "", false
}

func (s *source) stringSet(file, varName string) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(s.files[file], func(n ast.Node) bool {
		v, ok := n.(*ast.ValueSpec)
		if !ok || v.Names[0].Name != varName {
			return true
		}
		for _, el := range v.Values[0].(*ast.CompositeLit).Elts {
			if k, ok := s.str(el.(*ast.KeyValueExpr).Key); ok {
				out[k] = true
			}
		}
		return false
	})
	return out
}

func (s *source) fn(file, name string) *ast.FuncDecl {
	for _, d := range s.files[file].Decls {
		if f, ok := d.(*ast.FuncDecl); ok && f.Name.Name == name {
			return f
		}
	}
	return nil
}

func (s *source) caseStrings(file, fn string) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(s.fn(file, fn), func(n ast.Node) bool {
		if c, ok := n.(*ast.CaseClause); ok {
			for _, e := range c.List {
				if v, ok := s.str(e); ok {
					out[v] = true
				}
			}
		}
		return true
	})
	return out
}

// routes finds every mux registration, including the pool routes registered in
// loops through the local helper route(method, provider, path).
func (s *source) routes() []Entry {
	scopes := map[string]string{
		"GET /healthz": "none", "POST /api/pair/redeem": "none (pairing code)", "GET /ws": "agent",
		"POST /api/ws-ticket": "agent", "POST /api/attachments": "agent", "GET /api/attachments/{id}": "agent",
		"GET /api/visuals/{id}": "agent", "HEAD /api/pool/api/hello": "none", "GET /api/artifacts/{threadId}/{sha256}": "agent", "POST /api/shutdown": "full",
	}
	var out []Entry
	add := func(pattern string, at ast.Node) {
		if !strings.Contains(pattern, " /") {
			return
		}
		scope := scopes[pattern]
		if scope == "" {
			scope = "pool token"
			if strings.HasSuffix(pattern, "/relay") {
				scope = "full"
			}
		}
		out = append(out, Entry{ID: "http:" + pattern, Name: pattern, Scope: scope, Source: s.pos(at)})
	}
	for _, file := range []string{"internal/daemon/server/server.go", "internal/daemon/accountpool/service.go"} {
		var walk func(n ast.Node, loop map[string][]string)
		walk = func(n ast.Node, loop map[string][]string) {
			ast.Inspect(n, func(n ast.Node) bool {
				if r, ok := n.(*ast.RangeStmt); ok {
					lit, ok1 := r.X.(*ast.CompositeLit)
					id, ok2 := r.Value.(*ast.Ident)
					if !ok1 || !ok2 {
						return true
					}
					var vals []string
					for _, e := range lit.Elts {
						if v, ok := s.str(e); ok {
							vals = append(vals, v)
						}
					}
					walk(r.Body, map[string][]string{id.Name: vals})
					return false
				}
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "HandleFunc" {
					if p, ok := s.str(c.Args[0]); ok {
						add(p, c)
					}
				}
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "route" && len(c.Args) == 3 {
					method := strings.ToUpper(strings.TrimPrefix(c.Args[0].(*ast.SelectorExpr).Sel.Name, "Method"))
					paths := []string{}
					if p, ok := s.str(c.Args[2]); ok {
						paths = append(paths, p)
					} else if v, ok := c.Args[2].(*ast.Ident); ok {
						paths = loop[v.Name]
					}
					for _, p := range paths {
						add(method+" "+s.consts["RoutePrefix"]+p, c)
					}
				}
				return true
			})
		}
		walk(s.files[file], nil)
	}
	return out
}

// sentEvents finds the event types the daemon sends: tables passed to EmitHint
// and values of Table and Kind fields.
func (s *source) sentEvents() (map[string]bool, error) {
	sent := map[string]bool{}
	mark := func(e ast.Expr) {
		if sel, ok := e.(*ast.SelectorExpr); ok {
			sent[s.consts[sel.Sel.Name]] = true
		}
	}
	err := filepath.WalkDir(filepath.Join(s.root, "internal/daemon"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(s.fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "EmitHint") {
					for _, a := range n.Args {
						mark(a)
					}
				}
			case *ast.KeyValueExpr:
				if k, ok := n.Key.(*ast.Ident); ok && (k.Name == "Table" || k.Name == "Kind") {
					mark(n.Value)
				}
			}
			return true
		})
		return nil
	})
	return sent, err
}

func (s *source) mcpTools() []Entry {
	core := s.stringSet("internal/daemon/mcp/tools_discovery.go", "eagerCoreTools")
	captain := s.stringSet("internal/daemon/mcp/tools_discovery.go", "eagerCaptainTools")
	crew := s.stringSet("internal/daemon/mcp/tools_discovery.go", "eagerCrewTools")
	var out []Entry
	for _, file := range s.sortedFiles() {
		if !strings.HasPrefix(file, "internal/daemon/mcp/") {
			continue
		}
		ast.Inspect(s.files[file], func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := c.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "registerTool" {
				return true
			}
			name, ok := s.str(c.Args[0])
			if !ok {
				return true
			}
			var exp []string
			if core[name] {
				exp = append(exp, "all threads")
			}
			if captain[name] {
				exp = append(exp, "captains")
			}
			if crew[name] {
				exp = append(exp, "crew and subagents")
			}
			if exp == nil {
				exp = append(exp, "tool_search")
			}
			out = append(out, Entry{ID: "mcp:" + name, Name: name, Scope: "agent", Exposure: strings.Join(exp, ", "), Source: s.pos(c)})
			return true
		})
	}
	return out
}

func (s *source) browserTools() []Entry {
	var out []Entry
	ast.Inspect(s.files["internal/browsermcp/mcp.go"], func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		if k, ok := kv.Key.(*ast.Ident); !ok || k.Name != "Name" {
			return true
		}
		if v, ok := s.str(kv.Value); ok {
			out = append(out, Entry{ID: "browser:" + v, Name: v, Scope: "browser pane", Source: s.pos(kv)})
		}
		return true
	})
	return out
}

// cli lists the subcommands of nova and novad, the hub subcommands and the
// pool commands both share.
func (s *source) cli() []Entry {
	var out []Entry
	switchCases := func(file, fn, prefix, scope string) {
		f := s.fn(file, fn)
		if f == nil {
			return
		}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CaseClause)
			if !ok || len(c.List) == 0 {
				return true
			}
			var names []string
			for _, e := range c.List {
				if v, ok := s.str(e); ok {
					names = append(names, v)
				}
			}
			if len(names) == 0 {
				return true
			}
			name := prefix + names[0]
			out = append(out, Entry{ID: "cli:" + name, Name: name, Scope: scope, Aliases: names[1:], Flags: s.flagsOf(c), Source: s.pos(c)})
			return false
		})
	}
	switchCases("cmd/nova/cli.go", "dispatchCLI", "nova ", "")
	switchCases("cmd/nova/cli.go", "runHubCLI", "nova hub ", "")
	switchCases("cmd/novad/main.go", "run", "novad ", "")
	ast.Inspect(s.files["internal/poolcli/poolcli.go"], func(n ast.Node) bool {
		v, ok := n.(*ast.ValueSpec)
		if !ok || v.Names[0].Name != "commands" {
			return true
		}
		for _, el := range v.Values[0].(*ast.CompositeLit).Elts {
			e := Entry{Scope: "full", Source: s.pos(el)}
			for _, f := range el.(*ast.CompositeLit).Elts {
				kv := f.(*ast.KeyValueExpr)
				list, _ := kv.Value.(*ast.CompositeLit)
				switch kv.Key.(*ast.Ident).Name {
				case "path":
					var words []string
					for _, w := range list.Elts {
						t, _ := s.str(w)
						words = append(words, t)
					}
					e.Name = "pool " + strings.Join(words, " ")
					e.ID = "cli:" + e.Name
				case "flags":
					for _, w := range list.Elts {
						t, _ := s.str(w)
						e.Flags = append(e.Flags, "--"+t)
					}
				}
			}
			out = append(out, e)
		}
		return false
	})
	return out
}

// flagsOf follows the calls made in a case clause to the function that
// declares the command's flags.
func (s *source) flagsOf(c *ast.CaseClause) []string {
	var flags []string
	ast.Inspect(c, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		var name string
		switch f := call.Fun.(type) {
		case *ast.Ident:
			name = f.Name
		case *ast.SelectorExpr:
			name = f.Sel.Name
		}
		dir := filepath.Dir(s.fset.Position(c.Pos()).Filename)
		for _, file := range s.sortedFiles() {
			if filepath.Join(s.root, filepath.Dir(file)) != dir && name != "Main" {
				continue
			}
			if f := s.fn(file, name); f != nil {
				flags = append(flags, s.declaredFlags(f, file)...)
			}
		}
		return true
	})
	return flags
}

func (s *source) declaredFlags(f *ast.FuncDecl, file string) []string {
	var flags []string
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := c.Fun.(*ast.Ident); ok && strings.HasPrefix(id.Name, "parse") {
			if g := s.fn(file, id.Name); g != nil && g != f {
				flags = append(flags, s.declaredFlags(g, file)...)
			}
			return true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || len(c.Args) < 3 {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "fs" {
			return true
		}
		arg := c.Args[0]
		if strings.HasSuffix(sel.Sel.Name, "Var") {
			arg = c.Args[1]
		}
		if v, ok := s.str(arg); ok {
			flags = append(flags, "--"+v)
		}
		return true
	})
	return flags
}

// Write saves the inventory as indented JSON.
func (i *Inventory) Write(path string) error {
	raw, err := json.MarshalIndent(i, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}
