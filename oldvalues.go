package main

import (
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"unicode"
)

// movedName names a result or a local that old(e) reads as a plain value, or "".
// old rewinds memory, not variables: `old(r)` is r now, so `r == old(r)` would
// hold of any r. As a place's base or index a name only says where to look,
// also as an argument beside a place.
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
	}
	return ""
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

func (s *specTrans) refuseMovedOld(e ast.Expr) bool {
	n := s.movedName(e)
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
	return b.String()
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
		if u.Info()&types.IsString != 0 {
			i := t.escapeDerived(fmt.Sprintf("byte%d", len(v)))
			return []string{fmt.Sprintf("(forall %s: Int :: {%s[%s]} 0 <= %s && %s < |%s| ==> inU8(%s[%s]))", i, v, i, i, i, v, v, i)}, true
		}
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
	case *types.Array, *types.Interface:
		return nil, false
	}
	return nil, true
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
