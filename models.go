package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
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
	owner string // the type's TypeString; "" for a call that may run code of others
	fn    string // FullName of the function whose contract covers it; "" for none
	msg   string
	read  bool // the package reads a value out of such an object
}

// noteAssumedFn records that fn has an assumed contract, and whether its
// clauses say something of the stored values: their type, or see modelSays.
func (t *translator) noteAssumedFn(fn *types.Func, clauses string) {
	if t.assumedFn == nil {
		t.assumedFn, t.typedModel = map[string]bool{}, map[string]bool{}
	}
	t.assumedFn[fn.FullName()] = true
	says := func(pred string) bool { return specNames(clauses, pred) }
	if recv := fn.Signature().Recv(); recv != nil && (strings.Contains(clauses, ".(") || slices.ContainsFunc(sortedKeys(t.predSays), says)) {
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
func findModelWrites(gofs []*ast.File, fset *token.FileSet, info *types.Info, pkg *types.Package, self string, s *swallows, heldRuns map[string]bool) ([]modelWrite, map[string]bool) {
	var out []modelWrite
	reads := valuesRead(gofs, info)
	held := passedAcross(gofs, info, pkg)
	maps.DeleteFunc(held, func(owner string, _ bool) bool { return !reads[owner] })
	tested := append([]types.Type(nil), s.tested...)
	g := &givers{info: info, pkg: pkg, s: s, bodies: map[*types.Func]*ast.BlockStmt{}, grown: grownLocals(gofs, info)}
	for _, f := range gofs {
		tested = append(tested, testedIfaces(f, info)...)
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				if fn, ok := info.Defs[fd.Name].(*types.Func); ok {
					g.bodies[fn] = fd.Body
				}
			}
		}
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
		note := func(x *ast.CallExpr, what, fn, typ string) {
			out = append(out, modelWrite{line: fset.Position(x.Lparen).Line, owner: typ, fn: fn,
				msg: fmt.Sprintf("a call of %s is unsupported: it has no contract and may write a %s", what, typ)})
		}
		oneOf := func(x *ast.CallExpr, what, key string) { // which one is not known, so no contract speaks for it
			all := map[string]bool{}
			for name := range s.impl[key] {
				maps.Copy(all, s.mayWrite(name))
			}
			for _, typ := range sortedKeys(all) {
				if held[typ] {
					note(x, what, "", typ)
				}
			}
		}
		var call func(x *ast.CallExpr, what string)
		call = func(x *ast.CallExpr, what string) {
			if b := callsBuiltin(info, x); b == "print" || b == "println" {
				for _, a := range x.Args { // it may run a method of each
					for _, m := range printCalls(info, a, info.TypeOf(a)) {
						call(&ast.CallExpr{Fun: m.(*ast.CallExpr).Fun, Lparen: x.Lparen}, b+", which runs Error or String of what it is given,")
					}
				}
				return
			} else if b != "" || info.Types[x.Fun].IsType() {
				return
			}
			fn := namedFunc(info, x.Fun)
			switch {
			case fn == nil: // a function value, which a library may have made
				oneOf(x, what, valueKey(info.TypeOf(x.Fun)))
				return
			case openMethod(fn):
				oneOf(x, what, methodKey(fn))
				return
			case fn.Pkg() == pkg:
				return
			}
			given := []types.Type{}
			if r := fn.Signature().Recv(); r != nil {
				given = append(given, r.Type())
			}
			for _, a := range x.Args {
				given = append(given, info.TypeOf(a))
			}
			for _, typ := range sortedKeys(s.mayWrite(fn.FullName())) {
				if slices.ContainsFunc(given, func(g types.Type) bool { return g != nil && s.mayReach(g, typ, pkg, held[typ]) }) {
					note(x, what, fn.FullName(), typ)
				}
			}
		}
		for _, d := range f.Decls {
			var lits map[*types.Var]bool
			if fd, ok := d.(*ast.FuncDecl); ok {
				lits = onlyLits(fd, info)
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if x, ok := n.(*ast.CallExpr); ok {
					call(x, types.ExprString(x.Fun))
					if runsOthers(x, lits, heldRuns, g) {
						out = append(out, modelWrite{line: fset.Position(x.Lparen).Line, msg: types.ExprString(x.Fun)})
					}
				}
				return true
			})
		}
	}
	for i := range out {
		out[i].read = reads[out[i].owner]
	}
	return out, held
}

