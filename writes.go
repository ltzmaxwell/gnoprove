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
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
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
		items = append(items, callArgItem{
			expr:     sel.X,
			typ:      t.ti.at(sel.X.GetSpan()),
			viperArg: args[0],
			objs:     t.launderObjects(sel.X),
			label:    "receiver",
			isRecv:   true,
			paramIdx: -1,
		})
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

	for _, it := range items {
		if it.typ == nil || isRealmValueType(it.typ) || (t.frameMode() && isRuntimeRealmType(it.typ)) {
			continue
		}
		pidx := it.paramIdx
		if pidx >= 0 && sig.Variadic() && sig.Params().Len() > 0 && pidx >= sig.Params().Len()-1 {
			pidx = sig.Params().Len() - 1
		}
		if it.isRecv {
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
			if t.writesThrough(f, -1) || !kinds.none() {
				t.launderCheckValue(it.viperArg, it.typ, it.objs, it.expr, callee, it.label, "", false, false, false, kinds, pre, indent, 0)
			} else if t.closureWritesThrough(f, -1) {
				t.launderCheckValue(it.viperArg, it.typ, it.objs, it.expr, callee, it.label, "", false, true, false, kinds, pre, indent, 0)
			}
			continue
		}
		wt := t.writesThrough(f, pidx)
		cwt := !wt && t.closureWritesThrough(f, pidx)
		kinds := t.writeKindsOf(f, pidx, isMethodExpr)
		if !wt && !cwt && kinds.none() {
			continue
		}
		if borrowedRecv != nil {
			if borrowedRealm == "" {
				t.errorf(call.GetSpan(), "unsupported: /p/ method %s on a potentially foreign value receiver writes through argument %s", callee, it.label)
				continue
			}
			t.launderCheckValue(it.viperArg, it.typ, it.objs, it.expr, callee, it.label, borrowedRealm, true, cwt, false, kinds, pre, indent, 0)
			continue
		}
		t.launderCheckValue(it.viperArg, it.typ, it.objs, it.expr, callee, it.label, "", false, cwt, false, kinds, pre, indent, 0)
	}
}

