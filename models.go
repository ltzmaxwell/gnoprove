package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// A library model that says of which type the stored values are ("avl/ledger":
// int64) is true only while every value goes in through its own contracts.
// Two ways around them are refused: a library function that has no contract and
// writes such an object, and an interface whose methods do.

// modelSays is what a shipped predicate without a body tells a proof about the
// object beyond the ticket: whoever hands one in owes it. "" is nothing more.
var modelSays = map[string]string{
	"avl/ledger Tree":      "every value kept in %s is an int64 of at least 0",
	"avl/objects TreeOf_T": "every value kept in %s is a *T that is not nil, and none is kept under two keys",
	"avl/map MapTree":      "no value kept in %s is nil",
	"avl/pkgmap Tree":      "no value kept in %s is nil",
	"avl/set SetTree":      "",
	"bptree/map BTree":     "no value kept in %s is nil, and none is kept under two keys",
	"bptree/set BSetTree":  "",
	"fifo/strlist StrList": "every entry of %s is a string",
	"addrset/set ASet":     "",
	"chain/banker Bank":    "",
	"grc20/ledger Ledger":  "",
	"ownable/owner Owned":  "",
	"uint256/uint256 U256": "",
}

// notePredSays keeps modelSays for pred of the module being read.
func (t *translator) notePredSays(pred string) {
	key := t.specModule + " " + pred
	if t.specModuleArg != "" {
		key = t.specModule + " " + strings.TrimSuffix(pred, "_"+t.specModuleArg) + "_T"
	}
	if says := modelSays[key]; says != "" {
		if t.predSays == nil {
			t.predSays = map[string]string{}
		}
		t.predSays[pred] = strings.Replace(says, "*T ", "*"+t.specModuleArg+" ", 1)
	}
}

// modelWrite is a place where the library type owner may be written.
type modelWrite struct {
	line  int
	owner string // the type's TypeString
	fn    string // FullName of the function whose contract covers it; "" for none
	msg   string
	read  bool // the package reads a value out of such an object
}

// noteAssumedFn records that fn has an assumed contract, and whether its
// clauses say of which type a stored value is.
func (t *translator) noteAssumedFn(fn *types.Func, clauses string) {
	if t.assumedFn == nil {
		t.assumedFn, t.typedModel = map[string]bool{}, map[string]bool{}
	}
	t.assumedFn[fn.FullName()] = true
	if recv := fn.Signature().Recv(); recv != nil && strings.Contains(clauses, ".(") {
		t.typedModel[ownerOf(recv.Type())] = true
	}
}

// ownerOf spells the named type t is, or points to.
func ownerOf(t types.Type) string {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	return spotType(t)
}