// libWrites is the library types of which the code of f may change an object,
// whatever contract the call has.
func (ti *typeIndex) libWrites(f *ast.File) map[string]bool {
	s, info, w := ti.libs, ti.goInfo, map[string]bool{}
	ofKey := func(key string) { // called through a value or an interface
		for name := range s.impl[key] {
			maps.Copy(w, s.mayWrite(name))
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		for _, l := range storeSites(n) {
			if t := info.TypeOf(l); t != nil {
				w[spotType(t)] = true
			}
		}
		switch x := n.(type) {
		case *ast.Ident:
			if fn, ok := info.Uses[x].(*types.Func); ok && fn.Pkg() != ti.pkg {
				maps.Copy(w, s.mayWrite(fn.FullName()))
				if openMethod(fn) {
					ofKey(methodKey(fn))
				}
			} else if ok && openMethod(fn) {
				ofKey(methodKey(fn))
			}
		case *ast.CallExpr:
			switch b := callsBuiltin(info, x); {
			case b == "copy" || b == "append": // writes the elements
				if s, ok := info.TypeOf(x.Args[0]).Underlying().(*types.Slice); ok {
					w[spotType(s.Elem())] = true
				}
			case b == "" && !info.Types[x.Fun].IsType() && namedFunc(info, x.Fun) == nil:
				ofKey(valueKey(info.TypeOf(x.Fun)))
			}
		default:
			unlisted(x, kRuns) // the writes are storeSites'
		}
		return true
	})
	return w
}

// uncheckedWrites: code of the package this run does not check, another file or
// a refused function, may write an object a typed model speaks for, or run code
// of others that holds one. Nothing says what is put there.
func (t *translator) uncheckedWrites() bool {
	here := map[string]bool{}
	for _, ti := range t.pkgTIs {
		if ti != nil && !t.pkgRefused {
			here[ti.self] = true
		}
	}
	seen := map[string]bool{}
	for _, ti := range t.pkgTIs {
		if ti == nil || ti.goInfo == nil {
			continue
		}
		for _, f := range ti.goFiles {
			file := filepath.Base(ti.goFset.Position(f.Pos()).Filename)
			if here[file] || seen[file] || file == ".gnobuiltins.gno" {
				continue
			}
			seen[file] = true
			writes := ti.libWrites(f)
			calls, held := findModelWrites(ti.goFiles, ti.goFset, ti.goInfo, ti.pkg, file, ti.libs, ti.heldRuns)
			for owner := range t.typedModel {
				if writes[owner] || slices.ContainsFunc(calls, func(w modelWrite) bool { return w.owner == owner || w.owner == "" && held[owner] }) {
					return true
				}
			}
		}
	}
	return false
}

// runsOthers: x may run code of another package that is not a library's own.
func runsOthers(x *ast.CallExpr, lits map[*types.Var]bool, heldRuns map[string]bool, g *givers) bool {
	info, pkg := g.info, g.pkg
	if info.Types[x.Fun].IsType() || ownLit(info, x.Fun, lits) {
		return false
	}
	if callsBuiltin(info, x) != "" {
		return printsOthers(info, x)
	}
	fn := namedFunc(info, x.Fun)
	if fn == nil || openMethod(fn) && fn.Exported() {
		return true
	}
	if fn.Pkg() == nil || fn.Pkg() == pkg {
		return false
	}
	if isRealmPath(fn.Pkg().Path()) {
		return true
	}
	held := heldRuns[fn.FullName()] // else it calls at most its function parameters
	given := slices.Clone(x.Args)
	if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && fn.Signature().Recv() != nil {
		given = append(given, sel.X)
	}
	return slices.ContainsFunc(given, func(a ast.Expr) bool {
		if own := namedFunc(info, a); ownLit(info, a, lits) || own != nil && own.Pkg() == pkg && !openMethod(own) {
			sig, ok := typeUnder(info.TypeOf(a)).(*types.Signature)
			body := g.bodies[own]
			if lit, isLit := ast.Unparen(a).(*ast.FuncLit); isLit {
				body = lit.Body
			}
			return held && (!ok || g.gives(sig, body))
		}
		tv := info.Types[a]
		if tv.Type == nil || tv.IsNil() || isRealmType(tv.Type) {
			return false
		}
		return isFuncType(tv.Type) || held && (g.code(tv.Type) || typeReaches(tv.Type, nil, func(h types.Type) bool {
			n, _ := types.Unalias(h).(*types.Named)
			for i := 0; n != nil && n.Obj().Pkg() == pkg && i < n.NumMethods(); i++ {
				if m := n.Method(i); g.gives(m.Signature(), g.bodies[m]) {
					return true
				}
			}
			return false
		}))
	})
}