// launderMayReachForeign reports whether objs (or any nested field/element
// reachable from objs within typ) may point to a foreign object.
func (t *translator) launderMayReachForeign(objs []string, typ types.Type, depth int) bool {
	if typ == nil || depth > 5 {
		return false
	}
	if mayBeForeign(objs) {
		return true
	}
	if len(objs) == 0 {
		return false
	}
	u := nonNilRaw(typ).Underlying()
	switch uu := u.(type) {
	case *types.Pointer:
		if st, ok := nonNilRaw(uu.Elem()).Underlying().(*types.Struct); ok {
			for i := 0; i < st.NumFields(); i++ {
				gf := st.Field(i)
				if !writableArgType(gf.Type()) && !isIfaceType(gf.Type()) && !structHasWritable(gf.Type(), 0) {
					continue
				}
				if t.launderMayReachForeign(t.launderFieldObjects(objs, gf.Name()), gf.Type(), depth+1) {
					return true
				}
			}
			return false
		}
		return t.launderMayReachForeign(t.launderFieldObjects(objs, "[*]"), uu.Elem(), depth+1)
	case *types.Struct:
		for i := 0; i < uu.NumFields(); i++ {
			gf := uu.Field(i)
			if !writableArgType(gf.Type()) && !isIfaceType(gf.Type()) && !structHasWritable(gf.Type(), 0) {
				continue
			}
			if t.launderMayReachForeign(t.launderFieldObjects(objs, gf.Name()), gf.Type(), depth+1) {
				return true
			}
		}
	case *types.Slice:
		return t.launderMayReachForeign(t.launderFieldObjects(objs, "[*]"), uu.Elem(), depth+1)
	case *types.Array:
		return t.launderMayReachForeign(t.launderFieldObjects(objs, "[*]"), uu.Elem(), depth+1)
	case *types.Map:
		return t.launderMayReachForeign(t.launderFieldObjects(objs, "[*]"), uu.Elem(), depth+1)
	}
	return false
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
	t.launderCheckValueGuarded(argExpr, "", typ, objs, expr, callee, what, expectedRealm, forceCheck, isClosure, guardNull, kinds, pre, indent, depth)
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
		if (forceCheck || mayBeForeign(objs)) && (depth == 0 && t.launderSeen == nil || depth > 0 && kinds.hits(typ)) {
			if isSliceType(typ) || vtype == "Ref" {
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
					fobjs := t.launderFieldObjects(objs, gf.Name())
					if len(fobjs) == 0 && mayBeForeign(objs) {
						fobjs = []string{extObj}
					}
					if !forceCheck && !t.launderMayReachForeign(fobjs, gf.Type(), 0) {
						continue
					}
					t.heapFieldsFor(owner, st, noSpan)
					fldExpr := fmt.Sprintf("%s.%s_%s", argExpr, owner, names[i])
					subGuard := t.readGuard(argExpr+" != null", guardHole, fldExpr)
					if pathGuard != "" {
						subGuard = strings.Replace(pathGuard, guardHole, subGuard, 1)
					}
					t.launderCheckValueGuarded(fldExpr, subGuard, gf.Type(), fobjs, nil, callee, what+"."+gf.Name(), expectedRealm, forceCheck, isClosure, true, kinds, pre, indent, depth+1)
				}
			}
		case *types.Slice:
			elemTyp := uu.Elem()
			if !writableArgType(elemTyp) && !isIfaceType(elemTyp) && !structHasWritable(elemTyp, 0) {
				return
			}
			elemObjs := t.launderFieldObjects(objs, "[*]")
			if len(elemObjs) == 0 && mayBeForeign(objs) {
				elemObjs = []string{extObj}
			}
			if !forceCheck && !t.launderMayReachForeign(elemObjs, elemTyp, 0) {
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
								fobjs := t.launderFieldObjects(elemObjs, gf.Name())
								if !forceCheck && !mayBeForeign(fobjs) {
									continue
								}
								fExpr := fmt.Sprintf("%s.%s_%s", elemExpr, owner, names[i])
								innerPreds = append(innerPreds, t.readGuard(elemExpr+" != null", fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", fExpr, fExpr, realmExpr), fExpr))
							}
						}
					}
				}
			} else if structHasWritable(elemTyp, 0) {
				innerPreds = append(innerPreds, t.launderElemPreds(elemExpr, elemTyp, elemObjs, realmExpr, forceCheck, kinds, depth+1)...)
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
			valObjs := t.launderFieldObjects(objs, "[*]")
			if len(valObjs) == 0 && mayBeForeign(objs) {
				valObjs = []string{extObj}
			}
			if !forceCheck && !t.launderMayReachForeign(valObjs, valTyp, 0) {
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
								fobjs := t.launderFieldObjects(valObjs, gf.Name())
								if !forceCheck && !mayBeForeign(fobjs) {
									continue
								}
								fExpr := fmt.Sprintf("%s.%s_%s", valExpr, owner, names[i])
								innerPreds = append(innerPreds, t.readGuard(valExpr+" != null", fmt.Sprintf("(%s != null ==> rlm(%s) == %s)", fExpr, fExpr, realmExpr), fExpr))
							}
						}
					}
				}
			} else if structHasWritable(valTyp, 0) {
				innerPreds = append(innerPreds, t.launderElemPreds(valExpr, valTyp, valObjs, realmExpr, forceCheck, kinds, depth+1)...)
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
			fobjs := t.launderFieldObjects(objs, gf.Name())
			if !forceCheck && !t.launderMayReachForeign(fobjs, gf.Type(), 0) {
				continue
			}
			subExpr := fmt.Sprintf("%s.%s", argExpr, destructor(key, sf.name))
			t.launderCheckValueGuarded(subExpr, pathGuard, gf.Type(), fobjs, nil, callee, what+"."+gf.Name(), expectedRealm, forceCheck, isClosure, true, kinds, pre, indent, depth+1)
		}
		return
	}
	if arr, isArr := u.(*types.Array); isArr {
		elemObjs := t.launderFieldObjects(objs, "[*]")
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
			check := fmt.Sprintf("(forall %s: Int :: 0 <= %s && %s < |%s| ==> (%s[%s] != null ==> rlm(%s[%s]) == %s))",
				k, k, k, argExpr, argExpr, k, argExpr, k, realmExpr)
			emitCheck(check, what)
			return
		}
		// Nested arrays (`[M][N]*Box`) and arrays of structs holding writable
		// fields (`[N]Wrap`): build quantified element predicates recursively.
		if structHasWritable(arr.Elem(), 0) {
			preds := t.launderArrPreds(argExpr, arr, elemObjs, expectedRealm, forceCheck, kinds, depth+1)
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
func (t *translator) launderArrPreds(arrExpr string, arr *types.Array, elemObjs []string, expectedRealm string, forceCheck bool, kinds *writeKinds, depth int) []string {
	if arr == nil || depth > 6 {
		return nil
	}
	k := t.bound()
	elemExpr := fmt.Sprintf("%s[%s]", arrExpr, k)
	inner := t.launderElemPreds(elemExpr, arr.Elem(), elemObjs, expectedRealm, forceCheck, kinds, depth+1)
	if len(inner) == 0 {
		return nil
	}
	out := make([]string, 0, len(inner))
	for _, p := range inner {
		out = append(out, fmt.Sprintf("(forall %s: Int :: 0 <= %s && %s < |%s| ==> %s)", k, k, k, arrExpr, p))
	}
	return out
}

func (t *translator) launderElemPreds(expr string, typ types.Type, objs []string, expectedRealm string, forceCheck bool, kinds *writeKinds, depth int) []string {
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
			fobjs := t.launderFieldObjects(objs, gf.Name())
			if !forceCheck && len(fobjs) == 0 && len(objs) > 0 && !mayBeForeign(objs) {
				continue
			}
			subExpr := fmt.Sprintf("%s.%s", expr, destructor(key, sf.name))
			out = append(out, t.launderElemPreds(subExpr, gf.Type(), fobjs, expectedRealm, forceCheck, kinds, depth+1)...)
		}
		return out
	}
	if arr, ok := u.(*types.Array); ok {
		subObjs := t.launderFieldObjects(objs, "[*]")
		if len(subObjs) == 0 && mayBeForeign(objs) {
			subObjs = []string{extObj}
		}
		return t.launderArrPreds(expr, arr, subObjs, expectedRealm, forceCheck, kinds, depth+1)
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
		for _, sub := range sortedKeys(t.pt.pts[o+"."+field]) {
			add(sub)
		}
		if field != "[*]" {
			for _, sub := range sortedKeys(t.pt.pts[o+".[*]"]) {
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

// writableRecv: a receiver whose object the method may write: a pointer,
// slice or map, or a struct this encoding holds as a Ref.
func writableRecv(typ types.Type) bool {
	if writableArgType(typ) {
		return true
	}
	if typ == nil {
		return false
	}
	_, structValue := types.Unalias(typ).Underlying().(*types.Struct)
	return structValue
}

// launderBorrows: a /p/ method on a receiver stamped another realm runs
// under that realm (row 5), not the caller's, so the caller owes nothing on
// the receiver. A stdlib method never borrows (row 6).
func (t *translator) launderBorrows(f *types.Func, recvObjs []string) bool {
	if f.Pkg() == nil || !strings.Contains(f.Pkg().Path(), "/p/") {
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
	if _, out := t.pt.exposed[o]; out {
		if _, ew := t.ewObj(o); ew {
			return true
		}
	}
	return false
}

// launderObjects is the points-to result for an expression: the objects its
// cell may hold. Positions the walker gave a fresh cell cannot be named
// again, so the answer is deliberately partial.
func (t *translator) launderObjects(e gnolang.Expr) []string {
	if t.pt == nil || e == nil {
		return nil
	}
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return sortedKeys(t.pt.pts[t.launderCell(x)])
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(x.X.GetSpan()) {
			return []string{extObj} // another package's variable
		}
		var out []string
		for _, o := range t.launderObjects(x.X) {
			out = append(out, sortedKeys(t.pt.pts[o+"."+string(x.Sel)])...)
		}
		return out
	case *gnolang.IndexExpr:
		var out []string
		for _, o := range t.launderObjects(x.X) {
			out = append(out, sortedKeys(t.pt.pts[o+".[*]"])...)
		}
		return out
	case *gnolang.SliceExpr:
		return t.launderObjects(x.X)
	case *gnolang.StarExpr:
		return t.launderObjects(x.X)
	case *gnolang.RefExpr:
		return t.launderObjects(x.X)
	case *gnolang.TypeAssertExpr:
		return t.launderObjects(x.X)
	case *gnolang.CompositeLitExpr:
		site := fmt.Sprintf("%s:%d:%d", strings.ReplaceAll(t.ti.self, ".", "_"), x.GetSpan().Pos.Line, x.GetSpan().Pos.Column)
		out := []string{site}
		if _, ok := t.pt.objs[site+"@x"]; ok {
			out = append(out, site+"@x")
		}
		return out
	case *gnolang.CallExpr:
		if t.ti != nil && t.ti.denotesType(x.Func.GetSpan()) && len(x.Args) == 1 {
			return t.launderObjects(x.Args[0])
		}
		return t.launderCallResultObjects(x, 0)
	}
	return nil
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

// launderCell is the local or package cell of a name, named as pointsto.go
// names it.
func (t *translator) launderCell(n *gnolang.NameExpr) string {
	name := string(n.Name)
	if t.ti.isGlobal(n.GetSpan()) {
		return "var:" + name
	}
	if o := t.ti.pkg.Scope().Lookup(name); o != nil && !t.locals[name] && !t.ti.isLocalVar(n.GetSpan()) {
		if _, isVar := o.(*types.Var); isVar {
			return "var:" + name
		}
	}
	if t.inMethod == "" {
		return ""
	}
	return "fn:" + t.inMethod + ":" + name
}

// ---------- the write-through scan (T107b reuses this) ----------

// writesThrough reports whether f may write through its receiver (param -1)
// or its param-th argument. An unknown body or a call it cannot follow counts
// as a write, so the call site asserts.
func (t *translator) writesThrough(f *types.Func, param int) bool {
	if f == nil || f.Pkg() == nil {
		return true
	}
	// A standard-library function the hand-written stubs model is governed
	// by them: the stubs say nothing about writing a plain argument, so the
	// call owes no check. A method still owes it: Encode writes its receiver.
	if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() == nil && stdPkgModeled(f.Pkg().Path()) {
		return false
	}
	key := f.FullName() + "|" + fmt.Sprint(param)
	if t.launderCache == nil {
		t.launderCache = map[string]bool{}
	}
	if v, ok := t.launderCache[key]; ok {
		return v
	}
	v := t.scanWritesThrough(f, param, map[string]bool{}, 0)
	t.launderCache[key] = v
	return v
}

// closureWritesThrough reports whether f may return a closure (or a local
// function value holding one, transitively) whose body writes through its
// receiver (param -1) or its param-th argument. The write happens later,
// under the realm of the call that created the closure (T121).
func (t *translator) closureWritesThrough(f *types.Func, param int) bool {
	if f == nil || f.Pkg() == nil {
		return true
	}
	key := f.FullName() + "|" + fmt.Sprint(param)
	if t.closureCache == nil {
		t.closureCache = map[string]bool{}
	}
	if v, ok := t.closureCache[key]; ok {
		return v
	}
	v := t.scanClosureWritesThrough(f, param, map[string]bool{}, 0)
	t.closureCache[key] = v
	return v
}

// launderASTs parses and caches all non-test .gno files of pkg.
func (t *translator) launderASTs(pkg string) []*ast.File {
	if t.launderAST == nil {
		t.launderAST = map[string][]*ast.File{}
	}
	if files, ok := t.launderAST[pkg]; ok {
		return files
	}
	var files []*ast.File
	// The importer's own files, whose names it resolved (builtinAST).
	if t.ti != nil {
		for _, f := range t.ti.impAST[pkg] {
			if !t.ti.shimFiles[f] {
				files = append(files, f)
			}
		}
	}
	if len(files) > 0 {
		t.launderAST[pkg] = files
		return files
	}
	paths := t.launderSources(pkg)
	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			continue
		}
		files = append(files, file)
	}
	t.launderAST[pkg] = files
	return files
}

func (t *translator) scanClosureWritesThrough(f *types.Func, param int, seen map[string]bool, depth int) bool {
	if depth > 8 {
		return true
	}
	key := f.FullName() + "|" + fmt.Sprint(param)
	if seen[key] {
		return false
	}
	seen[key] = true
	pkgFiles := t.launderASTs(f.Pkg().Path())
	if len(pkgFiles) == 0 {
		return true
	}
	sig, _ := f.Type().(*types.Signature)
	for _, file := range pkgFiles {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != f.Name() || fd.Body == nil {
				continue
			}
			if !launderDeclMatches(fd, sig) {
				continue
			}
			var name string
			if param < 0 {
				if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
					continue
				}
				name = fd.Recv.List[0].Names[0].Name
			} else {
				var ok bool
				name, ok = launderParamName(fd.Type.Params, param)
				if !ok {
					continue
				}
			}
			return t.launderClosureReturn(pkgFiles, fd.Body, fd.Type, name, f.Pkg().Path(), seen, depth)
		}
	}
	return true // no body found: it may return a writing closure
}

