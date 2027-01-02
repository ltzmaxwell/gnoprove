package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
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
//   - 1<<n + 1<<n is added as an int whatever its place is, and 1<<n + 1 where
//     no place gives it a type stops the VM;
//   - a comparison put where a named bool goes stays a bool;
//   - p, ok = m[k], a range with =, f(g()) and return g() do not turn an
//     unnamed type, or the bool ok, into a named one, though p = m[k] does;
//   - x[a:b] of a named string or slice is unnamed to the compiler, so nothing
//     turns the value, which still has the name, into an unnamed one;
//   - a comparison converted straight to an interface has no type at all, nor
//     has a constant with no type whose name its block declares again later;
//   - a name that begins as !(a < b), or true && a < b, has no type, and so has
//     a switch on a < b: neither is equal to a bool;
//   - any(nil) and any(1) beside an == or in a switch: the VM drops the any, and
//     nil takes the type of the other side, the constant keeps none;
//   - a whole constant goes into a float32 through a float64: it rounds twice;
//   - a name is a loop's variable to one of them only (loopNames).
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
		loopNames(f, info, func(id *ast.Ident) {
			note(id, "%s is unsupported here: a loop around it declares a %s too, and the VM takes the other one than Go, so rename one", id.Name, id.Name)
		})
		nameless := namelessIn(f, info)
		untyped := func(e ast.Expr) { // e goes where nothing gives it a type
			if looseShift(e, info) && mixedShift(e, info) {
				note(e, "%s where no type is given is unsupported: the VM may stop on it, so write int(...) around the shift", types.ExprString(e))
			}
		}
		begins := func(e ast.Expr) { // e is the first value of a name declared with no type
			untyped(e)
			switch x := ast.Unparen(e).(type) {
			case *ast.BinaryExpr:
				if x.Op == token.SHL || x.Op == token.SHR || comparison(x.Op) {
					return
				}
			case *ast.UnaryExpr:
			default:
				return
			}
			if typelessOnVM(e, info) {
				note(e, "a name that begins as %s is unsupported: the VM gives it no type, so declare the name with its type", types.ExprString(e))
			}
		}
		amount := func(e ast.Expr) {
			if looseShift(e, info) {
				note(e, "shifting by %s is unsupported: the VM may give the amount another type, so name it first", types.ExprString(e))
			}
		}
		eachPut(f, info, func(to, from types.Type, at ast.Node) {
			e, _ := at.(ast.Expr)
			if e != nil && types.IsInterface(to) {
				untyped(e)
			}
			if e == nil || types.IsInterface(to) {
				return
			}
			if _, named := types.Unalias(to).(*types.Named); !named && nameless(e) {
				name := types.TypeString(from, types.RelativeTo(pkg))
				note(e, "%s put where a %s goes is unsupported: the VM leaves it a %s, so write %s(...) around it first", types.ExprString(e), to, name, name)
			}
		})
		eachReuse(f, info, nameless, func(at ast.Node, name string) {
			note(at, "assigning %s is unsupported: it began as a part x[a:b] of a named type, so the VM gives it no name; declare it with its type", name)
		})
		bare := func(x, y ast.Expr, consts bool) {
			for _, e := range [][2]ast.Expr{{x, y}, {y, x}} {
				in := bareInterface(e[0], info)
				if in == nil || !info.Types[in].IsNil() && !(consts && looseResult(e[1], info)) ||
					info.Types[in].IsNil() && (types.IsInterface(info.TypeOf(e[1])) || info.Types[e[1]].IsNil()) {
					continue
				}
				note(e[0], "comparing %s with %s is unsupported: the VM drops the conversion, so put it in a variable first", types.ExprString(e[0]), types.ExprString(e[1]))
				return
			}
		}
		structs := func(at, x, y ast.Expr) {
			a, b := info.TypeOf(x), info.TypeOf(y)
			if a == nil || b == nil { // a program with type errors
				return
			}
			if _, ok := a.Underlying().(*types.Struct); ok && !types.IsInterface(b) && !types.Identical(a, b) {
				name := func(t types.Type) string { return types.TypeString(t, types.RelativeTo(pkg)) }
				note(at, "comparing %s with %s is unsupported: one is a %s and the other a %s, so put one in a variable of the other's type first", types.ExprString(x), types.ExprString(y), name(a), name(b))
			}
		}
		turned := map[ast.Expr]bool{} // comparisons whose place does give them the named type
		var results []*types.Tuple    // of the functions around the node
		var walk func(ast.Node) bool
		walk = func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok && roundsTwice(e, info) {
				note(e, "the constant %s in a float32 is unsupported: the VM rounds a whole number this big twice, so write float32(float64(...)) around it", types.ExprString(e))
				return false
			}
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
			case *ast.Ident:
				if c, ok := info.Uses[x].(*types.Const); ok && looseConst(x, info) && declaredLater(pkg, x, c) {
					note(x, "using the constant %s where this block declares the name again further on is unsupported: the VM gives this use no type, so rename one of them", x.Name)
				}
			case *ast.UnaryExpr:
				if x.Op == token.AND && nameless(x.X) {
					note(x, "%s is unsupported: %s began as a part x[a:b] of a named type, so to the VM this points to a value with no name; declare it with its type", types.ExprString(x), types.ExprString(x.X))
				}
			case *ast.SelectorExpr:
				if m := info.Selections[x]; m != nil && m.Kind() == types.MethodVal && nameless(x.X) && isPointer(m.Obj().Type().(*types.Signature).Recv().Type()) {
					note(x, "%s is unsupported: %s began as a part x[a:b] of a named type, so the VM gives it no name; declare it with its type", types.ExprString(x), types.ExprString(x.X))
				}
			case *ast.ValueSpec:
				if x.Type == nil {
					for _, v := range x.Values {
						begins(v)
					}
				}
				if x.Type != nil && !types.IsInterface(info.TypeOf(x.Type)) {
					for _, v := range x.Values {
						markTurned(v, turned)
					}
				}
			case *ast.CallExpr:
				if info.Types[x.Fun].IsType() && len(x.Args) == 1 {
					arg := ast.Unparen(x.Args[0])
					if !types.IsInterface(info.TypeOf(x.Fun)) {
						markTurned(arg, turned)
					} else if b, ok := arg.(*ast.BinaryExpr); ok && comparison(b.Op) && info.Types[b].Value == nil {
						note(x, "%s is unsupported: the VM gives a comparison put straight in an interface no type, so write bool(...) around it", types.ExprString(x))
					}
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
				if x.Tok == token.SHL_ASSIGN || x.Tok == token.SHR_ASSIGN {
					amount(x.Rhs[0])
				}
				for i, v := range x.Rhs {
					if x.Tok == token.DEFINE && len(x.Lhs) == len(x.Rhs) {
						begins(v)
					} else if len(x.Lhs) == len(x.Rhs) && placeType(info, x.Lhs[i]) == nil {
						untyped(v)
					}
				}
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
				if x.Tag != nil {
					for _, c := range x.Body.List {
						for _, v := range c.(*ast.CaseClause).List {
							bare(x.Tag, v, false)
							structs(v, x.Tag, v)
							if info.Types[v].Value == nil && typelessOnVM(x.Tag, info) {
								note(v, "the case %s of a switch on %s is unsupported: the VM gives what is switched on no type and finds it equal to none that has one, so name it first", types.ExprString(v), types.ExprString(x.Tag))
							}
						}
					}
				}
				if x.Tag != nil && nameless(x.Tag) {
					note(x.Tag, "a switch on %s is unsupported: the VM finds it equal to no constant, so convert it to its type first", types.ExprString(x.Tag))
				}
				if x.Tag != nil && looseShift(x.Tag, info) {
					note(x.Tag, "a switch on %s is unsupported: the VM shifts the constant as a number of any size, so write int(...) around it", types.ExprString(x.Tag))
				}
			case *ast.BinaryExpr:
				if shift := x.Op == token.SHL || x.Op == token.SHR; shift {
					amount(x.Y)
				} else if t := info.TypeOf(x); !comparison(x.Op) && looseShift(x.X, info) && looseShift(x.Y, info) && t != types.Typ[types.Int] {
					note(x, "%s is unsupported: the VM takes two shifted constants together as an int, so write %s(...) around each", types.ExprString(x), types.TypeString(t, types.RelativeTo(pkg)))
				}
				if x.Op == token.ADD && !turned[x] && nameless(x.Y) && looseConst(x.X, info) {
					name := types.TypeString(info.TypeOf(x), types.RelativeTo(pkg))
					note(x, "%s is unsupported: the VM gives it the type of its left part, a constant with none, so write %s(...) around the right one", types.ExprString(x), name)
				}
				if !comparison(x.Op) || info.Types[x].Value != nil {
					return true
				}
				bare(x.X, x.Y, true)
				structs(x, x.X, x.Y)
				if (x.Op == token.EQL || x.Op == token.NEQ) && nameless(x.X) != nameless(x.Y) {
					note(x, "%s is unsupported: the VM finds a part x[a:b] of a named string equal to no constant, so convert it to its type first", types.ExprString(x))
				}
				l, r := looseShift(x.X, info), looseShift(x.Y, info)
				same := (x.Op == token.EQL || x.Op == token.NEQ) && plainShift(x.X, info) && plainShift(x.Y, info)
				if !same && (l && (r || looseConst(x.Y, info)) || r && looseConst(x.X, info)) {
					note(x, "%s is unsupported: the VM shifts the constant as a number of any size, so write int(...) around the shift", types.ExprString(x))
				}
				if t, ok := types.Unalias(info.TypeOf(x)).(*types.Named); ok && !turned[x] {
					note(x, "the comparison %s put where a %s goes is unsupported: the VM leaves it a bool, so write %s(...) around it", types.ExprString(x), t.Obj().Name(), t.Obj().Name())
				}
			case *ast.IncDecStmt, *ast.TypeSwitchStmt: // adds a 1 of x's type; keeps the type found
			default:
				unlisted(x, kWrites|kBinds|kHands) // gives no value a place; a literal's values are eachPut's
			}
			return true
		}
		ast.Inspect(f, walk)
	}
	return out
}

