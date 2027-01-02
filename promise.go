package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// A promise is read here and nowhere else: what it names, which fields it
// selects, what it binds. Ask a promise; never search its text.
type promise struct {
	src string
	// Read as Go. If not (raw Viper, a clause that does not parse), names
	// and fields both hold every word, so no question is missed.
	read   bool
	names  map[string]bool // read as a name: not a field, not a bound variable
	fields map[string]bool // selected from a value, x.f
	bound  map[string]bool // the variables its quantifiers bind
}

// readPromise reads the expression of a clause, without its keyword.
func readPromise(src string) *promise {
	p := &promise{src: src, read: true, names: map[string]bool{}, fields: map[string]bool{}, bound: map[string]bool{}}
	err := visitPromise(src, func(n ast.Node, bound map[string]bool) bool {
		maps.Copy(p.bound, bound)
		switch x := n.(type) {
		case *ast.SelectorExpr:
			p.fields[x.Sel.Name] = true
		case *ast.Ident:
			if !bound[x.Name] {
				p.names[x.Name] = true
			}
		default:
			unlisted(n, kBinds) // only a word names a thing; the parts are visited
		}
		return true
	})
	if err == nil {
		return p
	}
	p.read = false
	for _, w := range identWord.FindAllString(blankStrings(src), -1) {
		p.names[w], p.fields[w] = true, true
	}
	return p
}

// readClause reads a whole clause line, keyword included.
func readClause(line string) *promise {
	line = strings.TrimSpace(line)
	for _, kw := range []string{"requires", "ensures", "invariant", "preserves", "decreases"} {
		if rest, ok := cutSpecKW(line, kw); ok {
			return readPromise(rest)
		}
	}
	return readPromise(line)
}

// readRule reads a rule with the predicates it names written out: what they
// name and select is part of it, their parameters are not.
func (t *translator) readRule(src string) *promise {
	p := readPromise(src)
	opened := map[string]bool{}
	for again := true; again; {
		again = false
		for _, n := range slices.Sorted(maps.Keys(p.names)) {
			body, ok := t.predBodies[n]
			if !ok || opened[n] {
				continue
			}
			opened[n], again = true, true
			in := readPromise(body.src)
			maps.Copy(p.fields, in.fields)
			for name := range in.names {
				p.names[name] = p.names[name] || !slices.Contains(body.formals, name)
			}
		}
	}
	return p
}

// goTree is src as Go syntax, its ghost forms turned into calls: ==> into
// implies, a bracketed quantifier into __quant__, unfolding into unfolding(P, e).
func goTree(src string) (ast.Expr, error) {
	return parser.ParseExpr(implications(nestedUnfolding(nestedQuantifier(labelledOld(src)))))
}

// visitPromise calls fn on every node of a promise, inside its quantifiers,
// their triggers and its unfoldings too, with the variables bound there. A
// selected field is seen through its selector alone.
func visitPromise(src string, fn func(n ast.Node, bound map[string]bool) bool) error {
	return visitBound(src, nil, fn)
}

func visitBound(src string, bound map[string]bool, fn func(n ast.Node, bound map[string]bool) bool) error {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil
	}
	if q, ok := splitQuantifier(src); ok {
		inner := map[string]bool{q.name: true}
		maps.Copy(inner, bound)
		triggers, body := splitTriggers(q.body)
		for _, trig := range triggers {
			for _, term := range splitArgs(trig) {
				if err := visitBound(term, inner, fn); err != nil {
					return err
				}
			}
		}
		return visitBound(body, inner, fn)
	}
	if rest, ok := strings.CutPrefix(src, "unfolding "); ok {
		if at := indexTopLevel(rest, " in "); at >= 0 {
			if err := visitBound(rest[:at], bound, fn); err != nil {
				return err
			}
			return visitBound(rest[at+4:], bound, fn)
		}
	}
	e, err := goTree(src)
	if err != nil {
		return err
	}
	return visitTree(e, bound, fn)
}

// visitTree is visitPromise for a promise read already: a quantifier in it is
// the text in a call of __quant__, which a plain walk does not look into.
func visitTree(e ast.Expr, bound map[string]bool, fn func(n ast.Node, bound map[string]bool) bool) error {
	var bad error
	var walk func(n ast.Node) bool
	walk = func(n ast.Node) bool {
		if n == nil || bad != nil {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if inner, ok := quantCall(call); ok {
				bad = visitBound(inner, bound, fn)
				return false
			}
		}
		if !fn(n, bound) {
			return false
		}
		if sel, ok := n.(*ast.SelectorExpr); ok {
			ast.Inspect(sel.X, walk)
			return false
		}
		return true
	}
	ast.Inspect(e, walk)
	return bad
}

