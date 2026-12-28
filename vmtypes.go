package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
)

// lineMsg is a line of a file and what is wrong there.
type lineMsg struct {
	line int
	msg  string
}

// otherOnVM lists the lines of file self where a value has another type on the
// VM than in go/types, which decides an ==, a switch, a map key or the end of
// a big shift:
//   - 1<<n beside a constant is compared as a number of any size;
//   - a comparison put where a named bool goes stays a bool;
//   - p, ok = m[k], a range with =, f(g()) and return g() do not turn an
//     unnamed type, or the bool ok, into a named one, though p = m[k] does.
func otherOnVM(gofs []*ast.File, fset *token.FileSet, info *types.Info, pkg *types.Package, self string) []lineMsg {
	var out []lineMsg
	for _, f := range gofs {
		if filepath.Base(fset.Position(f.Pos()).Filename) != self {
			continue
		}
		note := func(n ast.Node, format string, args ...any) {
			out = append(out, lineMsg{fset.Position(n.Pos()).Line, fmt.Sprintf(format, args...)})
		}
		stays := func(n ast.Node, from, to types.Type) {
			if from == nil || to == nil || types.IsInterface(to) || types.Identical(types.Default(from), to) {
				return
			}
			short := types.RelativeTo(pkg)
			note(n, "a %s taken from several values at once and put where a %s goes is unsupported: the VM leaves its type as it is, so name the value first and assign it alone", types.TypeString(types.Default(from), short), types.TypeString(to, short))
		}
		turned := map[ast.Expr]bool{} // comparisons whose place does give them the named type
		var results []*types.Tuple    // of the functions around the node
		var walk func(ast.Node) bool
		walk = func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl, *ast.FuncLit:
				var sig *types.Signature
				if d, ok := x.(*ast.FuncDecl); ok {
					if o := info.Defs[d.Name]; o != nil {
						sig, _ = o.Type().(*types.Signature)
					}
				} else {
					sig, _ = info.TypeOf(x.(ast.Expr)).(*types.Signature)
				}
				if sig == nil {
					return true
				}
				results = append(results, sig.Results())
				if d, ok := x.(*ast.FuncDecl); ok {
					if d.Body != nil {
						ast.Inspect(d.Body, walk)
					}
				} else {
					ast.Inspect(x.(*ast.FuncLit).Body, walk)
				}
				results = results[:len(results)-1]
				return false
			case *ast.ValueSpec:
				if x.Type != nil {
					for _, v := range x.Values {
						markTurned(v, turned)
					}
				}
			case *ast.CallExpr:
				if info.Types[x.Fun].IsType() && len(x.Args) == 1 {
					markTurned(x.Args[0], turned)
					return true
				}
				sig, _ := info.TypeOf(x.Fun).(*types.Signature)
				if sig == nil || len(x.Args) != 1 {
					return true
				}
				if tup, ok := info.TypeOf(x.Args[0]).(*types.Tuple); ok {
					for i := 0; i < tup.Len(); i++ {
						stays(x, tup.At(i).Type(), paramAt(sig, i, false))
					}
				}
			case *ast.ReturnStmt:
				if len(x.Results) != 1 || len(results) == 0 {
					return true
				}
				if tup, ok := info.TypeOf(x.Results[0]).(*types.Tuple); ok {
					want := results[len(results)-1]
					for i := 0; i < min(tup.Len(), want.Len()); i++ {
						stays(x, tup.At(i).Type(), want.At(i).Type())
					}
				}
			case *ast.AssignStmt:
				if len(x.Lhs) != 2 || len(x.Rhs) != 1 {
					return true
				}
				tup, ok := info.TypeOf(x.Rhs[0]).(*types.Tuple)
				if _, call := ast.Unparen(x.Rhs[0]).(*ast.CallExpr); !ok || call {
					return true
				}
				stays(x, tup.At(0).Type(), placeType(info, x.Lhs[0]))
				stays(x, types.Typ[types.Bool], placeType(info, x.Lhs[1])) // go/types gives it the type of its place
			case *ast.RangeStmt:
				if x.Tok != token.ASSIGN {
					return true
				}
				k, v := rangeTypes(info.TypeOf(x.X))
				stays(x, k, placeType(info, x.Key))
				stays(x, v, placeType(info, x.Value))
			case *ast.SwitchStmt:
				if x.Tag != nil && looseShift(x.Tag, info) {
					note(x.Tag, "a switch on %s is unsupported: the VM shifts the constant as a number of any size, so write int(...) around it", types.ExprString(x.Tag))
				}
			case *ast.BinaryExpr:
				if !comparison(x.Op) || info.Types[x].Value != nil {
					return true
				}
				l, r := looseShift(x.X, info), looseShift(x.Y, info)
				same := (x.Op == token.EQL || x.Op == token.NEQ) && plainShift(x.X, info) && plainShift(x.Y, info)
				if !same && (l && (r || looseConst(x.Y, info)) || r && looseConst(x.X, info)) {
					note(x, "%s is unsupported: the VM shifts the constant as a number of any size, so write int(...) around the shift", types.ExprString(x))
				}
				if t, ok := types.Unalias(info.TypeOf(x)).(*types.Named); ok && !turned[x] {
					note(x, "the comparison %s put where a %s goes is unsupported: the VM leaves it a bool, so write %s(...) around it", types.ExprString(x), t.Obj().Name(), t.Obj().Name())
				}
			}
			return true
		}
		ast.Inspect(f, walk)
	}
	return out
}