// bareInterface is the nil or the constant that e converts straight to an
// interface, or nil.
func bareInterface(e ast.Expr, info *types.Info) ast.Expr {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok || !info.Types[c.Fun].IsType() || len(c.Args) != 1 || !types.IsInterface(info.TypeOf(c.Fun)) {
		return nil
	}
	arg := ast.Unparen(c.Args[0])
	if tv := info.Types[arg]; tv.IsNil() || tv.Value != nil {
		return arg
	}
	return bareInterface(arg, info)
}

// looseResult: e is a constant with no type of its own, as a comparison of
// two constants is whatever their types.
func looseResult(e ast.Expr, info *types.Info) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.UnaryExpr:
		return looseResult(x.X, info)
	case *ast.BinaryExpr:
		if comparison(x.Op) {
			return info.Types[x].Value != nil
		}
		if x.Op == token.LAND || x.Op == token.LOR {
			return info.Types[x].Value != nil && (looseResult(x.X, info) || looseResult(x.Y, info))
		}
	default:
		unlisted(x, 0) // looseConst answers below
	}
	return looseConst(e, info)
}

// namelessIn says which expressions of f have a named type that the VM's
// compiler takes for the unnamed one below it: x[a:b], and what is made of it.
func namelessIn(f *ast.File, info *types.Info) func(ast.Expr) bool {
	vars := map[types.Object]bool{}
	var is func(e ast.Expr) bool
	is = func(e ast.Expr) bool {
		switch x := ast.Unparen(e).(type) {
		case *ast.SliceExpr:
			t := types.Unalias(info.TypeOf(x))
			_, named := t.(*types.Named)
			return named
		case *ast.Ident:
			return vars[info.ObjectOf(x)]
		case *ast.BinaryExpr:
			return x.Op == token.ADD && (is(x.X) || is(x.Y))
		case *ast.CallExpr:
			id, ok := ast.Unparen(x.Fun).(*ast.Ident)
			return ok && builtinObject(info.Uses[id]) == "append" && len(x.Args) > 0 && is(x.Args[0])
		case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr, *ast.TypeAssertExpr, *ast.UnaryExpr:
			return false // a place and an assertion give their own type, and &x is reported where it stands
		default:
			unlisted(x, kLeads) // has the type it names
		}
		return false
	}
	for again := true; again; {
		again = false
		note := func(name, v ast.Expr) {
			if id, ok := name.(*ast.Ident); ok && info.Defs[id] != nil && !vars[info.Defs[id]] && is(v) {
				vars[info.Defs[id]], again = true, true
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				if x.Tok == token.DEFINE && len(x.Lhs) == len(x.Rhs) {
					for i, v := range x.Rhs {
						note(x.Lhs[i], v)
					}
				}
			case *ast.ValueSpec:
				if x.Type == nil && len(x.Names) == len(x.Values) {
					for i, v := range x.Values {
						note(x.Names[i], v)
					}
				}
			case *ast.RangeStmt, *ast.TypeSwitchStmt, *ast.FuncLit, *ast.FuncDecl:
				// an element, or a written type; := is an AssignStmt
			default:
				unlisted(x, kBinds) // names nothing
			}
			return true
		})
	}
	return is
}