// givers finds the functions of ours that give a library that calls them code
// of others: by a result, or by a store in what they are handed.
type givers struct {
	info   *types.Info
	pkg    *types.Package
	s      *swallows
	bodies map[*types.Func]*ast.BlockStmt
	grown  map[*types.Var]bool // see grownLocals
	seen   map[*ast.BlockStmt]bool
}

// code: a value of type t may lead to code of others.
func (g *givers) code(t types.Type) bool {
	return t != nil && typeReaches(t, nil, func(h types.Type) bool {
		n, named := types.Unalias(h).(*types.Named)
		return mayBeCode(h) || named && n.Obj().Pkg() != nil && n.Obj().Pkg() != g.pkg && isRealmPath(n.Obj().Pkg().Path()) && runnable(types.NewPointer(h))
	})
}

func (g *givers) gives(sig *types.Signature, body *ast.BlockStmt) bool {
	if g.code(sig.Results()) {
		return true
	}
	if body == nil {
		return slices.ContainsFunc(tupleTypes(sig.Params()), func(t types.Type) bool { return !isFuncType(t) && g.code(t) })
	}
	g.seen = map[*ast.BlockStmt]bool{}
	return g.stores(body)
}

// stores: body, or a function of ours that it calls, stores what may lead to
// code of others somewhere else than in a variable of its own.
func (g *givers) stores(body *ast.BlockStmt) (found bool) {
	if g.seen[body] {
		return false // the first look at it answers
	}
	g.seen[body] = true
	ast.Inspect(body, func(n ast.Node) bool {
		for _, l := range storeSites(n) {
			if _, name := ast.Unparen(l).(*ast.Ident); !name && g.code(g.info.TypeOf(l)) {
				found = true
			}
		}
		if x, ok := n.(*ast.CallExpr); ok && !found {
			found = g.passes(x)
		}
		return !found
	})
	return found
}

// passes: the call x stores such a value, or may.
func (g *givers) passes(x *ast.CallExpr) bool {
	given := func(a ast.Expr) bool { return g.code(g.info.TypeOf(a)) }
	switch b := callsBuiltin(g.info, x); {
	case b == "append":
		id, _ := ast.Unparen(x.Args[0]).(*ast.Ident)
		v, _ := g.info.Uses[id].(*types.Var)
		return len(x.Args) > 1 && given(x.Args[0]) && !g.grown[v] && !g.info.Types[x.Args[0]].IsNil()
	case b != "":
		return b == "copy" && given(x.Args[0])
	case g.info.Types[x.Fun].IsType():
		return false
	}
	if _, lit := ast.Unparen(x.Fun).(*ast.FuncLit); lit {
		return false // its body is read where it stands
	}
	fn := namedFunc(g.info, x.Fun)
	if fn != nil && g.bodies[fn] != nil {
		return g.stores(g.bodies[fn])
	}
	if !slices.ContainsFunc(x.Args, given) {
		return false
	}
	if fn == nil || openMethod(fn) || fn.Pkg() == g.pkg {
		return true
	}
	to := []types.Type{}
	if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && fn.Signature().Recv() != nil {
		to = append(to, g.info.TypeOf(sel.X))
	}
	for _, a := range x.Args {
		to = append(to, g.info.TypeOf(a))
	}
	for typ := range g.s.mayWrite(fn.FullName()) {
		if slices.ContainsFunc(to, func(t types.Type) bool { return t != nil && g.s.mayReach(t, typ, g.pkg, true) }) {
			return true
		}
	}
	return false
}

