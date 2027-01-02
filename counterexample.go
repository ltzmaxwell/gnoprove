package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/big"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// cxArgs is what -counterexample adds to the backend's command line:
// Silicon refuses a model without the more complete exhale.
var cxArgs = []string{"--exhaleMode", "1", "--counterexample", "resolved"}

// cxScope is what a model's Viper names can map back to: the Gno names of
// each function, the package's globals, and its struct fields.
type cxScope struct {
	funcs   map[string]*cxFunc   // by Viper method name
	globals map[string]int       // name -> declaration order
	fields  map[string][2]string // Viper field Owner_field -> owner, field
	pos     map[string]string    // Viper method -> file.gno:LINE of its Gno declaration
}

type cxFunc struct {
	order   map[string]int    // every Gno name in scope -> declaration order
	typ     map[string]string // declared type, where the source writes one
	params  map[string]bool
	results []string // "" for an unnamed result
	rtypes  []string
}

// cxScopeOf reads the Gno names straight from the source; the translator's
// renames are undone by name shape in gnoName.
func cxScopeOf(paths []string) *cxScope {
	sc := &cxScope{funcs: map[string]*cxFunc{}, globals: map[string]int{}, fields: map[string][2]string{}, pos: map[string]string{}}
	fset := token.NewFileSet()
	for _, p := range paths {
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		sc.addFile(f)
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				recv := ""
				if fd.Recv != nil && len(fd.Recv.List) > 0 {
					recv = cxRecvName(fd.Recv.List[0].Type)
				}
				sc.pos[ownMethod(recv, fd.Name.Name)] = fmt.Sprintf("%s:%d", filepath.Base(p), fset.Position(fd.Pos()).Line)
			}
		}
	}
	return sc
}

func (sc *cxScope) addFile(f *ast.File) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.ValueSpec:
					if d.Tok == token.VAR {
						for _, n := range s.Names {
							sc.globals[n.Name] = len(sc.globals)
						}
					}
				case *ast.TypeSpec:
					st, ok := s.Type.(*ast.StructType)
					if !ok {
						continue
					}
					for _, fl := range st.Fields.List {
						for _, n := range fl.Names {
							sc.fields[dblUnderscore(s.Name.Name)+"_"+n.Name] = [2]string{s.Name.Name, n.Name}
						}
						if len(fl.Names) == 0 {
							name := strings.TrimPrefix(types2str(fl.Type), "*")
							if i := strings.LastIndexByte(name, '.'); i >= 0 {
								name = name[i+1:]
							}
							sc.fields[dblUnderscore(s.Name.Name)+"_"+name] = [2]string{s.Name.Name, name}
						}
					}
				default:
					unlisted(s, kAny) // an import
				}
			}
		case *ast.FuncDecl:
			fn := &cxFunc{order: map[string]int{}, typ: map[string]string{}, params: map[string]bool{}}
			add := func(n string) {
				if n == "" || n == "_" {
					return
				}
				if _, ok := fn.order[n]; !ok {
					fn.order[n] = len(fn.order)
				}
			}
			recv := ""
			if d.Recv != nil && len(d.Recv.List) > 0 {
				recv = cxRecvName(d.Recv.List[0].Type)
				for _, n := range d.Recv.List[0].Names {
					add(n.Name)
					fn.params[n.Name] = true
					fn.typ[n.Name] = types2str(d.Recv.List[0].Type)
				}
			}
			for _, fl := range d.Type.Params.List {
				for _, n := range fl.Names {
					add(n.Name)
					fn.params[n.Name] = true
					fn.typ[n.Name] = types2str(fl.Type)
				}
			}
			if d.Type.Results != nil {
				for _, fl := range d.Type.Results.List {
					ty := types2str(fl.Type)
					if len(fl.Names) == 0 {
						fn.results = append(fn.results, "")
						fn.rtypes = append(fn.rtypes, ty)
					}
					for _, n := range fl.Names {
						fn.rtypes = append(fn.rtypes, ty)
						if n.Name == "_" {
							fn.results = append(fn.results, "")
							continue
						}
						fn.results = append(fn.results, n.Name)
						fn.typ[n.Name] = ty
						add(n.Name)
					}
				}
			}
			if d.Body != nil {
				ast.Inspect(d.Body, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.FuncLit:
						return false // lifted into a method of its own
					case *ast.AssignStmt:
						if n.Tok == token.DEFINE {
							for _, e := range n.Lhs {
								if id, ok := e.(*ast.Ident); ok {
									add(id.Name)
								}
							}
						}
					case *ast.ValueSpec:
						for _, id := range n.Names {
							add(id.Name)
							if n.Type != nil {
								fn.typ[id.Name] = types2str(n.Type)
							}
						}
					case *ast.RangeStmt:
						for _, e := range []ast.Expr{n.Key, n.Value} {
							if id, ok := e.(*ast.Ident); ok && n.Tok == token.DEFINE {
								add(id.Name)
							}
						}
					case *ast.TypeSwitchStmt: // its v := is an assignment, visited
					default:
						unlisted(n, kBinds) // only what names a variable
					}
					return true
				})
			}
			sc.funcs[ownMethod(recv, d.Name.Name)] = fn
		default:
			unlisted(d, kAny) // no other declaration there is
		}
	}
}

