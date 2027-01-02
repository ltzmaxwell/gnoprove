package main

import (
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// movedName names a result or a local that old(e) reads as a plain value, or "".
// old rewinds memory, not variables: `old(r)` is r now, so `r == old(r)` would
// hold of any r. As a place's base or index a name only says where to look, as
// does an argument beside a place: setSince refuses those the body changed.
func (s *specTrans) movedName(e ast.Expr) string {
	first := func(es ...ast.Expr) string {
		for _, e := range es {
			if e == nil {
				continue
			}
			if n := s.movedName(e); n != "" {
				return n
			}
		}
		return ""
	}
	switch x := e.(type) {
	case *ast.Ident:
		if s.moves(x.Name) {
			return x.Name
		}
	case *ast.ParenExpr:
		return s.movedName(x.X)
	case *ast.UnaryExpr:
		return s.movedName(x.X)
	case *ast.BinaryExpr:
		return first(x.X, x.Y)
	case *ast.TypeAssertExpr:
		return s.movedName(x.X)
	case *ast.CompositeLit:
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			if n := s.movedName(el); n != "" {
				return n
			}
		}
	case *ast.SelectorExpr:
		if typ := s.typeOfSpec(x.X); typ != nil && isStructValue(typ) {
			return s.movedName(x.X)
		}
	case *ast.IndexExpr:
		if s.partOfValue(x.X) {
			return first(x.X, x.Index)
		}
	case *ast.SliceExpr:
		if s.partOfValue(x.X) {
			return first(x.X, x.Low, x.High, x.Max)
		}
	case *ast.CallExpr:
		if inner, ok := quantCall(x); ok {
			return s.movedInQuantifier(inner)
		}
		args := x.Args
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok && s.typeOfSpec(sel.X) != nil {
			args = append([]ast.Expr{sel.X}, args...)
		}
		for _, a := range args {
			if typ := s.typeOfSpec(a); typ != nil && sharesState(typ) {
				return "" // it reads memory: the rest says where
			}
		}
		return first(args...)
	case *ast.StarExpr: // a place in memory: the name says where to look
	default:
		unlisted(x, kValue) // only what reads a variable or holds a value of one
	}
	return ""
}

// movedInQuantifier is movedName for the body of a quantifier inside old(...).
func (s *specTrans) movedInQuantifier(src string) string {
	q, ok := splitQuantifier(strings.TrimSpace(src))
	if !ok {
		e, err := goTree(src)
		if err != nil {
			s.fail("cannot parse `%s`", src)
			return ""
		}
		return s.movedName(e)
	}
	inner := *s
	inner.sc = s.sc.withBound(q.name, s.t.resolveTypeName(q.typ))
	_, body := splitTriggers(q.body)
	n := inner.movedInQuantifier(body)
	if s.err == "" {
		s.err = inner.err
	}
	return n
}

// partOfValue: e is an array or a string that is itself a value, not a place in
// memory: its index then says which value, not where to look.
func (s *specTrans) partOfValue(e ast.Expr) bool {
	typ := s.typeOfSpec(e)
	if typ == nil {
		return false
	}
	switch nonNil(typ).(type) {
	case *types.Array, *types.Basic:
	default:
		return false
	}
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.SelectorExpr:
			if typ := s.typeOfSpec(x.X); typ == nil || !isStructValue(typ) {
				return false
			}
			e = x.X
		case *ast.IndexExpr:
			if !s.partOfValue(x.X) {
				return false
			}
			e = x.X
		case *ast.StarExpr:
			return false
		case *ast.Ident:
			_, local := s.sc.names[x.Name]
			_, body := s.t.bodyNames[x.Name]
			return local || body
		default:
			return true
		}
	}
}

// moves: name is a variable whose value here is not the one it had on entry.
func (s *specTrans) moves(name string) bool {
	if s.sc.bound[name] || s.sc.inPure || s.sc.inPred {
		return false
	}
	if !s.inBody {
		return s.sc.resultVars[name]
	}
	if _, loop := s.t.loopNames[name]; loop {
		return true
	}
	own := s.sc.spelled(name)
	if _, copied := s.t.rename[own]; copied {
		return true
	}
	_, param := s.sc.names[name]
	_, local := s.t.bodyNames[name]
	return local && (!param || s.sc.resultVars[name])
}

// setSince names a variable read anywhere in e that the body may have set since
// the label, "" for the entry: old(xs[i]) would not say which of its values.
func (s *specTrans) setSince(e ast.Expr, label string) (name string) {
	if !s.inBody || s.t.ti == nil || s.t.ti.goFset == nil {
		return ""
	}
	err := visitTree(e, nil, func(n ast.Node, bound map[string]bool) bool {
		if x, ok := n.(*ast.Ident); ok && name == "" && !bound[x.Name] && !s.sc.bound[x.Name] && s.moves(x.Name) && s.t.setBetween(x.Name, label) {
			name = x.Name
		}
		return true
	})
	if err != nil { // what it reads is not known
		s.fail("cannot parse `%s`", specText(e))
	}
	return name
}