// launderClosureReturn walks a function body looking for a returned closure
// literal (or a local function value / named return holding one, or a helper
// call returning one) whose body writes through name or any local alias of it.
func (t *translator) launderClosureReturn(files []*ast.File, body *ast.BlockStmt, ft *ast.FuncType, name, pkg string, seen map[string]bool, depth int) bool {
	_, aliases := t.ti.launderCollectAliases(body, ft, name)
	namedRets := []string{}
	if ft != nil && ft.Results != nil {
		for _, f := range ft.Results.List {
			for _, id := range f.Names {
				if id.Name != "" && id.Name != "_" {
					namedRets = append(namedRets, id.Name)
				}
			}
		}
	}
	fv := map[string]bool{}
	changed := true
	for changed {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			switch x := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.AssignStmt:
				if len(x.Lhs) != len(x.Rhs) {
					return true
				}
				for i, r := range x.Rhs {
					if t.launderClosureValue(r, aliases, files, pkg, seen, depth, fv) {
						if id, ok := x.Lhs[i].(*ast.Ident); ok && id.Name != "_" && !fv[id.Name] {
							fv[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.GenDecl:
				if x.Tok != token.VAR {
					return true
				}
				for _, s := range x.Specs {
					vs, ok := s.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, v := range vs.Values {
						if i >= len(vs.Names) {
							break
						}
						if t.launderClosureValue(v, aliases, files, pkg, seen, depth, fv) {
							if vs.Names[i].Name != "_" && !fv[vs.Names[i].Name] {
								fv[vs.Names[i].Name] = true
								changed = true
							}
						}
					}
				}
			}
			return true
		})
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(x.Results) == 0 {
				for _, nr := range namedRets {
					if fv[nr] {
						found = true
						return false
					}
				}
				return true
			}
			for _, r := range x.Results {
				if t.launderClosureValue(r, aliases, files, pkg, seen, depth, fv) {
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

// launderClosureValue: e is a closure literal writing any name in aliases, a
// local function value already known to hold one, a composite literal wrapping
// one, or a helper call returning one.
func (t *translator) launderClosureValue(e ast.Expr, aliases map[string]bool, files []*ast.File, pkg string, seen map[string]bool, depth int, fv map[string]bool) bool {
	if e == nil || depth > 8 {
		return false
	}
	switch x := e.(type) {
	case *ast.FuncLit:
		for a := range aliases {
			if t.launderBodyWrites(files, x.Body, x.Type, nil, a, pkg, seen, depth+1) {
				return true
			}
		}
		return false
	case *ast.Ident:
		return fv[x.Name]
	case *ast.ParenExpr:
		return t.launderClosureValue(x.X, aliases, files, pkg, seen, depth, fv)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return t.launderClosureValue(x.X, aliases, files, pkg, seen, depth, fv)
		}
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			v := elt
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				v = kv.Value
			}
			if t.launderClosureValue(v, aliases, files, pkg, seen, depth, fv) {
				return true
			}
		}
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok {
			callee := t.ti.launderOwnFunc(files, id)
			if callee == nil {
				for _, a := range x.Args {
					if t.ti.launderRootedAny(a, aliases) {
						return true
					}
				}
				return false
			}
			for i, a := range x.Args {
				if t.ti.launderRootedAny(a, aliases) {
					if t.launderScanClosureDecl(files, callee, pkg, i, seen, depth) {
						return true
					}
				}
			}
			return false
		}
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
			ms := launderOwnMethods(files, sel.Sel.Name)
			if t.ti.launderRootedAny(sel.X, aliases) {
				if len(ms) == 0 {
					return true
				}
				for _, m := range ms {
					if t.launderScanClosureDecl(files, m, pkg, -1, seen, depth) {
						return true
					}
				}
			}
			for i, a := range x.Args {
				if !t.ti.launderRootedAny(a, aliases) {
					continue
				}
				if len(ms) == 0 {
					return true
				}
				for _, m := range ms {
					if t.launderScanClosureDecl(files, m, pkg, i, seen, depth) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (t *translator) launderScanClosureDecl(files []*ast.File, fd *ast.FuncDecl, pkg string, idx int, seen map[string]bool, depth int) bool {
	if fd == nil || fd.Body == nil || depth > 8 {
		return true
	}
	key := fmt.Sprintf("cl|%s|%s.%s|%d", pkg, astRecvName(fd.Recv), fd.Name.Name, idx)
	if seen[key] {
		return false
	}
	seen[key] = true
	var name string
	if idx < 0 {
		if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
			return true
		}
		name = fd.Recv.List[0].Names[0].Name
	} else {
		var ok bool
		name, ok = launderParamName(fd.Type.Params, idx)
		if !ok {
			return true
		}
	}
	return t.launderClosureReturn(files, fd.Body, fd.Type, name, pkg, seen, depth+1)
}

func (t *translator) scanWritesThrough(f *types.Func, param int, seen map[string]bool, depth int) bool {
	if depth > 8 {
		return true
	}
	key := f.FullName() + "|" + fmt.Sprint(param)
	if seen[key] {
		return false // a cycle writes no more than its members
	}
	seen[key] = true
	pkgFiles := t.launderASTs(f.Pkg().Path())
	if len(pkgFiles) == 0 {
		return true
	}
	sig, _ := f.Type().(*types.Signature)
	for _, file := range pkgFiles {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != f.Name() || fd.Body == nil {
				continue
			}
			if !launderDeclMatches(fd, sig) {
				continue
			}
			var name string
			if param < 0 {
				if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
					continue
				}
				name = fd.Recv.List[0].Names[0].Name
			} else {
				var ok bool
				name, ok = launderParamName(fd.Type.Params, param)
				if !ok {
					continue
				}
			}
			return t.launderBodyWrites(pkgFiles, fd.Body, fd.Type, fd.Recv, name, f.Pkg().Path(), seen, depth)
		}
	}
	return true // no body found: it may write
}

// launderParamName returns the name of the idx-th positional parameter in fl,
// expanding grouped declarations like `a, b *Box` and variadic `xs ...*Box`.
func launderParamName(fl *ast.FieldList, idx int) (string, bool) {
	if fl == nil || idx < 0 {
		return "", false
	}
	pos := 0
	for _, f := range fl.List {
		_, isVariadic := f.Type.(*ast.Ellipsis)
		if len(f.Names) == 0 {
			if pos == idx || (isVariadic && idx >= pos) {
				return "", false
			}
			pos++
			continue
		}
		for _, nm := range f.Names {
			if pos == idx || (isVariadic && idx >= pos) {
				if nm.Name == "" || nm.Name == "_" {
					return "", false
				}
				return nm.Name, true
			}
			pos++
		}
	}
	return "", false
}

// launderDeclMatches: the Gno declaration is the method or function the
// type checker named (receiver type and arity agree).
func launderDeclMatches(fd *ast.FuncDecl, sig *types.Signature) bool {
	if sig == nil {
		return true
	}
	if (fd.Recv != nil) != (sig.Recv() != nil) {
		return false
	}
	if fd.Recv != nil && len(fd.Recv.List) > 0 {
		want := sig.Recv().Type().String()
		got := ""
		switch rt := fd.Recv.List[0].Type.(type) {
		case *ast.StarExpr:
			got = "*" + launderTypeName(rt.X)
		case *ast.Ident:
			got = rt.Name
		}
		if got != "" && !strings.HasSuffix(want, got) {
			wantBare := strings.TrimPrefix(want, "*")
			gotBare := strings.TrimPrefix(got, "*")
			if i := strings.LastIndex(gotBare, "."); i >= 0 {
				gotBare = gotBare[i+1:]
			}
			if (strings.HasPrefix(got, "*") != strings.HasPrefix(want, "*")) ||
				(wantBare != gotBare && !strings.HasSuffix(wantBare, "."+gotBare)) {
				return false
			}
		}
	}
	return fd.Type.Params.NumFields() == sig.Params().Len()
}

func launderTypeName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return launderTypeName(x.X) + "." + x.Sel.Name
	}
	return ""
}

// launderCollectAliases collects local variable declarations (including
// function parameters and named results from ft) and propagates local aliases
// derived from name via :=, =, var, type assertion, or range.
func (ti *typeIndex) launderCollectAliases(body *ast.BlockStmt, ft *ast.FuncType, name string) (map[string]bool, map[string]bool) {
	localDecls := map[string]bool{name: true}
	if ft != nil {
		for _, fl := range []*ast.FieldList{ft.Params, ft.Results} {
			if fl == nil {
				continue
			}
			for _, f := range fl.List {
				for _, id := range f.Names {
					if id.Name != "" && id.Name != "_" {
						localDecls[id.Name] = true
					}
				}
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, l := range x.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						localDecls[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				if id.Name != "_" {
					localDecls[id.Name] = true
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				if id, ok := x.Key.(*ast.Ident); ok && id.Name != "_" {
					localDecls[id.Name] = true
				}
				if id, ok := x.Value.(*ast.Ident); ok && id.Name != "_" {
					localDecls[id.Name] = true
				}
			}
		}
		return true
	})

	aliases := map[string]bool{name: true}
	changed := true
	for changed {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			if _, isLit := n.(*ast.FuncLit); isLit {
				return false
			}
			switch x := n.(type) {
			case *ast.AssignStmt:
				if len(x.Lhs) == len(x.Rhs) {
					for i, r := range x.Rhs {
						if !ti.launderRootedAny(r, aliases) {
							continue
						}
						if id, ok := x.Lhs[i].(*ast.Ident); ok && id.Name != "_" && localDecls[id.Name] && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				} else if len(x.Rhs) == 1 && ti.launderRootedAny(x.Rhs[0], aliases) {
					// Multi-return (`_, p := pair(o)`), comma-ok type assertion, or map lookup.
					for _, l := range x.Lhs {
						if id, ok := l.(*ast.Ident); ok && id.Name != "_" && localDecls[id.Name] && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.ValueSpec:
				if len(x.Names) == len(x.Values) {
					for i, r := range x.Values {
						if ti.launderRootedAny(r, aliases) {
							id := x.Names[i]
							if id.Name != "_" && !aliases[id.Name] {
								aliases[id.Name] = true
								changed = true
							}
						}
					}
				} else if len(x.Values) == 1 && ti.launderRootedAny(x.Values[0], aliases) {
					for _, id := range x.Names {
						if id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.RangeStmt:
				if ti.launderRootedAny(x.X, aliases) {
					for _, tgt := range []ast.Expr{x.Key, x.Value} {
						if id, ok := tgt.(*ast.Ident); ok && id.Name != "_" && localDecls[id.Name] && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			}
			return true
		})
	}
	return localDecls, aliases
}

// declaresPkgVar: a file of the package has a package-level variable name.
func declaresPkgVar(files []*ast.File, name string) bool {
	for _, f := range files {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.VAR {
				continue
			}
			for _, s := range g.Specs {
				if v, ok := s.(*ast.ValueSpec); ok && slices.ContainsFunc(v.Names, func(id *ast.Ident) bool { return id.Name == name }) {
					return true
				}
			}
		}
	}
	return false
}

// launderBodyWrites walks body looking for a write through name (or any local
// alias derived from name via :=, =, var, type assertion, or range), a local
// closure writing through name that is invoked or escaped during this call,
// an escape that lets someone else write it, or a call it cannot follow.
func (t *translator) launderBodyWrites(files []*ast.File, body *ast.BlockStmt, ft *ast.FuncType, recv *ast.FieldList, name, pkg string, seen map[string]bool, depth int) bool {
	if body == nil || depth > 8 {
		return depth > 8
	}
	localDecls, aliases := t.ti.launderCollectAliases(body, ft, name)
	// Record declared AST types for receiver/parameters so method calls on an
	// imported or interface receiver cannot be shadowed by an unrelated local
	// type's no-op method of the same name.
	paramTypes := map[string]ast.Expr{}
	for _, fl := range []*ast.FieldList{recv, func() *ast.FieldList {
		if ft != nil {
			return ft.Params
		}
		return nil
	}()} {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			for _, id := range f.Names {
				if id.Name != "" && id.Name != "_" {
					paramTypes[id.Name] = f.Type
				}
			}
		}
	}
	localConcrete := launderLocalConcreteTypes(files)

	// Track local variables holding closures that write through any alias, so
	// `fn := func() { b.V = 99 }; fn()` (or `defer fn()`, `run(fn)`) counts as
	// an immediate write, while an uncalled returned closure stays handled by
	// closureWritesThrough (T121).
	writingClosures := map[string]bool{}
	var isWritingClosure func(ast.Expr) bool
	isWritingClosure = func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.FuncLit:
			for a := range aliases {
				if t.launderBodyWrites(files, x.Body, x.Type, nil, a, pkg, seen, depth+1) {
					return true
				}
			}
			return false
		case *ast.Ident:
			return writingClosures[x.Name]
		case *ast.ParenExpr:
			return isWritingClosure(x.X)
		case *ast.SelectorExpr:
			return isWritingClosure(x.X)
		case *ast.IndexExpr:
			return isWritingClosure(x.X)
		case *ast.IndexListExpr:
			return isWritingClosure(x.X)
		case *ast.StarExpr:
			return isWritingClosure(x.X)
		case *ast.TypeAssertExpr:
			return isWritingClosure(x.X)
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				return isWritingClosure(x.X)
			}
		case *ast.CompositeLit:
			for _, elt := range x.Elts {
				if isWritingClosure(elt) {
					return true
				}
			}
		case *ast.KeyValueExpr:
			return isWritingClosure(x.Key) || isWritingClosure(x.Value)
		case *ast.CallExpr:
			if isWritingClosure(x.Fun) {
				return true
			}
			for _, a := range x.Args {
				if isWritingClosure(a) {
					return true
				}
			}
		}
		return false
	}
	markWritingClosure := func(e ast.Expr) bool {
		if nm := rootIdent(e); nm != "" && nm != "_" && !writingClosures[nm] {
			writingClosures[nm] = true
			return true
		}
		return false
	}
	clChanged := true
	for clChanged {
		clChanged = false
		ast.Inspect(body, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			if _, isLit := n.(*ast.FuncLit); isLit {
				return false
			}
			switch x := n.(type) {
			case *ast.AssignStmt:
				if len(x.Lhs) == len(x.Rhs) {
					for i, r := range x.Rhs {
						if isWritingClosure(r) && markWritingClosure(x.Lhs[i]) {
							clChanged = true
						}
					}
				} else if len(x.Rhs) == 1 && isWritingClosure(x.Rhs[0]) {
					for _, l := range x.Lhs {
						if markWritingClosure(l) {
							clChanged = true
						}
					}
				}
			case *ast.ValueSpec:
				if len(x.Names) == len(x.Values) {
					for i, r := range x.Values {
						if isWritingClosure(r) && markWritingClosure(x.Names[i]) {
							clChanged = true
						}
					}
				} else if len(x.Values) == 1 && isWritingClosure(x.Values[0]) {
					for _, id := range x.Names {
						if markWritingClosure(id) {
							clChanged = true
						}
					}
				}
			case *ast.RangeStmt:
				if isWritingClosure(x.X) {
					for _, tgt := range []ast.Expr{x.Key, x.Value} {
						if tgt != nil && markWritingClosure(tgt) {
							clChanged = true
						}
					}
				}
			}
			return true
		})
	}

	writes := false
	ast.Inspect(body, func(n ast.Node) bool {
		if writes || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if t.ti.launderRootedAny(l, aliases) {
					// Reassigning a bare local alias variable itself (`p = nil`)
					// is not a write through the object; writing a field/index/deref
					// (`p.X = 1`, `p[0] = 1`, `*p = 1`) is.
					if _, bare := l.(*ast.Ident); !bare {
						writes = true
						return false
					}
				}
			}
			for _, r := range x.Rhs {
				if t.ti.launderAliasOfAny(r, aliases) || isWritingClosure(r) {
					for _, l := range x.Lhs {
						switch lv := l.(type) {
						case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
							writes = true // stored away: someone may write it
							return false
						case *ast.Ident:
							// A block's local may only hide the package variable stored to here.
							if lv.Name != "_" && (!localDecls[lv.Name] || declaresPkgVar(files, lv.Name)) {
								writes = true // stored into a package variable
								return false
							}
						}
					}
				}
			}
		case *ast.IncDecStmt:
			if t.ti.launderRootedAny(x.X, aliases) {
				if _, bare := x.X.(*ast.Ident); !bare {
					writes = true
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if e != nil && t.ti.launderRootedAny(e, aliases) {
						if _, bare := e.(*ast.Ident); !bare {
							writes = true
							return false
						}
					}
				}
			}
		case *ast.SendStmt:
			if t.ti.launderRootedAny(x.Value, aliases) || isWritingClosure(x.Value) {
				writes = true
			}
		case *ast.FuncLit:
			return false // uncalled closure literal: handled via writingClosures or closureWritesThrough (T121)
		case *ast.CallExpr:
			// Invoking a local closure variable (fn(), defer fn()) or passing a
			// writing closure to any callee may execute its write during this call.
			if isWritingClosure(x.Fun) {
				writes = true
				return false
			}
			for _, a := range x.Args {
				if isWritingClosure(a) {
					writes = true
					return false
				}
			}
			for a := range aliases {
				if t.launderCallWrites(files, x, a, pkg, paramTypes, localConcrete, seen, depth) {
					writes = true
					return false
				}
			}
		}
		return true
	})
	return writes
}