func cxRecvName(e ast.Expr) string {
	recv := strings.TrimPrefix(types2str(e), "*")
	if i := strings.IndexByte(recv, '['); i >= 0 {
		recv = recv[:i]
	}
	return recv
}

func types2str(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return "*" + types2str(e.X)
	case *ast.SelectorExpr:
		return types2str(e.X) + "." + e.Sel.Name
	case *ast.IndexExpr:
		return types2str(e.X) + "[" + types2str(e.Index) + "]"
	case *ast.ArrayType:
		if e.Len == nil {
			return "[]" + types2str(e.Elt)
		}
		return "[n]" + types2str(e.Elt)
	case *ast.MapType:
		return "map"
	case *ast.FuncType:
		return "func"
	case *ast.InterfaceType:
		return "interface"
	default:
		unlisted(e, 0) // shown as ?
	}
	return "?"
}

var (
	cxShadowRe = regexp.MustCompile(`^(.+)_s\d*$`)
	cxResultRe = regexp.MustCompile(`^res(\d+)$`)
	cxRangeRe  = regexp.MustCompile(`^i_range\d*$`)
)

// gnoName is the Gno spelling of a store variable of fn, or "" when it is
// the translator's own (a temporary, a blank parameter). rank orders the
// line; a higher prio wins when two Viper names spell the same Gno name.
func (fn *cxFunc) gnoName(v string, store map[string]bool) (name string, rank, prio int) {
	if m := cxResultRe.FindStringSubmatch(v); m != nil {
		i, _ := strconv.Atoi(m[1])
		if i < len(fn.results) && fn.results[i] == "" {
			if len(fn.results) == 1 {
				return "result", 1 << 20, 2
			}
			return fmt.Sprintf("result[%d]", i), 1<<20 + i, 2
		}
	}
	if cxRangeRe.MatchString(v) {
		return v, 1 << 19, 1 // the specification's own name for the index
	}
	base, prio := v, 1
	switch {
	case strings.HasSuffix(v, "_l") || strings.HasSuffix(v, "_l$"):
		base, prio = strings.TrimSuffix(strings.TrimSuffix(v, "$"), "_l"), 2
	case cxShadowRe.MatchString(v):
		base, prio = cxShadowRe.FindStringSubmatch(v)[1], 0
	}
	if _, ok := fn.order[base]; !ok {
		if b := strings.TrimSuffix(base, "_g"); b != base {
			base = b
		}
	}
	rank, ok := fn.order[base]
	if !ok {
		return "", 0, 0
	}
	if fn.params[base] && base == v && (store[v+"_l"] || store[v+"_l$"]) {
		// A parameter the body assigns: the Viper parameter keeps the entry value.
		return "old(" + base + ")", rank, 2
	}
	for _, r := range fn.results {
		if r == base {
			return base + " (result)", rank, prio
		}
	}
	return base, rank, prio
}

// typeOf is the declared type behind a Viper store name, or "" when the
// source leaves it to inference.
func (fn *cxFunc) typeOf(v string) string {
	if m := cxResultRe.FindStringSubmatch(v); m != nil {
		if i, _ := strconv.Atoi(m[1]); i < len(fn.results) && fn.results[i] == "" {
			return fn.rtypes[i]
		}
	}
	v = strings.TrimSuffix(strings.TrimSuffix(v, "$"), "_l")
	if m := cxShadowRe.FindStringSubmatch(v); m != nil && !hasKey(fn.order, v) {
		v = m[1]
	}
	return fn.typ[strings.TrimSuffix(v, "_g")]
}

// cxEntry is one `name = value` of a where: line.
type cxEntry struct {
	name, value string
	rank, prio  int
	sub         int
}

