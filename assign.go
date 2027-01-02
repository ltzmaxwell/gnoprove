package main

import (
	"fmt"
	"go/types"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// Assignment, in all its shapes: one target, several at once, the
// compound forms, and the rebuild an element needs when it has no
// location of its own.

// assign covers single assignment, define, and the multi-value forms, which
// Viper only allows when the right-hand side is a single call.
func (t *translator) assign(x *gnolang.AssignStmt, indent string) string {
	if t.refuseNarrowShift(x) {
		return ""
	}
	for _, l := range x.Lhs {
		if t.refusePromoted(l) {
			return ""
		}
	}
	if t.refusePersistStore(x) {
		return ""
	}
	var b strings.Builder
	var pre []string
	// A field written inside an iteration callback is mutation during
	// iteration: the walk holds the tree at a read share, and the objects
	// the tree invariant names are what the callback was handed.
	if t.inIterCb {
		for _, l := range x.Lhs {
			if _, ok := l.(*gnolang.SelectorExpr); ok {
				t.errorf(l.GetSpan(), "unsupported: assigning a field inside an iteration callback (mutation during iteration)")
				return ""
			}
			if n, ok := l.(*gnolang.NameExpr); ok && !t.locals[string(n.Name)] && t.ti.isGlobal(l.GetSpan()) {
				t.errorf(l.GetSpan(), "unsupported: assigning the package-level %s inside an iteration callback (mutation during iteration)", n.Name)
				return ""
			}
		}
	}
	// One store, one fit: a slot is filled by a single assignment.
	if len(x.Lhs) > 1 {
		for _, l := range x.Lhs {
			if c, what, ok := t.fnPlace(l); ok && c != "" {
				t.errorf(x.GetSpan(), "storing into the slot %s in a multiple assignment is unsupported: write it on its own", what)
				return ""
			}
		}
	}

	// v, ok := x.(T)
	if len(x.Rhs) == 1 && len(x.Lhs) == 2 {
		if assert, ok := x.Rhs[0].(*gnolang.TypeAssertExpr); ok {
			vtype := t.viperType(assert.Type)
			ty := t.ti.at(assert.Type.GetSpan())
			zero := t.zeroOfType(ty)
			if zero == "" {
				zero = t.zeroFor(vtype)
			}
			if zero == "" {
				t.errorf(assert.GetSpan(), "comma-ok type assertion to %s is unsupported: no zero value for the failed case", gnoTypeString(assert.Type))
				return ""
			}
			value, test := t.typeAssert(assert, &pre, indent)
			writeAll(&b, pre)
			target, ok1 := t.slot(&b, indent, x.Lhs[0], vtype, x.Op == gnolang.DEFINE)
			okName, ok2 := t.slot(&b, indent, x.Lhs[1], "Bool", x.Op == gnolang.DEFINE)
			if !ok1 || !ok2 {
				return ""
			}
			b.WriteString(t.storeCommaOk(x, target, okName, test, value, zero, ty, indent))
			t.noteRefAlias(x.Lhs[0], nil)
			t.noteGlobalAlias(x.Lhs[0], x.Rhs[0])
			t.noteRefAlias(x.Lhs[1], nil)
			return b.String()
		}
	}

	// v, ok := m[k]. The read already gives Go's zero value for a key that
	// is not there; what the second result adds is which of the two it was.
	if len(x.Rhs) == 1 && len(x.Lhs) == 2 {
		if ix, isIndex := x.Rhs[0].(*gnolang.IndexExpr); isIndex {
			mt := nonNil(t.ti.at(ix.X.GetSpan()))
			field := ""
			if isMapType(mt) {
				field = t.mapField(mt)
			}
			if isMapType(mt) && t.floatMapKey(mt, ix.GetSpan()) {
				return b.String()
			}
			if field != "" && t.nopanicOn() {
				if what := t.nopanicMapKey(mt); what != "" {
					t.nopanicRefuse(ix.GetSpan(), what)
					return b.String()
				}
			}
			if field != "" {
				elem := mt.(*types.Map).Elem()
				if zero := t.zeroOfType(elem); zero != "" {
					// The key and the map are evaluated once: asking t.expr
					// for the whole index would hoist any call in them a
					// second time.
					base := t.expr(ix.X, &pre, indent)
					key := t.valueExpr(ix.Index, &pre, indent)
					key, ok := t.mapKey(mt, key, ix.GetSpan())
					if !ok {
						return b.String()
					}
					// Snapshot base/key when writing either LHS could overwrite
					// them (e.g. `v, ok = m[ok]`, `k, ok = m[k]`, or field targets).
					valLhs, valIsName := x.Lhs[0].(*gnolang.NameExpr)
					okLhs, okIsName := x.Lhs[1].(*gnolang.NameExpr)
					snapBase := !okIsName || !valIsName ||
						(okLhs.Name != "_" && t.exprUsesName(ix.X, string(okLhs.Name))) ||
						(valLhs.Name != "_" && t.exprUsesName(ix.X, string(valLhs.Name)))
					snapKey := !okIsName || !valIsName ||
						(okLhs.Name != "_" && t.exprUsesName(ix.Index, string(okLhs.Name))) ||
						(valLhs.Name != "_" && t.exprUsesName(ix.Index, string(valLhs.Name)))
					if snapBase && !isConstArg(base) {
						btmp := t.fresh("Ref")
						pre = append(pre, fmt.Sprintf("%svar %s: Ref", indent, btmp),
							fmt.Sprintf("%s%s := %s", indent, btmp, base))
						base = btmp
					}
					if snapKey && !isConstArg(key) {
						if kt := t.viperOf(mt.(*types.Map).Key()); kt != "" {
							ktmp := t.fresh(kt)
							pre = append(pre, fmt.Sprintf("%svar %s: %s", indent, ktmp, kt),
								fmt.Sprintf("%s%s := %s", indent, ktmp, key))
							key = ktmp
						}
					}
					writeAll(&b, pre)
					target, ok1 := t.slot(&b, indent, x.Lhs[0], t.viperOf(elem), x.Op == gnolang.DEFINE)
					okName, ok2 := t.slot(&b, indent, x.Lhs[1], "Bool", x.Op == gnolang.DEFINE)
					if !ok1 || !ok2 {
						return ""
					}
					b.WriteString(t.storeCommaOk(x, target, okName, fmt.Sprintf("(%s in domain(%s.%s))", key, base, field),
						fmt.Sprintf("%s.%s[%s]", base, field, key), zero, elem, indent))
					t.noteRefAlias(x.Lhs[0], nil)
					t.noteGlobalAlias(x.Lhs[0], x.Rhs[0])
					t.noteRefAlias(x.Lhs[1], nil)
					return b.String()
				}
			}
		}
	}

	if len(x.Rhs) == 1 && len(x.Lhs) > 1 {
		call, ok := x.Rhs[0].(*gnolang.CallExpr)
		if !ok {
			t.errorf(x.GetSpan(), "multi-value assignment needs a call on the right")
			return ""
		}
		name, args, ok := t.callTarget(call, &pre, indent)
		if !ok {
			return ""
		}
		t.bankerCallAssert(name, args, call, &pre, indent)
		targets := make([]string, 0, len(x.Lhs))
		type mvSlot struct {
			direct bool
			target string
			typ    string
			goTyp  types.Type
			update string
		}
		slots := make([]mvSlot, len(x.Lhs))
		hasUpdate := false
		seenDirect := map[string]bool{}
		hasDupDirect := false
		var stagingTmps []string
		declared := t.resultTypes[name]
		for li, l := range x.Lhs {
			typ := t.viperTypeAt(l)
			// `_` has no type of its own, so the callee's result supplies
			// it; under `=` the lookup above falls back to Int, so a blank
			// takes the declared result, else the go/types signature's.
			if n, ok := l.(*gnolang.NameExpr); ok && (n.Name == "_" || t.resultTyped) {
				typ = t.blankResultType(call, declared, li, typ)
			}
			if typ == "" && li < len(declared) {
				typ = declared[li]
			}
			if typ == "" {
				typ = "Int"
			}
			// `a, _ := f()` still needs somewhere to put the result Viper
			// has no blank for: give it a local nobody reads.
			if n, ok := l.(*gnolang.NameExpr); ok && n.Name == "_" {
				throwaway := t.fresh(typ)
				fmt.Fprintf(&b, "%svar %s: %s\n", indent, throwaway, typ)
				targets = append(targets, throwaway)
				continue
			}
			// a[i] is not a location: catch the result in a local and
			// update the array after the call, as `a := a[i := tmp]`.
			if ix, ok := l.(*gnolang.IndexExpr); ok && t.isArrayExpr(ix.X) {
				if t.refuseChainCoinsMutation(l) {
					return ""
				}
				if x.Op != gnolang.DEFINE {
					t.noteGlobalWriteTo(l)
				}
				tmp := t.fresh(typ)
				t.declare(&b, indent, tmp, typ)
				if gt := t.ti.at(l.GetSpan()); gt != nil {
					t.noteLocal(tmp, gt, nil)
				}
				stagingTmps = append(stagingTmps, tmp)
				targets = append(targets, tmp)
				var u string
				if t.nestedArrayTarget(ix) {
					var uPre []string
					u = t.setNestedElement(ix, tmp, &uPre, indent)
				} else {
					arr := t.expr(ix.X, &pre, indent)
					idx := t.expr(ix.Index, &pre, indent)
					u = t.setArrayElement(ix, arr, idx, tmp, indent)
				}
				slots[li] = mvSlot{update: u}
				hasUpdate = true
				continue
			}
			// A sliced local array: catch the value, then fill its buffer.
			if _, ba, ok := t.arrBox(l); ok {
				tmp := t.fresh(typ)
				t.declare(&b, indent, tmp, typ)
				if gt := t.ti.at(l.GetSpan()); gt != nil {
					t.noteLocal(tmp, gt, nil)
				}
				stagingTmps = append(stagingTmps, tmp)
				targets = append(targets, tmp)
				var u strings.Builder
				// `a, x := f()` with a already in scope assigns into its buffer.
				fresh := x.Op == gnolang.DEFINE && !t.ti.redefines(l.GetSpan())
				t.defineBoxedArr(&u, indent, string(l.(*gnolang.NameExpr).Name), ba, tmp, fresh)
				slots[li] = mvSlot{update: u.String()}
				hasUpdate = true
				continue
			}
			// An addressed struct is a heap object: catch the value, then
			// build a fresh object from it, as the one-value define does.
			if n, ok := l.(*gnolang.NameExpr); ok {
				if _, boxed := t.boxedStruct[string(n.Name)]; boxed {
					if x.Op != gnolang.DEFINE {
						t.errorf(x.GetSpan(), "assigning a call's results to the addressed struct %s with = is unsupported", n.Name)
						return ""
					}
					tmp := t.fresh(typ)
					t.declare(&b, indent, tmp, typ)
					if gt := t.ti.at(l.GetSpan()); gt != nil {
						t.noteLocal(tmp, gt, nil)
					}
					stagingTmps = append(stagingTmps, tmp)
					targets = append(targets, tmp)
					var u strings.Builder
					if t.ti.redefines(n.GetSpan()) && t.locals[t.cellName(string(n.Name))] {
						// st already in scope: Go writes into the box a pointer may hold.
						key := t.boxedStruct[string(n.Name)]
						values := make([]string, len(t.fields[key]))
						for i, f := range t.fields[key] {
							values[i] = fmt.Sprintf("%s.%s", tmp, destructor(key, f.name))
						}
						loc := t.cellName(string(n.Name))
						if c, ok := t.boxCell[string(n.Name)]; ok {
							loc = c
						}
						t.storeIntoBox(&u, indent, loc, key, values)
					} else {
						t.boxCopy(&u, indent, string(n.Name), tmp)
					}
					slots[li] = mvSlot{update: u.String()}
					hasUpdate = true
					continue
				}
			}
			// A package-level struct value is an object: catch the value,
			// then write it in field by field.
			if key := t.globalStructKey(l); key != "" {
				name := string(l.(*gnolang.NameExpr).Name)
				t.touchGlobal(name, true)
				tmp := t.fresh(typ)
				t.declare(&b, indent, tmp, typ)
				if gt := t.ti.at(l.GetSpan()); gt != nil {
					t.noteLocal(tmp, gt, nil)
				}
				stagingTmps = append(stagingTmps, tmp)
				targets = append(targets, tmp)
				writes, ok := t.storeFields(x, "assigning a struct value to the package-level "+name,
					t.globalSlot(name), key, tmp, indent)
				if !ok {
					return ""
				}
				slots[li] = mvSlot{update: strings.Join(writes, "\n") + "\n"}
				hasUpdate = true
				continue
			}
			// *p, err = f() on a struct pointer: catch the returned struct value
			// in a staging temp and write it field by field into *p, matching the
			// single-value *p = v path.
			if star, ok := l.(*gnolang.StarExpr); ok {
				if t.refuseSiblingUse(t.ti.at(star.X.GetSpan()), star.GetSpan(), true) {
					return ""
				}
				if key := t.pointeeStruct(star.X); key != "" {
					if x.Op != gnolang.DEFINE {
						t.noteGlobalWriteTo(l)
					}
					ptrExpr := t.expr(star.X, &pre, indent)
					ptrTmp := t.fresh("Ref")
					t.declare(&b, indent, ptrTmp, "Ref")
					if pt := t.ti.at(star.X.GetSpan()); pt != nil {
						t.noteLocal(ptrTmp, pt, nil)
					}
					stagingTmps = append(stagingTmps, ptrTmp)
					pre = append(pre, fmt.Sprintf("%s%s := %s", indent, ptrTmp, ptrExpr))
					t.nopanicNilGuard(star.X, ptrTmp, &pre, indent)
					t.saw(star)
					tmp := t.fresh(typ)
					t.declare(&b, indent, tmp, typ)
					if gt := t.ti.at(l.GetSpan()); gt != nil {
						t.noteLocal(tmp, gt, nil)
					}
					stagingTmps = append(stagingTmps, tmp)
					targets = append(targets, tmp)
					writes, ok := t.storeFields(x, "writing through a pointer to "+key, ptrTmp, key, tmp, indent)
					if !ok {
						return ""
					}
					slots[li] = mvSlot{update: strings.Join(writes, "\n") + "\n"}
					hasUpdate = true
					continue
				}
			}
			// An addressed local gets its cell here too, as the one-value
			// path does; its target below is then the cell's field.
			if n, ok := l.(*gnolang.NameExpr); ok && x.Op == gnolang.DEFINE {
				t.allocCell(&b, indent, string(n.Name), n.GetSpan())
			}
			if x.Op != gnolang.DEFINE && t.refuseNonLocationTarget(l, "a multi-value call assignment") {
				return ""
			}
			if x.Op != gnolang.DEFINE {
				t.noteGlobalWriteTo(l)
			}
			target, ok := t.assignTarget(l, &pre, indent)
			if !ok {
				return ""
			}
			// A non-interface call result assigned to an interface LHS needs
			// boxing (value box or typed nilBox), so stage into a temp of the
			// result's concrete Viper type and box on the write-back.
			var retGo, lhsGo types.Type
			if t.ti != nil {
				lhsGo = t.ti.at(l.GetSpan())
				if tup, ok := t.ti.at(call.GetSpan()).(*types.Tuple); ok && li < tup.Len() {
					retGo = tup.At(li).Type()
				}
			}
			if lhsGo != nil && types.IsInterface(nonNil(lhsGo)) && retGo != nil {
				if _, isFn := nonNil(retGo).Underlying().(*types.Signature); isFn {
					t.errorf(l.GetSpan(), "a function value boxed into an interface is unsupported")
					return ""
				}
			}
			needsBox := lhsGo != nil && types.IsInterface(nonNil(lhsGo)) &&
				retGo != nil && !types.IsInterface(nonNil(retGo)) && !isUntypedNil(retGo) &&
				(t.viperOf(retGo) != "Ref" || t.isNilRef(retGo))
			needsAdapt := lhsGo != nil && retGo != nil && !types.IsInterface(nonNil(lhsGo)) && !types.IsInterface(nonNil(retGo)) &&
				((isStructValue(lhsGo) && isStructValue(retGo) && t.structKeyOf(lhsGo) != t.structKeyOf(retGo)) ||
					(isSliceType(lhsGo) && isSliceType(retGo) && isChainCoins(lhsGo) != isChainCoins(retGo)))
			// Viper binds a call's results to local variables only, so a
			// field or element target (or boxed/adapted target) catches into
			// one and is written after -- the same shape `a[i]` above needed.
			if strings.ContainsAny(target, ".[") || needsBox || needsAdapt {
				if x.Op == gnolang.DEFINE && !strings.ContainsAny(target, ".[") {
					t.declare(&b, indent, target, typ)
				}
				tmpTyp := typ
				if needsBox || needsAdapt {
					if rt := t.viperOf(retGo); rt != "" {
						tmpTyp = rt
					}
				}
				tmp := t.fresh(tmpTyp)
				t.declare(&b, indent, tmp, tmpTyp)
				if gt := retGo; gt != nil {
					t.noteLocal(tmp, gt, nil)
				} else if gt := t.ti.at(l.GetSpan()); gt != nil {
					t.noteLocal(tmp, gt, nil)
				}
				stagingTmps = append(stagingTmps, tmp)
				targets = append(targets, tmp)
				val := tmp
				if needsBox {
					if t.viperOf(retGo) != "Ref" {
						val = t.box(tmp, retGo)
					} else {
						val = t.boxPtr(tmp, retGo)
					}
				} else if needsAdapt {
					val = t.adaptType(l.GetSpan(), lhsGo, retGo, tmp)
				}
				slots[li] = mvSlot{update: fmt.Sprintf("%s%s := %s\n", indent, target, val)}
				hasUpdate = true
				continue
			}
			if x.Op == gnolang.DEFINE {
				t.declare(&b, indent, target, typ)
			}
			if seenDirect[target] {
				hasDupDirect = true
			}
			seenDirect[target] = true
			slots[li] = mvSlot{direct: true, target: target, typ: typ, goTyp: lhsGo}
			targets = append(targets, target)
		}
		// When any LHS requires deferred writeback (or two LHS name the same
		// target), stage every direct LHS too so all assignments execute
		// strictly left-to-right (e.g. `a[0], a = pairArr()` overwrites `a`
		// last rather than letting `a[0]` clobber the new `a`).
		if hasUpdate || hasDupDirect {
			for li := range slots {
				if !slots[li].direct {
					continue
				}
				tmp := t.fresh(slots[li].typ)
				t.declare(&b, indent, tmp, slots[li].typ)
				if slots[li].goTyp != nil {
					t.noteLocal(tmp, slots[li].goTyp, nil)
				}
				stagingTmps = append(stagingTmps, tmp)
				targets[li] = tmp
				slots[li].update = fmt.Sprintf("%s%s := %s\n", indent, slots[li].target, tmp)
			}
		}
		t.beforeCall(call, name, args, &pre, indent)
		writeAll(&b, pre)
		fmt.Fprintf(&b, "%s%s := %s(%s)\n", indent,
			strings.Join(targets, ", "), name, strings.Join(args, ", "))
		// A call is a call whatever catches its results. Without these the
		// multi-value form let a dynamic callee leave the caller's state
		// believed, and left a closure to be reopened by the next call --
		// in a sibling branch, where it was never folded.
		var post []string
		t.afterCall(call, name, targets, &post, indent)
		writeAll(&b, post)
		for _, s := range slots {
			if s.update != "" {
				b.WriteString(s.update)
			}
		}
		for _, st := range stagingTmps {
			delete(t.locals, st)
			delete(t.localGo, st)
		}
		for _, l := range x.Lhs {
			t.noteRefAlias(l, nil)
			t.noteGlobalAlias(l, x.Rhs[0])
		}
		return b.String()
	}

	if len(x.Lhs) != len(x.Rhs) {
		t.errorf(x.GetSpan(), "unsupported assignment shape")
		return ""
	}
	// Go assigns the right-hand sides simultaneously. Reading them into
	// temporaries first is what makes `a, b = b, a` a swap; in sequence the
	// second would read the value the first had just written.
	if len(x.Lhs) > 1 {
		if !t.simpleTargets(x.Lhs) {
			t.errorf(x.GetSpan(), "a simultaneous assignment to this kind of target is unsupported")
			return ""
		}
		return t.parallelAssign(x, indent)
	}
	for i := range x.Lhs {
		t.noteGlobalWriteTo(x.Lhs[i])
		t.noteBoxAlias(x.Lhs[i], x.Rhs[i])
		t.noteRefAlias(x.Lhs[i], x.Rhs[i])
		if name, ok := x.Lhs[i].(*gnolang.NameExpr); ok && name.Name == "_" {
			// `_ = e` only evaluates e; hoisted calls still run.
			t.discard(&b, x.Rhs[i], &pre, indent)
			continue
		}
		// A sliced local array is a header: its elements take the value.
		if _, ba, ok := t.arrBox(x.Lhs[i]); ok {
			name := string(x.Lhs[i].(*gnolang.NameExpr).Name)
			src := t.boxedArrValue(&b, x.Rhs[i], &pre, indent)
			t.defineBoxedArr(&b, indent, name, ba, src, x.Op == gnolang.DEFINE)
			continue
		}
		// An addressed struct variable is a heap object: build it from the
		// right-hand side rather than assigning an ADT to it.
		if name, ok := x.Lhs[i].(*gnolang.NameExpr); ok {
			if key, boxed := t.boxedStruct[string(name.Name)]; boxed {
				// The cell is keyed by name: a same-named local of another type
				// in a sibling scope would be filled as if it were the struct.
				if typ := t.ti.at(x.Lhs[i].GetSpan()); typ != nil && !isStructValue(typ) {
					t.conflict = fmt.Sprintf("%s is both an addressed struct and a %s, and its cell is keyed by name",
						name.Name, types.TypeString(typ, func(*types.Package) string { return "" }))
					continue
				}
				fresh := x.Op == gnolang.DEFINE && !t.locals[t.cellName(string(name.Name))]
				t.defineBoxedStruct(&b, indent, string(name.Name), key, x.Rhs[i], &pre, fresh)
				continue
			}
			if x.Op == gnolang.DEFINE {
				t.allocCell(&b, indent, string(name.Name), name.GetSpan())
			}
		}
		var rhs string
		if c, what, ok := t.fnPlace(x.Lhs[i]); ok && c != "" {
			rhs = t.slotStore(what, c, x.Rhs[i], &pre, indent)
		} else if t.unslotted(x.Lhs[i], x.Rhs[i]) {
			continue
		} else {
			rhs = t.expr(x.Rhs[i], &pre, indent)
		}
		rhs = t.boxInto(x.Lhs[i], x.Rhs[i], rhs)
		// Reading a heap-held struct field into a value: Gno copies it, so
		// the local gets the fields rather than the object.
		// Not when the target is itself a heap-held field: that is a copy
		// between two objects, handled below.
		targetIsRef := false
		if lsel, ok := x.Lhs[i].(*gnolang.SelectorExpr); ok {
			targetIsRef = t.refStructOf(lsel) != ""
		}
		if sel, ok := x.Rhs[i].(*gnolang.SelectorExpr); ok && !targetIsRef {
			if key := t.refStructOf(sel); key != "" && t.viperTypeAt(x.Lhs[i]) == adtName(key) {
				if v, ok := t.derefToValue(sel.GetSpan(), rhs, t.ti.at(sel.GetSpan())); ok {
					rhs = v
				}
			}
		}

		// A struct VALUE written into a package-level variable: its
		// object is the variable, so the value is written in field by field.
		if key := t.globalStructKey(x.Lhs[i]); key != "" {
			name := string(x.Lhs[i].(*gnolang.NameExpr).Name)
			t.touchGlobal(name, true)
			snap := t.fresh(adtName(key))
			pre = append(pre,
				fmt.Sprintf("%svar %s: %s", indent, snap, adtName(key)),
				fmt.Sprintf("%s%s := %s", indent, snap, rhs))
			writes, ok := t.storeFields(x, "assigning a struct value to the package-level "+name,
				t.globalSlot(name), key, snap, indent)
			if !ok {
				return ""
			}
			writeAll(&b, append(pre, writes...))
			pre = nil
			continue
		}

		// Any other struct value bound for a reference-held global.
		if name, ok := x.Lhs[i].(*gnolang.NameExpr); ok && !t.locals[string(name.Name)] {
			if typ, isGlobal := t.globals[string(name.Name)]; isGlobal && typ == "Ref" &&
				strings.HasSuffix(t.viperTypeAt(x.Rhs[i]), "_v") {
				t.errorf(x.GetSpan(), "assigning a struct value to the package-level %s "+
					"is unsupported: it is stored as a reference, and this would write a value",
					name.Name)
				continue
			}
		}

		// x.f = v into a sliced array field: the field is a header over a
		// buffer slices may share, so v's elements are written into it.
		if sel, ok := x.Lhs[i].(*gnolang.SelectorExpr); ok {
			if n, heap := t.heapArrayOf(sel); heap {
				if !t.writeHeapArray(&b, sel, n, x.Rhs[i], rhs, &pre, indent) {
					continue
				}
				pre = nil
				continue
			}
		}

		// v.f = e on a struct value rebuilds it: an ADT has no locations.
		// A promoted field is read through the embedded value that holds
		// it, and a destructor read is not a location. Writing one means
		// rebuilding every value on the way out, which this does not do.
		if t.refusePromoted(x.Lhs[i]) {
			continue
		}

		// A field of a struct value, an array element or a map entry has
		// no location: the write rebuilds or updates what holds it.
		if t.inPlaceTarget(x.Lhs[i]) {
			writeAll(&b, pre)
			pre = nil
			b.WriteString(t.storeInPlace(x, x.Lhs[i], x.Op, rhs, indent))
			continue
		}

		// x.f = e where f is a struct field held as a heap object: Gno
		// copies the struct INTO f's memory, so the fields of the object f
		// holds are overwritten in place; a pointer or slice taken from f
		// before the copy sees it. Rebinding f to a fresh object would not.
		if sel, ok := x.Lhs[i].(*gnolang.SelectorExpr); ok {
			if key := t.refStructOf(sel); key != "" {
				// The source may be another heap object or a value.
				fromRef := false
				if src, isSel := x.Rhs[i].(*gnolang.SelectorExpr); isSel {
					fromRef = t.refStructOf(src) != ""
				}
				dst := t.expr(sel, &pre, indent)
				writes, ok := t.copyIntoHeld(x, dst, key, rhs, fromRef, indent)
				if !ok {
					return ""
				}
				pre = append(pre, writes...)
				writeAll(&b, pre)
				pre = nil
				continue
			}
		}

		// *c = v on a struct pointer writes into the object the caller can
		// see, field by field. Assigning the reference instead would rebind
		// a local and lose the write, which is silent.
		if star, ok := x.Lhs[i].(*gnolang.StarExpr); ok {
			// A store through *p writes the pointee's heap fields.
			if t.refuseSiblingUse(t.ti.at(star.X.GetSpan()), star.GetSpan(), true) {
				return ""
			}
			if key := t.pointeeStruct(star.X); key != "" {
				target := t.expr(star.X, &pre, indent)
				// A write through *p dereferences whatever the target type
				// is; the load's nil assert belongs on the store too (C8-2).
				t.nopanicNilGuard(star.X, target, &pre, indent)
				t.saw(star)
				snap := t.fresh(adtName(key))
				pre = append(pre,
					fmt.Sprintf("%svar %s: %s", indent, snap, adtName(key)),
					fmt.Sprintf("%s%s := %s", indent, snap, rhs))
				writes, ok := t.storeFields(x, "writing through a pointer to "+key, target, key, snap, indent)
				if !ok {
					return ""
				}
				pre = append(pre, writes...)
				writeAll(&b, pre)
				pre = nil
				continue
			}
		}

		if t.refuseSliceGlobalElem(x.Lhs[i]) || t.refuseChainCoinsMutation(x.Lhs[i]) {
			return ""
		}
		if x.Op == gnolang.DEFINE {
			if n, ok := x.Lhs[i].(*gnolang.NameExpr); ok {
				t.avoidGhostLocal(string(n.Name))
			}
		}
		lhs, ok := t.assignTarget(x.Lhs[i], &pre, indent)
		if !ok {
			return ""
		}
		writeAll(&b, pre)
		pre = nil
		if x.Op == gnolang.DEFINE {
			typ := t.viperTypeAt(x.Rhs[i])
			if typ == "" {
				typ = "Int"
			}
			if !strings.Contains(lhs, ".") {
				t.declare(&b, indent, lhs, typ)
			}
		}
		if rhs, ok = t.compoundValue(x.Lhs[i], x.Op, lhs, rhs, &pre, indent); !ok {
			return ""
		}
		writeAll(&b, pre)
		pre = nil
		fmt.Fprintf(&b, "%s%s := %s\n", indent, lhs, rhs)
		if t.mapTreeRefill(x.Lhs[i], x.Rhs[i]) {
			fmt.Fprintf(&b, "%sexhale acc(Tree(%s))\n", indent, lhs)
			fmt.Fprintf(&b, "%sinhale acc(MapTree(%s))\n", indent, lhs)
		}
	}
	return b.String()
}

// mapTreeRefill: a fresh avl.NewTree() written to the guarded map field also
// holds its MapTree, which avl/ledger's NewTree contract does not promise.
func (t *translator) mapTreeRefill(l, r gnolang.Expr) bool {
	if t.tinv.mapStruct == "" || t.tinv.mapPtrField == "" {
		return false
	}
	if !t.ptrTreeField(l, t.ti, t.tinv.mapStruct, t.tinv.mapPtrField) {
		return false
	}
	return isNewTreeRhs(r, avlNames(t.ti))
}

// compoundValue is the value `l op= rhs` stores, where lhs reads l: `a += b`
// is `a := a + b`, and the operator is part of the statement, not
// decoration on it. A plain = or := gives rhs back.
func (t *translator) compoundValue(l gnolang.Expr, op gnolang.Word, lhs, rhs string, pre *[]string, indent string) (string, bool) {
	t.nopanicCompound(op, rhs, pre, indent)
	if t.viperTypeAt(l) == "Flt" && compoundBase(op) != op {
		// `total += s.Value` on a float: Viper's + is not addition on
		// an uninterpreted sort, and Viper reads it as permission
		// arithmetic. The plain form already goes to the domain.
		if fn := floatOp(compoundBase(op)); fn != "" {
			v := fmt.Sprintf("%s(%s, %s)", fn, lhs, rhs)
			if float32Arith(compoundBase(op)) && isFloat32Type(t.ti.at(l.GetSpan())) {
				return "fRound32(" + v + ")", true
			}
			return v, true
		}
		t.errorf(l.GetSpan(), "operator %s on a float is unsupported", op)
		return "", false
	}
	if fn := bitwiseFunc(compoundBase(op)); fn != "" {
		return t.intResult(l, compoundBase(op), lhs, rhs, fmt.Sprintf("%s(%s, %s)", fn, lhs, rhs), pre, indent), true
	}
	if fn := compoundFunc(op); fn != "" {
		return t.intResult(l, compoundBase(op), lhs, rhs, fmt.Sprintf("%s(%s, %s)", fn, lhs, rhs), pre, indent), true
	}
	if o := compoundOp(op); o != "" {
		// `s += t` on strings is concatenation, which Viper spells ++;
		// its + on sequences is not that.
		if o == "+" && t.viperTypeAt(l) == "Seq[Int]" {
			o = "++"
		}
		return t.intResult(l, compoundBase(op), lhs, rhs, fmt.Sprintf("%s %s (%s)", lhs, o, rhs), pre, indent), true
	}
	if op != gnolang.ASSIGN && op != gnolang.DEFINE {
		t.errorf(l.GetSpan(), "assignment operator %s is unsupported", op)
		return "", false
	}
	return rhs, true
}

// inPlaceTarget reports whether l has no location of its own, so a write
// to it is a rebuild or an update: a field of a struct value, an array
// element, a map entry. The read of l is then separate from the write.
func (t *translator) inPlaceTarget(l gnolang.Expr) bool {
	switch e := l.(type) {
	case *gnolang.SelectorExpr:
		return isStructValue(t.ti.at(e.X.GetSpan())) && !t.boxedBase(e) &&
			len(t.ti.embedPath(e.GetSpan(), string(e.Sel))) == 0
	case *gnolang.IndexExpr:
		return isMapType(t.ti.at(e.X.GetSpan())) || t.isArrayExpr(e.X)
	case *gnolang.NameExpr, *gnolang.StarExpr: // a place of its own
	default:
		unlisted(l, kAny) // nothing else is a place to write to
	}
	return false
}

// refusePromoted refuses a write to a promoted field or a part of it (e.V,
// e.V[0], e.T.X): it sits in an embedded value or in another object, whose
// realm the write check must ask for. Naming the embedded field says which.
func (t *translator) refusePromoted(l gnolang.Expr) bool {
	for whole := true; ; whole = false {
		if ix, ok := l.(*gnolang.IndexExpr); ok && t.isArrayExpr(ix.X) {
			l = ix.X
			continue
		}
		sel, ok := l.(*gnolang.SelectorExpr)
		if !ok {
			return false
		}
		if path := t.ti.embedPath(sel.GetSpan(), string(sel.Sel)); len(path) > 0 {
			if whole {
				t.errorf(sel.GetSpan(), "assigning to the promoted field .%s is unsupported: it sits in an embedded value, which has no location of its own here", sel.Sel)
			} else {
				t.errorf(sel.GetSpan(), "assigning to a part of the promoted field .%s is unsupported: name the embedded field it is in (.%s.%s)", sel.Sel, path[len(path)-1].Name(), sel.Sel)
			}
			return true
		}
		if !isStructValue(nonNil(t.ti.at(sel.X.GetSpan()))) {
			return false
		}
		l = sel.X
	}
}

// hasCall reports whether e makes a call anywhere: reading and writing it
// separately would make that call twice.
func hasCall(e gnolang.Expr) bool {
	found := false
	gnolang.Transcribe(e, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if _, ok := n.(*gnolang.CallExpr); ok && stage == gnolang.TRANS_ENTER {
			found = true
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}

// hasUserCall reports whether e makes a call to a user function or method:
// builtin-only arguments to println/print (len, recover, conversions, field
// reads) have no effect, so they stay dropped (T120 round 3).
func (t *translator) hasUserCall(e gnolang.Expr) bool {
	found := false
	gnolang.Transcribe(e, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if found {
			return n, gnolang.TRANS_SKIP
		}
		call, ok := n.(*gnolang.CallExpr)
		if !ok || stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch fn := call.Func.(type) {
		case *gnolang.NameExpr:
			if t.ti.isBuiltin(fn.GetSpan()) {
				switch string(fn.Name) {
				case "copy", "delete", "append", "clear", "panic", "recover":
					found = true
					return n, gnolang.TRANS_SKIP
				}
				return n, gnolang.TRANS_CONTINUE // pure builtin: inspect args only
			}
			if t.ti.denotesType(fn.GetSpan()) {
				return n, gnolang.TRANS_CONTINUE // a conversion: no effect to keep
			}
		case *gnolang.SelectorExpr:
			if (isRealmType(t.ti.at(fn.X.GetSpan())) || isRuntimeRealmType(t.ti.at(fn.X.GetSpan())) || t.unsafeRealmCall(fn.X)) && realmFrameMethod[string(fn.Sel)] {
				return n, gnolang.TRANS_CONTINUE // the frame model's own view of a realm value
			}
			if _, ok := t.unsafeFrameCall(call); ok {
				return n, gnolang.TRANS_CONTINUE // a stack read the frame model reads itself: no effect
			}
		default:
			unlisted(call.Func, 0) // taken for a user's function, just below
		}
		found = true
		return n, gnolang.TRANS_SKIP
	})
	return found
}

// callsOwn: e runs code this package wrote, or a function value.
func (t *translator) callsOwn(e gnolang.Expr) bool {
	found := false
	gnolang.Transcribe(e, func(_ []gnolang.Node, _ gnolang.TransField, _ int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if call, ok := n.(*gnolang.CallExpr); ok && stage == gnolang.TRANS_ENTER && !t.ti.denotesType(call.Func.GetSpan()) {
			fn := t.calleeFunc(call)
			name, _ := call.Func.(*gnolang.NameExpr)
			found = found || fn != nil && fn.Pkg() == t.ti.pkg || fn == nil && (name == nil || !t.ti.isBuiltin(name.GetSpan()))
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}

// incDecInPlace is `l++` / `l--` on a target with no location of its own,
// as the assignment `l += 1` writes it; ok is false for any other target.
func (t *translator) incDecInPlace(x *gnolang.IncDecStmt, indent string) (string, bool) {
	if t.refusePromoted(x.X) || t.refuseSliceGlobalElem(x.X) || t.refuseChainCoinsMutation(x.X) {
		return "", true
	}
	if !t.inPlaceTarget(x.X) {
		return "", false
	}
	op := gnolang.ADD_ASSIGN
	if x.Op == gnolang.DEC {
		op = gnolang.SUB_ASSIGN
	}
	one := "1"
	if t.viperTypeAt(x.X) == "Flt" {
		one = t.floatConst("1")
	}
	return t.storeInPlace(x, x.X, op, one, indent), true
}

// refuseCallbackAssign refuses reassigning or taking the address of a
// parameter bound to a callback contract (`// @ requires cb is C`): calls
// through cb dispatch to C_call unconditionally, so replacing cb without a fit
// check would let an arbitrary function masquerade under C.
func (t *translator) refuseCallbackAssign(l gnolang.Expr) bool {
	n, ok := l.(*gnolang.NameExpr)
	if !ok {
		return false
	}
	if c := t.callbackOf[string(n.Name)]; c != "" {
		t.errorf(l.GetSpan(), "reassigning or addressing callback parameter %s (bound to %s) is unsupported", n.Name, c)
		return true
	}
	return false
}

// refuseNonLocationTarget refuses assignment targets that cannot be written
// with a single Viper `target := rhs` (slot contracts needing a fit check,
// ADT struct-value fields, Seq array elements, map entries, promoted fields,
// heap-held struct fields, package-level struct values, addressed struct cells,
// or struct pointer dereferences).
func (t *translator) refuseNonLocationTarget(l gnolang.Expr, kind string) bool {
	if c, what, ok := t.fnPlace(l); ok && c != "" {
		t.errorf(l.GetSpan(), "assigning %s (%s) in %s is unsupported: the slot contract cannot be fit-checked here", what, c, kind)
		return true
	}
	if t.refusePromoted(l) || t.refuseSliceGlobalElem(l) {
		return true
	}
	if t.inPlaceTarget(l) {
		t.errorf(l.GetSpan(), "assigning to a struct-value field, array element, or map entry in %s is unsupported", kind)
		return true
	}
	if key := t.globalStructKey(l); key != "" {
		t.errorf(l.GetSpan(), "assigning a package-level struct value in %s is unsupported", kind)
		return true
	}
	if n, ok := l.(*gnolang.NameExpr); ok && t.boxedStruct[string(n.Name)] != "" {
		t.errorf(l.GetSpan(), "assigning an addressed struct local %s in %s is unsupported", n.Name, kind)
		return true
	}
	if sel, ok := l.(*gnolang.SelectorExpr); ok {
		if _, heap := t.heapArrayOf(sel); heap {
			t.errorf(l.GetSpan(), "assigning a sliced array field in %s is unsupported", kind)
			return true
		}
		if t.refStructOf(sel) != "" {
			t.errorf(l.GetSpan(), "assigning a heap-held struct field in %s is unsupported", kind)
			return true
		}
	}
	if star, ok := l.(*gnolang.StarExpr); ok && t.pointeeStruct(star.X) != "" {
		t.errorf(l.GetSpan(), "writing through a struct pointer in %s is unsupported", kind)
		return true
	}
	return false
}

// isChainCoins reports whether typ is chain.Coins.
func isChainCoins(typ types.Type) bool {
	if typ == nil {
		return false
	}
	n, ok := types.Unalias(typ).(*types.Named)
	return ok && n.Obj().Name() == "Coins" && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "chain"
}

// isChainCoin reports whether typ is chain.Coin.
func isChainCoin(typ types.Type) bool {
	if typ == nil {
		return false
	}
	n, ok := types.Unalias(typ).(*types.Named)
	return ok && n.Obj().Name() == "Coin" && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "chain"
}

// isChainCoinsOrCoinSlice reports whether typ is chain.Coins or a slice whose
// element type is chain.Coin (which may share backing storage with chain.Coins).
func isChainCoinsOrCoinSlice(typ types.Type) bool {
	if isChainCoins(typ) {
		return true
	}
	if typ == nil {
		return false
	}
	if sl, ok := types.Unalias(typ).Underlying().(*types.Slice); ok {
		return isChainCoin(sl.Elem())
	}
	return false
}

// chainCoinsPureActive reports whether chain/banker or chain/origsend models
// AmountOf/validCoins as pure functions over a chain.Coins slice Ref.
func (t *translator) chainCoinsPureActive() bool {
	return t.pure["chain_Coins_AmountOf"] || t.declared["validCoins"] || t.pure["validCoins"]
}

// refuseChainCoinsMutation refuses writes into elements of a chain.Coins (or
// []chain.Coin) slice when chain/banker or chain/origsend models
// AmountOf/validCoins as pure functions over the slice reference (which ignore
// in-place element writes).
func (t *translator) refuseChainCoinsMutation(l gnolang.Expr) bool {
	if !t.chainCoinsPureActive() {
		return false
	}
	for e := l; e != nil; {
		switch x := e.(type) {
		case *gnolang.IndexExpr:
			if t.ti != nil && isChainCoinsOrCoinSlice(t.ti.at(x.X.GetSpan())) {
				t.errorf(l.GetSpan(), "mutating an element of chain.Coins is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice")
				return true
			}
			e = x.X
		case *gnolang.SelectorExpr:
			e = x.X
		case *gnolang.StarExpr:
			e = x.X
		default:
			return false
		}
	}
	return false
}

// storeInPlace writes `l op= rhs` for an inPlaceTarget l, which it reads
// once for a compound op and then rebuilds or updates.
func (t *translator) storeInPlace(stmt gnolang.Node, l gnolang.Expr, op gnolang.Word, rhs, indent string) string {
	if t.refuseChainCoinsMutation(l) {
		return ""
	}
	var b strings.Builder
	var pre []string
	if op != gnolang.ASSIGN && op != gnolang.DEFINE {
		if hasCall(l) {
			t.errorf(stmt.GetSpan(), "a compound assignment to a field, element or entry whose target makes a call is unsupported")
			return ""
		}
		var ok bool
		if rhs, ok = t.compoundValue(l, op, t.expr(l, &pre, indent), rhs, &pre, indent); !ok {
			return ""
		}
	}
	switch e := l.(type) {
	case *gnolang.SelectorExpr:
		target, value := t.rebuildValue(e, rhs, &pre, indent)
		writeAll(&b, pre)
		fmt.Fprintf(&b, "%s%s := %s\n", indent, target, value)
	case *gnolang.IndexExpr:
		if t.nestedArrayTarget(e) {
			b.WriteString(t.setNestedElement(e, rhs, &pre, indent))
			break
		}
		target := t.expr(e.X, &pre, indent)
		idx := t.expr(e.Index, &pre, indent)
		if isMapType(t.ti.at(e.X.GetSpan())) {
			// An interface key may be uncomparable: row 19. A float key
			// compares with an equality the VM does not have (C7-1).
			if t.floatMapKey(t.ti.at(e.X.GetSpan()), e.GetSpan()) {
				return ""
			}
			if t.nopanicOn() {
				if what := t.nopanicMapKey(t.ti.at(e.X.GetSpan())); what != "" {
					t.nopanicRefuse(e.GetSpan(), what)
					return ""
				}
			}
			// A write to a nil map panics; T287c refuses the row (7).
			if t.nopanicOn() {
				t.nopanicRefuse(e.GetSpan(), "nil map write")
				return ""
			}
			field := t.mapField(t.ti.at(e.X.GetSpan()))
			if field == "" {
				t.errorf(stmt.GetSpan(), "a map with this key or value type is unsupported")
				return ""
			}
			idx, ok := t.mapKey(t.ti.at(e.X.GetSpan()), t.heldValue(e.Index, idx), e.GetSpan())
			if !ok {
				return ""
			}
			writeAll(&b, pre)
			fmt.Fprintf(&b, "%s%s.%s := %s.%s[%s := %s]\n", indent, target, field, target, field, idx, rhs)
			break
		}
		writeAll(&b, pre)
		b.WriteString(t.setArrayElement(e, target, idx, rhs, indent))
	default:
		unlisted(l, kAny) // inPlaceTarget says yes to these two only
	}
	return b.String()
}

// storeFields writes the struct value v field by field into the object
// target names: a struct held by reference keeps its object, so anyone
// sharing it sees the write. what names the write in a refusal.
func (t *translator) storeFields(at gnolang.Node, what, target, key, v, indent string) ([]string, bool) {
	// An imported type's fields are declared on demand; one with pointer
	// methods owns them through its contracts, so nothing grants a write.
	if !t.structs[key] {
		typ := t.structType[key]
		if typ == nil || hasPointerMethods(typ) {
			t.errorf(at.GetSpan(), "%s is unsupported: %s is an imported type whose fields its own methods own", what, key)
			return nil, false
		}
		t.heapFieldsFor(t.heapOwner(key), typ, at.GetSpan())
	}
	var out []string
	for _, f := range t.fields[key] {
		slot := fmt.Sprintf("%s.%s_%s", target, key, f.name)
		if f.cell != "" {
			slot += "." + f.cell
		}
		if _, heap := t.heapArray[key+"_"+f.name]; heap {
			t.errorf(at.GetSpan(), "%s is unsupported: field %s is an array this package slices, so copying the header would share the buffer Go copies", what, f.name)
			return nil, false
		}
		if t.refStruct[key+"_"+f.name] != "" {
			t.errorf(at.GetSpan(), "%s is unsupported: field %s is a struct held by reference", what, f.name)
			return nil, false
		}
		out = append(out, fmt.Sprintf("%s%s := %s.%s", indent, slot, v, destructor(key, f.name)))
	}
	return out, true
}

// globalStructKey names the struct a package-level struct VALUE holds,
// stored as a reference to its object; "" for any other target.
func (t *translator) globalStructKey(l gnolang.Expr) string {
	n, ok := l.(*gnolang.NameExpr)
	if !ok || t.locals[string(n.Name)] || t.globals[string(n.Name)] != "Ref" {
		return ""
	}
	typ := t.ti.at(n.GetSpan())
	if !isStructValue(typ) {
		return ""
	}
	if key := t.structKeyOf(typ); t.fields[key] != nil {
		return key
	}
	return ""
}

// discard evaluates e for `_ = e`. A division stays in the text, so that a
// divisor of zero stops the proof here as it does in `x := e`.
func (t *translator) discard(b *strings.Builder, e gnolang.Expr, pre *[]string, indent string) {
	value := t.expr(e, pre, indent)
	if strings.Contains(value, "gnoQuo(") || strings.Contains(value, "gnoRem(") {
		*pre = append(*pre, fmt.Sprintf("%sassert %s == %s", indent, value, value))
	}
	writeAll(b, *pre)
	*pre = nil
}

func (t *translator) parallelAssign(x *gnolang.AssignStmt, indent string) string {
	var b strings.Builder
	var pre []string

	for _, l := range x.Lhs {
		if t.refuseCallbackAssign(l) || t.refuseChainCoinsMutation(l) {
			return ""
		}
	}
	snap := make([]string, len(x.Rhs))
	for i := range x.Rhs {
		if t.refuseLateRead(x.Rhs[i], x.Rhs[i+1:]) {
			return ""
		}
		if n, ok := x.Lhs[i].(*gnolang.NameExpr); ok && n.Name == "_" {
			t.discard(&b, x.Rhs[i], &pre, indent) // still evaluated, for its calls
			continue
		}
		typ := t.viperTypeAt(x.Rhs[i])
		if typ == "" {
			typ = t.viperTypeAt(x.Lhs[i])
		}
		if t.ti != nil && types.IsInterface(nonNil(t.ti.at(x.Lhs[i].GetSpan()))) {
			typ = "Ref"
		}
		if typ == "" {
			t.errorf(x.GetSpan(), "a simultaneous assignment needs a known type on the right")
			return ""
		}
		value := t.expr(x.Rhs[i], &pre, indent)
		value = t.boxInto(x.Lhs[i], x.Rhs[i], value)
		writeAll(&b, pre)
		pre = nil
		tmp := t.fresh(typ)
		fmt.Fprintf(&b, "%svar %s: %s\n%s%s := %s\n", indent, tmp, typ, indent, tmp, value)
		snap[i] = tmp
	}
	for i := range x.Lhs {
		if snap[i] == "" {
			continue
		}
		if n, ok := x.Lhs[i].(*gnolang.NameExpr); ok && x.Op == gnolang.DEFINE {
			t.declare(&b, indent, ident(string(n.Name)), t.types[snap[i]])
		}
		// An array element is not a location: a Viper sequence is a value,
		// so the whole array is reassigned with one element replaced. The
		// single-assignment path already does this; the simultaneous one
		// has to as well, or it emits `a[i] := v`, which does not parse.
		if ix, isIndex := x.Lhs[i].(*gnolang.IndexExpr); isIndex && t.nestedArrayTarget(ix) {
			b.WriteString(t.setNestedElement(ix, snap[i], &pre, indent))
			pre = nil
			continue
		}
		if ix, isIndex := x.Lhs[i].(*gnolang.IndexExpr); isIndex && t.isArrayExpr(ix.X) {
			arr := t.expr(ix.X, &pre, indent)
			idx := t.expr(ix.Index, &pre, indent)
			writeAll(&b, pre)
			pre = nil
			b.WriteString(t.setArrayElement(ix, arr, idx, snap[i], indent))
			continue
		}
		// A struct value global is its object: the value goes in field by field.
		if key := t.globalStructKey(x.Lhs[i]); key != "" {
			name := string(x.Lhs[i].(*gnolang.NameExpr).Name)
			t.touchGlobal(name, true)
			writes, ok := t.storeFields(x, "assigning a struct value to the package-level "+name,
				t.globalSlot(name), key, snap[i], indent)
			if !ok {
				return ""
			}
			writeAll(&b, writes)
			continue
		}
		t.writeAt = x.Lhs[i]
		target := t.expr(x.Lhs[i], &pre, indent)
		t.writeAt = nil
		writeAll(&b, pre)
		pre = nil
		fmt.Fprintf(&b, "%s%s := %s\n", indent, target, snap[i])
	}
	for i := range x.Lhs {
		t.noteGlobalWriteTo(x.Lhs[i])
		t.noteBoxAlias(x.Lhs[i], x.Rhs[i])
		t.noteRefAlias(x.Lhs[i], x.Rhs[i])
	}
	return b.String()
}

// refuseNarrowShift refuses `x <<= n` for a count n of fewer than 64 bits: the
// VM reads the count's whole 8-byte slot, and what is left in the rest of it
// is no part of n. The plain `x << n` converts the count first.
func (t *translator) refuseNarrowShift(x *gnolang.AssignStmt) bool {
	if x.Op != gnolang.SHL_ASSIGN && x.Op != gnolang.SHR_ASSIGN || len(x.Rhs) != 1 || t.ti.constantAt(x.Rhs[0].GetSpan()) != nil {
		return false
	}
	typ := t.ti.at(x.Rhs[0].GetSpan())
	if b, ok := typeUnder(typ).(*types.Basic); ok && (b.Info()&types.IsUntyped != 0 || slices.Contains([]types.BasicKind{types.Int, types.Int64, types.Uint, types.Uint64}, b.Kind())) {
		return false
	}
	t.errorf(x.GetSpan(), "unsupported: %s with a count that is not 64 bits wide: the VM reads memory beside the count; write it out, as in `x = x << n (or >>)`", x.Op.TokenString())
	return true
}

// compoundOp is the arithmetic in `a += b` and its siblings, or "" for a
// plain assignment. Dropping it would quietly turn `a += b` into `a = b`.
func compoundOp(op gnolang.Word) string {
	switch op {
	case gnolang.ADD_ASSIGN:
		return "+"
	case gnolang.SUB_ASSIGN:
		return "-"
	case gnolang.MUL_ASSIGN:
		return "*"
	}
	return ""
}

// compoundFunc names the correction for `a /= b` and `a %= b`, whose
// operators Viper spells with different semantics. See gnoQuo in the prelude.
func compoundFunc(op gnolang.Word) string {
	switch op {
	case gnolang.QUO_ASSIGN:
		return "gnoQuo"
	case gnolang.REM_ASSIGN:
		return "gnoRem"
	}
	return ""
}

// compoundBase is the plain operator behind a compound assignment, so that
// `a |= b` can be handled wherever `a | b` is.
func compoundBase(op gnolang.Word) gnolang.Word {
	switch op {
	case gnolang.BAND_ASSIGN:
		return gnolang.BAND
	case gnolang.BOR_ASSIGN:
		return gnolang.BOR
	case gnolang.XOR_ASSIGN:
		return gnolang.XOR
	case gnolang.SHL_ASSIGN:
		return gnolang.SHL
	case gnolang.SHR_ASSIGN:
		return gnolang.SHR
	case gnolang.BAND_NOT_ASSIGN:
		return gnolang.BAND_NOT
	// The arithmetic ones, so a float's compound assignment can reach the
	// domain function its plain form already reaches.
	case gnolang.ADD_ASSIGN:
		return gnolang.ADD
	case gnolang.SUB_ASSIGN:
		return gnolang.SUB
	case gnolang.MUL_ASSIGN:
		return gnolang.MUL
	case gnolang.QUO_ASSIGN:
		return gnolang.QUO
	}
	return op
}

// setArrayElement writes one element of an array. A Viper sequence is a
// value, so the whole array is reassigned with that element replaced --
// and where the array is a field of a struct VALUE, the field is itself a
// destructor rather than a location, so the struct is rebuilt around the
// new array. Both assignment paths come through here.
func (t *translator) setArrayElement(ix *gnolang.IndexExpr, arr, idx, value, indent string) string {
	// An element write in a nopanic body is the index row, refused (2b).
	if t.nopanicOn() {
		t.nopanicRefuse(ix.GetSpan(), "index")
		return ""
	}
	updated := fmt.Sprintf("%s[%s := %s]", arr, idx, value)
	// A struct VALUE has no location, so writing one element means
	// rebuilding the whole value. One whose address is taken has been
	// moved to the heap and does have a location, and `arr` already
	// names it -- rebuilding that one produced `x := Uint_v_mk(...)`
	// for an x the file had declared a Ref, and the backend threw away
	// every file it happened in.
	if sel, isField := ix.X.(*gnolang.SelectorExpr); isField &&
		isStructValue(nonNil(t.ti.at(sel.X.GetSpan()))) && !t.boxedBase(sel) {
		var pre []string
		dst, rebuilt := t.rebuildValue(sel, updated, &pre, indent)
		var b strings.Builder
		writeAll(&b, pre)
		fmt.Fprintf(&b, "%s%s := %s\n", indent, dst, rebuilt)
		return b.String()
	}
	return fmt.Sprintf("%s%s := %s\n", indent, arr, updated)
}

// nestedArrayTarget reports a[i][j]: an element of an array that is itself
// an element of an array.
func (t *translator) nestedArrayTarget(ix *gnolang.IndexExpr) bool {
	inner, ok := ix.X.(*gnolang.IndexExpr)
	return ok && t.isArrayExpr(ix.X) && t.isArrayExpr(inner.X)
}

// setNestedElement writes a[i]...[k] = value. Each row is a value, so every
// row on the way out is rebuilt; the container and each index are evaluated
// once, in order, so a snapshotted operand is not read again after a write.
func (t *translator) setNestedElement(ix *gnolang.IndexExpr, value string, pre *[]string, indent string) string {
	chain := []*gnolang.IndexExpr{ix}
	for {
		in, ok := chain[len(chain)-1].X.(*gnolang.IndexExpr)
		if !ok || !t.isArrayExpr(in.X) {
			break
		}
		chain = append(chain, in)
	}
	last := len(chain) - 1
	arrs := make([]string, len(chain))
	idxs := make([]string, len(chain))
	arrs[last] = t.expr(chain[last].X, pre, indent)
	for k := last; k >= 0; k-- {
		idxs[k] = t.expr(chain[k].Index, pre, indent)
		if k < last {
			arrs[k] = fmt.Sprintf("%s[%s]", arrs[k+1], idxs[k+1])
		}
	}
	for k := 0; k < last; k++ {
		value = fmt.Sprintf("%s[%s := %s]", arrs[k], idxs[k], value)
	}
	var b strings.Builder
	writeAll(&b, *pre)
	b.WriteString(t.setArrayElement(chain[last], arrs[last], idxs[last], value, indent))
	return b.String()
}

// boxInto boxes a struct value or a named scalar stored where an interface
// is declared, as a call argument or a literal element is: an interface
// holds a reference, so writing the value unboxed is ill-typed.
func (t *translator) boxInto(lhs, rhs gnolang.Expr, value string) string {
	return t.boxTo(t.ti.at(lhs.GetSpan()), rhs, value)
}

// storeCommaOk writes the two results of `v, ok = x.(T)` or `v, ok = m[k]`: v,
// of type typ, and then ok, as Go orders them. ok waits in a local of its own
// when writing v could change what it names, or when it goes into an interface.
func (t *translator) storeCommaOk(x *gnolang.AssignStmt, target, okName, test, value, zero string, typ types.Type, indent string) string {
	ok, first, last := okName, "", ""
	boxed := t.boxAs(x.Lhs[1], types.Typ[types.Bool], okName) != okName
	if boxed || target == okName || strings.Contains(target, ".") || strings.Contains(okName, ".") {
		ok = t.fresh("Bool")
		first = fmt.Sprintf("%svar %s: Bool\n", indent, ok)
		last = fmt.Sprintf("%s%s := %s\n", indent, okName, t.boxAs(x.Lhs[1], types.Typ[types.Bool], ok))
	}
	v := t.boxAs(x.Lhs[0], typ, fmt.Sprintf("(%s ? %s : %s)", ok, value, zero))
	return fmt.Sprintf("%s%s%s := %s\n%s%s := %s\n%s", first, indent, ok, test, indent, target, v, last)
}

// boxAs is boxInto for a value of type rt that no expression of its own
// stands for: a comma-ok result, or what a range hands out.
func (t *translator) boxAs(lhs gnolang.Expr, rt types.Type, value string) string {
	lt := t.ti.at(lhs.GetSpan())
	if n, ok := lhs.(*gnolang.NameExpr); ok && n.Name == "_" || lt == nil || rt == nil {
		return value
	}
	if !types.IsInterface(lt) || types.IsInterface(rt) {
		return t.adaptType(lhs.GetSpan(), lt, rt, value)
	}
	if _, isFn := nonNil(rt).Underlying().(*types.Signature); isFn || isStructValue(rt) {
		t.errorf(lhs.GetSpan(), "storing a %s into an interface here is unsupported: take it into a variable of its type first", rt)
		return value
	}
	return t.box(value, rt)
}

// adaptType checks implicit/explicit type adaptation from rt -> lt:
//  1. Refuses aliasing between chain.Coins and another slice type when
//     chain/banker or chain/origsend models AmountOf/validCoins as pure.
//  2. Adapts unnamed-vs-named struct values (refusing slotted destination
//     structs via holdsSlot, else rebuilding the target ADT field by field).
func (t *translator) adaptType(span gnolang.Span, lt, rt types.Type, value string) string {
	if lt == nil || rt == nil {
		return value
	}
	if !types.IsInterface(nonNil(lt)) && !types.IsInterface(nonNil(rt)) {
		if t.pure["chain_Coins_AmountOf"] || t.declared["validCoins"] || t.pure["validCoins"] {
			if isChainCoins(lt) != isChainCoins(rt) && isSliceType(lt) && isSliceType(rt) {
				t.errorf(span, "aliasing between chain.Coins and another slice type is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice")
				return value
			}
		}
		if isStructValue(lt) && isStructValue(rt) {
			keyTo, keyFrom := t.structKeyOf(lt), t.structKeyOf(rt)
			if keyTo != "" && keyFrom != "" && keyTo != keyFrom {
				if what := t.holdsSlot(lt); what != "" {
					t.errorf(span, "assigning to %s is unsupported: it holds the slot %s, which a value of %s would fill with no fit",
						t.typeNameOf(lt), what, keyFrom)
					return value
				}
				t.adtFor(lt)
				t.adtFor(rt)
				args := make([]string, 0, len(t.fields[keyTo]))
				for _, f := range t.fields[keyTo] {
					found := false
					for _, g := range t.fields[keyFrom] {
						if g.name == f.name {
							args = append(args, fmt.Sprintf("%s.%s", value, destructor(keyFrom, g.name)))
							found = true
							break
						}
					}
					if !found {
						t.errorf(span, "assigning %s to %s is unsupported: %s has no field %s", keyFrom, keyTo, keyFrom, f.name)
						return value
					}
				}
				return fmt.Sprintf("%s(%s)", ctorName(keyTo), strings.Join(args, ", "))
			}
		}
	}
	return value
}

// boxTo is boxInto with the declared type given: a `var e error = v`
// declaration and an `error(v)` conversion name it rather than a target.
func (t *translator) boxTo(lt types.Type, rhs gnolang.Expr, value string) string {
	rt := t.ti.at(rhs.GetSpan())
	value = t.adaptType(rhs.GetSpan(), lt, rt, value)
	if lt == nil || rt == nil || !types.IsInterface(lt) || types.IsInterface(rt) {
		return value
	}
	if _, isFn := nonNil(rt).Underlying().(*types.Signature); isFn {
		t.errorf(rhs.GetSpan(), "a function value boxed into an interface is unsupported")
		return value
	}
	if t.isNilRef(rt) {
		return t.boxPtr(value, rt)
	}
	if t.viperOf(rt) == "Ref" {
		return value
	}
	// A heap-held struct field is copied out before it is boxed.
	return t.box(t.heldValue(rhs, value), rt)
}

// blankResultType is the sort of a call's li-th result caught by `_`: the
// callee's recorded results, else its go/types signature, else typ.
func (t *translator) blankResultType(call *gnolang.CallExpr, declared []string, li int, typ string) string {
	if li < len(declared) && declared[li] != "" {
		return declared[li]
	}
	if sig := t.ti.signatureAt(call.Func.GetSpan(), calleeName(call.Func)); sig != nil && li < sig.Results().Len() {
		if v := t.viperOf(sig.Results().At(li).Type()); v != "" {
			return v
		}
	}
	return typ
}

// writeHeapArray writes the array value rhs element by element into the
// buffer of the sliced array field sel, whose length is n.
func (t *translator) writeHeapArray(b *strings.Builder, sel *gnolang.SelectorExpr, n int64, rhsExpr gnolang.Expr, rhs string, pre *[]string, indent string) bool {
	if !strings.HasPrefix(t.viperTypeAt(rhsExpr), "Seq[") {
		t.errorf(sel.GetSpan(), "assigning a sliced array field from another one is unsupported: it would share their buffers")
		return false
	}
	field := t.sliceElem(t.ti.at(sel.GetSpan()))
	if field == "" {
		field = "elem_Int"
	}
	hdr := t.expr(sel, pre, indent)
	val := t.fresh(t.viperTypeAt(rhsExpr))
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: %s", indent, val, t.viperTypeAt(rhsExpr)),
		fmt.Sprintf("%s%s := %s", indent, val, rhs))
	writeAll(b, *pre)
	q := t.bound()
	loc := fmt.Sprintf("aloc(%s.slice_arr, %s)", hdr, q)
	rng := fmt.Sprintf("forall %s: Int :: { %s } %s.slice_off <= %s && %s < %s.slice_off + %d ==>", q, loc, hdr, q, q, hdr, n)
	fmt.Fprintf(b, "%sexhale %s acc(%s.%s)\n", indent, rng, loc, field)
	fmt.Fprintf(b, "%sinhale %s acc(%s.%s) && %s.%s == %s[%s - %s.slice_off]\n", indent, rng, loc, field, loc, field, val, q, hdr)
	return true
}

// copyIntoHeld writes the struct rhs into the existing object dst, field by
// field, and a sliced array element by element into dst's own buffer. Every
// source value is read before any write, so dst and rhs may be one object.
func (t *translator) copyIntoHeld(at gnolang.Node, dst, key, rhs string, fromRef bool, indent string) ([]string, bool) {
	what := "copying into the held field " + dst
	if !fromRef {
		snap := t.fresh(adtName(key))
		out := []string{fmt.Sprintf("%svar %s: %s", indent, snap, adtName(key)), fmt.Sprintf("%s%s := %s", indent, snap, rhs)}
		writes, ok := t.storeFields(at, what, dst, key, snap, indent)
		return append(out, writes...), ok
	}
	owner := t.heapOwner(key)
	t.heapFieldsFor(owner, t.structType[key], at.GetSpan())
	bare := t.bareStruct(key)
	var reads, writes []string
	for _, f := range t.fields[key] {
		from := fmt.Sprintf("%s.%s_%s", rhs, owner, f.name)
		to := fmt.Sprintf("%s.%s_%s", dst, owner, f.name)
		if n, heap := t.heapArray[bare+"_"+f.name]; heap {
			field, _ := t.arrayFieldElem(bare + "_" + f.name)
			elem := t.viperOf(t.heapArrayElem[bare+"_"+f.name])
			if elem == "" {
				t.errorf(at.GetSpan(), "%s is unsupported: no element type for field %s", what, f.name)
				return nil, false
			}
			sq := t.fresh("Seq[" + elem + "]")
			q := t.bound()
			src := fmt.Sprintf("aloc(%s.slice_arr, %s)", from, q)
			reads = append(reads,
				fmt.Sprintf("%svar %s: Seq[%s]", indent, sq, elem),
				fmt.Sprintf("%sinhale |%s| == %d && forall %s: Int :: { %s } %s.slice_off <= %s && %s < %s.slice_off + %d ==> %s[%s - %s.slice_off] == %s.%s",
					indent, sq, n, q, src, from, q, q, from, n, sq, q, from, src, field))
			loc := fmt.Sprintf("aloc(%s.slice_arr, %s)", to, q)
			rng := fmt.Sprintf("forall %s: Int :: { %s } %s.slice_off <= %s && %s < %s.slice_off + %d ==>", q, loc, to, q, q, to, n)
			writes = append(writes,
				fmt.Sprintf("%sexhale %s acc(%s.%s)", indent, rng, loc, field),
				fmt.Sprintf("%sinhale %s acc(%s.%s) && %s.%s == %s[%s - %s.slice_off]", indent, rng, loc, field, loc, field, sq, q, to))
			continue
		}
		if t.refStruct[key+"_"+f.name] != "" {
			t.errorf(at.GetSpan(), "%s is unsupported: field %s is a struct held by reference", what, f.name)
			return nil, false
		}
		if f.cell != "" {
			from += "." + f.cell
			to += "." + f.cell // the cell stays: &dst.f taken before still names it
		}
		tmp := t.fresh(f.viper)
		reads = append(reads, fmt.Sprintf("%svar %s: %s", indent, tmp, f.viper), fmt.Sprintf("%s%s := %s", indent, tmp, from))
		writes = append(writes, fmt.Sprintf("%s%s := %s", indent, to, tmp))
	}
	return append(reads, writes...), true
}

// exprUsesName reports whether e mentions the bare identifier name anywhere.
func (t *translator) exprUsesName(e gnolang.Expr, name string) bool {
	if e == nil || name == "" || name == "_" {
		return false
	}
	found := false
	gnolang.Transcribe(e, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if found {
			return n, gnolang.TRANS_SKIP
		}
		if stage == gnolang.TRANS_ENTER {
			if ne, ok := n.(*gnolang.NameExpr); ok && string(ne.Name) == name && !t.ti.fieldKey(ne, ftype) {
				found = true
				return n, gnolang.TRANS_SKIP
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}