// launderLocalConcreteTypes returns every non-interface type name declared in files.
func launderLocalConcreteTypes(files []*ast.File) map[string]bool {
	out := map[string]bool{}
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, sp := range gd.Specs {
				ts, ok := sp.(*ast.TypeSpec)
				if !ok || ts.Name == nil {
					continue
				}
				if _, isIface := ts.Type.(*ast.InterfaceType); !isIface {
					out[ts.Name.Name] = true
				}
			}
		}
	}
	return out
}

// launderLocalRecvType returns the bare local concrete type name of recvExpr if
// recvExpr is a bare identifier whose declared parameter/receiver type is T or
// *T for a concrete type T declared in this package; "" otherwise (imported
// type, interface, field/index chain, or un-typed local alias).
func launderLocalRecvType(recvExpr ast.Expr, paramTypes map[string]ast.Expr, localConcrete map[string]bool) string {
	for {
		p, ok := recvExpr.(*ast.ParenExpr)
		if !ok {
			break
		}
		recvExpr = p.X
	}
	id, ok := recvExpr.(*ast.Ident)
	if !ok {
		return ""
	}
	te := paramTypes[id.Name]
	if te == nil {
		return ""
	}
	for {
		switch x := te.(type) {
		case *ast.StarExpr:
			te = x.X
		case *ast.ParenExpr:
			te = x.X
		case *ast.Ident:
			if localConcrete[x.Name] {
				return x.Name
			}
			return ""
		default:
			return ""
		}
	}
}

