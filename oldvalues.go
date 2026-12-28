package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
	"unicode"
)

// movedName names a result or a local that old(e) reads as a plain value, or "".
// old rewinds memory, not variables: `old(r)` is r now, so `r == old(r)` would
// hold of any r. As a place's base or index, or an argument, a name only says
// where to look.
func (s *specTrans) movedName(e ast.Expr) string {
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
		if n := s.movedName(x.X); n != "" {
			return n
		}
		return s.movedName(x.Y)
	case *ast.SelectorExpr:
		if typ := s.typeOfSpec(x.X); typ != nil && isStructValue(typ) {
			return s.movedName(x.X)
		}
	case *ast.IndexExpr:
		if typ := s.typeOfSpec(x.X); typ != nil {
			switch types.Unalias(typ).Underlying().(type) {
			case *types.Array, *types.Basic:
				return s.movedName(x.X)
			}
		}
	case *ast.CallExpr:
		fn, ok := x.Fun.(*ast.Ident)
		if !ok || len(x.Args) != 1 {
			return ""
		}
		if fn.Name == "len" || fn.Name == "cap" || fn.Name == "any" || types.Universe.Lookup(fn.Name) != nil {
			if typ := s.typeOfSpec(x.Args[0]); typ != nil && isMapType(typ) {
				return ""
			}
			return s.movedName(x.Args[0])
		}
	}
	return ""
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
	s.fail("old(%s) reads the variable %s, and old goes back in memory only, so this is unsupported: %s %s", exprText(e), n, n, what)
	return true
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

// inRange is the range a bound variable of typ ranges over, "" for none.
func inRange(name string, typ types.Type) string {
	if w := intWidth(typ); w != "" {
		return fmt.Sprintf("in%s(%s)", w, ident(name))
	}
	return ""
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