// markTurned marks the comparisons e, a value that is converted, is made of.
func markTurned(e ast.Expr, turned map[ast.Expr]bool) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		markTurned(x.X, turned)
	case *ast.UnaryExpr:
		markTurned(x.X, turned)
	case *ast.BinaryExpr:
		if turned[x] = true; x.Op == token.LAND || x.Op == token.LOR {
			markTurned(x.X, turned)
			markTurned(x.Y, turned)
		}
	}
}

func comparison(op token.Token) bool {
	switch op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		return true
	}
	return false
}

// looseConst: e is a constant with no type of its own.
func looseConst(e ast.Expr, info *types.Info) bool {
	switch x := e.(type) {
	case *ast.BasicLit:
		return true
	case *ast.ParenExpr:
		return looseConst(x.X, info)
	case *ast.UnaryExpr:
		return looseConst(x.X, info)
	case *ast.BinaryExpr:
		if x.Op == token.SHL || x.Op == token.SHR {
			return looseConst(x.X, info) && info.Types[x.Y].Value != nil
		}
		return looseConst(x.X, info) && looseConst(x.Y, info)
	case *ast.SelectorExpr:
		return looseConst(x.Sel, info)
	case *ast.Ident:
		c, ok := info.Uses[x].(*types.Const)
		if !ok {
			return false
		}
		b, ok := c.Type().(*types.Basic)
		return ok && b.Info()&types.IsUntyped != 0
	}
	return false
}

// looseShift: e is built only from constants with no type, and shifts one of
// them by an amount known when it runs.
func looseShift(e ast.Expr, info *types.Info) bool {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return looseShift(x.X, info)
	case *ast.UnaryExpr:
		return looseShift(x.X, info)
	case *ast.BinaryExpr:
		if x.Op == token.SHL || x.Op == token.SHR {
			return looseShift(x.X, info) || looseConst(x.X, info) && info.Types[x.Y].Value == nil
		}
		if comparison(x.Op) {
			return false
		}
		l, r := looseShift(x.X, info), looseShift(x.Y, info)
		return l && (r || looseConst(x.Y, info)) || r && looseConst(x.X, info)
	}
	return false
}

// plainShift: e is an int constant or a bare shift of one. With == and != the
// VM makes such a shift an int, as Go does; a rune it makes an int too.
func plainShift(e ast.Expr, info *types.Info) bool {
	b, ok := ast.Unparen(e).(*ast.BinaryExpr)
	shift := ok && b.Op == token.SHL && looseConst(b.X, info)
	return types.Identical(info.TypeOf(e), types.Typ[types.Int]) && (shift || looseConst(e, info))
}

// placeType is the type of what is assigned to, nil for nothing, _ and a new
// name.
func placeType(info *types.Info, e ast.Expr) types.Type {
	if e == nil {
		return nil
	}
	if id, ok := e.(*ast.Ident); ok && (id.Name == "_" || info.Defs[id] != nil) {
		return nil
	}
	return info.TypeOf(e)
}