// launderCallWrites: a call that writes through name, directly (builtins) or
// in a callee reached with name as an argument or receiver.
func (t *translator) launderCallWrites(files []*ast.File, x *ast.CallExpr, name, pkg string, paramTypes map[string]ast.Expr, localConcrete map[string]bool, seen map[string]bool, depth int) bool {
	fun := x.Fun
	for {
		p, ok := fun.(*ast.ParenExpr)
		if !ok {
			break
		}
		fun = p.X
	}
	if lit, ok := fun.(*ast.FuncLit); ok {
		shadowed := false
		if lit.Type != nil && lit.Type.Params != nil {
			for _, f := range lit.Type.Params.List {
				for _, id := range f.Names {
					if id.Name == name {
						shadowed = true
					}
				}
			}
		}
		if !shadowed && t.launderBodyWrites(files, lit.Body, lit.Type, nil, name, pkg, seen, depth+1) {
			return true
		}
		for i, a := range x.Args {
			if t.ti.launderRooted(a, name) {
				if lit.Type == nil {
					return true
				}
				pname, ok := launderParamName(lit.Type.Params, i)
				if !ok {
					return true
				}
				if t.launderBodyWrites(files, lit.Body, lit.Type, nil, pname, pkg, seen, depth+1) {
					return true
				}
			}
		}
		return false
	}
	if id, ok := x.Fun.(*ast.Ident); ok {
		callee := t.ti.launderOwnFunc(files, id)
		if callee == nil {
			switch t.ti.builtinAST(id) {
			case "len", "cap":
				return false // reads the header, writes nothing
			case "delete", "clear":
				return len(x.Args) > 0 && t.ti.launderRooted(x.Args[0], name)
			case "copy":
				return len(x.Args) > 0 && t.ti.launderRooted(x.Args[0], name)
			case "append":
				for _, a := range x.Args {
					if t.ti.launderRooted(a, name) {
						return true // spare capacity writes the array
					}
				}
				return false
			}
			for _, a := range x.Args {
				if t.ti.launderRooted(a, name) {
					return true // an unknown function may write what it is handed
				}
			}
			return false
		}
		for i, a := range x.Args {
			if t.ti.launderRooted(a, name) {
				if t.launderScanDecl(files, callee, pkg, i, seen, depth) {
					return true
				}
			}
		}
		return false
	}
	if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
		if t.ti.launderRooted(sel.X, name) {
			// Match only the method declared on sel.X's own local concrete
			// receiver type so an unrelated local no-op (e.g. Dummy.Set)
			// cannot shadow an imported type's writing method (mslib2.Box.Set).
			recvType := launderLocalRecvType(sel.X, paramTypes, localConcrete)
			if recvType == "" {
				return true
			}
			matched := false
			for _, m := range launderOwnMethods(files, sel.Sel.Name) {
				if astRecvName(m.Recv) != recvType {
					continue
				}
				matched = true
				if t.launderScanDecl(files, m, pkg, -1, seen, depth) {
					return true
				}
			}
			if !matched {
				return true // promoted or imported method: fail closed
			}
			return false
		}
	}
	for _, a := range x.Args {
		if t.ti.launderRooted(a, name) {
			return true
		}
	}
	return false
}