// jumpsBy: n holds a jump of one of these kinds, not looking into literals.
func jumpsBy(n ast.Node, kinds ...token.Token) (yes bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		if b, ok := n.(*ast.BranchStmt); ok {
			yes = yes || slices.Contains(kinds, b.Tok)
		}
		_, lit := n.(*ast.FuncLit)
		return !lit
	})
	return yes
}

// setBetween: code sets a variable called name, which lived at the label, on a
// way from there to the rule being read: between the two, or in a loop round it.
func (t *translator) setBetween(name, label string) bool {
	from, here := t.labelAt[label], t.ruleLine
	if label != "" && from == 0 {
		return true // the label stands below the rule, or in another function
	}
	line := func(p token.Pos) int { return t.ti.goFset.Position(p).Line }
	set := false
	for _, f := range t.ti.goFiles {
		if filepath.Base(t.ti.goFset.Position(f.Pos()).Filename) != t.ti.self {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || here < line(fd.Pos()) || here > line(fd.End()) {
				continue
			}
			around := func(n ast.Node) bool { return line(n.Pos()) < here && here <= line(n.End()) }
			var above []ast.Node
			var lits []*ast.FuncLit // the literals the rule stands in: each may run later than the lines below it
			ast.Inspect(fd, func(n ast.Node) bool {
				if l, ok := n.(*ast.FuncLit); ok && around(l) {
					lits = append(lits, l)
				}
				return true
			})
			ast.Inspect(fd, func(n ast.Node) bool {
				if n == nil {
					above = above[:len(above)-1]
					return true
				}
				above = append(above, n)
				var sets []ast.Expr
				switch x := n.(type) {
				case *ast.RangeStmt:
					if x.Tok == token.ASSIGN {
						sets = []ast.Expr{x.Key, x.Value}
					}
				case *ast.AssignStmt:
					sets = x.Lhs
				case *ast.IncDecStmt:
					sets = []ast.Expr{x.X}
				case *ast.CallExpr: // a callee writes through an address: that variable is in memory, where old is right
				default:
					unlisted(n, kWrites) // only what sets a variable
				}
				for _, e := range sets {
					if e == nil {
						continue
					}
					v, _ := t.ti.direct(e).(*types.Var) // (v), v.f and v[i] of an array too
					if v == nil || v.Name() != name || label != "" && line(v.Pos()) >= from || label == "" && !paramOf(fd, v) {
						continue
					}
					at := line(e.Pos())
					flows, again := at >= from && at < here, jumpsBy(fd.Body, token.GOTO)
					for _, l := range lits {
						again = again || e.Pos() < l.Pos() || l.End() <= e.Pos()
					}
					for i, n := range above {
						switch x := n.(type) {
						case *ast.FuncLit:
							again = true // it may run at any time
						case *ast.ForStmt, *ast.RangeStmt:
							again = again || line(n.Pos()) >= from && line(n.Pos()) <= here && here <= line(n.End())
						case *ast.IfStmt:
							if i+1 < len(above) && (above[i+1] == x.Body && x.Else != nil && around(x.Else) || above[i+1] == x.Else && around(x.Body)) {
								flows = false // the other branch
							}
						case *ast.BlockStmt:
							if _, ends := lastOf(x).(*ast.ReturnStmt); ends && !around(x) && !jumpsBy(x, token.BREAK, token.CONTINUE) {
								flows = false
							}
						default:
							unlisted(n, kLoops) // flows stays as it is, and only loops come back
						}
					}
					set = set || flows || again
				}
				return true
			})
		}
	}
	return set
}

func lastOf(b *ast.BlockStmt) ast.Stmt {
	if len(b.List) == 0 {
		return nil
	}
	return b.List[len(b.List)-1]
}

// paramOf: v is a parameter or the receiver of fd, or of a literal in it.
func paramOf(fd *ast.FuncDecl, v *types.Var) bool {
	found := false
	ast.Inspect(fd, func(n ast.Node) bool {
		list, ok := n.(*ast.FieldList)
		found = found || ok && list.Pos() <= v.Pos() && v.Pos() < list.End()
		return true
	})
	return found
}

func (s *specTrans) refuseMovedOld(e ast.Expr, label string) bool {
	n := s.movedName(e)
	if n == "" {
		n = s.setSince(e, label)
	}
	if n == "" {
		return false
	}
	what := "is set by the body"
	if !s.inBody {
		what = "is a result, which has no value on entry"
	}
	s.fail("old(%s) reads the variable %s, and old goes back in memory only, so this is unsupported: %s %s", specText(e), n, n, what)
	return true
}

// specText is e as written.
func specText(e ast.Expr) string {
	var b strings.Builder
	if err := printer.Fprint(&b, token.NewFileSet(), e); err != nil {
		return exprText(e)
	}
	out := b.String()
	ast.Inspect(e, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if inner, ok := quantCall(call); ok {
				out = strings.ReplaceAll(out, "__quant__("+call.Args[0].(*ast.BasicLit).Value+")", inner)
			}
		}
		return true
	})
	return out
}