// eachReuse calls f where a variable that nameless names is assigned a value
// that is not nameless too.
func eachReuse(f *ast.File, info *types.Info, nameless func(ast.Expr) bool, do func(at ast.Node, name string)) {
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || as.Tok == token.ADD_ASSIGN {
			return true
		}
		for i, l := range as.Lhs {
			id, ok := ast.Unparen(l).(*ast.Ident)
			if ok && info.Defs[id] == nil && nameless(id) && (len(as.Lhs) != len(as.Rhs) || !nameless(as.Rhs[i])) {
				do(as, id.Name)
			}
		}
		return true
	})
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
	default:
		unlisted(x, 0) // not marked: reported
	}
}

// declaredLater: a block around id, inside the one of c, declares c's name too.
// Its declaration must stand further on, for id means c.
func declaredLater(pkg *types.Package, id *ast.Ident, c *types.Const) bool {
	for s := pkg.Scope().Innermost(id.Pos()); s != nil && s != c.Parent() && s != pkg.Scope(); s = s.Parent() {
		if s.Lookup(id.Name) != nil {
			return true
		}
	}
	return false
}

// roundsTwice: e is a whole constant put in a float32 that a float64 may not
// hold exactly. go/types has rounded its value already, once.
func roundsTwice(e ast.Expr, info *types.Info) bool {
	tv := info.Types[e]
	if tv.Value == nil || !isFloat32Type(tv.Type) || !pastExact(tv.Value) {
		return false
	}
	var whole func(e ast.Expr) bool
	whole = func(e ast.Expr) bool {
		switch x := ast.Unparen(e).(type) {
		case *ast.BasicLit:
			return x.Kind == token.INT || x.Kind == token.CHAR
		case *ast.UnaryExpr:
			return whole(x.X)
		case *ast.BinaryExpr:
			return whole(x.X) && (x.Op == token.SHL || x.Op == token.SHR || whole(x.Y))
		case *ast.CallExpr:
			return len(x.Args) == 1 && isFloat32Type(info.TypeOf(x.Fun)) && whole(x.Args[0])
		case *ast.SelectorExpr:
			return wholeConst(info.Uses[x.Sel])
		case *ast.Ident:
			return wholeConst(info.Uses[x])
		default:
			unlisted(x, 0) // no constant is made of anything else
		}
		return false
	}
	return whole(e)
}