// launderScanDecl scans an AST declaration's receiver (idx < 0) or parameter at idx.
func (t *translator) launderScanDecl(files []*ast.File, fd *ast.FuncDecl, pkg string, idx int, seen map[string]bool, depth int) bool {
	if fd == nil || fd.Body == nil {
		return true
	}
	key := fmt.Sprintf("%s|%s.%s|%d", pkg, astRecvName(fd.Recv), fd.Name.Name, idx)
	if seen[key] || depth > 8 {
		return true
	}
	seen[key] = true
	var name string
	if fd.Recv != nil && idx < 0 {
		if len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
			return true
		}
		name = fd.Recv.List[0].Names[0].Name
	} else {
		var ok bool
		name, ok = launderParamName(fd.Type.Params, idx)
		if !ok {
			return true
		}
	}
	return t.launderBodyWrites(files, fd.Body, fd.Type, fd.Recv, name, pkg, seen, depth+1)
}

// launderOwnFunc is the package-level function id refers to, across all files of pkg.
func (ti *typeIndex) launderOwnFunc(files []*ast.File, id *ast.Ident) *ast.FuncDecl {
	if obj := ti.objectOf(id); obj != nil {
		if _, ok := obj.(*types.Func); !ok {
			return nil // a local or a variable took the function's name
		}
	}
	for _, file := range files {
		if file == nil {
			continue
		}
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == id.Name {
				return fd
			}
		}
	}
	return nil
}