// quantCall is the quantifier that nestedQuantifier put into a call.
func quantCall(call *ast.CallExpr) (string, bool) {
	id, ok := call.Fun.(*ast.Ident)
	if !ok || id.Name != "__quant__" || len(call.Args) != 1 {
		return "", false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	inner, err := strconv.Unquote(lit.Value)
	return inner, err == nil
}

// namesAny reports whether one of the promises reads name.
func namesAny(ps []*promise, name string) bool {
	return slices.ContainsFunc(ps, func(p *promise) bool { return p.names[name] })
}

func readAll(srcs []string) []*promise {
	out := make([]*promise, len(srcs))
	for i, s := range srcs {
		out[i] = readClause(s)
	}
	return out
}

// ticket is one permission a promise states: acc(x.f, 1/2), owns(x.f),
// acc(P(x.f)) or P(x), taken apart.
type ticket struct {
	pred string // the predicate it is of, or ""
	root string // the name the place starts at
	path string // the fields after it, ".f.g"; "[]" for an element
	full bool   // the whole ticket, which allows a write
	text string
}

// tickets are the permissions src states, wherever they stand in it.
func tickets(src string) []ticket {
	var out []ticket
	_ = visitPromise(src, func(n ast.Node, _ map[string]bool) bool { // unreadable: specClause refuses it
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		t := ticket{full: true, text: strings.ReplaceAll(types.ExprString(call), " / ", "/")} // a share is written 1/2
		switch place := call.Args[0]; id.Name {
		case "acc", "accAll", "owns", "ownsAll", "reads", "readsAll":
			if len(call.Args) > 1 {
				share := types.ExprString(ast.Unparen(call.Args[1]))
				t.full = share == "write" || share == "1"
			} else {
				t.full = !strings.HasPrefix(id.Name, "reads")
			}
			if p, ok := ast.Unparen(place).(*ast.CallExpr); ok && len(p.Args) > 0 {
				t.pred, place = types.ExprString(p.Fun), p.Args[0]
			}
			t.root, t.path = ticketPlace(place)
			out = append(out, t)
			return false
		default:
			if token.IsExported(id.Name) { // how a predicate is spelled
				t.pred = id.Name
				t.root, t.path = ticketPlace(place)
				out = append(out, t)
			}
		}
		return true
	})
	return out
}

// ticketPlace is the name a place starts at, and its path from there.
func ticketPlace(e ast.Expr) (root, path string) {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name, ""
	case *ast.ParenExpr:
		return ticketPlace(x.X)
	case *ast.StarExpr:
		return ticketPlace(x.X)
	case *ast.TypeAssertExpr:
		return ticketPlace(x.X)
	case *ast.SelectorExpr:
		root, path = ticketPlace(x.X)
		return root, path + "." + x.Sel.Name
	case *ast.IndexExpr:
		root, path = ticketPlace(x.X)
		return root, path + "[]"
	case *ast.SliceExpr:
		return ticketPlace(x.X)
	default:
		unlisted(e, 0) // "": a place that starts at no name
	}
	return "", ""
}

// selectors are the names, sorted, a field of st is selected from: x of x.f,
// (*x).f too.
func selectors(src string, st *types.Struct) []string {
	found := map[string]bool{}
	err := visitPromise(src, func(n ast.Node, bound map[string]bool) bool {
		if x, ok := n.(*ast.SelectorExpr); ok && st != nil {
			if id, ok := bareValue(x.X).(*ast.Ident); ok && !bound[id.Name] && fieldNamed(st, x.Sel.Name) != nil {
				found[id.Name] = true
			}
		}
		return true
	})
	if err != nil && st != nil { // `for each` not yet written out: x . f by its tokens
		toks := specTokens(src)
		for i := range toks {
			if bareAt(toks, i) && i+2 < len(toks) && toks[i+1].tok == token.PERIOD && fieldNamed(st, toks[i+2].lit) != nil {
				found[toks[i].lit] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// bareValue is e without brackets and stars around it.
func bareValue(e ast.Expr) ast.Expr {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			return e
		}
	}
}

// renamed is the promise with the free name from spelled to; fields keep
// their names, and a quantifier's own variable to gives way to a new one, or
// it would capture the name. False when to is read already.
func (p *promise) renamed(from, to string) (string, bool) {
	if from == to {
		return p.src, true
	}
	if !p.read || p.names[to] {
		return "", false
	}
	src := p.src
	if p.bound[to] {
		fresh := to + "_b"
		for p.names[fresh] || p.bound[fresh] {
			fresh += "b"
		}
		src = renameBare(src, to, fresh)
	}
	return renameBare(src, from, to), true
}

func renameBare(src, from, to string) string {
	toks := specTokens(src)
	var edits []specEdit
	for i := range toks {
		if bareAt(toks, i) && toks[i].lit == from {
			edits = append(edits, specEdit{toks[i].pos, toks[i].end, to})
		}
	}
	return applyEdits(src, edits)
}
