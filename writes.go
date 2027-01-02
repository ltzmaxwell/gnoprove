package main

// T107c: a call into a contract-less /p/ or stdlib function or method runs
// under the caller's ctx (gnoprove-realms.md §6 rows 6-7), so it may write
// through every pointer, slice or map argument it is handed. When the
// points-to result says such an argument may be another realm's object, the
// call owes the same check a direct write owes. Only an object the encoding
// holds as a Ref is asserted (a pointer, slice, map or tree, never a struct
// value, basic value, string or interface holding a value), and only when its
// points-to cell may hold ext: another realm's object (a realm call's result,
// a value read from another realm's variable, a /p/ object a holder may have
// written, a non-crossing parameter from another realm, T118). A library
// result (a fresh unreal object), an own allocation, ext:fresh (an entry's
// argument: unreal until the realm persists it, then its own, T115), and an
// empty cell are never foreign here: an own object, even handed out, still
// carries this realm's stamp.

import (
	"fmt"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// launderCall emits the write check for the writable arguments of a call
// that the library rule hands to /p/ or stdlib code with no assumed contract.
func (t *translator) launderCall(call *gnolang.CallExpr, name string, args []string, argBase int, pre *[]string, indent string) {
	if t.stampMode() != "r" || t.pt == nil || t.ti == nil {
		return
	}
	t.launderAt = call.GetSpan()
	defer func(n int) {
		if len(t.errs) == n {
			t.refuseBag(call)
		}
	}(len(t.errs))
	t.launderIfaceCall(call, args, argBase, pre, indent)
	t.launderValueCall(call, args, argBase, pre, indent)
	if lib, _ := t.libCallSite(call); !lib {
		return
	}
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok {
		return // a function value: not this shape
	}
	isMethodExpr := t.ti.denotesType(sel.X.GetSpan())
	var f *types.Func
	if t.ti.isPackage(sel.X.GetSpan()) {
		f = t.ti.externFuncAt(sel.GetSpan(), string(sel.Sel))
	} else {
		f = t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	}
	if f == nil {
		return
	}
	sig, ok := f.Type().(*types.Signature)
	if !ok || sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		return
	}
	callee := callText(call.Func)
	unboxed := t.argExprs[call]

	type callArgItem struct {
		expr     gnolang.Expr
		typ      types.Type
		viperArg string
		objs     []string
		label    string
		isRecv   bool
		paramIdx int // -1 for receiver, >=0 for parameter
	}
	var items []callArgItem

	// Regular method call receiver (borrow rule #5 applies when receiver is
	// foreign; method expressions do NOT borrow in GnoVM).
	if sig.Recv() != nil && !isMethodExpr && argBase > 0 {
		it := callArgItem{
			expr:     sel.X,
			typ:      t.ti.at(sel.X.GetSpan()),
			viperArg: args[0],
			objs:     t.launderObjects(sel.X),
			label:    "receiver",
			isRecv:   true,
			paramIdx: -1,
		}
		// args[0] is already the embedded field that declares the method, and
		// for a value receiver the copy, not the pointer to it.
		for _, e := range t.ti.embedPath(sel.GetSpan(), string(sel.Sel)) {
			it.expr, it.typ, it.objs = nil, e.Type(), t.launderFieldObjects(it.objs, e.Name())
			it.label += "." + e.Name()
		}
		if p, ok := nonNilRaw(it.typ).Underlying().(*types.Pointer); ok && isValueRecv(sig.Recv().Type()) {
			it.expr, it.typ = nil, p.Elem()
		}
		items = append(items, it)
	}

	// Arguments (either forwarded from a multi-return inner call or direct).
	if inner, isig := t.multiArg(call); inner != nil {
		for i := 0; i < isig.Results().Len() && argBase+i < len(args); i++ {
			isRecv := isMethodExpr && sig.Recv() != nil && i == 0
			pidx := i
			label := fmt.Sprintf("argument %d", i)
			if isMethodExpr && sig.Recv() != nil {
				if isRecv {
					pidx = -1
					label = "receiver"
				} else {
					pidx = i - 1
				}
			}
			items = append(items, callArgItem{
				typ:      isig.Results().At(i).Type(),
				viperArg: args[argBase+i],
				objs:     t.launderCallResultObjects(inner, i),
				label:    label,
				isRecv:   isRecv,
				paramIdx: pidx,
			})
		}
	} else {
		for i, a := range call.Args {
			if argBase+i >= len(args) {
				break
			}
			argExpr := args[argBase+i]
			if i < len(unboxed) && unboxed[i] != "" {
				argExpr = unboxed[i]
			}
			isRecv := isMethodExpr && sig.Recv() != nil && i == 0
			pidx := i
			label := launderArgName(a, i)
			if isMethodExpr && sig.Recv() != nil {
				if isRecv {
					pidx = -1
					label = "receiver"
				} else {
					pidx = i - 1
				}
			}
			items = append(items, callArgItem{
				expr:     a,
				typ:      t.ti.at(a.GetSpan()),
				viperArg: argExpr,
				objs:     t.launderObjects(a),
				label:    label,
				isRecv:   isRecv,
				paramIdx: pidx,
			})
		}
	}

	// v.M() with a pointer receiver passes the address of the struct v holds.
	if len(items) > 0 && items[0].isRecv && isPointer(sig.Recv().Type()) && isStructValue(items[0].typ) {
		items[0].typ, items[0].expr = types.NewPointer(items[0].typ), nil
	}

	// When a dot-receiver /p/ method call borrows a potentially foreign
	// receiver, the callee runs under the receiver's realm (rlm(recv)), not
	// the caller's ctx. Any non-receiver argument the callee writes through
	// must therefore belong to that borrowed realm (even if the argument is
	// owned by the caller — writing a caller-owned object inside a borrowed
	// foreign receiver method panics in GnoVM).
	var borrowedRecv *callArgItem
	var borrowedRealm string
	for idx := range items {
		it := &items[idx]
		if it.isRecv && !isMethodExpr && writableRecv(sig.Recv().Type()) && t.launderBorrows(f, it.objs) {
			borrowedRecv = it
			rvt := ""
			if it.expr != nil {
				rvt = t.viperTypeAt(it.expr)
			} else {
				rvt = t.viperOf(it.typ)
			}
			if rvt == "Ref" {
				ctxName := "1"
				if t.stampMode() != "r" {
					ctxName = "pctx()"
				}
				borrowedRealm = fmt.Sprintf("(%s != null ? rlm(%s) : %s)", it.viperArg, it.viperArg, ctxName)
			}
			break
		}
	}

	// mayWrite counts a write in a closure the call returns; the message says so.
	byClosure := false
	owners := &ownerRuns{}
	defer func() {
		t.refuseForeignOwner(call, callee, owners)
		if borrowedRecv == nil || borrowedRealm == "" {
			return
		}
		for _, param := range slices.Sorted(maps.Keys(owners.kinds)) { // and what a borrowed receiver holds
			if k := owners.kinds[param]; param >= 0 && k.reachedBy(borrowedRecv.typ) {
				t.launderSeen = map[string]bool{}
				t.launderCheckValue(borrowedRecv.viperArg, borrowedRecv.typ, borrowedRecv.objs, borrowedRecv.expr, callee, borrowedRecv.label, borrowedRealm, false, false, false, k, pre, indent, 0)
				t.launderSeen = nil
			}
		}
	}()
	for i := 0; i < sig.Results().Len(); i++ {
		_, isFunc := types.Unalias(sig.Results().At(i).Type()).Underlying().(*types.Signature)
		byClosure = byClosure || isFunc
	}
	for _, it := range items {
		if it.typ == nil || isRealmValueType(it.typ) || (t.frameMode() && isRuntimeRealmType(it.typ)) {
			continue
		}
		if !it.isRecv || borrowedRecv == nil {
			owners.arg(paramIndex(sig, it.paramIdx), it.objs, it.typ, it.label)
		}
		if t.refuseKeptWrite(call, f, it.paramIdx, isMethodExpr, it.typ, callee, it.label) {
			continue
		}
		pidx := it.paramIdx
		if pidx >= 0 && sig.Variadic() && sig.Params().Len() > 0 && pidx >= sig.Params().Len()-1 {
			pidx = sig.Params().Len() - 1
		}
		if it.isRecv {
			if t.refuseGiven(call, callee, it.label, it.objs, it.typ, func(how int) *writeKinds {
				if how == owned { // its own methods run as it does
					return &writeKinds{}
				}
				return t.writeKindsVia(f, -1, isMethodExpr, how)
			}, false) {
				continue
			}
			if !writableRecv(sig.Recv().Type()) {
				continue
			}
			// Method expressions (*p.T).M(other.B, ...) run under the caller's
			// realm in GnoVM (no receiver borrow); only dot-receiver calls borrow.
			kinds := t.writeKindsOf(f, -1, isMethodExpr)
			if !isMethodExpr && t.launderBorrows(f, it.objs) {
				if !kinds.none() && borrowedRealm != "" { // what it writes inside must be its owner's too
					t.launderSeen = map[string]bool{}
					t.launderCheckValue(it.viperArg, it.typ, it.objs, it.expr, callee, it.label, borrowedRealm, false, false, false, kinds, pre, indent, 0)
					t.launderSeen = nil
				}
				continue
			}
			if t.mayWrite(f, []int{-1}, false, true) || !kinds.none() {
				t.launderCheckValue(it.viperArg, it.typ, it.objs, it.expr, callee, it.label, "", false, byClosure, false, kinds, pre, indent, 0)
			}
			continue
		}
		if t.refuseGiven(call, callee, it.label, it.objs, it.typ, func(how int) *writeKinds { return t.writeKindsVia(f, pidx, isMethodExpr, how) }, borrowedRecv != nil) {
			continue
		}
		kinds := t.writeKindsOf(f, pidx, isMethodExpr)
		if !t.mayWrite(f, []int{pidx}, false, true) && kinds.none() {
			continue
		}
		owners.join(pidx, kinds)
		if borrowedRecv != nil {
			if borrowedRealm == "" {
				t.errorf(call.GetSpan(), "unsupported: /p/ method %s on a potentially foreign value receiver writes through argument %s", callee, it.label)
				continue
			}
			t.launderCheckValue(it.viperArg, it.typ, it.objs, it.expr, callee, it.label, borrowedRealm, true, byClosure, false, kinds, pre, indent, 0)
			continue
		}
		t.launderCheckValue(it.viperArg, it.typ, it.objs, it.expr, callee, it.label, "", false, byClosure, false, kinds, pre, indent, 0)
	}
}