// launderOwnMethods finds EVERY method by name across all files of pkg.
func launderOwnMethods(files []*ast.File, name string) []*ast.FuncDecl {
	var out []*ast.FuncDecl
	for _, file := range files {
		if file == nil {
			continue
		}
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil && fd.Name.Name == name {
				out = append(out, fd)
			}
		}
	}
	return out
}

// launderRooted: e reads the object the variable names (through fields,
// elements, dereference, reslice, address-of, type assertion, composites, or calls).
func (ti *typeIndex) launderRooted(e ast.Expr, name string) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == name
	case *ast.SelectorExpr:
		return ti.launderRooted(x.X, name)
	case *ast.IndexExpr:
		return ti.launderRooted(x.X, name)
	case *ast.IndexListExpr:
		return ti.launderRooted(x.X, name)
	case *ast.StarExpr:
		return ti.launderRooted(x.X, name)
	case *ast.SliceExpr:
		return ti.launderRooted(x.X, name)
	case *ast.ParenExpr:
		return ti.launderRooted(x.X, name)
	case *ast.TypeAssertExpr:
		return ti.launderRooted(x.X, name)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return ti.launderRooted(x.X, name)
		}
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			if ti.launderRooted(elt, name) {
				return true
			}
		}
	case *ast.KeyValueExpr:
		return ti.launderRooted(x.Key, name) || ti.launderRooted(x.Value, name)
	case *ast.CallExpr:
		if b := ti.builtinAST(x.Fun); b == "len" || b == "cap" {
			return false
		}
		if ti.launderRooted(x.Fun, name) {
			return true
		}
		for _, a := range x.Args {
			if ti.launderRooted(a, name) {
				return true
			}
		}
	}
	return false
}