// nameClash says why the result name n is ambiguous here, or "": the program
// declares the same name, and the reader may mean that one.
func (t *translator) nameClash(n string, sig *types.Signature) string {
	for i := 0; i < sig.Params().Len(); i++ {
		if sig.Params().At(i).Name() == n {
			return "a parameter"
		}
	}
	if recv := sig.Recv(); recv != nil && recv.Name() == n {
		return "the receiver"
	}
	if t.ti.pkg.Scope().Lookup(n) != nil {
		return "a package-level name"
	}
	return ""
}

// valueRange lists what tells a Go value of typ from the rest of the Viper
// type that models it; false when that cannot be said.
func (t *translator) valueRange(v string, typ types.Type, depth int) ([]string, bool) {
	if w := intWidth(typ); w != "" {
		return []string{fmt.Sprintf("in%s(%s)", w, v)}, true
	}
	switch u := nonNil(typ).(type) {
	case *types.Basic:
		if u.Info()&types.IsString == 0 {
			return nil, true
		}
		i := t.escapeDerived(fmt.Sprintf("byte%d", len(v)))
		return []string{fmt.Sprintf("(forall %s: Int :: {%s[%s]} 0 <= %s && %s < |%s| ==> inU8(%s[%s]))", i, v, i, i, i, v, v, i)}, true
	case *types.Struct:
		owner := t.ownerOfType(typ, adtName(""))
		if owner == "" || depth > 6 {
			return nil, false
		}
		var out []string
		for i := 0; i < u.NumFields(); i++ {
			at := slices.IndexFunc(t.fields[owner], func(f structField) bool { return f.name == u.Field(i).Name() })
			if at < 0 {
				return nil, false
			}
			if t.fields[owner][at].viper == "Ref" && isStructValue(u.Field(i).Type()) {
				return nil, false
			}
			in, ok := t.valueRange(v+"."+destructor(owner, u.Field(i).Name()), u.Field(i).Type(), depth+1)
			if !ok {
				return nil, false
			}
			out = append(out, in...)
		}
		return out, true
	}
	return nil, t.shipped && !types.IsInterface(typ) // a reference does not say its type
}

// narrowRange lists the ranges of the integers in typ that are narrower than
// 64 bits: P{300} is no P whose field is a uint8. False when one is out of
// reach here, in an array or behind a reference.
func (t *translator) narrowRange(v string, typ types.Type, depth int) ([]string, bool) {
	if w := intWidth(typ); w != "" {
		if w == "I64" {
			return nil, true
		}
		return []string{fmt.Sprintf("in%s(%s)", w, v)}, true
	}
	st, ok := nonNil(typ).(*types.Struct)
	if !ok || depth > 6 {
		return nil, !holdsNarrow(typ, 0)
	}
	owner := t.ownerOfType(typ, adtName(""))
	var out []string
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !holdsNarrow(f.Type(), 0) {
			continue
		}
		at := slices.IndexFunc(t.fields[owner], func(g structField) bool { return g.name == f.Name() })
		if owner == "" || at < 0 || t.fields[owner][at].viper == "Ref" {
			return nil, false
		}
		in, ok := t.narrowRange(v+"."+destructor(owner, f.Name()), f.Type(), depth+1)
		if !ok {
			return nil, false
		}
		out = append(out, in...)
	}
	return out, true
}

// holdsNarrow: a value of typ holds, in itself, an integer below 64 bits.
func holdsNarrow(typ types.Type, depth int) bool {
	if w := intWidth(typ); w != "" {
		return w != "I64"
	}
	switch u := nonNil(typ).(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if depth > 6 || holdsNarrow(u.Field(i).Type(), depth+1) {
				return true
			}
		}
	case *types.Array:
		return depth > 6 || holdsNarrow(u.Elem(), depth+1)
	}
	return false
}

// lookalikeSpec reports a comment that reads as a contract line and is not one:
// a third slash, a wide or a hidden character where `// @ ` belongs.
func lookalikeSpec(comment string) (clause string, ok bool) {
	text, line := strings.CutPrefix(comment, "//")
	if !line || strings.HasPrefix(text, "//") {
		return "", false
	}
	text = strings.TrimLeftFunc(strings.TrimPrefix(text, "/"), hiddenOrSpace)
	at := false
	for _, mark := range []string{"@", "＠", "﹫"} {
		if rest, found := strings.CutPrefix(text, mark); found {
			text, at = rest, true
		}
	}
	if !at {
		return "", false
	}
	clean := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' {
			return r
		}
		if unicode.IsSpace(r) {
			return ' '
		}
		if hiddenOrSpace(r) {
			return -1
		}
		return r
	}, text))
	_, use := parseUse(clean)
	if !use && !opensClause(clean) && !fileClause(clean) {
		return "", false
	}
	plain := strings.HasPrefix(comment, "// @") && strings.TrimSpace(strings.TrimPrefix(comment, "// @")) == clean
	return clean, !plain
}

// hiddenOrSpace: r leaves no mark on the page.
func hiddenOrSpace(r rune) bool { return unicode.IsSpace(r) || unicode.In(r, unicode.Cf) }

func (sc *specScope) noteClash(name, other string) {
	if other == "" {
		return
	}
	if sc.clash == nil {
		sc.clash = map[string]string{}
	}
	sc.clash[name] = other
}
