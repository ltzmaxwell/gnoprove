package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// The VM runs a function literal as the package whose variable keeps it, and
// a declared function as its caller. So a call of a function value owes the
// write check of every body it may run, and nothing a caller hands to another
// package's kept literal may be written there, its own objects included.

const keptWriteMsg = "unsupported: %s may write %s in a function literal another package keeps in a variable: the VM runs it as that package and rejects the write"

// keptLits are the literals of imported packages that one of their variables
// may keep, by type.
func (ix *codeIndex) keptLits(ti *typeIndex) map[ast.Node]bool {
	if ix.libKeeps != nil {
		return ix.libKeeps
	}
	ix.libKeeps, ix.spotIn = map[ast.Node]bool{}, map[ast.Node]*ast.FuncDecl{}
	for path, files := range ti.impAST {
		var kept []types.Type
		anything := false // an interface may hold a literal of any type
		for _, f := range files {
			for _, d := range f.Decls {
				gd, ok := d.(*ast.GenDecl)
				if !ok || gd.Tok != token.VAR {
					continue
				}
				for _, sp := range gd.Specs {
					for _, id := range sp.(*ast.ValueSpec).Names {
						o := ti.objectOf(id)
						if o == nil {
							continue
						}
						holdsType(o.Type(), func(h types.Type) bool {
							switch u := h.Underlying().(type) {
							case *types.Signature:
								kept = append(kept, u)
							case *types.Interface:
								anything = anything || u.NumMethods() == 0
							}
							return false
						})
					}
				}
			}
		}
		for _, f := range files {
			var in *ast.FuncDecl
			spot := map[*ast.FuncLit]bool{}
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.FuncLit)
				if !ok {
					switch x := n.(type) {
					case *ast.FuncDecl:
						in = x
					case *ast.CallExpr:
						ix.usedOnSpot(ti, x, spot)
					default:
						unlisted(x, 0) // kept: nothing says the literal runs on the spot
					}
					return true
				}
				if spot[lit] {
					if in != nil && lit.Pos() < in.End() && !isLibPath(path) {
						ix.spotIn[lit] = in
					}
					return true
				}
				u := ix.lits[lit]
				if anything || u == nil || u.sig == nil || slices.ContainsFunc(kept, func(k types.Type) bool { return types.Identical(k, u.sig) }) {
					ix.libKeeps[lit] = true
				}
				return true
			})
		}
	}
	return ix.libKeeps
}

// usedOnSpot adds the literals call runs or hands over that nothing keeps
// after it returns: such a literal runs only while the code around it does.
func (ix *codeIndex) usedOnSpot(ti *typeIndex, call *ast.CallExpr, spot map[*ast.FuncLit]bool) {
	if lit, ok := ast.Unparen(call.Fun).(*ast.FuncLit); ok {
		spot[lit] = true
	}
	for i, a := range call.Args {
		lit, ok := ast.Unparen(a).(*ast.FuncLit)
		if !ok || ti.isTypeAST(call.Fun) || ti.builtinAST(call.Fun) != "" {
			continue
		}
		cs, all := newWriteScan(ti, ix, false, true).callees(call)
		for _, c := range cs {
			all = all && c.unit != nil && !c.expr && !ix.keepsParam(ti, c.unit, i, true)
		}
		if all && len(cs) > 0 {
			spot[lit] = true
		}
	}
}

// keepsParam: the i-th parameter of u may outlive the call in memory, a
// package's variable or a panic, or, with results, in what u returns.
func (ix *codeIndex) keepsParam(ti *typeIndex, u *codeUnit, i int, results bool) bool {
	ps := paramObjs(ti, u.typ.Params)
	if len(ps) == 0 {
		return true
	}
	s := newWriteScan(ti, ix, false, true)
	s.moves = &writeKinds{}
	s.reach(u, false)
	s.hold(ps[min(i, len(ps)-1)])
	s.run(false)
	for o := range s.held {
		if v, ok := o.(*types.Var); ok && isPkgLevel(v) {
			return true
		}
	}
	return !s.moves.none() || len(s.stored) > 0 || s.thrown || results && len(s.results[u.node]) > 0
}

// unitWrites is what u may write through its i-th parameter (-1: the
// receiver), and whether a literal another package keeps writes any of it.
func (t *translator) unitWrites(u *codeUnit, i int, byExpr bool) (*writeKinds, bool) {
	ix := t.ti.codeIndexOf()
	key := fmt.Sprintf("%p %d %v", u, i, byExpr)
	if k, ok := ix.unitKinds[key]; ok {
		return k, ix.unitKept[key]
	}
	s := newWriteScan(t.ti, ix, false, true)
	s.kinds = &writeKinds{}
	s.reach(u, false)
	s.asCaller[u.node] = byExpr || u.recv == nil
	ps := paramObjs(t.ti, u.typ.Params)
	if i < 0 {
		ps, i = paramObjs(t.ti, u.recv), 0
	}
	if len(ps) > 0 {
		s.hold(ps[min(i, len(ps)-1)])
	}
	s.run(false)
	s.ownersRun()
	lits, kept := ix.keptLits(t.ti), false
	for _, r := range s.order {
		in := ix.spotIn[r.node]
		kept = kept || s.writes[r.node] && (lits[r.node] || in != nil && s.units[in] != nil)
	}
	ix.unitKinds[key], ix.unitKept[key] = s.kinds, kept
	return s.kinds, kept
}