func (ti *typeIndex) launderRootedAny(e ast.Expr, names map[string]bool) bool {
	for n := range names {
		if ti.launderRooted(e, n) {
			return true
		}
	}
	return false
}

// launderAliasOfAny reports whether e directly aliases a mutable reference in
// names (itself, type-asserted, resliced, address-taken, composite-wrapped, or converted).
func (ti *typeIndex) launderAliasOfAny(e ast.Expr, names map[string]bool) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return names[x.Name]
	case *ast.ParenExpr:
		return ti.launderAliasOfAny(x.X, names)
	case *ast.TypeAssertExpr:
		return ti.launderAliasOfAny(x.X, names)
	case *ast.SliceExpr:
		return ti.launderAliasOfAny(x.X, names)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return ti.launderRootedAny(x.X, names)
		}
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			if ti.launderAliasOfAny(elt, names) {
				return true
			}
		}
	case *ast.KeyValueExpr:
		return ti.launderAliasOfAny(x.Key, names) || ti.launderAliasOfAny(x.Value, names)
	case *ast.CallExpr:
		if b := ti.builtinAST(x.Fun); b == "len" || b == "cap" {
			return false
		}
		for _, a := range x.Args {
			if ti.launderAliasOfAny(a, names) {
				return true
			}
		}
	}
	return false
}

// launderSources lists the Gno files of an imported package, when they are
// reachable: the -realms fixtures' own sources, or the gno tree's examples
// and stdlibs.
func (t *translator) launderSources(path string) []string {
	if f, ok := realmFiles[path]; ok {
		return []string{f}
	}
	root := gnoRoot(".")
	if root == "" {
		return nil
	}
	for _, base := range []string{"examples", "gnovm/stdlibs", "gnovm/tests/stdlibs", filepath.Join("examples", "quarantined")} {
		dir := filepath.Join(root, base, filepath.FromSlash(path))
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var out []string
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".gno") || strings.HasSuffix(n, "_test.gno") {
				continue
			}
			out = append(out, filepath.Join(dir, n))
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}