// passedAcross lists the library types (spotType) of which a value may pass
// between this package and other code, by the types of what passes and by
// what a library's struct shows. A hidden field is reached only by the functions
// of its package, whose types count.
func passedAcross(gofs []*ast.File, info *types.Info, pkg *types.Package) map[string]bool {
	out, seen := map[string]bool{}, map[types.Type]bool{}
	var pass func(typ types.Type)
	tuple := func(tup *types.Tuple) {
		for v := range tup.Variables() {
			pass(v.Type())
		}
	}
	fields := func(u *types.Struct) {
		for f := range u.Fields() {
			if f.Exported() || f.Embedded() {
				pass(f.Type())
			}
		}
	}
	pass = func(typ types.Type) {
		if typ == nil || seen[typ] {
			return
		}
		seen[typ] = true
		n, _ := types.Unalias(typ).(*types.Named)
		if n != nil && n.Obj().Pkg() != pkg {
			out[spotType(n)] = true
		}
		switch u := typ.Underlying().(type) {
		case *types.Pointer:
			pass(u.Elem())
		case *types.Slice:
			pass(u.Elem())
		case *types.Array:
			pass(u.Elem())
		case *types.Map:
			pass(u.Key())
			pass(u.Elem())
		case *types.Tuple:
			tuple(u)
		case *types.Signature:
			tuple(u.Params())
			tuple(u.Results())
		case *types.Interface:
			for m := range u.Methods() {
				pass(m.Type())
			}
		case *types.Struct:
			fields(u)
		}
	}
	called := map[ast.Expr]bool{}
	for _, f := range gofs {
		eachConversion(f, info, func(_, from types.Type, _ ast.Node) { pass(from) })
		ast.Inspect(f, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok {
				if lib := namedOf(info.TypeOf(e)); lib != nil && lib.Obj().Pkg() != pkg {
					if u, ok := lib.Underlying().(*types.Struct); ok {
						fields(u)
					} else {
						pass(lib.Underlying()) // its methods see what it holds
					}
				}
			}
			switch x := n.(type) {
			case *ast.FuncDecl:
				if fn, ok := info.Defs[x.Name].(*types.Func); ok && fn.Exported() {
					pass(fn.Type())
					if r := fn.Signature().Recv(); r != nil {
						pass(r.Type())
					}
				}
			case *ast.ValueSpec:
				for _, id := range x.Names {
					if v, ok := info.Defs[id].(*types.Var); ok && v.Exported() && v.Parent() == pkg.Scope() {
						pass(v.Type())
					}
				}
			case *ast.TypeAssertExpr:
				if x.Type != nil {
					pass(info.TypeOf(x.Type))
				}
			case *ast.CaseClause:
				for _, e := range x.List {
					if tv := info.Types[e]; tv.IsType() {
						pass(tv.Type)
					}
				}
			case *ast.CallExpr:
				called[ast.Unparen(x.Fun)] = true
				if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok {
					called[sel.Sel] = true
				}
				if info.Types[x.Fun].IsType() { // one struct type may convert to another
					for _, a := range x.Args {
						pass(info.TypeOf(a))
					}
					pass(info.TypeOf(x))
					break
				} else if callsBuiltin(info, x) != "" {
					break
				}
				fn := namedFunc(info, x.Fun)
				if fn != nil && fn.Pkg() == pkg && !openMethod(fn) {
					break // its parameters are ours, or passed above
				}
				for _, a := range x.Args {
					pass(info.TypeOf(a))
				}
				if fn == nil || fn.Signature().Recv() != nil || fn.Pkg() == nil || isRealmPath(fn.Pkg().Path()) ||
					slices.ContainsFunc(x.Args, func(a ast.Expr) bool { _, basic := typeUnder(info.TypeOf(a)).(*types.Basic); return !basic }) {
					pass(info.TypeOf(x)) // else what a library makes of numbers and strings is new
				} else {
					for v := range fn.Signature().Results().Variables() {
						if n := namedOf(v.Type()); n == nil || n.Obj().Pkg() != fn.Pkg() {
							pass(v.Type()) // a new list may be one the library keeps too
						}
					}
				}
			case *ast.FuncLit:
				pass(info.TypeOf(x))
			case *ast.Ident:
				switch o := info.Uses[x].(type) {
				case *types.Func: // used as a value
					if !called[x] {
						pass(o.Type())
						if r := o.Signature().Recv(); r != nil {
							pass(r.Type())
						}
					}
				case *types.Var:
					if o.Pkg() != nil && o.Pkg() != pkg && o.Parent() == o.Pkg().Scope() {
						pass(o.Type())
					}
				}
			case *ast.ReturnStmt: // its types are the function's, passed above
			default:
				unlisted(x, kHands) // only what leaves the package, or comes from a library, matters
			}
			return true
		})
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
			default:
				unlisted(x, kRuns) // only a method gives a value of unknown type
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
		default:
			unlisted(x, 0) // nothing else asserts a type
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
				several(func(i int) types.Type {
					if i >= sig.Results().Len() {
						return nil // not Go: more results than declared
					}
					return sig.Results().At(i).Type()
				}, x.Results)
			default:
				unlisted(x, 0) // only a return gives a result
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
			several(func(i int) types.Type {
				if i >= len(x.Lhs) {
					return nil // not Go: more values than names
				}
				return info.TypeOf(x.Lhs[i])
			}, x.Rhs)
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
					if keyed {
						if id, ok := kv.Key.(*ast.Ident); ok && info.Uses[id] != nil {
							give(info.Uses[id].Type(), info.TypeOf(e), e)
						}
					} else if i < u.NumFields() {
						give(u.Field(i).Type(), info.TypeOf(e), e)
					}
				case *types.Map:
					if keyed {
						give(u.Key(), info.TypeOf(kv.Key), kv.Key)
					}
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
		case *ast.KeyValueExpr, *ast.ReturnStmt: // with the literal and the function above
		case *ast.IncDecStmt, *ast.TypeSwitchStmt: // what is put there has the place's type
		default:
			unlisted(x, kWrites|kBinds|kBuilds|kHands) // puts no value anywhere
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
	compared := func(a, b ast.Expr) { // one is made the other's type
		for _, p := range [][2]ast.Expr{{a, b}, {b, a}} {
			if _, basic := typeUnder(info.TypeOf(p[0])).(*types.Basic); !basic {
				note(info.TypeOf(p[0]), info.TypeOf(p[1]), p[1])
			}
		}
	}
	ast.Inspect(n, func(n ast.Node) bool { // append(a, b...) takes b as a []T
		if x, ok := n.(*ast.BinaryExpr); ok && (x.Op == token.EQL || x.Op == token.NEQ) {
			compared(x.X, x.Y)
		}
		if x, ok := n.(*ast.SwitchStmt); ok && x.Tag != nil {
			for _, c := range x.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					compared(x.Tag, e)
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
		held := t.heldModel(ti)
		for _, w := range ti.modelWrites {
			d := declAtLine(t.pkgFiles[i], w.line)
			if w.owner == "" && held != "" && (d == fd || d == nil) {
				t.errs = append(t.errs, fmt.Sprintf("%d: a call of %s is unsupported: it may run code of others, which may write a %s they hold, and the model in use says what a %s holds", w.line, w.msg, held, held))
			}
			if w.read && t.typedModel[w.owner] && !t.assumedFn[w.fn] && (d == fd || d == nil) {
				t.errs = append(t.errs, fmt.Sprintf("%d: %s, and the model in use says what a %s holds", w.line, w.msg, w.owner))
			}
		}
	}
}

// heldModel is a library type a typed model speaks for, one of whose objects
// this package works on while code of others may hold it, or "". Such code
// owes the model nothing.
func (t *translator) heldModel(ti *typeIndex) string {
	for _, owner := range sortedKeys(t.typedModel) {
		if t.pt == nil || !ti.modelHeld[owner] {
			continue
		}
		for c := range t.pt.ofLib[owner] {
			for o := range t.pt.pts[c] {
				if _, out := t.pt.exposed[o]; out || isExt(o) {
					return owner
				}
			}
		}
	}
	return ""
}