// findModelWrites lists those places of file self.
func findModelWrites(gofs []*ast.File, fset *token.FileSet, info *types.Info, pkg *types.Package, self string, s *swallows) []modelWrite {
	var out []modelWrite
	reads := valuesRead(gofs, info)
	tested := append([]types.Type(nil), s.tested...)
	for _, f := range gofs {
		tested = append(tested, testedIfaces(f, info)...)
	}
	for _, f := range gofs {
		if filepath.Base(fset.Position(f.Pos()).Filename) != self {
			continue
		}
		eachConversion(f, info, func(to, from types.Type, at ast.Node) {
			for _, iface := range append([]types.Type{to}, tested...) {
				if iface != to && !types.Implements(from, iface.Underlying().(*types.Interface)) {
					continue
				}
				ms := types.NewMethodSet(iface)
				for i := range ms.Len() {
					m, _, _ := types.LookupFieldOrMethod(from, true, pkg, ms.At(i).Obj().Name())
					fn, ok := m.(*types.Func)
					if !ok || fn.Pkg() == nil || fn.Pkg() == pkg || fn.Signature().Recv() == nil || len(s.mayWrite(fn.FullName())) == 0 {
						continue
					}
					out = append(out, modelWrite{line: fset.Position(at.Pos()).Line, owner: ownerOf(fn.Signature().Recv().Type()),
						msg: fmt.Sprintf("giving a %s to the interface %s is unsupported: %s called through it follows no contract", types.TypeString(from, types.RelativeTo(pkg)), types.TypeString(to, types.RelativeTo(pkg)), fn.Name())})
				}
			}
		})
		ast.Inspect(f, func(n ast.Node) bool {
			x, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn := staticCallee(info, x)
			if fn == nil || fn.Pkg() == nil || fn.Pkg() == pkg {
				return true
			}
			given := []types.Type{}
			if r := fn.Signature().Recv(); r != nil {
				given = append(given, r.Type())
			}
			for _, a := range x.Args {
				given = append(given, info.TypeOf(a))
			}
			for _, g := range given {
				if g == nil {
					continue
				}
				for typ := range s.mayWrite(fn.FullName()) {
					if s.mayReach(g, typ, pkg) {
						out = append(out, modelWrite{line: fset.Position(x.Pos()).Line, owner: typ, fn: fn.FullName(),
							msg: fmt.Sprintf("a call of %s is unsupported: it has no contract and may write a %s", types.ExprString(x.Fun), typ)})
					}
				}
			}
			return true
		})
	}
	for i := range out {
		out[i].read = reads[out[i].owner]
	}
	return out
}

// valuesRead lists the types (spotType) one of whose methods gives a file of
// gofs a value of unknown type, as a result or to a callback that names it.
func valuesRead(gofs []*ast.File, info *types.Info) map[string]bool {
	out := map[string]bool{}
	for _, f := range gofs {
		blind := map[ast.Expr]bool{}        // functions called without looking at a value
		dropped := map[*ast.CallExpr]bool{} // calls whose unknown results go to _
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ExprStmt:
				if c, ok := x.X.(*ast.CallExpr); ok {
					dropped[c] = true
				}
			case *ast.AssignStmt:
				c, ok := x.Rhs[0].(*ast.CallExpr)
				tup, several := info.TypeOf(x.Rhs[0]).(*types.Tuple)
				if ok && several {
					dropped[c] = true
					for i, l := range x.Lhs {
						if id, ok := l.(*ast.Ident); (!ok || id.Name != "_") && has(leadsTo(tup.At(i).Type()), anyType) {
							dropped[c] = false
						}
					}
				}
			case *ast.CallExpr:
				fun := ast.Unparen(x.Fun)
				sig, ok := info.TypeOf(fun).(*types.Signature)
				if !ok || givesAny(sig) && !dropped[x] {
					return true
				}
				blind[fun] = true
				for i, a := range x.Args {
					if p := sig.Params(); i >= p.Len() || runnable(p.At(i).Type()) && !ignoresAny(a, info) {
						blind[fun] = false
					}
				}
			case *ast.SelectorExpr:
				if sel := info.Selections[x]; sel != nil && sel.Kind() != types.FieldVal && !blind[x] {
					if r := sel.Obj().(*types.Func).Signature().Recv(); r != nil {
						out[ownerOf(r.Type())] = true
					}
				}
			}
			return true
		})
	}
	return out
}

func givesAny(sig *types.Signature) bool {
	for i := range sig.Results().Len() {
		if has(leadsTo(sig.Results().At(i).Type()), anyType) {
			return true
		}
	}
	return false
}

// ignoresAny: e is a function literal that names no parameter of an unknown
// type.
func ignoresAny(e ast.Expr, info *types.Info) bool {
	lit, ok := ast.Unparen(e).(*ast.FuncLit)
	if !ok {
		return false
	}
	for _, p := range lit.Type.Params.List {
		for _, id := range p.Names {
			if t := info.TypeOf(p.Type); id.Name != "_" && (t == nil || has(leadsTo(t), anyType)) {
				return false
			}
		}
	}
	return true
}