// whereLine is the `where:` line for one failing assertion: every model
// entry whose name maps back to Gno, in Gno spelling, and nothing else.
func (sc *cxScope) whereLine(method string, m cxModel) string {
	fn := sc.funcs[method]
	if fn == nil {
		fn = &cxFunc{order: map[string]int{}, params: map[string]bool{}}
	}
	store := map[string]bool{}
	for _, v := range m.store {
		store[v.name] = true
	}
	heap, old := byRef(m.heap), byRef(m.old)
	var out []cxEntry
	add := func(e cxEntry) { out = append(out, e) }

	for _, v := range m.store {
		vname := v.name
		cell := (strings.HasSuffix(vname, "_c") || strings.HasSuffix(vname, "_c$")) && v.typ == "Ref"
		if cell {
			vname = strings.TrimSuffix(strings.TrimSuffix(vname, "$"), "_c")
		}
		name, rank, prio := fn.gnoName(vname, store)
		if name == "" {
			continue
		}
		sub := 0
		if strings.HasPrefix(name, "old(") {
			sub = 1
		}
		if cell {
			if val, ok := cellValue(heap, v.value); ok {
				add(cxEntry{name, val, rank, prio, 0})
			}
			continue
		}
		if val, ok := gnoValue(v.value, v.typ); ok {
			add(cxEntry{name, val, rank, prio, sub})
			continue
		}
		if v.typ != "Ref" || strings.HasPrefix(name, "old(") {
			continue
		}
		// A pointer or struct: its fields, where their names map.
		ty := fn.typeOf(vname)
		cur := sc.refEntries(heap, v.value, name, ty)
		for i, e := range cur {
			add(cxEntry{e[0], e[1], rank, prio, 2 + 2*i})
		}
		if fn.params[strings.TrimSuffix(name, " (result)")] {
			now := map[string]string{}
			for _, e := range cur {
				now[e[0]] = e[1]
			}
			for i, e := range sc.refEntries(old, v.value, name, ty) {
				if now[e[0]] != e[1] {
					add(cxEntry{"old(" + e[0] + ")", e[1], rank, prio, 3 + 2*i})
				}
			}
		}
	}
	for i, g := range sc.globalEntries(heap, old) {
		add(cxEntry{g[0], g[1], 1<<21 + i, 1, 0})
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].rank != out[j].rank {
			return out[i].rank < out[j].rank
		}
		return out[i].sub < out[j].sub
	})
	best := map[string]int{}
	for i, e := range out {
		if j, ok := best[e.name]; !ok || e.prio > out[j].prio {
			best[e.name] = i
		}
	}
	var parts []string
	for i, e := range out {
		if best[e.name] == i {
			parts = append(parts, e.name+" = "+e.value)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "  where: " + strings.Join(parts, ", ")
}

func byRef(fs []cxField) map[string][]cxField {
	out := map[string][]cxField{}
	for _, f := range fs {
		out[f.ref] = append(out[f.ref], f)
	}
	return out
}

// cellValue is what a cell holds: its one ptr_T field.
func cellValue(heap map[string][]cxField, ref string) (string, bool) {
	for _, f := range heap[ref] {
		if strings.HasPrefix(f.field, "ptr_") {
			return gnoValue(f.value, f.typ)
		}
	}
	return "", false
}

// refEntries names what the heap says about the object at ref: *p for a
// pointer to a scalar, p.f for a field whose name maps, len(p) for a slice.
// A declared type ty must agree: unconstrained references may all alias.
func (sc *cxScope) refEntries(heap map[string][]cxField, ref, name, ty string) [][2]string {
	var out [][2]string
	for _, f := range heap[ref] {
		switch {
		case strings.HasPrefix(f.field, "ptr_"):
			if ty != "" && !strings.HasPrefix(ty, "*") {
				continue
			}
			if val, ok := gnoValue(f.value, f.typ); ok {
				out = append(out, [2]string{"*" + name, val})
			}
		case f.field == "slice_len":
			if ty != "" && !strings.HasPrefix(ty, "[") {
				continue
			}
			if val, ok := gnoValue(f.value, f.typ); ok {
				out = append(out, [2]string{"len(" + name + ")", val})
			}
		default:
			of, ok := sc.fields[f.field]
			if !ok || ty != "" && strings.TrimPrefix(ty, "*") != of[0] {
				continue
			}
			sub := name + "." + of[1]
			if val, ok := gnoValue(f.value, f.typ); ok {
				out = append(out, [2]string{sub, val})
			} else if f.typ == "Ref" {
				// A field whose address is taken lives in a cell; a slice
				// field is a header. One level, no further.
				if val, ok := cellValue(heap, f.value); ok {
					out = append(out, [2]string{sub, val})
				}
				for _, g := range heap[f.value] {
					if g.field == "slice_len" {
						if val, ok := gnoValue(g.value, g.typ); ok {
							out = append(out, [2]string{"len(" + sub + ")", val})
						}
					}
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// globalEntries reads package variables off their glob_x fields, and their
// entry value as old(x) where it differs.
func (sc *cxScope) globalEntries(heap, old map[string][]cxField) [][2]string {
	read := func(h map[string][]cxField) map[string]string {
		vals := map[string]string{}
		for _, fs := range h {
			for _, f := range fs {
				g, ok := strings.CutPrefix(f.field, "glob_")
				if !ok {
					continue
				}
				if !hasKey(sc.globals, g) {
					if g = strings.TrimSuffix(g, "_g"); !hasKey(sc.globals, g) {
						continue
					}
				}
				if val, ok := gnoValue(f.value, f.typ); ok {
					vals[g] = val
				} else if val, ok := cellValue(h, f.value); ok && f.typ == "Ref" {
					vals[g] = val
				}
			}
		}
		return vals
	}
	now, then := read(heap), read(old)
	names := make([]string, 0, len(now))
	for g := range now {
		names = append(names, g)
	}
	sort.Slice(names, func(i, j int) bool { return sc.globals[names[i]] < sc.globals[names[j]] })
	var out [][2]string
	for _, g := range names {
		out = append(out, [2]string{g, now[g]})
		if v, ok := then[g]; ok && v != now[g] {
			out = append(out, [2]string{"old(" + g + ")", v})
		}
	}
	return out
}

func hasKey(m map[string]int, k string) bool { _, ok := m[k]; return ok }

var cxNegRe = regexp.MustCompile(`^\(- (\d+)\)$`)

// gnoValue is a model value in Gno spelling: integers, booleans, and concrete
// UTF-8 byte sequences (Gno strings / addresses encoded as Seq[Int]).
func gnoValue(v, typ string) (string, bool) {
	switch typ {
	case "Int":
		if m := cxNegRe.FindStringSubmatch(v); m != nil {
			v = "-" + m[1]
		}
		if _, ok := new(big.Int).SetString(v, 10); ok {
			return v, true
		}
	case "Bool":
		if v == "true" || v == "false" {
			return v, true
		}
	case "Seq[Int]":
		if s, ok := decodeSeqString(v); ok {
			return s, true
		}
	}
	return "", false
}

// decodeSeqString decodes a concrete Viper Seq[Int] counterexample value such
// as `Seq()`, `Seq(100, 101, 110)`, or `[100, 101]` into a Go quoted string.
func decodeSeqString(v string) (string, bool) {
	s := strings.TrimSpace(v)
	var inner string
	switch {
	case strings.HasPrefix(s, "Seq(") && strings.HasSuffix(s, ")"):
		inner = strings.TrimSpace(s[4 : len(s)-1])
	case strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"):
		inner = strings.TrimSpace(s[1 : len(s)-1])
	default:
		return "", false
	}
	if inner == "" {
		return `""`, true
	}
	parts := strings.Split(inner, ",")
	if len(parts) > 128 {
		return "", false
	}
	bs := make([]byte, 0, len(parts))
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if m := cxNegRe.FindStringSubmatch(tok); m != nil {
			return "", false
		}
		n, err := strconv.Atoi(tok)
		if err != nil || n < 0 || n > 255 {
			return "", false
		}
		bs = append(bs, byte(n))
	}
	return strconv.Quote(string(bs)), true
}

var cxVprPosRe = regexp.MustCompile(`\s*\([^()]*\.vpr@[^()]*\)$`)

// assertionKey names a backend error without the generated file: the Gno
// declaration it falls in, and the message less its .vpr position.
func (sc *cxScope) assertionKey(errLine string, ranges []methodRange) string {
	msg := strings.TrimSpace(errLine)
	if j := strings.Index(msg, "] "); strings.HasPrefix(msg, "[") && j > 0 {
		msg = msg[j+2:]
	}
	msg = cxVprPosRe.ReplaceAllString(msg, "")
	pos := "?"
	if m := posRe.FindStringSubmatch(errLine); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && sc.pos[methodAt(ranges, n)] != "" {
			pos = sc.pos[methodAt(ranges, n)]
		}
	}
	return pos + ": " + msg
}

// methodAt is the Viper method a .vpr line falls in, or "".
func methodAt(ranges []methodRange, line int) string {
	for _, r := range ranges {
		if line >= r.start && line <= r.end {
			return r.name
		}
	}
	return ""
}

// whereFor is the where: line under one backend error line, given the
// model text that follows it.
func (sc *cxScope) whereFor(errLine string, after []string, ranges []methodRange) string {
	m := posRe.FindStringSubmatch(errLine)
	if m == nil {
		return ""
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return ""
	}
	return sc.whereLine(methodAt(ranges, n), parseModel(after))
}
