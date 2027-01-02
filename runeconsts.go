package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
)

// The VM gives an untyped rune mixed with an untyped int the type int, where
// go/types says rune: `x := 'a' + 1` is an int there. mixedRune finds those.
type mixedRune struct {
	info  *types.Info
	mixed map[*types.Const]bool // constants built that way, in any package
	// packages with a variable that takes such a type
	badPkg map[string]bool
}

// kinds of a constant with no type yet; anything else is notUntyped.
const (
	notUntyped = iota
	untypedInt
	untypedRune
	mixedKind // int on the VM, rune in go/types
)

func (m *mixedRune) kind(e ast.Expr) int {
	switch x := e.(type) {
	case *ast.BasicLit:
		switch x.Kind {
		case token.CHAR:
			return untypedRune
		case token.INT:
			return untypedInt
		}
	case *ast.ParenExpr:
		return m.kind(x.X)
	case *ast.UnaryExpr:
		return m.kind(x.X)
	case *ast.BinaryExpr:
		a := m.kind(x.X)
		switch x.Op {
		case token.SHL, token.SHR:
			return a
		case token.ADD, token.SUB, token.MUL, token.QUO, token.REM, token.AND, token.OR, token.XOR, token.AND_NOT:
			b := m.kind(x.Y)
			if a == notUntyped || b == notUntyped {
				return notUntyped
			}
			if a == b {
				return a
			}
			return mixedKind
		}
	case *ast.SelectorExpr:
		return m.kind(x.Sel)
	case *ast.Ident:
		if c, ok := m.info.Uses[x].(*types.Const); ok {
			b, _ := c.Type().(*types.Basic)
			switch {
			case m.mixed[c]:
				return mixedKind
			case b != nil && b.Kind() == types.UntypedInt:
				return untypedInt
			case b != nil && b.Kind() == types.UntypedRune:
				return untypedRune
			}
		}
	default:
		unlisted(x, 0) // anything else has a type
	}
	return notUntyped
}

// wraps: e is arithmetic of runes with a value past 32 bits. The VM computes
// it in an int32 and wraps, go/types does not.
func (m *mixedRune) wraps(e ast.Expr, v constant.Value) bool {
	if m.kind(e) != untypedRune {
		return false
	}
	n, exact := constant.Int64Val(constant.ToInt(v))
	return !exact || n != int64(int32(n))
}

// mark adds the constants gofs declares with no type from a mixed value.
func (m *mixedRune) mark(gofs []*ast.File) {
	for changed := true; changed; {
		changed = false
		for _, f := range gofs {
			ast.Inspect(f, func(n ast.Node) bool {
				gd, ok := n.(*ast.GenDecl)
				if !ok || gd.Tok != token.CONST {
					return true
				}
				var last *ast.ValueSpec
				for _, sp := range gd.Specs {
					vs := sp.(*ast.ValueSpec)
					if last == nil || len(vs.Values) > 0 {
						last = vs
					}
					for i, nm := range vs.Names {
						c, ok := m.info.Defs[nm].(*types.Const)
						if ok && !m.mixed[c] && last.Type == nil && i < len(last.Values) && m.kind(last.Values[i]) == mixedKind {
							m.mixed[c], changed = true, true
						}
					}
				}
				return false
			})
		}
	}
}

// lines are the lines of file self ("" for a library: outside its functions)
// where a mixed value takes its own type and not one the place gives it:
// checked again with an int put there, the type is another one.
func (m *mixedRune) lines(gofs []*ast.File, fset *token.FileSet, pkg, self string, imp types.Importer) []int {
	was := map[*ast.BinaryExpr]ast.BinaryExpr{}
	var named []ast.Expr
	skip := map[ast.Node]bool{} // where the type does not matter: a constant's declaration, an array length
	at := map[int]bool{}
	for _, f := range gofs {
		ast.Inspect(f, func(n ast.Node) bool {
			switch d := n.(type) {
			case *ast.GenDecl:
				if d.Tok == token.CONST {
					ast.Inspect(d, func(n ast.Node) bool { skip[n] = true; return true })
				}
			case *ast.ArrayType:
				if d.Len != nil {
					ast.Inspect(d.Len, func(n ast.Node) bool { skip[n] = true; return true })
				}
			case *ast.BlockStmt:
				if self == "" {
					return false
				}
			case *ast.ImportSpec:
				p := fset.Position(d.Pos())
				if path, _ := strconv.Unquote(d.Path.Value); m.badPkg[path] && filepath.Base(p.Filename) == self {
					at[p.Line] = true
				}
			default:
				unlisted(d, 0) // an expression: looked at below
			}
			e, ok := n.(ast.Expr)
			if !ok || m.kind(e) != mixedKind {
				return true
			}
			for {
				if p, ok := e.(*ast.ParenExpr); ok {
					e = p.X
				} else if u, ok := e.(*ast.UnaryExpr); ok {
					e = u.X
				} else {
					break
				}
			}
			if b, ok := e.(*ast.BinaryExpr); ok {
				was[b] = *b
			} else {
				named = append(named, e)
			}
			return false
		})
	}
	if len(was)+len(named) == 0 {
		return slices.Sorted(maps.Keys(at))
	}
	note := func(e ast.Expr) {
		if p := fset.Position(e.Pos()); (self == "" || filepath.Base(p.Filename) == self) && !skip[e] {
			at[p.Line] = true
		}
	}
	for b := range was {
		v := "1"
		if c := m.info.Types[b].Value; c != nil && c.Kind() == constant.Int && constant.Sign(c) > 0 {
			v = c.ExactString()
		}
		b.X, b.Op, b.Y = &ast.BasicLit{ValuePos: b.Pos(), Kind: token.INT, Value: v}, token.OR, &ast.BasicLit{ValuePos: b.Y.Pos(), Kind: token.INT, Value: "0"}
	}
	again := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Error: func(error) {}, Importer: imp, DisableUnusedImportCheck: true}
	conf.Check(pkg, fset, gofs, again)
	differs := func(e ast.Expr) bool {
		t := again.Types[e].Type
		return t == nil || !types.Identical(t, m.info.Types[e].Type)
	}
	for b, old := range was {
		if differs(b) {
			note(b)
		}
		*b = old
	}
	for _, e := range named {
		// Another package's constant keeps its type here: asked without the place.
		if sel, ok := e.(*ast.SelectorExpr); ok && isRune(m.info.Types[sel].Type) || !ok && differs(e) {
			note(e)
		}
	}
	return slices.Sorted(maps.Keys(at))
}

func isRune(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && (b.Kind() == types.Int32 || b.Kind() == types.UntypedRune)
}