// testedIfaces is the interfaces with methods that n asserts a value to be.
func testedIfaces(n ast.Node, info *types.Info) []types.Type {
	var out []types.Type
	add := func(e ast.Expr) {
		if t := info.TypeOf(e); t != nil && types.IsInterface(t) && t.Underlying().(*types.Interface).NumMethods() > 0 {
			out = append(out, t)
		}
	}
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.TypeAssertExpr:
			if x.Type != nil {
				add(x.Type)
			}
		case *ast.TypeSwitchStmt:
			for _, c := range x.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					add(e)
				}
			}
		}
		return true
	})
	return out
}

// eachConversion calls f for each value of a concrete type that n puts where
// an interface is declared.
func eachConversion(n ast.Node, info *types.Info, f func(to, from types.Type, at ast.Node)) {
	eachPut(n, info, func(to, from types.Type, at ast.Node) {
		if types.IsInterface(to) && !types.IsInterface(from) {
			f(to, from, at)
		}
	})
}

// eachPut calls f for each value n puts somewhere: what is declared there, the
// value's own type, and where it is written.
func eachPut(n ast.Node, info *types.Info, f func(to, from types.Type, at ast.Node)) {
	give := func(to, from types.Type, at ast.Node) {
		if to != nil && from != nil {
			f(to, from, at)
		}
	}
	// several: vs, or the results of the one call vs is, go to the types to.
	several := func(to func(i int) types.Type, vs []ast.Expr) {
		if len(vs) == 1 {
			if tup, ok := info.TypeOf(vs[0]).(*types.Tuple); ok {
				for i := range tup.Len() {
					give(to(i), tup.At(i).Type(), vs[0])
				}
				return
			}
		}
		for i, v := range vs {
			give(to(i), info.TypeOf(v), v)
		}
	}
	results := func(typ types.Type, body *ast.BlockStmt) {
		sig, ok := typ.(*types.Signature)
		if !ok || body == nil {
			return
		}
		ast.Inspect(body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				several(func(i int) types.Type { return sig.Results().At(i).Type() }, x.Results)
			}
			return true
		})
	}
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if o := info.Defs[x.Name]; o != nil {
				results(o.Type(), x.Body)
			}
		case *ast.FuncLit:
			results(info.TypeOf(x), x.Body)
		case *ast.AssignStmt:
			several(func(i int) types.Type { return info.TypeOf(x.Lhs[i]) }, x.Rhs)
		case *ast.ValueSpec:
			if x.Type != nil {
				several(func(int) types.Type { return info.TypeOf(x.Type) }, x.Values)
			}
		case *ast.RangeStmt:
			if x.Value != nil {
				switch u := typeUnder(info.TypeOf(x.X)).(type) {
				case interface{ Elem() types.Type }:
					give(info.TypeOf(x.Value), u.Elem(), x)
				}
			}
			if m, ok := typeUnder(info.TypeOf(x.X)).(*types.Map); ok && x.Key != nil {
				give(info.TypeOf(x.Key), m.Key(), x)
			}
		case *ast.IndexExpr:
			if m, ok := typeUnder(info.TypeOf(x.X)).(*types.Map); ok {
				give(m.Key(), info.TypeOf(x.Index), x.Index)
			}
		case *ast.CompositeLit:
			for i, e := range x.Elts {
				kv, keyed := e.(*ast.KeyValueExpr)
				if keyed {
					e = kv.Value
				}
				switch u := typeUnder(litType(info.TypeOf(x))).(type) {
				case *types.Struct:
					if !keyed {
						give(u.Field(i).Type(), info.TypeOf(e), e)
					} else if o := info.Uses[kv.Key.(*ast.Ident)]; o != nil {
						give(o.Type(), info.TypeOf(e), e)
					}
				case *types.Map:
					give(u.Key(), info.TypeOf(kv.Key), kv.Key)
					give(u.Elem(), info.TypeOf(e), e)
				case interface{ Elem() types.Type }:
					give(u.Elem(), info.TypeOf(e), e)
				}
			}
		case *ast.CallExpr:
			if info.Types[x.Fun].IsType() {
				several(func(int) types.Type { return info.TypeOf(x.Fun) }, x.Args)
				return true
			}
			sig, ok := info.TypeOf(x.Fun).(*types.Signature)
			if !ok || x.Ellipsis.IsValid() && info.Types[x.Fun].IsBuiltin() {
				return true
			}
			several(func(i int) types.Type {
				p := sig.Params()
				if !x.Ellipsis.IsValid() && sig.Variadic() && i >= p.Len()-1 {
					if s, ok := p.At(p.Len() - 1).Type().(*types.Slice); ok {
						return s.Elem()
					}
					return nil
				}
				if i >= p.Len() {
					return nil
				}
				return p.At(i).Type()
			}, x.Args)
		}
		return true
	})
}