// paramIndex is the parameter of sig that takes the i-th argument.
func paramIndex(sig *types.Signature, i int) int {
	if n := sig.Params().Len(); sig.Variadic() && i >= n {
		return n - 1
	}
	return i
}

// ownerRuns gathers, for one library call, the receivers whose owner writes what
// the call was handed, and the arguments that may lead to another realm's object.
type ownerRuns struct {
	kinds map[int]*writeKinds // by the parameter written, -1 the receiver
	args  []ownerArg
}

type ownerArg struct {
	param int
	objs  []string
	typ   types.Type
	what  string
}

func (o *ownerRuns) join(param int, k *writeKinds) {
	if k == nil {
		return
	}
	for _, r := range k.owners {
		if o.kinds == nil {
			o.kinds = map[int]*writeKinds{}
		}
		if o.kinds[param] == nil {
			o.kinds[param] = &writeKinds{}
		}
		o.kinds[param].add(r)
	}
}

func (o *ownerRuns) arg(param int, objs []string, typ types.Type, what string) {
	o.args = append(o.args, ownerArg{param, objs, typ, what})
}

// refuseForeignOwner refuses a library call that may write this realm's object
// in a method it calls on another realm's: the VM runs that as the other realm.
func (t *translator) refuseForeignOwner(call *gnolang.CallExpr, callee string, o *ownerRuns) {
	for _, a := range o.args {
		for param, k := range o.kinds { // an argument's own check looks inside it
			if param != a.param && k.reachedBy(a.typ) && t.launderMayReachForeign(a.objs, a.typ) {
				t.errorf(call.GetSpan(), "unsupported: %s may write what it is handed in a method it calls on %s, which may be another realm's object: the VM rejects that write", callee, a.what)
				return
			}
		}
	}
}

// refuseGiven refuses a call that may write what code inside an argument
// returns to the library, or stores in an object the library lends it, when
// that may have another owner: neither has a name here to check. kinds is what
// the call may write each way.
func (t *translator) refuseGiven(call *gnolang.CallExpr, callee, what string, objs []string, typ types.Type, kindsOf func(how int) *writeKinds, borrows bool) bool {
	if !typeReaches(typ, nil, func(h types.Type) bool {
		n, _ := types.Unalias(h).(*types.Named)
		_, fn := typeUnder(h).(*types.Signature)
		return fn || types.IsInterface(h) || n != nil && n.NumMethods() > 0
	}) {
		return false
	}
	kinds, lent := kindsOf(returned), kindsOf(lentOut)
	if kinds.none() && lent.none() {
		return t.refuseTwoRealms(call, callee, what, objs, kindsOf, borrows)
	}
	results, params := t.pt.gives(t, objs, typ)
	// its code is another realm's, or a library's literal that keeps such an object, and so may its result be
	bad := !kinds.none() && (mayBeForeign(objs) || t.pt.keptByLib(objs)) && codeReturns(typ, kinds, map[types.Type]bool{})
	for _, g := range results {
		if !kinds.none() && kinds.leadsTo(g.typ) {
			bad = bad || borrows && refType(g.typ) || t.launderMayReachForeign(g.objs, g.typ)
		}
	}
	if bad {
		t.errorf(call.GetSpan(), "unsupported: %s may write what %s returns to it, which may be another realm's object: the VM rejects that write", callee, what)
		return true
	}
	for _, g := range params {
		if lent.none() || !refType(g.typ) {
			continue
		}
		if inner := t.stored(g.objs, g.typ, lent); inner != "" {
			t.errorf(call.GetSpan(), "unsupported: %s may write what %s stores in an object it is lent, which may be another realm's object: the VM rejects that write", callee, what)
			return true
		}
	}
	return t.refuseTwoRealms(call, callee, what, objs, kindsOf, borrows)
}

// refuseTwoRealms refuses a call when it or an argument may be another realm's,
// for the VM runs a method on that argument as the argument's owner.
func (t *translator) refuseTwoRealms(call *gnolang.CallExpr, callee, what string, objs []string, kindsOf func(how int) *writeKinds, borrows bool) bool {
	if !borrows && !mayBeForeign(objs) {
		return false
	}
	k := kindsOf(owned)
	if k.none() && !k.puts {
		return false
	}
	t.errorf(call.GetSpan(), "unsupported: %s and a method it calls on %s may run as two realms, and one may write what the other made: the VM rejects that write", callee, what)
	return true
}

// keptByLib: a library was handed another realm's object to keep in what objs lead to.
func (p *pointsTo) keptByLib(objs []string) bool {
	return slices.ContainsFunc(p.leadTo(objs), func(o string) bool {
		switch typeUnder(derefType(p.objs[o].typ)).(type) {
		case *types.Slice, *types.Array, *types.Map: // those are elements
			return false
		}
		return !isExt(o) && p.pts[o+".[*]"][extObj]
	})
}

// stored is a place inside what objs, of type typ, lead to that may hold another
// realm's object of kinds, the objects themselves left out.
func (t *translator) stored(objs []string, typ types.Type, kinds *writeKinds) string {
	own := withoutExt(objs)
	w := &foreignWalk{t: t, kinds: kinds, lent: true, seen: map[string]bool{}}
	return w.inside(own, typ, "")
}