// refuseKeptWrite refuses a call of f when a literal another package keeps
// writes what the call hands it, and reports whether it did.
func (t *translator) refuseKeptWrite(call *gnolang.CallExpr, f *types.Func, i int, byExpr bool, typ types.Type, callee, what string) bool {
	u := t.ti.codeIndexOf().decls[f]
	if u == nil || typ != nil && !holdsRef(typ) {
		return false
	}
	if _, kept := t.unitWrites(u, i, byExpr); !kept {
		return false
	}
	t.errorf(call.GetSpan(), keptWriteMsg, callee, what)
	return true
}

// launderValueCall is launderCall for a function value: every checked body of
// its type that is used as a value may be the one that runs.
func (t *translator) launderValueCall(call *gnolang.CallExpr, args []string, argBase int, pre *[]string, indent string) {
	x := t.fileHolds().calls[spanKey(call.GetSpan())]
	if x == nil || t.ti.isTypeAST(x.Fun) || t.ti.builtinAST(x.Fun) != "" {
		return
	}
	switch fun := ast.Unparen(x.Fun).(type) {
	case *ast.Ident:
		if _, static := t.ti.objectOf(fun).(*types.Func); static {
			return
		}
	case *ast.SelectorExpr:
		if _, static := t.ti.objectOf(fun.Sel).(*types.Func); static {
			return
		}
	default:
		unlisted(fun, 0) // no name to ask, so it is checked as a function value
	}
	ix := t.ti.codeIndexOf()
	cs, _ := newWriteScan(t.ti, ix, false, true).callees(x)
	callee := callText(call.Func)
	unboxed := t.argExprs[call]
	owners := &ownerRuns{}
	hand := func(i int, arg string, typ types.Type, objs []string, e gnolang.Expr, what string) {
		if typ == nil || !holdsRef(typ) || isRealmValueType(typ) || (t.frameMode() && isRuntimeRealmType(typ)) {
			return
		}
		kinds := &writeKinds{}
		there := map[string]*writeKinds{} // what code of another realm writes, which runs as that realm
		for _, c := range cs {
			if c.unit == nil {
				kinds.add(nil)
				continue
			}
			if c.fn != nil && c.fn.Pkg() == t.ti.pkg {
				continue // its own body is checked, and what it asks of a caller
			}
			at := i
			if c.expr { // T.M takes its receiver first
				at--
			}
			k, kept := t.unitWrites(c.unit, at, c.expr)
			if kept {
				t.errorf(call.GetSpan(), keptWriteMsg, callee, what)
				return
			}
			if t.refuseGiven(call, callee, what, objs, typ, func(how int) *writeKinds { return t.unitKindsVia(c.unit, at, c.expr, how) }, false) {
				return
			}
			into := kinds
			if r := foreignCode(t, c.pkg()); r != "" {
				if there[r] == nil {
					there[r] = &writeKinds{}
				}
				into = there[r]
			}
			into.any = into.any || k.any
			owners.join(i, k)
			for _, w := range k.list {
				into.add(w)
			}
		}
		for _, r := range slices.Sorted(maps.Keys(there)) {
			if k := there[r]; !k.none() {
				t.launderCheckValue(arg, typ, objs, e, callee, what, strconv.Itoa(t.rlmTag(r)), true, false, true, k, pre, indent, 0)
			}
		}
		if !kinds.none() {
			t.launderCheckValue(arg, typ, objs, e, callee, what, "", false, false, false, kinds, pre, indent, 0)
		}
		owners.arg(i, objs, typ, what)
	}
	defer func() { t.refuseForeignOwner(call, callee, owners) }()
	if inner, isig := t.multiArg(call); inner != nil {
		for i := 0; i < isig.Results().Len() && argBase+i < len(args); i++ {
			hand(i, args[argBase+i], isig.Results().At(i).Type(), t.launderCallResultObjects(inner, i), nil, fmt.Sprintf("argument %d", i))
		}
		return
	}
	for i, a := range call.Args {
		if argBase+i >= len(args) {
			break
		}
		arg := args[argBase+i]
		if i < len(unboxed) && unboxed[i] != "" {
			arg = unboxed[i]
		}
		hand(i, arg, t.ti.at(a.GetSpan()), t.launderObjects(a), a, launderArgName(a, i))
	}
}