// retype is a value put where another type goes with no conversion written.
type retype struct{ to, from types.Type }

// litType is what a literal noted with typ makes: `{...}` in a []*T is &T{...}.
func litType(typ types.Type) types.Type {
	if p, ok := typeUnder(typ).(*types.Pointer); ok {
		return p.Elem()
	}
	return typ
}

// noteRetypes notes in out each value of n, by where it is written, that becomes
// one of another type and refers to an object: the VM converts it there.
func noteRetypes(n ast.Node, info *types.Info, out map[ast.Node][]retype) {
	note := func(to, from types.Type, at ast.Node) {
		if to == nil || from == nil || types.Identical(to, from) || types.IsInterface(to) || types.IsInterface(from) {
			return
		}
		if _, basic := typeUnder(from).(*types.Basic); !basic {
			out[at] = append(out[at], retype{to, from})
		}
	}
	eachPut(n, info, note)
	ast.Inspect(n, func(n ast.Node) bool { // append(a, b...) takes b as a []T
		if x, ok := n.(*ast.SwitchStmt); ok && x.Tag != nil { // a case is compared as the tag's type, or the tag as its
			for _, c := range x.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					note(info.TypeOf(x.Tag), info.TypeOf(e), e)
					note(info.TypeOf(e), info.TypeOf(x.Tag), x.Tag)
				}
			}
		}
		if x, ok := n.(*ast.CallExpr); ok && x.Ellipsis.IsValid() && len(x.Args) == 2 && info.Types[x.Fun].IsBuiltin() {
			if sl, ok := typeUnder(info.TypeOf(x.Args[0])).(*types.Slice); ok {
				note(types.NewSlice(sl.Elem()), info.TypeOf(x.Args[1]), x.Args[1])
			}
		}
		return true
	})
}

// retypesOf are this package's own.
func (ti *typeIndex) retypesOf() map[ast.Node][]retype {
	if ti.ownPutAs == nil && ti.goInfo != nil {
		ti.ownPutAs = map[ast.Node][]retype{}
		for _, f := range ti.goFiles {
			noteRetypes(f, ti.goInfo, ti.ownPutAs)
		}
	}
	return ti.ownPutAs
}

// refuseModelWrites refuses the places of fd that write an object of a typed
// model around its contracts.
func (t *translator) refuseModelWrites(fd *gnolang.FuncDecl, tis []*typeIndex) {
	for i, ti := range tis {
		if ti == nil || len(t.typedModel) == 0 {
			continue
		}
		for _, w := range ti.modelWrites {
			if d := declAtLine(t.pkgFiles[i], w.line); w.read && t.typedModel[w.owner] && !t.assumedFn[w.fn] && (d == fd || d == nil) {
				t.errs = append(t.errs, fmt.Sprintf("%d: %s, and the model in use says what a %s holds", w.line, w.msg, w.owner))
			}
		}
	}
}