// withoutExt is objs without another realm's object itself.
func withoutExt(objs []string) []string {
	return slices.DeleteFunc(slices.Clone(objs), func(o string) bool { return o == extObj })
}

// codeReturns: a function or method inside a value of typ, or inside what one
// of those returns, may return what leads to memory of kinds.
func codeReturns(typ types.Type, kinds *writeKinds, seen map[types.Type]bool) bool {
	gives := func(f types.Type) bool {
		sig, ok := typeUnder(f).(*types.Signature)
		return ok && (holdsRef(sig.Results()) && kinds.leadsTo(sig.Results()) || codeReturns(sig.Results(), kinds, seen))
	}
	return typeReaches(typ, nil, func(h types.Type) bool {
		if seen[h] {
			return false
		}
		seen[h] = true
		if it, ok := h.Underlying().(*types.Interface); ok {
			if kinds == nil || kinds.wide || it.NumMethods() == 0 {
				return true
			}
			for i := range it.NumMethods() {
				if gives(it.Method(i).Type()) {
					return true
				}
			}
		} else if gives(h) {
			return true
		}
		if n, ok := types.Unalias(h).(*types.Named); ok {
			set := types.NewMethodSet(types.NewPointer(n))
			for i := 0; i < set.Len(); i++ {
				if gives(set.At(i).Type()) {
					return true
				}
			}
		}
		return false
	})
}

// given is one result or parameter of a function of this package.
type given struct {
	objs []string
	typ  types.Type
}

// namedRecv is the named type sig's receiver has, or points to.
func namedRecv(sig *types.Signature) *types.Named {
	if sig.Recv() == nil {
		return nil
	}
	typ := types.Unalias(sig.Recv().Type())
	if ptr, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(ptr.Elem())
	}
	n, _ := typ.(*types.Named)
	return n
}

// gives are the results and parameters of every function of this package that a
// holder of objs, of type typ, can call at any depth: function values and methods.
func (p *pointsTo) gives(t *translator, objs []string, typ types.Type) (out, params []given) {
	seen, seenType := map[string]bool{}, map[types.Type]bool{}
	var look func(types.Type)
	results := func(cell string, ps []string, sig *types.Signature) {
		if seen[cell] {
			return
		}
		seen[cell] = true
		for j := 0; sig != nil && j < sig.Params().Len() && j < len(ps); j++ {
			params = append(params, given{sortedKeys(p.pts[ps[j]]), sig.Params().At(j).Type()})
		}
		for j := 0; sig != nil && j < sig.Results().Len(); j++ {
			got := sortedKeys(p.pts[fmt.Sprintf("%s:%d", cell, j)])
			out = append(out, given{got, sig.Results().At(j).Type()})
			objs = append(objs, got...)
			look(sig.Results().At(j).Type())
		}
	}
	methods := func(typ types.Type) {
		set := types.NewMethodSet(typ)
		for i := 0; i < set.Len(); i++ {
			fn := set.At(i).Obj().(*types.Func)
			sig := fn.Type().(*types.Signature)
			if n := namedRecv(sig); n != nil && p.own != nil && p.own(fn.Pkg()) {
				if name := ownMethod(n.Obj().Name(), fn.Name()); p.funcs[name] != nil {
					results("fn:"+name+":result", p.heldParams("fnval:"+name), sig)
				}
			}
		}
	}
	// A value with no reference in it is no object: its methods are found by type.
	look = func(typ types.Type) {
		typeReaches(typ, nil, func(h types.Type) bool {
			if seenType[h] {
				return false
			}
			seenType[h] = true
			iface, isIface := h.Underlying().(*types.Interface)
			if !isIface {
				methods(h)
				return false
			}
			for _, name := range t.ti.pkg.Scope().Names() {
				tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName)
				if ok && !types.IsInterface(tn.Type()) && !refType(tn.Type()) && types.Implements(tn.Type(), iface) {
					methods(tn.Type())
				}
			}
			return false
		})
	}
	look(typ)
	for len(objs) > 0 {
		o := objs[0]
		objs = objs[1:]
		if seen[o] || isExt(o) {
			continue
		}
		seen[o] = true
		if p.lits[o] {
			sig, _ := typeUnder(p.objs[o].typ).(*types.Signature)
			results("lit:"+o, p.litParams[o], sig)
			continue
		}
		if strings.HasPrefix(o, "fnval:") {
			if fd := p.funcs[fnvalName(o)]; fd != nil {
				results("fn:"+fnvalName(o)+":result", p.heldParams(o), t.signatureOf(fd))
			}
			objs = append(objs, sortedKeys(p.pts[p.mvRecv[o]])...)
			continue
		}
		if n := p.namedOf(o); n != nil {
			methods(types.NewPointer(n))
		}
		look(p.objs[o].typ)
		for c, held := range p.pts {
			if strings.HasPrefix(c, o+".") {
				objs = append(objs, sortedKeys(held)...)
			}
		}
	}
	return out, params
}

// libMethods are the /p/ methods a call of the interface method m may run.
func (t *translator) libMethods(m *types.Func) (out []method) {
	for _, c := range t.ti.codeIndexOf().methodsFor(m) {
		if c.fn != nil && c.typ != nil && c.fn.Pkg() != nil && isLibPath(c.fn.Pkg().Path()) {
			out = append(out, c)
		}
	}
	return out
}

// launderIfaceCall is launderCall through an interface. The receiver's own
// fields are not in the model there, so what may lie inside is refused.
func (t *translator) launderIfaceCall(call *gnolang.CallExpr, args []string, argBase int, pre *[]string, indent string) {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || t.ti.isPackage(sel.X.GetSpan()) || t.ti.denotesType(sel.X.GetSpan()) {
		return
	}
	m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	if m == nil {
		return
	}
	sig, _ := m.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || !types.IsInterface(sig.Recv().Type()) || isRealmValueType(sig.Recv().Type()) || isRuntimeRealmType(sig.Recv().Type()) {
		return
	}
	recv := t.launderObjects(sel.X)
	for _, e := range t.ti.embedPath(sel.GetSpan(), string(sel.Sel)) {
		recv = t.launderFieldObjects(recv, e.Name())
	}
	recv = t.promotedOn(recv, m)
	callee := callText(call.Func)
	owners := &ownerRuns{}
	for i, a := range call.Args {
		owners.arg(paramIndex(sig, i), t.launderObjects(a), t.ti.at(a.GetSpan()), launderArgName(a, i))
	}
	defer func() { t.refuseForeignOwner(call, callee, owners) }()
	done := map[int]bool{}
	for _, lm := range t.libMethods(m) {
		borrows := t.launderBorrows(lm.fn, recv)
		_, elsewhere := promotedPath(lm.typ, m) // the receiver is not what the interface holds
		elsewhere = elsewhere || lm.inner
		if t.refuseKeptWrite(call, lm.fn, -1, false, nil, callee, "its receiver") {
			return
		}
		owners.arg(-1, recv, lm.typ, "its receiver")
		if !done[-1] && t.writesForeignRecv(call, callee, lm, recv, borrows) {
			done[-1] = true
		}
		for i, a := range call.Args {
			pidx := i
			if n := sig.Params().Len(); sig.Variadic() && i >= n {
				pidx = n - 1
			}
			if t.refuseKeptWrite(call, lm.fn, pidx, false, t.ti.at(a.GetSpan()), callee, launderArgName(a, i)) {
				return
			}
			if t.refuseGiven(call, callee, launderArgName(a, i), t.launderObjects(a), t.ti.at(a.GetSpan()), func(how int) *writeKinds { return t.writeKindsVia(lm.fn, pidx, false, how) }, borrows) {
				return
			}
			kinds := t.writeKindsOf(lm.fn, pidx, false)
			if argBase+i >= len(args) || !t.mayWrite(lm.fn, []int{pidx}, false, true) && kinds.none() {
				continue
			}
			owners.join(pidx, kinds)
			owner := ""
			if borrows { // it runs as the receiver's owner
				if elsewhere || argBase == 0 || !isPointer(lm.fn.Type().(*types.Signature).Recv().Type()) {
					if !done[i] {
						done[i] = true
						t.errorf(call.GetSpan(), "unsupported: %s may run a method of %s that writes through %s as the owner of its receiver, which may be another realm: the VM rejects that write", callee, types.TypeString(lm.typ, nil), launderArgName(a, i))
					}
					continue
				}
				owner = fmt.Sprintf("(%s != null ? rlm(%s) : 1)", args[0], args[0])
			}
			arg := args[argBase+i]
			if u := t.argExprs[call]; i < len(u) && u[i] != "" {
				arg = u[i]
			}
			t.launderCheckValue(arg, t.ti.at(a.GetSpan()), t.launderObjects(a), a, callee, launderArgName(a, i), owner, borrows, false, false, kinds, pre, indent, 0)
		}
	}
}