// wholeConst: o is a constant with no type and no fraction, or a float32 made of
// a constant that may have been one.
func wholeConst(o types.Object) bool {
	c, ok := o.(*types.Const)
	if !ok {
		return false
	}
	k := kindOf(c.Type())
	return k == types.UntypedInt || k == types.UntypedRune || k == types.Float32
}

// pastExact: v is 1<<53 or more, up or down: a float64 may not hold it exactly.
func pastExact(v constant.Value) bool {
	f, _ := constant.Float64Val(constant.ToFloat(v))
	return math.Abs(f) >= 1<<53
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
	default:
		unlisted(x, 0) // no constant, or one that names its type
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
	default:
		unlisted(x, 0) // only an operator leaves a shifted constant without a type
	}
	return false
}

// typelessOnVM: e is no constant, yet on the VM it has no type of its own, as a
// constant. An operator gives the type of its left part, unless the right one
// has a type or neither is a constant.
func typelessOnVM(e ast.Expr, info *types.Info) bool {
	if info.Types[e].Value != nil {
		return false
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.UnaryExpr:
		return typelessOnVM(x.X, info)
	case *ast.BinaryExpr:
		if x.Op == token.SHL || x.Op == token.SHR {
			return typelessOnVM(x.X, info) || looseResult(x.X, info)
		}
		return comparison(x.Op) || typelessOnVM(x.X, info) && looseResult(x.Y, info) || typelessOnVM(x.Y, info) && looseResult(x.X, info)
	default:
		unlisted(x, 0) // only an operator leaves a value without a type
	}
	return false
}

// mixedShift: e joins a shifted constant with a constant that is not.
func mixedShift(e ast.Expr, info *types.Info) bool {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return mixedShift(x.X, info)
	case *ast.UnaryExpr:
		return mixedShift(x.X, info)
	case *ast.BinaryExpr:
		if x.Op == token.SHL || x.Op == token.SHR {
			return mixedShift(x.X, info)
		}
		return looseShift(x.X, info) != looseShift(x.Y, info) || mixedShift(x.X, info) || mixedShift(x.Y, info)
	default:
		unlisted(x, 0) // joins nothing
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