// writesForeignRecv refuses a call that may run the library method lm on recv
// when that writes what is another realm's inside it.
func (t *translator) writesForeignRecv(call *gnolang.CallExpr, callee string, lm method, recv []string, borrows bool) bool {
	if !t.mayWrite(lm.fn, []int{-1}, false, true) {
		return false
	}
	if borrows { // that of another realm runs as its owner, any other as ours
		w := &foreignWalk{t: t, kinds: t.writeKindsOf(lm.fn, -1, false), objects: true, seen: map[string]bool{}}
		if ours := withoutExt(recv); len(ours) == 0 || w.inside(ours, lm.typ, "") == "" {
			return false
		}
	} else if !t.launderMayReachForeign(recv, lm.typ) {
		return false
	}
	t.errorf(call.GetSpan(), "unsupported: %s may run a method of %s that writes through its receiver, which may hold another realm's object: the VM rejects that write", callee, types.TypeString(lm.typ, nil))
	return true
}

// launderPrint is launderIfaceCall for the String and Error print runs.
func (t *translator) launderPrint(call *gnolang.CallExpr) {
	if t.stampMode() != "r" || t.pt == nil || t.ti == nil {
		return
	}
	on := func(typ types.Type, objs []string) bool {
		if typ == nil {
			typ = types.Universe.Lookup("any").Type()
		}
		for _, name := range []string{"String", "Error"} {
			lms, m := []method(nil), textMethod[name]
			if sel := textMethodOf(typ, name); sel != nil {
				m = sel.Obj().(*types.Func)
			}
			if types.IsInterface(typ) {
				lms = t.libMethods(m)
			} else if m != textMethod[name] && m.Pkg() != nil && isLibPath(m.Pkg().Path()) {
				if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
					typ = ptr.Elem()
				}
				lms = []method{{fn: m, typ: typ}}
			}
			recv, callee := t.promotedOn(objs, m), callText(call.Func)
			for _, lm := range lms {
				if t.refuseKeptWrite(call, lm.fn, -1, false, nil, callee, "its argument") || t.writesForeignRecv(call, callee, lm, recv, t.launderBorrows(lm.fn, recv)) {
					return true
				}
			}
		}
		return false
	}
	if inner, isig := t.multiArg(call); inner != nil {
		for i := range isig.Results().Len() {
			if on(isig.Results().At(i).Type(), t.launderCallResultObjects(inner, i)) {
				return
			}
		}
		return
	}
	for _, a := range call.Args {
		if t.printArgCallsMethod(a) && on(t.ti.at(a.GetSpan()), t.launderObjects(a)) {
			return
		}
	}
}

// promotedPath: the embedded fields that lead from a value of type typ to the
// receiver of its method m, and whether one of them is a pointer.
func promotedPath(typ types.Type, m *types.Func) (names []string, pointer bool) {
	if !isPointer(typ) && !types.IsInterface(typ) {
		typ = types.NewPointer(typ)
	}
	_, index, _ := types.LookupFieldOrMethod(typ, true, m.Pkg(), m.Name())
	for i := 0; i < len(index)-1; i++ {
		if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
			typ = ptr.Elem()
		}
		st, ok := typeUnder(typ).(*types.Struct)
		if !ok {
			return names, true
		}
		f := st.Field(index[i])
		names, typ = append(names, f.Name()), f.Type()
		pointer = pointer || refType(typ) && !valueAgg(typ)
	}
	return names, pointer
}

// promotedOn: the objects the method m really runs on, for objs in an interface.
func (t *translator) promotedOn(objs []string, m *types.Func) (out []string) {
	for _, o := range objs {
		in := []string{o}
		if typ := t.pt.objs[o].typ; o != extObj && typ != nil {
			names, _ := promotedPath(typ, m)
			for _, name := range names {
				in = t.launderFieldObjects(in, name)
			}
		}
		for _, i := range in {
			if !slices.Contains(out, i) {
				out = append(out, i)
			}
		}
	}
	return out
}

// launderMayReachForeign reports whether objs, of type typ, or anything they
// lead to may be another realm's object.
func (t *translator) launderMayReachForeign(objs []string, typ types.Type) bool {
	if typ == nil {
		return false
	}
	w := &foreignWalk{t: t, seen: map[string]bool{}}
	return mayBeForeign(objs) || w.from(objs, typ, "") != ""
}

// foreignWalk looks through everything a value leads to for a place that may
// hold another realm's object of kinds and that done, the checks emitted, lacks.
type foreignWalk struct {
	t       *translator
	kinds   *writeKinds
	done    map[string]bool // nil: no place has a check
	force   bool            // every object counts as another realm's
	lent    bool            // an object a library lends: one of no known type is looked into too
	objects bool            // a function is no such place
	seen    map[string]bool // what is being looked into: a type and its objects
}

// from is the first such place in objs, of type typ, or "". path names it as
// launderCheckValue does; a value no place names is "?".
func (w *foreignWalk) from(objs []string, typ types.Type, path string) string {
	if typ == nil || !refType(typ) || isRealmValueType(typ) || w.t.frameMode() && isRuntimeRealmType(typ) || len(objs) == 0 && !w.force && !w.t.leadsForeign(typ) {
		return ""
	}
	_, isFn := typeUnder(typ).(*types.Signature)
	if (w.force || mayBeForeign(objs)) && (holdsObject(typ) && !isFn || isFn && w.done == nil && !w.objects) && w.kinds.hits(typ) && !w.done[path] {
		return path + "?"
	}
	return w.inside(objs, typ, path)
}

// inside is from for what objs hold.
func (w *foreignWalk) inside(objs []string, typ types.Type, path string) string {
	key := types.TypeString(typ, nil) + " " + strings.Join(objs, " ")
	if w.seen[key] {
		if w.done == nil {
			return ""
		}
		// A cycle: a check for each turn of it would never end.
		again := &foreignWalk{t: w.t, kinds: w.kinds, force: w.force, seen: map[string]bool{}}
		return again.from(objs, typ, path+"...")
	}
	w.seen[key] = true
	if w.done != nil {
		// Every way through is a path of its own: first ask if any leads to such a place.
		if whole := (&foreignWalk{t: w.t, kinds: w.kinds, force: w.force, seen: map[string]bool{}}); whole.inside(objs, typ, path) == "" {
			delete(w.seen, key)
			return ""
		}
		defer delete(w.seen, key)
	}
	at := func(field string, ft types.Type, fv *types.Var, path string) string {
		in := w.t.launderFieldObjects(objs, field)
		if field == "*" {
			in = w.t.pointees(objs)
		}
		in = slices.DeleteFunc(in, func(o string) bool {
			return !w.t.pt.fits(o, ft)
		})
		if len(in) == 0 && (w.force || mayBeForeign(objs)) {
			in = []string{extObj}
		}
		if fv == nil || w.t.weFill(fv) {
			in = w.t.orForeign(in, ft)
		}
		return w.from(in, ft, path)
	}
	u := typeUnder(typ)
	if ptr, ok := u.(*types.Pointer); ok {
		if _, isStruct := typeUnder(ptr.Elem()).(*types.Struct); !isStruct {
			return at("*", ptr.Elem(), nil, "*"+path)
		}
		u = typeUnder(ptr.Elem())
	}
	switch u := u.(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if p := at(u.Field(i).Name(), u.Field(i).Type(), u.Field(i), path+"."+u.Field(i).Name()); p != "" {
				return p
			}
		}
	case *types.Slice:
		return at("[*]", u.Elem(), nil, path+"[*]")
	case *types.Array:
		return at("[*]", u.Elem(), nil, path+"[*]")
	case *types.Map:
		if p := at("[k]", u.Key(), nil, path+"[k]"); p != "" {
			return p
		}
		return at("[*]", u.Elem(), nil, path+"[*]")
	case *types.Interface:
		for _, o := range objs {
			ot := w.t.pt.objs[o].typ
			if o == extObj || !w.lent && (ot == nil || types.IsInterface(ot)) {
				continue
			}
			if ot == nil || types.IsInterface(ot) { // no type names its places
				if slices.Contains(w.t.pt.leadTo([]string{o}), extObj) {
					return path + ".(any)"
				}
			} else if p := w.inside([]string{o}, ot, path+".(any)"); p != "" {
				return p
			}
		}
	}
	return ""
}

// pointees are what the variables and elements objs are addresses of hold.
func (t *translator) pointees(objs []string) []string {
	out := t.launderFieldObjects(objs, "[*]")
	for _, o := range t.launderFieldObjects(objs, "*") {
		if !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

func isIfaceType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := nonNilRaw(typ).Underlying().(*types.Interface)
	return ok
}

// launderCheckValue emits the write-laundering stamp check for a Ref-held
// argument (pointer, slice, map, interface), and recursively for any nested
// foreign-reachable writable fields/elements inside pointers-to-structs,
// slices, maps, struct values, or array values.
func (t *translator) launderCheckValue(argExpr string, typ types.Type, objs []string, expr gnolang.Expr, callee, what, expectedRealm string, forceCheck, isClosure, guardNull bool, kinds *writeKinds, pre *[]string, indent string, depth int) {
	if isRealmValueType(typ) || isRuntimeRealmType(typ) {
		return // no library can write a realm value
	}
	t.launderDone = map[string]bool{what: t.launderSeen != nil}
	t.launderCheckValueGuarded(argExpr, "", typ, objs, expr, callee, what, expectedRealm, forceCheck, isClosure, guardNull, kinds, pre, indent, depth)
	w := &foreignWalk{t: t, kinds: kinds, done: t.launderDone, force: forceCheck, seen: map[string]bool{}}
	if at := w.from(objs, typ, what); at != "" {
		t.errorf(t.launderAt, "unsupported: %s may write %s, which may be another realm's object and has no form a check can take: the VM rejects that write", callee, strings.TrimSuffix(at, "?"))
	}
	t.launderDone = nil
}

func (t *translator) launderCheckValueGuarded(argExpr, pathGuard string, typ types.Type, objs []string, expr gnolang.Expr, callee, what, expectedRealm string, forceCheck, isClosure, guardNull bool, kinds *writeKinds, pre *[]string, indent string, depth int) {
	if typ == nil || depth > 6 {
		return
	}
	if name := types.TypeString(typ, nil); t.launderSeen[name] {
		return // a tree's own links: each type is looked into once
	} else if t.launderSeen != nil && isPointer(typ) {
		t.launderSeen[name] = true
		defer delete(t.launderSeen, name)
	}
	u := nonNilRaw(typ).Underlying()
	_, isIface := u.(*types.Interface)
	emitCheck := func(pred, label string) {
		t.declareRlm()
		if pathGuard != "" {
			pred = strings.Replace(pathGuard, guardHole, pred, 1)
		}
		verb := "assert"
		if t.stampMode() == "p" {
			verb = "assume"
		}
		msg := fmt.Sprintf("write check: a /p/ call may write its argument %s: the VM rejects a write to another realm's object", label)
		if isClosure {
			msg = fmt.Sprintf("write check: the closure returned by %s may write its argument %s with this realm's authority: the VM rejects a write to another realm's object", callee, label)
		}
		*pre = append(*pre, fmt.Sprintf("%s%s %s // %s", indent, verb, pred, msg))
		t.launderWrites = append(t.launderWrites, callee+": "+label)
	}
	resolveRealm := func() string {
		if expectedRealm != "" {
			return expectedRealm
		}
		return t.ctxExpr()
	}
	if writableArgType(typ) || isIface {
		vtype := ""
		if expr != nil {
			vtype = t.viperTypeAt(expr)
		} else {
			vtype = t.viperOf(typ)
		}
		// The flow only saves the check where the type says no such object can be.
		if (forceCheck || mayBeForeign(objs) || t.stampMode() != "p" && t.pt.foreign.may(typ)) && (depth == 0 && t.launderSeen == nil || depth > 0 && kinds.hits(typ)) {
			if isSliceType(typ) || vtype == "Ref" {
				t.launderDone[what] = true
				if pathGuard == "" {
					if isClosure {
						t.launderClosureCheckRealm(argExpr, expectedRealm, guardNull, callee, what, pre, indent)
					} else {
						t.launderCheckRealm(argExpr, expectedRealm, false, guardNull, callee, what, pre, indent)
					}
				} else {
					t.declareRlm()
					realmExpr := resolveRealm()
					pred := fmt.Sprintf("rlm(%s) == %s", argExpr, realmExpr)
					if guardNull {
						pred = fmt.Sprintf("(%s != null ==> %s)", argExpr, pred)
					}
					emitCheck(pred, what)
				}
			}
		}
		// Recurse into caller-allocated containers (`*Struct`, `[]T`, `map[K]V`)
		// whose fields/elements may hold foreign-realm references even when the
		// outer container itself is caller-owned (`!mayBeForeign(objs)`).
		if vtype != "Ref" && !isSliceType(typ) {
			return
		}
		switch uu := u.(type) {
		case *types.Pointer:
			if st, ok := nonNilRaw(uu.Elem()).Underlying().(*types.Struct); ok {
				if isRealmValueType(uu.Elem()) || (t.frameMode() && isRuntimeRealmType(uu.Elem())) || !structHasWritable(uu.Elem(), 0) {
					return
				}
				key := t.structKeyOf(uu.Elem())
				owner := t.heapOwner(key)
				if owner == "" {
					return
				}
				names := heapFieldNames(st)
				for i := 0; i < st.NumFields(); i++ {
					gf := st.Field(i)
					if !writableArgType(gf.Type()) && !isIfaceType(gf.Type()) && !structHasWritable(gf.Type(), 0) {
						continue
					}
					fobjs := t.fieldMay(objs, gf)
					if len(fobjs) == 0 && mayBeForeign(objs) {
						fobjs = []string{extObj}
					}
					if !forceCheck && !t.launderMayReachForeign(fobjs, gf.Type()) {
						continue
					}
					t.heapFieldsFor(owner, st, noSpan)
					t.noteWholeRead(uu.Elem())
					fldExpr := fmt.Sprintf("%s.%s_%s", argExpr, owner, names[i])
					subGuard := t.readGuard(argExpr+" != null", guardHole, fldExpr)
					if pathGuard != "" {
						subGuard = strings.Replace(pathGuard, guardHole, subGuard, 1)
					}
					t.launderCheckValueGuarded(fldExpr, subGuard, gf.Type(), fobjs, nil, callee, what+"."+gf.Name(), expectedRealm, forceCheck, isClosure, true, kinds, pre, indent, depth+1)
				}
			} else if in := t.pointees(objs); t.viperOf(uu.Elem()) == "Ref" && holdsObject(uu.Elem()) && (forceCheck || t.launderMayReachForeign(in, uu.Elem())) { // see heldChecks
				at := argExpr + ".ptr_Ref"
				guard := t.readGuard(argExpr+" != null", guardHole, at)
				if pathGuard != "" {
					guard = strings.Replace(pathGuard, guardHole, guard, 1)
				}
				t.launderCheckValueGuarded(at, guard, uu.Elem(), in, nil, callee, "*"+what, expectedRealm, forceCheck, isClosure, true, kinds, pre, indent, depth+1)
			}
		case *types.Slice:
			elemTyp := uu.Elem()
			if !writableArgType(elemTyp) && !isIfaceType(elemTyp) && !structHasWritable(elemTyp, 0) {
				return
			}
			elemObjs := t.heldMay(objs, "[*]", elemTyp)
			if len(elemObjs) == 0 && mayBeForeign(objs) {
				elemObjs = []string{extObj}
			}
			if !forceCheck && !t.launderMayReachForeign(elemObjs, elemTyp) {
				return
			}
			ef := t.sliceElem(typ)
			if ef == "" {
				return
			}
			t.declareRlm()
			realmExpr := resolveRealm()
			k := t.bound()
			loc := fmt.Sprintf("aloc(%s.slice_arr, %s)", argExpr, k)
			elemExpr := loc + "." + ef
			var innerPreds []string
			if (writableArgType(elemTyp) || isIfaceType(elemTyp)) && ef == "elem_Ref" {
				if (forceCheck || mayBeForeign(elemObjs)) && kinds.hits(elemTyp) {
					t.launderDone[what+"[*]"] = true
					innerPreds = append(innerPreds, fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", elemExpr, elemExpr, realmExpr))
				}
				// Also check one level of nested pointer fields (e.g. `[]*Holder` holding foreign `*Box`).
				if ep, ok := nonNilRaw(elemTyp).Underlying().(*types.Pointer); ok {
					if st, ok := nonNilRaw(ep.Elem()).Underlying().(*types.Struct); ok && structHasWritable(ep.Elem(), 0) {
						owner := t.heapOwner(t.structKeyOf(ep.Elem()))
						if owner != "" {
							t.heapFieldsFor(owner, st, noSpan)
							names := heapFieldNames(st)
							for i := 0; i < st.NumFields(); i++ {
								gf := st.Field(i)
								if !writableArgType(gf.Type()) && !isIfaceType(gf.Type()) || !kinds.hits(gf.Type()) {
									continue
								}
								fobjs := t.fieldMay(elemObjs, gf)
								if !forceCheck && !mayBeForeign(fobjs) {
									continue
								}
								t.launderDone[what+"[*]."+gf.Name()] = true
								t.noteWholeRead(ep.Elem())
								fExpr := fmt.Sprintf("%s.%s_%s", elemExpr, owner, names[i])
								innerPreds = append(innerPreds, t.readGuard(elemExpr+" != null", fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", fExpr, fExpr, realmExpr), fExpr))
							}
						}
					}
				}
			} else if structHasWritable(elemTyp, 0) {
				innerPreds = append(innerPreds, t.launderElemPreds(elemExpr, what+"[*]", elemTyp, elemObjs, realmExpr, forceCheck, kinds, depth+1)...)
			}
			for _, ip := range innerPreds {
				in := fmt.Sprintf("%s.slice_off <= %s && %s < %s.slice_off + %s.slice_len", argExpr, k, k, argExpr, argExpr)
				all := fmt.Sprintf("(forall %s: Int :: { %s } %s)", k, loc, t.readGuard(in, ip, elemExpr))
				emitCheck(t.readGuard(argExpr+" != null", all, argExpr+".slice_arr", argExpr+".slice_off", argExpr+".slice_len"), what+"[*]")
			}
		case *types.Map:
			valTyp := uu.Elem()
			if !writableArgType(valTyp) && !isIfaceType(valTyp) && !structHasWritable(valTyp, 0) {
				return
			}
			valObjs := t.heldMay(objs, "[*]", valTyp)
			if len(valObjs) == 0 && mayBeForeign(objs) {
				valObjs = []string{extObj}
			}
			if !forceCheck && !t.launderMayReachForeign(valObjs, valTyp) {
				return
			}
			mf := t.mapField(typ)
			kv := t.viperOf(uu.Key())
			if mf == "" || kv == "" {
				return
			}
			t.declareRlm()
			realmExpr := resolveRealm()
			k := t.bound()
			mExpr := argExpr + "." + mf
			valExpr := fmt.Sprintf("%s[%s]", mExpr, k)
			var innerPreds []string
			if (writableArgType(valTyp) || isIfaceType(valTyp)) && t.viperOf(valTyp) == "Ref" {
				if (forceCheck || mayBeForeign(valObjs)) && kinds.hits(valTyp) {
					t.launderDone[what+"[*]"] = true
					innerPreds = append(innerPreds, fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", valExpr, valExpr, realmExpr))
				}
				if vp, ok := nonNilRaw(valTyp).Underlying().(*types.Pointer); ok {
					if st, ok := nonNilRaw(vp.Elem()).Underlying().(*types.Struct); ok && structHasWritable(vp.Elem(), 0) {
						owner := t.heapOwner(t.structKeyOf(vp.Elem()))
						if owner != "" {
							t.heapFieldsFor(owner, st, noSpan)
							names := heapFieldNames(st)
							for i := 0; i < st.NumFields(); i++ {
								gf := st.Field(i)
								if !writableArgType(gf.Type()) && !isIfaceType(gf.Type()) || !kinds.hits(gf.Type()) {
									continue
								}
								fobjs := t.fieldMay(valObjs, gf)
								if !forceCheck && !mayBeForeign(fobjs) {
									continue
								}
								t.launderDone[what+"[*]."+gf.Name()] = true
								t.noteWholeRead(vp.Elem())
								fExpr := fmt.Sprintf("%s.%s_%s", valExpr, owner, names[i])
								innerPreds = append(innerPreds, t.readGuard(valExpr+" != null", fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", fExpr, fExpr, realmExpr), fExpr))
							}
						}
					}
				}
			} else if structHasWritable(valTyp, 0) {
				innerPreds = append(innerPreds, t.launderElemPreds(valExpr, what+"[*]", valTyp, valObjs, realmExpr, forceCheck, kinds, depth+1)...)
			}
			for _, ip := range innerPreds {
				all := fmt.Sprintf("(forall %s: %s :: { %s } (%s in domain(%s)) ==> %s)", k, kv, valExpr, k, mExpr, ip)
				emitCheck(t.readGuard(argExpr+" != null", all, mExpr), what+"[*]")
			}
		}
		return
	}
	if st, isStruct := u.(*types.Struct); isStruct {
		if isRealmValueType(typ) || (t.frameMode() && isRuntimeRealmType(typ)) || !structHasWritable(typ, 0) {
			return
		}
		key := t.structKeyOf(typ)
		if key == "" || t.adtFor(typ) == "" {
			return
		}
		sfs := t.fields[key]
		if len(sfs) != st.NumFields() {
			return
		}
		for i := 0; i < st.NumFields(); i++ {
			sf := sfs[i]
			if sf.cell != "" {
				continue // addressed field cell holds a heap Ref, not the field value directly
			}
			gf := st.Field(i)
			fobjs := t.fieldMay(objs, gf)
			if !forceCheck && !t.launderMayReachForeign(fobjs, gf.Type()) {
				continue
			}
			t.noteWholeRead(typ)
			subExpr := fmt.Sprintf("%s.%s", argExpr, destructor(key, sf.name))
			t.launderCheckValueGuarded(subExpr, pathGuard, gf.Type(), fobjs, nil, callee, what+"."+gf.Name(), expectedRealm, forceCheck, isClosure, true, kinds, pre, indent, depth+1)
		}
		return
	}
	if arr, isArr := u.(*types.Array); isArr {
		elemObjs := t.heldMay(objs, "[*]", arr.Elem())
		if len(elemObjs) == 0 && mayBeForeign(objs) {
			elemObjs = []string{extObj}
		}
		_, elemIface := nonNilRaw(arr.Elem()).Underlying().(*types.Interface)
		if (writableArgType(arr.Elem()) || elemIface) && t.viperOf(typ) == "Seq[Ref]" {
			if !forceCheck && !mayBeForeign(elemObjs) || !kinds.hits(arr.Elem()) {
				return
			}
			t.declareRlm()
			realmExpr := resolveRealm()
			k := t.bound()
			t.launderDone[what+"[*]"] = true
			check := fmt.Sprintf("(forall %s: Int :: 0 <= %s && %s < |%s| ==> (%s[%s] != null ==> rlm(%s[%s]) == %s))",
				k, k, k, argExpr, argExpr, k, argExpr, k, realmExpr)
			emitCheck(check, what)
			return
		}
		// Nested arrays (`[M][N]*Box`) and arrays of structs holding writable
		// fields (`[N]Wrap`): build quantified element predicates recursively.
		if structHasWritable(arr.Elem(), 0) {
			preds := t.launderArrPreds(argExpr, what, arr, elemObjs, expectedRealm, forceCheck, kinds, depth+1)
			if len(preds) > 0 {
				for _, p := range preds {
					emitCheck(p, what)
				}
			}
		}
	}
}

// guardHole is where a path's guard takes the claim it guards.
const guardHole = "\x00"

// readGuard is "when cond holds, pred does", for a pred that reads locs. What
// cannot be read may be another realm's, so an assert needs the reads too; a
// /p/ package's own assume must not claim them.
func (t *translator) readGuard(cond, pred string, locs ...string) string {
	var ps []string
	for _, l := range locs {
		ps = append(ps, "perm("+l+") > none")
	}
	may := strings.Join(ps, " && ")
	if t.stampMode() == "p" {
		return fmt.Sprintf("(%s && %s ==> %s)", cond, may, pred)
	}
	return fmt.Sprintf("(%s ==> %s && %s)", cond, may, pred)
}

// heapFieldNames are the names heapFieldsFor declares st's fields under.
func heapFieldNames(st *types.Struct) []string {
	out, blanks := make([]string, st.NumFields()), 0
	for i := range out {
		out[i] = structFieldName(st.Field(i).Name(), &blanks)
	}
	return out
}

// launderArrPreds recursively builds quantified rlm(...) predicates for every
// writable leaf inside an array of structs or multi-dimensional array.
func (t *translator) launderArrPreds(arrExpr, path string, arr *types.Array, elemObjs []string, expectedRealm string, forceCheck bool, kinds *writeKinds, depth int) []string {
	if arr == nil || depth > 6 {
		return nil
	}
	k := t.bound()
	elemExpr := fmt.Sprintf("%s[%s]", arrExpr, k)
	inner := t.launderElemPreds(elemExpr, path+"[*]", arr.Elem(), elemObjs, expectedRealm, forceCheck, kinds, depth+1)
	if len(inner) == 0 {
		return nil
	}
	out := make([]string, 0, len(inner))
	for _, p := range inner {
		out = append(out, fmt.Sprintf("(forall %s: Int :: 0 <= %s && %s < |%s| ==> %s)", k, k, k, arrExpr, p))
	}
	return out
}

func (t *translator) launderElemPreds(expr, path string, typ types.Type, objs []string, expectedRealm string, forceCheck bool, kinds *writeKinds, depth int) []string {
	if typ == nil || depth > 6 {
		return nil
	}
	u := nonNilRaw(typ).Underlying()
	_, isIface := u.(*types.Interface)
	if writableArgType(typ) || isIface {
		if isRealmValueType(typ) || (t.frameMode() && isRuntimeRealmType(typ)) {
			return nil
		}
		if !forceCheck && len(objs) > 0 && !mayBeForeign(objs) || !kinds.hits(typ) {
			return nil
		}
		realmExpr := expectedRealm
		if realmExpr == "" {
			realmExpr = t.ctxExpr()
		}
		t.launderDone[path] = true
		return []string{fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", expr, expr, realmExpr)}
	}
	if st, ok := u.(*types.Struct); ok {
		if isRealmValueType(typ) || (t.frameMode() && isRuntimeRealmType(typ)) || !structHasWritable(typ, 0) {
			return nil
		}
		key := t.structKeyOf(typ)
		if key == "" || t.adtFor(typ) == "" {
			return nil
		}
		sfs := t.fields[key]
		if len(sfs) != st.NumFields() {
			return nil
		}
		var out []string
		for i := 0; i < st.NumFields(); i++ {
			sf := sfs[i]
			if sf.cell != "" {
				continue
			}
			gf := st.Field(i)
			fobjs := t.fieldMay(objs, gf)
			if !forceCheck && len(fobjs) == 0 && len(objs) > 0 && !mayBeForeign(objs) {
				continue
			}
			t.noteWholeRead(typ)
			subExpr := fmt.Sprintf("%s.%s", expr, destructor(key, sf.name))
			out = append(out, t.launderElemPreds(subExpr, path+"."+gf.Name(), gf.Type(), fobjs, expectedRealm, forceCheck, kinds, depth+1)...)
		}
		return out
	}
	if arr, ok := u.(*types.Array); ok {
		subObjs := t.heldMay(objs, "[*]", arr.Elem())
		if len(subObjs) == 0 && mayBeForeign(objs) {
			subObjs = []string{extObj}
		}
		return t.launderArrPreds(expr, path, arr, subObjs, expectedRealm, forceCheck, kinds, depth+1)
	}
	return nil
}

func structHasWritable(typ types.Type, depth int) bool {
	if typ == nil || depth > 6 {
		return false
	}
	u := nonNilRaw(typ).Underlying()
	if writableArgType(typ) {
		return true
	}
	if _, ok := u.(*types.Interface); ok {
		return true
	}
	if st, ok := u.(*types.Struct); ok {
		for i := 0; i < st.NumFields(); i++ {
			if structHasWritable(st.Field(i).Type(), depth+1) {
				return true
			}
		}
	}
	if arr, ok := u.(*types.Array); ok {
		return structHasWritable(arr.Elem(), depth+1)
	}
	return false
}

// heldMay is what the elements of objs, of type typ, may hold: what the flow
// says, and where it says nothing, another realm's object if the type lets one in.
func (t *translator) heldMay(objs []string, field string, typ types.Type) []string {
	return t.orForeign(t.launderFieldObjects(objs, field), typ)
}

// fieldMay is heldMay for a field. Only a library's own code fills its hidden
// fields, and there the flow alone decides.
func (t *translator) fieldMay(objs []string, f *types.Var) []string {
	in := t.launderFieldObjects(objs, f.Name())
	if !t.weFill(f) {
		return in
	}
	return t.orForeign(in, f.Type())
}

func (t *translator) weFill(f *types.Var) bool {
	return f.Exported() || f.Pkg() == nil || t.pt != nil && t.pt.own(f.Pkg())
}

func (t *translator) orForeign(objs []string, typ types.Type) []string {
	if t.stampMode() != "p" && t.pt != nil && len(objs) == 0 && t.pt.foreign.may(typ) {
		return []string{extObj}
	}
	return objs
}

// leadsForeign: a value of type typ may lead to another realm's object.
func (t *translator) leadsForeign(typ types.Type) bool {
	return t.stampMode() != "p" && t.pt != nil && typeReaches(typ, nil, t.pt.foreign.may)
}

func (t *translator) launderFieldObjects(objs []string, field string) []string {
	if t.pt == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(o string) {
		if !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	for _, o := range objs {
		if o == extObj {
			add(extObj)
			continue
		}
		for _, sub := range t.pt.inOrder(o + "." + field) {
			add(sub)
		}
		if field != "[*]" {
			for _, sub := range t.pt.inOrder(o + ".[*]") {
				add(sub)
			}
		}
	}
	return out
}

// launderContracted: a spec module states what this callee writes.
func (t *translator) launderContracted(name string) bool {
	if t.assumedLib[name] || t.assumedLib[name+"_g"] {
		return true
	}
	base := strings.TrimRight(strings.TrimRight(name, "0123456789"), "_")
	if base == name {
		return false
	}
	return t.assumedLib[base] || t.assumedLib[base+"_g"] || t.assumedVariadic[base]
}

// stdPkgModeled: a standard-library package a shipped std/* spec module
// covers. Its hand-written stubs are the contract the translator resolves
// these imports against (strings.Join, strings.Split, strconv.*).
func stdPkgModeled(path string) bool {
	if path == "" || strings.Contains(path, ".") {
		return false
	}
	base := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		base = path[i+1:]
	}
	for _, m := range stdModules() {
		if m == "std/"+base {
			return true
		}
	}
	return false
}

// launderCheck is the assertion: the callee may write through arg, and the
// VM rejects a write to another realm's object.
func (t *translator) launderCheck(arg string, slice bool, callee, what string, pre *[]string, indent string) {
	t.launderCheckOpt(arg, slice, false, callee, what, pre, indent)
}

func (t *translator) launderCheckOpt(arg string, slice, guardNull bool, callee, what string, pre *[]string, indent string) {
	t.launderCheckRealm(arg, "", slice, guardNull, callee, what, pre, indent)
}

func (t *translator) launderCheckRealm(arg, expectedRealm string, slice, guardNull bool, callee, what string, pre *[]string, indent string) {
	t.declareRlm()
	realmExpr := expectedRealm
	if realmExpr == "" {
		realmExpr = t.ctxExpr()
	}
	obj := arg
	check := fmt.Sprintf("rlm(%s) == %s", obj, realmExpr)
	if guardNull {
		check = fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", obj, obj, realmExpr)
	}
	if slice {
		obj += ".slice_arr"
		// Reading the backing array needs permission to it: a frame that
		// holds none cannot hand it to the callee, so the check is vacuous.
		check = fmt.Sprintf("perm(%s) > none ==> rlm(%s) == %s", obj, obj, realmExpr)
	}
	verb := "assert"
	if t.stampMode() == "p" {
		verb = "assume"
	}
	msg := fmt.Sprintf("write check: a /p/ call may write its argument %s: the VM rejects a write to another realm's object", what)
	*pre = append(*pre, fmt.Sprintf("%s%s %s // %s", indent, verb, check, msg))
	t.launderWrites = append(t.launderWrites, callee+": "+what)
}

// launderClosureCheck is the assertion for a closure the callee returns that
// writes through a captured argument when it runs: the closure carries the
// realm of the call that created it (borrow rule #3), so the creating call
// owes the same check a direct write owes. It names the object, never a
// field of it: reading a slice's backing array would need a permission the
// check itself must not require.
func (t *translator) launderClosureCheck(arg, callee, what string, pre *[]string, indent string) {
	t.launderClosureCheckOpt(arg, false, callee, what, pre, indent)
}

func (t *translator) launderClosureCheckOpt(arg string, guardNull bool, callee, what string, pre *[]string, indent string) {
	t.launderClosureCheckRealm(arg, "", guardNull, callee, what, pre, indent)
}

func (t *translator) launderClosureCheckRealm(arg, expectedRealm string, guardNull bool, callee, what string, pre *[]string, indent string) {
	t.declareRlm()
	realmExpr := expectedRealm
	if realmExpr == "" {
		realmExpr = t.ctxExpr()
	}
	verb := "assert"
	if t.stampMode() == "p" {
		verb = "assume"
	}
	check := fmt.Sprintf("rlm(%s) == %s", arg, realmExpr)
	if guardNull {
		check = fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", arg, arg, realmExpr)
	}
	msg := fmt.Sprintf("write check: the closure returned by %s may write its argument %s with this realm's authority: the VM rejects a write to another realm's object", callee, what)
	*pre = append(*pre, fmt.Sprintf("%s%s %s // %s", indent, verb, check, msg))
	t.launderWrites = append(t.launderWrites, callee+" returns a closure: "+what)
}

// launderArgName names an argument in a note: its source spelling when it has
// one, else its position.
func launderArgName(a gnolang.Expr, i int) string {
	if d := describeArg(a); d != "" {
		return d
	}
	if s := exprSrc(a); s != "" && s != "a value" {
		return s
	}
	return fmt.Sprintf("argument %d", i)
}

// writableArgType: a pointer, slice or map carries an object a callee may
// write through. An avl tree is a pointer.
func writableArgType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	switch types.Unalias(typ).Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	}
	return false
}

// writableRecv: a receiver the method may write through or run as the owner of:
// a pointer, slice, map or function, or a struct or array that may hold one.
func writableRecv(typ types.Type) bool {
	if writableArgType(typ) {
		return true
	}
	if typ == nil {
		return false
	}
	if _, isFn := types.Unalias(typ).Underlying().(*types.Signature); isFn {
		return true
	}
	return isValueRecv(typ)
}

// isValueRecv: a struct or array receiver, which a call copies.
func isValueRecv(typ types.Type) bool {
	switch types.Unalias(typ).Underlying().(type) {
	case *types.Struct, *types.Array:
		return true
	}
	return false
}

// launderBorrows: a /p/ method on a receiver stamped another realm runs
// under that realm (row 5), not the caller's, so the caller owes nothing on
// the receiver. A stdlib method never borrows (row 6), nor does a struct or
// array receiver: the call copies it, and a copy has no owner.
func (t *translator) launderBorrows(f *types.Func, recvObjs []string) bool {
	if f.Pkg() == nil || !isLibPath(f.Pkg().Path()) || isValueRecv(f.Type().(*types.Signature).Recv().Type()) {
		return false
	}
	for _, o := range recvObjs {
		if t.foreignObj(o) {
			return true
		}
	}
	return false
}

// mayBeForeign: the points-to cell may hold ext, another realm's object.
// Nothing else is foreign: a fresh library result is unreal, an own
// allocation (even handed out) is this realm's, ext:fresh is an entry's
// argument until the realm persists it, and an empty cell names no object.
func mayBeForeign(cell []string) bool {
	for _, o := range cell {
		if o == extObj {
			return true
		}
	}
	return false
}

// foreignObj: an object from outside, or a /p/ object that left the realm
// (borrow rule #2 lets a holder write it). ext:fresh is not foreign here:
// an entry's argument is unreal until the realm persists it, and then it is
// the realm's own (T115).
func (t *translator) foreignObj(o string) bool {
	if o == extObj {
		return true
	}
	if isFreshObj(o) {
		return false
	}
	if _, out := t.pt.exposed[o]; out {
		if _, ew := t.ewObj(o); ew {
			return true
		}
	}
	return false
}

// launderObjects is what e may point at, as the points-to walk saw it; an
// expression it did not see may point at another realm's object.
func (t *translator) launderObjects(e gnolang.Expr) []string {
	if t.pt == nil || e == nil {
		return nil
	}
	cells, seen := t.pt.at[e]
	if !seen {
		return []string{extObj}
	}
	objs := map[string]bool{}
	for _, c := range cells {
		maps.Copy(objs, t.pt.pts[c])
	}
	return sortedKeys(objs)
}

// launderCallResultObjects returns the points-to objects of call's idx-th
// result cell, checking both normal and lifted (@x) contexts.
func (t *translator) launderCallResultObjects(call *gnolang.CallExpr, idx int) []string {
	if t.pt == nil || t.ti == nil || call == nil {
		return nil
	}
	site := fmt.Sprintf("%s:%d:%d", strings.ReplaceAll(t.ti.self, ".", "_"), call.GetSpan().Pos.Line, call.GetSpan().Pos.Column)
	var out []string
	seen := map[string]bool{}
	for _, k := range []string{
		fmt.Sprintf("call:%s:%d", site, idx),
		fmt.Sprintf("call:%s@x:%d", site, idx),
	} {
		for _, o := range sortedKeys(t.pt.pts[k]) {
			if !seen[o] {
				seen[o] = true
				out = append(out, o)
			}
		}
	}
	return out
}
