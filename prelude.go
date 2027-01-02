package main

// The passes that run before any body is translated, and the lifting of
// a function literal into a method of its own. A literal becomes a
// method plus an object: a tag saying which literal it is, and a field
// per captured variable, held by one predicate.

import (
	"fmt"
	"go/types"
	"maps"
	"math/big"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// findCallbackParams records, package-wide, which parameter of which function
// is bound to a callback contract. The literal that has to meet a contract is
// written at the call site, which may be in another file, so the binding has
// to be known before any body is translated.
func (t *translator) findCallbackParams(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		for _, d := range fn.Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok {
				continue
			}
			for _, line := range t.annotationsAbove(fd.GetSpan().Pos.Line) {
				rest, ok := cutSpecKW(line, "requires")
				if !ok {
					continue
				}
				param, contract, bound := strings.Cut(strings.TrimSpace(rest), " is ")
				if !bound {
					continue
				}
				param, contract = t.scopeFor(fd).spelled(strings.TrimSpace(param)), strings.TrimSpace(contract)
				for at, p := range fd.Type.Params {
					if string(p.Name) != param {
						continue
					}
					if t.paramContract[t.declName(fd)] == nil {
						t.paramContract[t.declName(fd)] = map[int]string{}
					}
					t.paramContract[t.declName(fd)][at] = contract
				}
			}
		}
	}
}

// findAddressedFields marks every field whose address is taken, explicitly
// with &x.f or implicitly by calling a pointer-receiver method on it. Such a
// field is a location in Gno, so it cannot be a component of a value: it is
// stored as its own heap object and named by reference. A struct field
// becomes the struct's own heap object; a scalar one becomes a single cell.
// findSlicedArrays marks the array-typed struct fields the package takes a
// slice of. Such a field cannot stay a Viper sequence: `a[:]` aliases the
// array, and a sequence is a value, so a copy would lose every write made
// through the slice. It becomes a slice header over a heap buffer instead,
// which is the one encoding where aliasing is real.
//
// Only fields, and only when sliced: a local array keeps the sequence,
// where a copy IS the semantics and the length comes with the type.
func (t *translator) findSlicedArrays(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	owners := map[string]string{}
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		gnolang.Transcribe(fn, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			sl, ok := n.(*gnolang.SliceExpr)
			if !ok {
				return n, gnolang.TRANS_CONTINUE
			}
			sel, ok := sl.X.(*gnolang.SelectorExpr)
			if !ok {
				return n, gnolang.TRANS_CONTINUE
			}
			typ := nonNil(t.ti.at(sel.GetSpan()))
			arr, isArray := typ.(*types.Array)
			if !isArray {
				return n, gnolang.TRANS_CONTINUE
			}
			if owner := t.ownStruct(t.ti.at(sel.X.GetSpan())); owner != "" {
				key := owner + "_" + string(sel.Sel)
				owners[key] = owner
				t.heapArray[key] = arr.Len()
				t.heapArrayElem[key] = arr.Elem()
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	// Putting the field on the heap costs the struct its value semantics,
	// so it is only worth it for a struct the package never copies. Where
	// it does -- p/onbloc/uint256 passes Uint by value everywhere -- the
	// sequence is the better model and slicing stays refused: trading one
	// honest refusal for another helps nobody.
	byValue := t.structsUsedByValue(files, srcs, tis)
	for key := range t.heapArray {
		if byValue[owners[key]] {
			delete(t.heapArray, key)
		}
	}
}

// structsUsedByValue names the structs the package ever handles as values
// rather than through a pointer: a composite literal that is not addressed,
// a value receiver, a value parameter or result, a declared variable.
func (t *translator) structsUsedByValue(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) map[string]bool {
	out := map[string]bool{}
	note := func(typ types.Type) {
		if typ == nil || !isStructValue(typ) {
			return
		}
		if name := t.structOwner(typ); name != "" {
			out[name] = true
		}
	}
	signature := func(typ gnolang.FuncTypeExpr) {
		for _, p := range typ.Params {
			note(t.ti.at(p.Type.GetSpan()))
		}
		for _, r := range typ.Results {
			note(t.ti.at(r.Type.GetSpan()))
		}
	}
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		addressed := map[gnolang.Expr]bool{}
		gnolang.Transcribe(fn, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.RefExpr:
				addressed[x.X] = true // &U{...} is a pointer, not a copy
			case *gnolang.CompositeLitExpr:
				if !addressed[gnolang.Expr(x)] {
					note(t.ti.at(x.GetSpan()))
				}
			case *gnolang.FuncDecl:
				if x.IsMethod {
					note(t.ti.at(x.Recv.Type.GetSpan()))
				}
				signature(x.Type)
			case *gnolang.FuncLitExpr:
				signature(x.Type)
			case *gnolang.ValueDecl:
				if x.Type != nil {
					note(t.ti.at(x.Type.GetSpan()))
				}
			case *gnolang.StarExpr:
				note(t.ti.at(x.GetSpan())) // *z = v copies the whole struct
			case *gnolang.IndexExpr, *gnolang.TypeAssertExpr, *gnolang.CallExpr: // append and copy refuse such elements
				note(t.ti.at(n.GetSpan())) // u := us[0] copies it too
			case *gnolang.SelectorExpr, *gnolang.NameExpr:
				// a field: its struct's declaration is refused then; a variable: what gave it its value is asked
			case *gnolang.SliceExpr, *gnolang.AssignStmt: // no struct itself; the parts are visited
			case *gnolang.RangeStmt: // a range over such values is refused
			case *gnolang.SwitchStmt: // a type switch names each case's type, and that is refused
			default:
				unlisted(n, kValue|kBinds) // only what has or names a struct's value
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	return out
}

func (t *translator) findAddressedFields(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	mark := func(sel *gnolang.SelectorExpr) {
		if !isStructValue(t.ti.at(sel.GetSpan())) {
			return
		}
		if owner := t.ownStruct(t.ti.at(sel.X.GetSpan())); owner != "" {
			t.refField[owner+"_"+string(sel.Sel)] = true
		}
	}
	// &x.f on a scalar: the same marking, but the object it becomes holds
	// one value rather than a struct's worth.
	markScalar := func(sel *gnolang.SelectorExpr) {
		typ := t.ti.at(sel.GetSpan())
		if typ == nil || isStructValue(typ) || ptrField(viperTypeOfGo(typ)) == "" {
			return
		}
		// An array is a sequence here, indistinguishable from a string once
		// it is in a cell -- and it would lose the length its type carries.
		if _, isArray := typ.Underlying().(*types.Array); isArray {
			return
		}
		if owner := t.ownStruct(t.ti.at(sel.X.GetSpan())); owner != "" {
			t.refField[owner+"_"+string(sel.Sel)] = true
		}
	}
	for i, fn := range files {
		t.lines, t.ti = srcs[i], tis[i]
		gnolang.Transcribe(fn, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch e := n.(type) {
			case *gnolang.RefExpr:
				if sel, ok := e.X.(*gnolang.SelectorExpr); ok {
					mark(sel)
					markScalar(sel)
				}
			case *gnolang.CallExpr:
				sel, ok := e.Func.(*gnolang.SelectorExpr)
				if !ok {
					return n, gnolang.TRANS_CONTINUE
				}
				base, ok := sel.X.(*gnolang.SelectorExpr)
				if !ok {
					return n, gnolang.TRANS_CONTINUE
				}
				m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
				if m == nil {
					return n, gnolang.TRANS_CONTINUE
				}
				sig, ok := m.Type().(*types.Signature)
				if !ok || sig.Recv() == nil {
					return n, gnolang.TRANS_CONTINUE
				}
				if _, ptr := sig.Recv().Type().(*types.Pointer); ptr {
					mark(base)
					// x.f.M() on a scalar f is (&x.f).M(): the same trigger.
					if _, isPtr := nonNil(t.ti.at(base.GetSpan())).(*types.Pointer); !isPtr {
						markScalar(base)
					}
				}
			case *gnolang.SelectorExpr, *gnolang.SliceExpr: // x.f.M and x.f[:] are refused where x.f has no place
			case *gnolang.NameExpr, *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr: // a value read
			default:
				unlisted(n, kLeads) // only what takes a field's address
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
}

// fieldsOfValue reads every field out of the struct an expression names.
// A heap object's fields are locations; a value's are destructors, and the
// two are spelled differently.
func (t *translator) fieldsOfValue(expr, key string, fromRef bool) []string {
	owner := t.heapOwner(key)
	if fromRef {
		t.heapFieldsFor(owner, t.structType[key], noSpan)
	}
	fields := t.fields[key]
	out := make([]string, len(fields))
	for i, f := range fields {
		if fromRef {
			out[i] = fmt.Sprintf("%s.%s_%s", expr, owner, f.name)
			if f.cell != "" {
				out[i] += "." + f.cell // the value, not the cell it sits in
			}
			continue
		}
		out[i] = fmt.Sprintf("%s.%s", expr, destructor(key, f.name))
	}
	return out
}

// closureEnv declares what a function value owns besides its code: the
// variables it captured. One predicate serves every closure, and its body is
// keyed by the tag, so unfolding it inside a literal yields that literal's
// captures and no other's -- a proof rather than an assumption.
func (t *translator) closureEnv() string {
	var b strings.Builder
	b.WriteString("\n// What a function value captured, and who may open it.\n")
	for _, f := range t.envFields {
		b.WriteString(f)
	}
	b.WriteString("predicate ClosureEnv(" + envParam + ": Ref) {\n")
	if len(t.envTags) == 0 {
		b.WriteString("  true\n}\n")
		return b.String()
	}
	var parts []string
	for _, tag := range t.envTags {
		own := t.envOf[tag]
		if len(own) == 0 {
			own = []string{"true"}
		}
		parts = append(parts, fmt.Sprintf("(closureTag(%s) == %d ==> %s)", envParam, tag, strings.Join(own, " && ")))
	}
	fmt.Fprintf(&b, "  %s\n}\n", strings.Join(parts, " &&\n  "))
	b.WriteString(t.closureOwn())
	return b.String()
}

// contextClause rewrites the contract's context parameters to the fresh names
// the lifted method declares, so a global or capture sharing a contract name
// is not shadowed in the body.
func contextClause(clause string, ctx []string, ctxRen map[string]string) string {
	for _, cn := range ctx {
		if fresh, ok := ctxRen[cn]; ok {
			clause = renameBare(clause, cn, fresh)
		}
	}
	return clause
}

// liftFuncLit turns a function literal into a top-level method. Viper has no
// function values, but it can have one method per literal, and that is where
// the literal's body gets verified. The literal's value becomes a tag naming
// the method -- useful only where a call is resolved statically, which is why
// calling through a function value is still refused.
//
// A literal that reads or assigns a captured variable is refused: a tag
// carries no captures, and inventing a footprint for them is how a model
// stops describing the program.
func (t *translator) liftFuncLit(x *gnolang.FuncLitExpr, pre *[]string, indent string) string {
	// A literal whose own body is refused must not be left behind when the
	// function containing it is dropped: it would stay in the output with
	// the placeholder a failed expression returns, typed as whatever the
	// literal was declared to return. That is how `res0 := 0` reached a
	// method returning Bool.
	errsBefore := len(t.errs)
	// Cleared on entry: the clauses belong to this literal, not to a literal
	// nested in its body.
	contract := t.litContract
	t.litContract = ""
	ctx := t.litCtx
	t.litCtx = nil
	ctxVals := t.litCtxVals
	t.litCtxVals = nil
	iterGlobal := t.litIterGlobal
	t.litIterGlobal = ""
	if contract != "" &&
		(len(x.Type.Params) != len(t.contractParams[contract])-len(ctx) ||
			len(x.Type.Results) != t.results[contract+"_call"]) {
		t.errorf(x.GetSpan(), "a function literal supplied where %s is required must have the shape %s",
			contract, t.contractSig[contract])
		return "0"
	}
	// Depth BEFORE this literal: a literal at the top of a function reads
	// that function's frame and resolves everything; only one nested in
	// another has a scope it cannot reach.
	nested := t.lifting > 0
	reads, assigns, unresolved := t.litCaptures(x, nested)
	if len(unresolved) > 0 {
		// A literal nested in another reads the outer literal's frame, not
		// the enclosing function's, so a variable two levels out has
		// nowhere to come from. Emitting the bare name cost
		// p/samcrew/urlfilter the whole file.
		t.errorf(x.GetSpan(), "a function literal nested in another cannot capture %s: it belongs to a scope outside the literal that encloses this one", strings.Join(unresolved, ", "))
		return "0"
	}
	// An assigned capture is a location shared with the enclosing scope, so
	// the variable was given a cell for its whole life before this body was
	// read. What the closure captures is then the cell, not a copy.
	for _, a := range assigns {
		if _, boxed := t.boxed[a]; !boxed {
			// A struct whose address is taken is a box a literal can write
			// through, the same as a scalar's cell.
			_, boxedArr := t.boxedArr[a]
			if _, boxedStruct := t.boxedStruct[a]; !boxedStruct && !boxedArr {
				t.errorf(x.GetSpan(), "a function literal that assigns the captured %s is unsupported: it has no cell", a)
				return "0"
			}
		}
		if !contains(reads, a) {
			reads = append(reads, a)
		}
	}
	// A context name (the tree and the range the walk supplies) is MODEL-ONLY:
	// the callback has no Go identifier of that name, so it must never shadow
	// a global or capture the body can name. It is renamed below.

	t.litCount++
	tag := t.litCount
	name := fmt.Sprintf("lit%d", tag)
	t.litTagCon[tag] = contract
	t.gnoLine[name] = x.GetSpan().Pos.Line
	if t.litEsc[x] != "" {
		if t.litDoors == nil {
			t.litDoors = map[string]string{}
		}
		t.litDoors[name] = fmt.Sprintf("the function literal at %s:%d", t.ti.self, x.GetSpan().Pos.Line)
	}
	// Each capture becomes a field of the closure object, so the body reads
	// it through f rather than from a scope Viper does not have.
	captured := make([]string, 0, len(reads))
	cells := map[string]string{}      // capture -> the cell field it opens
	boxedKeys := map[string]string{}  // capture -> the struct key its box holds
	boxedCells := map[string]string{} // capture -> where that box lives in the env
	arrCells := map[string]string{}   // capture -> where a boxed array's header lives in the env
	var caps []envCap
	var restIn, restOut []string
	var litShared []sharedCell
	for _, r := range reads {
		field := t.escapeDerived(fmt.Sprintf("%s_env_%s", name, ident(r)))
		typ := t.localType(r)
		if typ == "" {
			typ = "Ref"
		}
		// A realm value is ephemeral, so the VM refuses a closure that
		// carries one out of the frame ("cannot persist realm value").
		if t.litEsc[x] != "" && (isRealmValueType(nameTypeIn(t, x, r)) || t.realmTainted[r]) {
			t.errorf(x.GetSpan(), "unsupported: storing the realm value %s in the closure capture: realm values are ephemeral (\"cannot persist realm value\")", r)
			return "0"
		}
		// Half: a capture that is only read needs no write permission, and
		// the creator keeping the other half is what makes the value still
		// known to be the one it closed over when the call returns.
		own := fmt.Sprintf("acc(%s.%s, 1/2)", envParam, field)
		// A struct whose address is taken lives in its box, as &x already
		// makes it. The environment holds the box and what it owns is the
		// box's fields, so a write through the literal is a write through
		// every other name for it -- the pointer taken elsewhere included.
		if ba, boxed := t.boxedArr[r]; boxed {
			// A sliced array: the env holds its header, half of the header's
			// fields (never written after allocation) and all its elements.
			if t.cellShare[r] > 1 {
				t.errorf(x.GetSpan(), "capturing the sliced array %s in more than one function literal is unsupported: its elements would be shared between the closures", r)
				return "0"
			}
			typ = "Ref"
			h := envParam + "." + field
			own = fmt.Sprintf("acc(%[1]s, 1/2) && acc(%[1]s.slice_arr, 1/2) && acc(%[1]s.slice_off, 1/2) && acc(%[1]s.slice_len, 1/2) && acc(%[1]s.slice_cap, 1/2)", h) +
				fmt.Sprintf(" && %[1]s.slice_off == 0 && %[1]s.slice_len == %[2]d && %[1]s.slice_cap == %[2]d", h, ba.n) +
				fmt.Sprintf(" && (forall %[4]s: Int :: { aloc(%[1]s.slice_arr, %[4]s) } 0 <= %[4]s && %[4]s < %[2]d ==> acc(aloc(%[1]s.slice_arr, %[4]s).%[3]s))", h, ba.n, ba.field, t.bound())
			arrCells[r] = h
		} else if key, boxed := t.boxedStruct[r]; boxed {
			typ = "Ref"
			own = fmt.Sprintf("acc(%s.%s, 1/2)", envParam, field)
			owner := t.heapOwner(key)
			t.heapFieldsFor(owner, t.structType[key], noSpan)
			k := t.cellShare[r]
			for _, f := range t.fields[key] {
				c := owner + "_" + f.name
				if k > 1 {
					own += fmt.Sprintf(" && acc(%s.%s.%s, 1/%d)", envParam, field, c, k)
					rest := fmt.Sprintf("acc(%s.%s.%s, %d/%d)", envParam, field, c, k-1, k)
					restIn = append(restIn, "  inhale "+rest+"\n")
					restOut = append(restOut, "  exhale "+rest+"\n")
					litShared = append(litShared, sharedCell{envParam + "." + field, c})
					continue
				}
				own += fmt.Sprintf(" && acc(%s.%s.%s)", envParam, field, c)
			}
			for _, f := range t.arrayLenFacts(envParam+"."+field, t.structType[key]) {
				own += " && " + f
			}
			boxedKeys[r], boxedCells[r] = key, envParam+"."+field
		} else if cell, boxed := t.boxed[r]; boxed {
			// A variable the literal assigns lives in a cell, and what is
			// captured is the cell: half of the reference, which never
			// moves, and all of what it holds, which the literal writes.
			typ, cells[r] = "Ref", cell
			own = fmt.Sprintf("acc(%[1]s.%[2]s, 1/2) && acc(%[1]s.%[2]s.%[3]s)", envParam, field, cell)
			// Several literals capture the cell: each env holds 1/k, and the
			// body takes the rest, which every sibling env lent to the call.
			if k := t.cellShare[r]; k > 1 {
				own = fmt.Sprintf("acc(%[1]s.%[2]s, 1/2) && acc(%[1]s.%[2]s.%[3]s, 1/%[4]d)", envParam, field, cell, k)
				rest := fmt.Sprintf("acc(%s.%s.%s, %d/%d)", envParam, field, cell, k-1, k)
				restIn = append(restIn, "  inhale "+rest+"\n")
				restOut = append(restOut, "  exhale "+rest+"\n")
				litShared = append(litShared, sharedCell{envParam + "." + field, cell})
			}
			// An array's length is its type's: whoever writes the cell
			// keeps it, and whoever opens it may rely on it.
			for _, f := range t.arrayLenFacts(fmt.Sprintf("%s.%s.%s", envParam, field, cell), nameTypeIn(t, x, r)) {
				own += " && " + f
			}
			// A locally boxed slice that this closure appends to (e.g.
			// `var out []T; tree.Iterate(..., func(...) { out = append(out, x) })`)
			// must carry its slice header and element permissions inside
			// ClosureEnv, since append requires exclusive slice ownership.
			if cell == "ptr_Ref" && t.cellShare[r] <= 1 && t.ti.litAppendsTo(x, r) {
				if goTyp := nameTypeIn(t, x, r); goTyp != nil {
					if _, isSl := goTyp.Underlying().(*types.Slice); isSl {
						if ef := t.sliceElem(goTyp); ef != "" {
							s := fmt.Sprintf("%s.%s.%s", envParam, field, cell)
							q := t.bound()
							own += fmt.Sprintf(" && %[1]s != null && acc(%[1]s.slice_arr) && acc(%[1]s.slice_off) && acc(%[1]s.slice_len) && acc(%[1]s.slice_cap) && %[1]s.slice_off >= 0 && 0 <= %[1]s.slice_len && %[1]s.slice_len <= %[1]s.slice_cap && (forall %[2]s: Int :: { aloc(%[1]s.slice_arr, %[2]s) } %[1]s.slice_off <= %[2]s && %[2]s < %[1]s.slice_off + %[1]s.slice_cap ==> acc(aloc(%[1]s.slice_arr, %[2]s).%[3]s))", s, q, ef)
							if t.stampMode() != "" && !noStamps {
								t.declareRlm()
								own += fmt.Sprintf(" && ((%s.slice_len < %s.slice_cap) ==> rlm(%s) == %s)", s, s, s, t.ctxExpr())
							}
						}
					}
				}
			}
		}
		t.envFields = append(t.envFields, fmt.Sprintf("field %s: %s\n", field, typ))
		// Capturing a callback captures what IT closed over, or the body
		// could hold the function value and still not be able to call it.
		if t.callbackOf[r] != "" {
			own += fmt.Sprintf(" && ClosureEnv(%s.%s)", envParam, field)
		}
		t.envOf[tag] = append(t.envOf[tag], own)
		captured = append(captured, field)
		caps = append(caps, envCap{field: field, typ: typ, gno: r, cell: cells[r],
			callback: t.callbackOf[r] != "", goTyp: nameTypeIn(t, x, r)})
	}
	t.envTags = append(t.envTags, tag)

	// A captured pointer whose stamp the creator already knows is its own
	// object carries that stamp into the literal (T121): after unfolding the
	// environment the body may rely on rlm(fval.capture) == 1. A pointer
	// whose cell may hold ext gets nothing, so its write still owes the check.
	// Computed before the literal's own locals replace the enclosing frame's.
	var ownStamps []string
	var aliasEqs []string
	for i, r := range reads {
		if t.capturedOwnPtr(r, nameTypeIn(t, x, r)) {
			t.declareRlm()
			ownStamps = append(ownStamps, fmt.Sprintf("  inhale rlm(%s.%s) == %s // captured at creation: the realm's own object\n", envParam, captured[i], t.ctxExpr()))
		}
		// Capturing &pkgvar: the env field is that pointer, so the literal's
		// contract states which package variable it aliases (T123). Wrap with
		// `unfolding ClosureEnv(fval) in` so the field read is framed, and skip
		// boxed captures whose cell value can change after closure creation.
		if loc, ok := t.refAlias[r]; ok && cells[r] == "" {
			aliasEqs = append(aliasEqs,
				"requires (unfolding ClosureEnv("+envParam+") in "+envParam+"."+captured[i]+" == "+loc+")",
				"ensures  (unfolding ClosureEnv("+envParam+") in "+envParam+"."+captured[i]+" == "+loc+")")
		}
	}

	// The literal is its own function: the enclosing one's locals, renames
	// and boxes must not leak into it, nor its own back out.
	saveRename, saveLocals := t.rename, t.locals
	// A literal's spec may name an enclosing binding it never reads in code,
	// so the literal is not its own whole scope: keep the names around it
	// for the model-word gate (T199 fix 4).
	outer := map[string]bool{}
	for _, m := range []map[string]string{t.rename, t.boxed, t.boxedStruct} {
		for n := range m {
			outer[n] = true
		}
	}
	for n := range t.boxedArr {
		outer[n] = true
	}
	for n := range t.locals {
		outer[n] = true
	}
	for n := range t.litOuter {
		outer[n] = true
	}
	saveLitOuter := t.litOuter
	t.litOuter = outer
	saveRefAlias, saveRefAliasGlobal, saveGlobalAlias, savePersistRefAlias := t.refAlias, t.refAliasGlobal, t.globalAlias, t.persistRefAlias
	saveBoxed, saveBoxedStruct, saveCellAllocObj := t.boxed, t.boxedStruct, t.cellAllocObj
	saveBoxCell, saveBoxAlias := t.boxCell, t.boxAlias
	saveBoxedArr, saveArrCell, saveArrWhy := t.boxedArr, t.arrCell, t.arrWhy
	litArr := map[string]boxArr{}
	for r := range arrCells {
		litArr[r] = t.boxedArr[r]
	}
	saveLoopSpec, saveLoopNames := t.loopSpec, t.loopNames
	saveLoopVars := t.loopVars
	saveCloseAfter, saveFrames := t.closeAfter, t.frames
	saveTop, saveTopEntry := t.top, t.topEntry
	saveEnvObjs := t.envObjs
	saveCellShare, saveShared := t.cellShare, t.shared
	saveOwnCaps := t.envCaps[envParam]
	t.envCaps[envParam] = caps
	saveEscEnv, saveEscCells := t.escEnv, t.escCells
	t.escEnv, t.escCells = map[string]string{}, nil
	if why := t.litEsc[x]; why != "" && contract == "" && len(cells)+len(boxedKeys)+len(arrCells) > 0 {
		t.escEnv[envParam] = why // its own captures: it may be run again inside
	}
	// The literal is its own method, so its defers and its name types are its
	// own too: the enclosing function's must not decide its exit forget (T249).
	saveDefers, saveResultTemps := t.defers, t.resultTemps
	saveDeferFlags, saveBodyDeferFlags := t.deferFlags, t.bodyDeferFlags
	saveLocalGo, saveLocalObj, saveRefTemps := t.localGo, t.localObj, t.refTemps
	saveRefTempAt := t.refTempAt
	saveRefTempAlias := t.refTempAlias
	t.defers, t.resultTemps = nil, map[string]types.Type{}
	t.deferFlags, t.bodyDeferFlags = nil, nil
	t.localGo, t.localObj, t.refTemps = map[string][]types.Type{}, map[string][]types.Object{}, map[string]types.Type{}
	t.refTempAlias = map[string]string{}
	t.litDepth++
	t.rename, t.locals = map[string]string{}, map[string]bool{}
	t.boxed, t.boxedStruct, t.cellAllocObj = map[string]string{}, map[string]string{}, map[types.Object]bool{}
	t.boxCell = map[string]string{}
	t.boxAlias = map[string]string{}
	t.refAlias = map[string]string{}
	t.refAliasGlobal = map[string]map[string]bool{}
	t.globalAlias = map[string]bool{}
	for capName := range saveGlobalAlias {
		t.globalAlias[capName] = true
	}
	t.persistRefAlias = map[string]bool{}
	for capName := range savePersistRefAlias {
		t.persistRefAlias[capName] = true
	}
	for r, key := range boxedKeys {
		t.boxedStruct[r] = key
		t.boxCell[r] = boxedCells[r]
	}
	t.boxedArr, t.arrCell, t.arrWhy = litArr, arrCells, map[string]string{}
	t.loopSpec, t.loopNames = nil, nil
	t.loopVars = nil
	// A lifted literal is its own body, so what decls.go clears per body is
	// cleared here -- except callbackOf, which the literal inherits because
	// a captured cb is bound on the ENCLOSING function's parameter, and which
	// a parameter or result of its own hides. A
	// closure left pending by the enclosing call unfolded a name this
	// method cannot see, costing the whole file.
	t.closeAfter, t.frames = nil, nil
	defer func(of map[string]string) { t.callbackOf = of }(t.callbackOf)
	defer func(at map[string]int, only map[string]string) { t.labelAt, t.contractOnly = at, only }(t.labelAt, t.contractOnly)
	t.labelAt, t.contractOnly = map[string]int{}, map[string]string{}
	t.callbackOf = maps.Clone(t.callbackOf)
	for _, f := range slices.Concat(x.Type.Params, x.Type.Results) {
		delete(t.callbackOf, string(f.Name))
	}

	ftype := x.Type
	if contract != "" {
		// The clauses were written against the contract's names, so a named
		// result is renamed onto res0 rather than the clauses onto it.
		rs := make(gnolang.FieldTypeExprs, len(ftype.Results))
		copy(rs, ftype.Results)
		for i := range rs {
			if rs[i].Name != "" {
				t.rename[string(rs[i].Name)] = fmt.Sprintf("res%d", i)
				rs[i].Name = ""
			}
		}
		ftype.Results = rs
	}
	fd := &gnolang.FuncDecl{Type: ftype}
	if sig, ok := typeUnder(t.ti.at(x.GetSpan())).(*types.Signature); ok {
		fd.SetAttribute(litSigAttr, sig)
	}
	// Spanned as the literal, so a body on its opening line takes no ghost
	// lines from above it: those belong to the enclosing declaration.
	fd.SetSpan(x.GetSpan())
	fd.Body = x.Body
	prevFD := t.curFD
	t.curFD = fd
	defer func() { t.curFD = prevFD }()
	t.recordLitTypes(x, fd, reads, caps)
	declared := declaredIn(x)
	t.escapeUnnamedResults(fd, declared)
	crossing := contract == "" && t.tinv.objT == "" && t.crossingLit(x)
	// A crossing literal mints its own frame; any other takes the caller's
	// frame id as a ghost parameter.
	topName := t.topParamName()
	t.top, t.topEntry = topName, ""
	if t.frameMode() {
		if crossing {
			t.declareFrameOf()
		} else {
			t.types[topName] = "Int"
			t.locals[topName] = true
		}
	}
	// The literal's own captures are lent too: a call it makes may reach them.
	t.envObjs = nil
	if len(captured) > 0 {
		t.envObjs = []envObj{{obj: envParam, field: captured[0]}}
	}
	// The closure object leads, as it does for a contract's call method, and
	// the captures are read out of it.
	params := []string{envParam + ": Ref"}
	var ranges []string // what the VM passes in fits its type
	for i, r := range reads {
		t.rename[r] = envParam + "." + captured[i]
		if cell, boxed := cells[r]; boxed {
			t.rename[r] += "." + cell // the value in the cell, not the cell
		}
	}
	// The context the walk supplies leads the literal's own parameters. Each
	// gets a fresh name, avoiding every global, capture and parameter, so the
	// clauses and the pinned bounds are rewritten below to name it too.
	used := map[string]bool{}
	for _, r := range reads {
		used[r] = true
	}
	for _, p := range x.Type.Params {
		used[ident(string(p.Name))], used[string(p.Name)] = true, true
	}
	for _, cn := range ctx {
		used[cn] = true
	}
	for i := len(ctx); i < len(t.contractParams[contract]); i++ {
		used[t.contractParams[contract][i]] = true
	}
	ctxRen := map[string]string{}
	for i, cn := range ctx {
		ctype := t.contractTypes[contract][i]
		name := t.freshNamed("ctx", ctype)
		for {
			_, global := t.globals[name]
			if !global && !used[name] {
				break
			}
			name = t.freshNamed("ctx", ctype)
		}
		used[name] = true
		ctxRen[cn] = name
		t.locals[name] = true
		t.types[name] = ctype
		if gt := t.contractGo[contract][cn]; gt != nil {
			t.localGo[name] = append(t.localGo[name], gt)
		}
		params = append(params, fmt.Sprintf("%s: %s", name, ctype))
	}
	var shapeParams []string
	firstParamViper := ""
	for i, p := range x.Type.Params {
		pname, ptype := ident(string(p.Name)), t.viperType(p.Type)
		switch {
		case contract != "":
			at := i + len(ctx)
			pname, ptype = t.contractParams[contract][at], t.contractTypes[contract][at]
			t.rename[string(p.Name)] = pname
			if own := string(p.Name); own != pname {
				t.contractOnly[pname] = own
			}
		case pname == "_" || pname == "":
			// `func(address) bool` names nothing; Viper needs a name.
			pname = t.escapeDerived(fmt.Sprintf("%s_unused%d", name, len(params)))
		}
		if i == 0 {
			firstParamViper = pname
		}
		if p.Name != "" && p.Name != "_" {
			t.locals[string(p.Name)] = true
		}
		t.types[pname] = ptype
		params = append(params, fmt.Sprintf("%s: %s", pname, ptype))
		shapeParams = append(shapeParams, ptype)
		for _, r := range t.sizedValue(pname, t.ti.at(p.Type.GetSpan())) {
			ranges = append(ranges, "  inhale "+r+"\n")
		}
	}
	if t.frameMode() && !crossing {
		params = append(params, topName+": Int")
		t.topParam[name] = true
	}
	// A variable a literal nested in this one writes lives in a cell, as in
	// a function; a parameter's cell is made on entry, holding what came in.
	isParam := map[string]bool{}
	for _, p := range x.Type.Params {
		isParam[string(p.Name)] = true
	}
	// A name from outside is the enclosing scope's to box, not this one's.
	boxedParams, _ := t.boxLocals(fd, isParam, declared)
	t.shared = litShared // after boxLocals, which starts the body's own
	var cellsIn []string
	for _, p := range boxedParams {
		src := ident(p)
		if renamed, ok := t.rename[p]; ok {
			src = renamed // a contract's parameter name
		}
		cell, field := t.cellName(p), t.boxed[p]
		t.locals[cell], t.types[cell] = true, "Ref"
		cellsIn = append(cellsIn, fmt.Sprintf("  var %s: Ref\n  %s := new(%s)\n  %s.%s := %s\n", cell, cell, field, cell, field, src))
	}
	// Viper's parameters are immutable: one the literal assigns gets a
	// local copy, as a function's does.
	var copies []string
	for _, name := range t.assignedParams(fd) {
		if _, boxed := t.boxed[name]; boxed {
			continue // its cell is the location
		}
		src := ident(name)
		if renamed, ok := t.rename[name]; ok {
			src = renamed // a contract's parameter name
		}
		local := t.escapeDerived(name + "_l")
		t.rename[name], t.types[local] = local, t.types[src]
		copies = append(copies, fmt.Sprintf("  var %s: %s\n  %s := %s\n", local, t.types[src], local, src))
	}
	var results []string
	var shapeResults []string
	for i, r := range x.Type.Results {
		rname := t.resultName(fd, i)
		t.locals[rname] = true
		t.types[rname] = t.viperType(r.Type)
		results = append(results, fmt.Sprintf("%s: %s", rname, t.viperType(r.Type)))
		shapeResults = append(shapeResults, t.viperType(r.Type))
	}
	t.litShape[tag] = fnvalueKeyFromViper(shapeParams, shapeResults)

	var b strings.Builder
	what := "lifted out of " + t.pkg
	if contract != "" {
		what = "checked against " + contract
	}
	fmt.Fprintf(&b, "\n// a function literal, %s\nmethod %s(%s)", what, name, strings.Join(params, ", "))
	if len(results) > 0 {
		fmt.Fprintf(&b, " returns (%s)", strings.Join(results, ", "))
	}
	// Every closure holds its environment, and hands it back. The tag is
	// what makes unfolding it give THIS literal's captures rather than
	// another's, so it is part of the contract rather than assumed.
	lit := []string{
		fmt.Sprintf("requires ClosureEnv(%[1]s) && closureTag(%[1]s) == %[2]d", envParam, tag),
		"ensures  ClosureEnv(" + envParam + ")",
	}
	lit = append(lit, aliasEqs...)
	for _, c := range t.contractClauses[contract] {
		if c = contextClause(c, ctx, ctxRen); c != "" {
			lit = append(lit, c)
		}
	}
	// A walk hands the callback a held object, so it holds that object's
	// fields too. The carried term grants them to the caller; the lifted
	// literal names only the tree, so they are restated on its value — UNLESS
	// iterGlobal != "", in which case objectsTerm(loc, true, "") below already
	// grants 1/2 of TreeOf_T(loc) and 1/2 of Mem_T(obj(loc, k)) for every key
	// (avoiding 3/2 TreeOf_T and 2/1 Mem_T vacuous over-grants).
	if len(ctx) > 0 && contract != "" && t.tinv.objT != "" && iterGlobal == "" {
		if cp := t.contractParams[contract]; len(cp) > len(ctx) {
			mem := t.memTerm(cp[len(cp)-1], "")
			lit = append(lit, "requires "+mem, "ensures  "+mem)
		}
	}
	// The callback runs inside a walk over the package's own tree, so it
	// holds the global and the invariant an exported helper on a held
	// object names in its own contract. Use half share (1/2) so it sums with
	// ObjectsIterCb's 1/2 to <= 1 rather than 3/2.
	if len(ctx) > 0 && iterGlobal != "" && t.tinv.objT != "" {
		loc := globalLoc(iterGlobal)
		term := t.objectsTerm(loc, true, "")
		ic := t.litInvClauses()
		if len(ic) >= 2 && strings.HasPrefix(ic[0], "requires acc(") {
			// The slot's permission first, then the tree it holds, then
			// the invariant that names it.
			lit = append(lit,
				"requires acc("+loc+", wildcard)", "ensures  acc("+loc+", wildcard)",
				"requires "+term, "ensures  "+term)
			lit = append(lit, ic[2:]...)
		} else {
			lit = append(lit,
				"requires acc("+loc+", wildcard)", "ensures  acc("+loc+", wildcard)",
				"requires "+term, "ensures  "+term)
			lit = append(lit, ic...)
		}
	}
	// What the call pins: the receiver when it is a package global, and each
	// bound given as a literal. The permission comes first when no other clause
	// carried it, so a pinned global tree can be read.
	// A global the package never assigns is a bodiless function, as the body
	// spells it: a value, with no permission to carry.
	if _, field := t.globals[iterGlobal]; len(ctx) > 0 && iterGlobal != "" && t.tinv.objT == "" && field {
		loc := globalLoc(iterGlobal)
		lit = append(lit, "requires acc("+loc+", wildcard)", "ensures  acc("+loc+", wildcard)")
	}
	for _, cn := range ctx {
		if v, ok := ctxVals[cn]; ok {
			fresh := ctxRen[cn]
			lit = append(lit, "requires "+fresh+" == "+v, "ensures  "+fresh+" == "+v)
		}
	}
	// Same hoist as an ordinary method: a lifted literal has the same
	// if/else chains and the same block-scoped locals.
	// Raised across the body, not just the capture scan: a literal inside
	// this one is lifted from there, and that is where it has to know it is
	// nested.
	t.lifting++
	t.litDyn = append(t.litDyn, map[bool]int{true: -1, false: 0}[contract != ""])
	t.litCon = append(t.litCon, contract)
	saveIter, saveIterGlobal := t.inIterCb, t.litIterGlobal
	saveGhost := t.ghostCtx
	if len(ctx) > 0 {
		t.inIterCb, t.litIterGlobal = true, iterGlobal
		gc := map[string]types.Type{}
		for _, cn := range ctx {
			gc[ctxRen[cn]] = t.contractGo[contract][cn]
		}
		t.ghostCtx = gc
	}
	saveLitPath := t.litPathMethod
	t.litPathMethod = name
	body := "  unfold ClosureEnv(" + envParam + ")\n" + strings.Join(ownStamps, "") + strings.Join(restIn, "") + strings.Join(ranges, "") + strings.Join(cellsIn, "") + strings.Join(copies, "")
	litBlock := t.block(x.Body, "  ", fd, x.GetSpan().End.Line)
	for _, f := range t.bodyDeferFlags {
		body += fmt.Sprintf("  var %s: Bool\n  %s := false\n", f, f)
	}
	body += litBlock
	if crossing {
		if t.pure["bpkgaddr"] {
			t.declareFrameHelp("frameIsSub")
			body = fmt.Sprintf("  inhale !frameIsSub(%s) // a crossing entry runs on its realm, not a synthesized sub-realm\n", firstParamViper) + body
		}
		if t.frameMode() {
			t.locals[topName] = true
			t.types[topName] = "Int"
			body = fmt.Sprintf("  var %s: Int\n  inhale frameOf(%s) == %s\n", topName, firstParamViper, topName) + body
			body += t.originCreditFacts(firstParamViper, holdsBankEntry(lit))
		}
	}
	t.litPathMethod = saveLitPath
	t.inIterCb, t.litIterGlobal = saveIter, saveIterGlobal
	t.ghostCtx = saveGhost
	// Not under avl/objects: its invariant needs the carried term, which a
	// lifted literal is not given (it keeps the rule above).
	dyn := t.litDyn[len(t.litDyn)-1] == 1 || crossing
	t.litDyn = t.litDyn[:len(t.litDyn)-1]
	t.litCon = t.litCon[:len(t.litCon)-1]
	t.lifting--
	// An escaping literal (returned, stored, or passed out) can be invoked from
	// outside the package just like an exported entry point, so it owes the
	// full package invariant on exit.
	escaping := t.litEsc[x] != "" && contract == ""
	// Its value is called only through a call that may re-enter, which owes
	// the invariant: so the literal may assume it, at a read share.
	if crossing || (escaping && len(t.invariants) > 0) {
		if escaping && len(t.invariants) > 0 && t.inInit() && strings.HasPrefix(t.litEsc[x], "handed to ") {
			t.errorf(x.GetSpan(), "passing a function literal out during init is unsupported: the package invariant is owed only at init's exit")
		}
		if escaping && len(t.invariants) > 0 && t.tinv.objT != "" {
			t.errorf(x.GetSpan(), "an escaping function literal under a package objects invariant is unsupported")
		}
		// An entry: the whole of each cell the invariant names, as an exported entry holds it.
		lit = append(lit, t.litInvClausesShare("")...)
	} else if dyn {
		lit = append(lit, t.litInvClauses()...)
	} else if contract == "" { // a call of its value assumes the invariant again
		lit = append(lit, t.litInvClausesShare("")...)
	}
	// A call inside the literal on a package-variable actual owes the callee's
	// field permissions, as an ordinary method's entry permissions do (T119).
	lit = append(lit, t.calleePathLitClauses(name)...)
	// The literal is its own entry method, so it carries the same global terms
	// a named function's contract gains (T123): permission to every package
	// variable its body reads or writes, with the same shares. Emit these before
	// entry rules so postconditions calling pure helpers over globals are framed.
	lit = append(lit, t.globalClauses(name)...)
	// Any escaping closure (even one matching a callback contract `h is Hook`)
	// may be stored and invoked later as an external entry point, so it must
	// still obey package-level // @ rule checks.
	if (t.litEsc[x] != "" || crossing) && len(t.entryRules) > 0 {
		var litCallees []string
		litMut := t.stmtsMutateGlobals(x.Body, &litCallees, nil)
		for _, c := range litCallees {
			for g := range t.globalMut[c] {
				litMut[g] = true
			}
		}
		for c := range t.globalCalls[name] {
			for g := range t.globalMut[c] {
				litMut[g] = true
			}
		}
		hasCur := false
		for _, p := range x.Type.Params {
			if string(p.Name) == "cur" && isRealmType(t.ti.at(p.Type.GetSpan())) {
				hasCur = true
				break
			}
		}
		if crossing && firstParamViper != "" {
			hasCur = true
		}
		var pkgVars []string
		for gv := range t.pkgVarNames {
			pkgVars = append(pkgVars, string(gv))
		}
		slices.Sort(pkgVars)
		who := t.gnoNames[t.inMethod]
		if who == "" {
			who = t.inMethod
		}
		for _, r := range t.entryRules {
			mentioned := t.ruleMentionedGlobals(r.expr)
			if readPromise(r.expr).names["cur"] && !hasCur {
				var written []string
				for _, g := range pkgVars {
					if mentioned[g] &&
						(t.globalWrit[name][g] || t.globalWrite[name][g] || t.globalWrit[name][treeKey(g)] || litMut[g]) {
						written = append(written, g)
					}
				}
				if len(written) > 0 {
					t.errorf(x.GetSpan(), "unsupported: rule %s names cur, but escaping closure in %s writes %s",
						r.name, who, strings.Join(written, ", "))
				}
				continue
			}
			sc := &specScope{names: map[string]types.Type{}, renamed: map[string]string{}, pkg: t.ti.pkg}
			for _, p := range x.Type.Params {
				if pname := string(p.Name); pname != "" && pname != "_" {
					if pt := t.ti.at(p.Type.GetSpan()); pt != nil {
						sc.names[pname] = pt
					}
				}
			}
			if crossing && firstParamViper != "" {
				if _, ok := sc.names["cur"]; !ok {
					sc.names["cur"] = t.ti.at(x.Type.Params[0].Type.GetSpan())
					sc.renamed["cur"] = firstParamViper
				}
			}
			for _, g := range pkgVars {
				if !mentioned[g] || t.globals[g] == "" {
					continue
				}
				loc := globalLoc(g)
				if !holdsAccShare(lit, "requires", loc, "") && !holdsAccShare(lit, "requires", loc, "1/2") {
					lit = append(lit, "requires acc("+loc+", 1/2)", "ensures  acc("+loc+", 1/2)")
				}
			}
			out := t.packageClause("ensures "+r.expr, sc, nil, "cur")
			if strings.TrimSpace(out) == "" {
				t.errorf(x.GetSpan(), "unsupported in escaping closure: rule %s (`%s`), because it does not translate there", r.name, r.expr)
				continue
			}
			lit = append(lit, out)
		}
	}
	if use, full := t.litLedgerUse(x.Body); use {
		share := ", wildcard"
		if full {
			share = ""
		}
		if !holdsAccShare(lit, "requires", "Bank()", strings.TrimPrefix(share, ", ")) {
			lit = append(lit, "requires acc(Bank()"+share+")")
		}
		if !holdsAccShare(lit, "ensures", "Bank()", strings.TrimPrefix(share, ", ")) {
			lit = append(lit, "ensures acc(Bank()"+share+")")
		}
	}
	if contract == "" && !crossing {
		var realmOrder []string
		realmExpr := map[string]string{}
		for _, p := range x.Type.Params {
			pname := string(p.Name)
			if pname == "" || pname == "_" {
				continue
			}
			if isRealmType(t.ti.at(p.Type.GetSpan())) {
				realmOrder = append(realmOrder, pname)
				realmExpr[pname] = ident(pname)
			}
		}
		for i, r := range reads {
			if isRealmValueType(nameTypeIn(t, x, r)) {
				expr := envParam + "." + captured[i]
				if cell, ok := cells[r]; ok {
					expr += "." + cell
				}
				realmOrder = append(realmOrder, r)
				realmExpr[r] = expr
			}
		}
		lit = append(lit, t.frameInferredLit(x, name, topName, tag, realmOrder, realmExpr)...)
	}
	for _, c := range dedupClauses(dedupAccLocations(orderContract(t.addTreeFieldReads(lit)))) {
		fmt.Fprintf(&b, "\n  %s", c)
	}
	if loc := t.untoldWrite(contract, lit); loc != "" {
		t.errorf(x.GetSpan(), "unsupported: a callback bound to %s changes %s, which the call that runs it is not told", contract, loc)
	}
	b.WriteString("\n{\n")
	if len(results) > 0 {
		body += "  label ret_end\n"
	}
	// Go assigns the results, then runs the deferred bodies: the literal's own
	// defers belong at its exit, not the caller's (T249).
	body += t.runDefers(fd, "  ")
	body += strings.Join(restOut, "") + "  fold ClosureEnv(" + envParam + ")\n"
	hoisted, conflict := hoistDecls(t.expandLends(body))
	if conflict != "" {
		t.errorf(x.GetSpan(), "%s", conflict)
	}
	b.WriteString(hoisted)
	b.WriteString("}\n")

	t.rename, t.locals = saveRename, saveLocals
	t.litOuter = saveLitOuter
	t.top, t.topEntry = saveTop, saveTopEntry
	t.refAlias, t.refAliasGlobal, t.globalAlias, t.persistRefAlias = saveRefAlias, saveRefAliasGlobal, saveGlobalAlias, savePersistRefAlias
	t.boxed, t.boxedStruct, t.cellAllocObj = saveBoxed, saveBoxedStruct, saveCellAllocObj
	t.boxCell, t.boxAlias = saveBoxCell, saveBoxAlias
	t.boxedArr, t.arrCell, t.arrWhy = saveBoxedArr, saveArrCell, saveArrWhy
	t.loopSpec, t.loopNames = saveLoopSpec, saveLoopNames
	t.loopVars = saveLoopVars
	t.closeAfter, t.frames = saveCloseAfter, saveFrames
	t.envObjs = saveEnvObjs
	t.cellShare, t.shared = saveCellShare, saveShared
	t.envCaps[envParam] = saveOwnCaps
	t.escEnv, t.escCells = saveEscEnv, saveEscCells
	t.defers, t.resultTemps = saveDefers, saveResultTemps
	t.deferFlags, t.bodyDeferFlags = saveDeferFlags, saveBodyDeferFlags
	t.localGo, t.localObj, t.refTemps = saveLocalGo, saveLocalObj, saveRefTemps
	t.refTempAt = saveRefTempAt
	t.refTempAlias = saveRefTempAlias
	t.litDepth--

	if len(t.errs) > errsBefore {
		return name // refused: the caller is dropped, and so is this
	}
	t.lifted = append(t.lifted, b.String())
	t.declared[name] = true
	t.litEmitted[tag] = true
	t.results[name] = len(results)
	// It is a verified method like any other, so it counts toward coverage.
	t.emitted = append(t.emitted, name)

	// The value is a fresh object: the tag says which literal it is, the
	// fields are what it captured, and folding hands both to the callee.
	obj := t.fresh("Ref")
	fields := strings.Join(captured, ", ")
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Ref", indent, obj),
		fmt.Sprintf("%s%s := new(%s)", indent, obj, fields),
		fmt.Sprintf("%sinhale closureTag(%s) == %d", indent, obj, tag))
	for i, r := range reads {
		value := t.outerName(r)
		if _, boxed := t.boxed[r]; boxed {
			value = t.cellName(r) // the cell itself: that is what is shared
		}
		if _, boxed := t.boxedStruct[r]; boxed {
			value = t.cellName(r) // the box itself: it is what the body writes
			if loc, ok := t.boxCell[r]; ok {
				value = loc // or the enclosing literal's captured box
			}
		}
		if _, boxed := t.boxedArr[r]; boxed {
			value = t.cellName(r) // the header: the buffer is what the body writes
			if loc, ok := t.arrCell[r]; ok {
				value = loc
			}
		}
		*pre = append(*pre, fmt.Sprintf("%s%s.%s := %s", indent, obj, captured[i], value))
	}
	*pre = append(*pre, fmt.Sprintf("%sfold ClosureEnv(%s)", indent, obj))
	// Only a closure holding something worth returning needs reopening.
	if len(captured) > 0 {
		t.closeAfter = append(t.closeAfter, obj)
		t.envObjs = append(t.envObjs, envObj{obj: obj, field: captured[0]})
		t.envCaps[obj] = caps
		if contract == "" {
			t.litEscaped(x, obj, reads)
		}
	}
	return obj
}

// envCap is one capture of a closure object: its field and type, the Gno
// name, the cell field it opens ("" for a value), and its Go type.
type envCap struct {
	field, typ, gno, cell string
	callback              bool
	goTyp                 types.Type
}

// arrayLenFacts are the lengths the type of v fixes: its own if it is an
// array, each array field's if it is a struct value.
func (t *translator) arrayLenFacts(v string, typ types.Type) []string {
	if n := arrayLen(typ); n >= 0 {
		return []string{fmt.Sprintf("|%s| == %d", v, n)}
	}
	if typ == nil || !isStructValue(typ) {
		return nil
	}
	owner := t.ownerOfType(typ, adtName(""))
	var out []string
	for _, f := range t.fields[owner] {
		if n := arrayLen(f.goTyp); n >= 0 && strings.HasPrefix(f.viper, "Seq[") {
			out = append(out, fmt.Sprintf("|%s.%s| == %d", v, destructor(owner, f.name), n))
		}
	}
	return out
}

// noteGlobalInit remembers which package-level variables cannot be nil.
// `var ErrX = errors.New(...)` is how every Gno package declares its
// errors, and a model that lets ErrX be nil makes "returned an error" and
// "returned nil" the same path -- which is exactly the distinction the
// contracts of such a package are about.
func (t *translator) noteGlobalInit(vd *gnolang.ValueDecl) {
	t.refuseMissing(vd)
	for i, name := range vd.NameExprs {
		if i >= len(vd.Values) {
			continue
		}
		call, ok := vd.Values[i].(*gnolang.CallExpr)
		if !ok {
			continue
		}
		sel, ok := call.Func.(*gnolang.SelectorExpr)
		if !ok || string(sel.Sel) != "New" || !t.isStdErrorsNew(sel, call) {
			continue
		}
		t.notNil[string(name.Name)] = true
	}
}

// refuseMissing reports a package variable whose initial value uses a package
// no root holds: what the variable starts as, and who owns it, is unknown.
func (t *translator) refuseMissing(vd *gnolang.ValueDecl) {
	for _, v := range vd.Values {
		gnolang.Transcribe(v, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if x, ok := n.(*gnolang.SelectorExpr); ok && stage == gnolang.TRANS_ENTER {
				if path := t.ti.missingImport(x.X.GetSpan()); path != "" {
					t.errorf(x.GetSpan(), "import %s not found: there is no declaration of %s to start a package variable from", path, x.Sel)
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
}

// isStdErrorsNew is whether errors.New here is the standard library's, by
// what the name resolves to: a local package imported as `errors` is not (A181).
func (t *translator) isStdErrorsNew(sel *gnolang.SelectorExpr, call *gnolang.CallExpr) bool {
	if pn, ok := t.ti.objectAt(sel.X.GetSpan()).(*types.PkgName); ok {
		return pn.Imported().Path() == "errors"
	}
	for _, sp := range []gnolang.Span{sel.GetSpan(), call.GetSpan(), sel.X.GetSpan()} {
		if fn := t.ti.externFuncAt(sp, "New"); fn != nil && fn.Pkg() != nil {
			return fn.Pkg().Path() == "errors"
		}
	}
	return false
}

// findFlatLabels records the labels a `goto` may use: those whose statement
// sits outside every loop, in a function where no `goto` to them sits inside
// one either. Viper rejects a jump into a loop, and a jump out of one would
// leave its invariant unaccounted for, so both ends have to be flat.
func (t *translator) findFlatLabels(body gnolang.Body) {
	t.labelsUsed, t.labelAt = map[string]bool{}, map[string]int{}
	flat, nested := map[string]bool{}, map[string]bool{}
	var walk func(stmts []gnolang.Stmt, inLoop bool)
	walk = func(stmts []gnolang.Stmt, inLoop bool) {
		for _, s := range stmts {
			if l := string(s.GetLabel()); l != "" {
				if inLoop {
					nested[l] = true
				} else {
					flat[l] = true
				}
			}
			if br, ok := s.(*gnolang.BranchStmt); ok && br.Op == gnolang.GOTO && br.Label != "" && inLoop {
				nested[string(br.Label)] = true
			}
			switch x := s.(type) {
			case *gnolang.IfStmt:
				walk(x.Then.Body, inLoop)
				walk(x.Else.Body, inLoop)
			case *gnolang.ForStmt:
				walk(x.Body, true)
			case *gnolang.RangeStmt:
				walk(x.Body, true)
			case *gnolang.SwitchStmt:
				for i := range x.Clauses {
					walk(x.Clauses[i].Body, inLoop)
				}
			case *gnolang.BlockStmt:
				walk(x.Body, inLoop)
			default:
				unlisted(s, kLoops|kBranches) // only what holds more lines
			}
		}
	}
	walk(body, false)
	for l := range flat {
		if !nested[l] {
			t.labelsUsed[l] = true
		}
	}
}

// whyNotLabelled says which of the two reasons a labelled branch was
// refused, because "unsupported" alone sends the reader looking for a
// feature rather than at their loop.
func (t *translator) whyNotLabelled(x *gnolang.BranchStmt) string {
	if x.Op != gnolang.GOTO {
		return ""
	}
	return ": the label or the jump is inside a loop, and Viper has no jump across one"
}

// hoistDecls lifts every `var` to the top of the method. Viper's locals are
// block-scoped and Gno's flattened blocks are not: a name declared in one
// arm of an if/else chain is used in the next, because the translator gives
// one Viper name to what Gno scoped separately. A name declared twice keeps
// its first type, which is what t.declare already decided.
func hoistDecls(body string) (string, string) {
	var decls, rest []string
	seen := map[string]string{}
	conflict := ""
	for _, line := range strings.Split(body, "\n") {
		name, typ, ok := declaredName(line)
		if !ok {
			rest = append(rest, line)
			continue
		}
		if was, taken := seen[name]; taken {
			// Two sibling Gno scopes, one Viper name, two types. Keeping
			// the first would send the second block's values to a variable
			// that cannot hold them, and a wrong type is worse than a
			// function this cannot translate.
			if was != typ && conflict == "" {
				conflict = fmt.Sprintf("%s is declared as both %s and %s; Viper has one scope per method, so the two cannot share a name", name, was, typ)
			}
			continue
		}
		seen[name] = typ
		decls = append(decls, "  "+strings.TrimLeft(line, " \t"))
	}
	if len(decls) == 0 {
		return body, conflict
	}
	return strings.Join(decls, "\n") + "\n" + strings.Join(rest, "\n"), conflict
}

// declaredName reads the name out of a `var x: T` line, and says no for
// anything else -- including a `var` inside a quantifier, which is not a
// statement and never starts a line of its own here.
func declaredName(line string) (name, typ string, ok bool) {
	rest, ok := strings.CutPrefix(strings.TrimLeft(line, " \t"), "var ")
	if !ok {
		return "", "", false
	}
	name, typ, ok = strings.Cut(rest, ": ")
	if !ok || name == "" || strings.ContainsAny(name, " \t,()") {
		return "", "", false
	}
	return name, strings.TrimSpace(typ), true
}

// recvName names the receiver. Gno lets a method ignore it -- `func
// (EvilMutator) Run()` -- and Viper has no anonymous parameter, so it gets
// one the body cannot refer to because the source never named it.
func recvName(fd *gnolang.FuncDecl) string {
	if n := string(fd.Recv.Name); n != "" && n != "_" {
		return ident(n)
	}
	used := map[string]bool{}
	for _, f := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		if f.Name != "" && f.Name != "_" {
			used[ident(string(f.Name))] = true
		}
	}
	if fd.Body != nil {
		gnolang.Transcribe(&gnolang.BlockStmt{Body: fd.Body}, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage == gnolang.TRANS_ENTER {
				if ne, ok := n.(*gnolang.NameExpr); ok && ne.Name != "" && ne.Name != "_" {
					used[ident(string(ne.Name))] = true
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	cand := "recv"
	for k := 2; used[cand]; k++ {
		cand = fmt.Sprintf("recv_%d", k)
	}
	return cand
}

// intPreludeMark is where intPrelude goes once the rows the program uses are known.
const intPreludeMark = "// <sized integer rows>\n"

// intPrelude declares, per sized integer row the program uses, its range
// and the VM's wrap. Viper's % is Euclidean, so a signed row is shifted
// into [0, 2^n) before the modulus and back after.
func intPrelude(program string) string {
	var b strings.Builder
	for _, w := range intWidths {
		if !strings.Contains(program, w+"(") {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("\n// Sized integers: the VM wraps on overflow, and so does this model.\n")
		}
		lo, hi := widthBounds(w)
		m := new(big.Int).Add(new(big.Int).Sub(hi, lo), big.NewInt(1))
		fmt.Fprintf(&b, "function in%s(a: Int): Bool { %s <= a && a <= %s }\n", w, lo, hi)
		if !strings.Contains(program, "wrap"+w+"(") {
			continue
		}
		if w[0] == 'U' {
			fmt.Fprintf(&b, "function wrap%s(a: Int): Int\n  ensures in%s(result)\n{ in%s(a) ? a : a %% %s }\n", w, w, w, m)
		} else {
			fmt.Fprintf(&b, "function wrap%s(a: Int): Int\n  ensures in%s(result)\n{ in%s(a) ? a : (a + %s) %% %s - %s }\n",
				w, w, w, new(big.Int).Neg(lo), m, new(big.Int).Neg(lo))
		}
	}
	return b.String()
}

// declaredIn names what a literal declares: its parameters and every
// variable its body defines, at any depth.
func declaredIn(x *gnolang.FuncLitExpr) map[string]bool {
	out := map[string]bool{}
	for _, p := range x.Type.Params {
		out[string(p.Name)] = true
	}
	note := func(e gnolang.Expr) {
		if n, ok := e.(*gnolang.NameExpr); ok {
			out[string(n.Name)] = true
		}
	}
	gnolang.Transcribe(x, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch st := n.(type) {
		case *gnolang.AssignStmt:
			if st.Op == gnolang.DEFINE {
				for _, l := range st.Lhs {
					note(l)
				}
			}
		case *gnolang.RangeStmt:
			if st.Op == gnolang.DEFINE {
				note(st.Key)
				note(st.Value)
			}
		case *gnolang.ValueDecl:
			for i := range st.NameExprs {
				out[string(st.NameExprs[i].Name)] = true
			}
		case *gnolang.SwitchStmt: // its name becomes a temporary in each case
		case *gnolang.FuncLitExpr: // one inside keeps its parameters to itself
		default:
			unlisted(n, kBinds) // only what declares a name
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return out
}

// nameTypeIn is the Go type of a name some occurrence in the literal has.
func nameTypeIn(t *translator, x *gnolang.FuncLitExpr, name string) types.Type {
	var typ types.Type
	gnolang.Transcribe(x, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if ne, ok := n.(*gnolang.NameExpr); ok && typ == nil && string(ne.Name) == name {
			typ = t.ti.at(ne.GetSpan())
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return typ
}

// renameLitShadows renames a literal's own declaration of a name visible
// where the literal is written, so the flat capture scan cannot take an
// inner `n := 5` for the literal's and miss the outer n it also writes.
func (t *translator) renameLitShadows(fd *gnolang.FuncDecl) {
	if fd.Body == nil {
		return
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		lit, ok := n.(*gnolang.FuncLitExpr)
		if !ok || stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		outer := declaredBefore(fd, lit)
		for _, f := range append(append(gnolang.FieldTypeExprs{}, lit.Type.Params...), lit.Type.Results...) {
			delete(outer, f.Name) // the literal's own parameter hides it
		}
		// The outer names stand as parameters of a body one block down, so
		// a declaration at the literal's top level is a new variable too.
		pseudo := &gnolang.FuncDecl{Body: []gnolang.Stmt{&gnolang.BlockStmt{Body: lit.Body}}}
		for name := range outer {
			pseudo.Type.Params = append(pseudo.Type.Params, gnolang.FieldTypeExpr{NameExpr: gnolang.NameExpr{Name: name}})
		}
		t.renameAvoid = allNames(fd)
		t.renameParamShadows(pseudo)
		t.renameAvoid = nil
		return n, gnolang.TRANS_CONTINUE
	})
}

// declaredBefore names what fd declares outside lit and before it: an
// over-approximation of what is in scope where lit is written.
func declaredBefore(fd *gnolang.FuncDecl, lit *gnolang.FuncLitExpr) map[gnolang.Name]bool {
	at := lit.GetSpan().Pos
	before := func(p gnolang.Pos) bool {
		return p.Line < at.Line || (p.Line == at.Line && p.Column < at.Column)
	}
	out := map[gnolang.Name]bool{}
	if fd.IsMethod {
		out[fd.Recv.Name] = true
	}
	for _, f := range append(append(gnolang.FieldTypeExprs{}, fd.Type.Params...), fd.Type.Results...) {
		out[f.Name] = true
	}
	note := func(e gnolang.Expr) {
		if ne, ok := e.(*gnolang.NameExpr); ok && ne != nil && before(ne.GetSpan().Pos) {
			out[ne.Name] = true
		}
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			if x == lit {
				return n, gnolang.TRANS_SKIP
			}
			if before(x.GetSpan().Pos) {
				for _, f := range append(append(gnolang.FieldTypeExprs{}, x.Type.Params...), x.Type.Results...) {
					out[f.Name] = true
				}
			}
		case *gnolang.AssignStmt:
			if x.Op == gnolang.DEFINE {
				for _, l := range x.Lhs {
					note(l)
				}
			}
		case *gnolang.RangeStmt:
			if x.Op == gnolang.DEFINE {
				note(x.Key)
				note(x.Value)
			}
		case *gnolang.ValueDecl:
			for i := range x.NameExprs {
				note(&x.NameExprs[i])
			}
		case *gnolang.SwitchStmt:
			if before(x.GetSpan().Pos) {
				out[x.VarName] = true
			}
		case *gnolang.FuncDecl: // fd itself, read above
		default:
			unlisted(n, kBinds) // only what declares a name
		}
		return n, gnolang.TRANS_CONTINUE
	})
	delete(out, "")
	delete(out, "_")
	return out
}

// localType is the Viper type of the variable a Gno name reads here. Types
// are recorded under the Gno name, not the mangled one (`field` -> field_g).
func (t *translator) localType(name string) string {
	if local, ok := t.rename[name]; ok {
		return t.types[local]
	}
	if typ := t.types[ident(name)]; typ != "" {
		return typ
	}
	return t.types[name]
}

// namedClosure is a package function's value: a fresh tag and an empty
// environment. What it owes the slot it enters is its fit, not this.
func (t *translator) namedClosure(pre *[]string, indent string) string {
	t.litCount++
	tag := t.litCount
	t.envTags = append(t.envTags, tag)
	obj := t.fresh("Ref")
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Ref", indent, obj),
		fmt.Sprintf("%s%s := closure(%d)", indent, obj, tag),
		fmt.Sprintf("%sfold ClosureEnv(%s)", indent, obj))
	return obj
}

// envParam is the function value's own parameter in every generated
// method and ClosureEnv; ident mangles a Gno name equal to it.
const envParam = "fval"

// genesisAttr marks a package initGenesis has already rewritten.
const genesisAttr gnolang.GnoAttribute = "gnoprove:genesis"

// genesisQuietAttr marks a package whose initializers write no package state,
// so a variable declared without a value is still zero when init runs.
const genesisQuietAttr gnolang.GnoAttribute = "gnoprove:genesisQuiet"

// initGenesis makes package initialization one method when a realm
// invariant is stated: the initializers of the globals it names run at the
// head of the only init (synthesized when there is none), whose exit owes it.
// Anything not modelled here starts unknown: more than one init, an
// initializer calling package code, a global declared in another file.
func initGenesis(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex, drop map[string]bool) {
	if len(files) == 0 || files[0].HasAttribute(genesisAttr) {
		return
	}
	files[0].SetAttribute(genesisAttr, true)
	invAt, invs := -1, []string(nil)
	for i, lines := range srcs {
		for _, line := range lines {
			rest, ok := strings.CutPrefix(line, "// @")
			if !ok {
				continue
			}
			clause, ok := strings.CutPrefix(strings.TrimSpace(rest), "invariant ")
			if ok && typeInvRe.FindStringSubmatch(strings.TrimSpace(clause)) == nil {
				invs = append(invs, clause)
				if invAt < 0 {
					invAt = i
				}
			}
		}
	}
	for _, clause := range sidecarInvariants() {
		if drop[clause] {
			continue
		}
		invs = append(invs, clause)
		if invAt < 0 {
			invAt = 0
		}
	}
	if invAt < 0 {
		return
	}
	var init *gnolang.FuncDecl
	initAt, inits := invAt, 0
	pkgFuncs := map[gnolang.Name]bool{}
	for i, fn := range files {
		for _, d := range fn.Decls {
			if fd, ok := d.(*gnolang.FuncDecl); ok && !fd.IsMethod {
				pkgFuncs[fd.Name] = true
				if fd.Name == "init" {
					init, initAt, inits = fd, i, inits+1
				}
			}
		}
	}
	inl, quiet := inlineFuncs(files, tis), true
	for i, fn := range files {
		for _, d := range fn.Decls {
			if vd, ok := d.(*gnolang.ValueDecl); ok && !vd.Const {
				for _, v := range vd.Values {
					quiet = quiet && effectFree(v, pkgFuncs, tis[i], false, inl)
				}
			}
		}
	}
	if quiet {
		files[0].SetAttribute(genesisQuietAttr, true)
	}
	if inits > 1 {
		return
	}
	read := readAll(invs)
	named := func(n gnolang.Name) bool { return namesAny(read, string(n)) }
	if init == nil {
		// If a single file declares the invariant-named package var(s), place
		// the synthetic init in that file so genesisAssigns translates their
		// initializers with that file's typeIndex.
		varFile, varFiles := -1, 0
		for i, fn := range files {
			hasNamedVar := false
			for _, d := range fn.Decls {
				if vd, ok := d.(*gnolang.ValueDecl); ok && !vd.Const {
					if slices.ContainsFunc(vd.NameExprs, func(n gnolang.NameExpr) bool { return named(n.Name) }) {
						hasNamedVar = true
						break
					}
				}
			}
			if hasNamedVar {
				varFile = i
				varFiles++
			}
		}
		if varFiles == 1 {
			initAt = varFile
		}
		// Line 1: no contract sits above it.
		init = &gnolang.FuncDecl{NameExpr: gnolang.NameExpr{Name: "init"}}
		init.Span = gnolang.Span{Pos: gnolang.Pos{Line: 1, Column: 1}, End: gnolang.Pos{Line: 1, Column: 1}}
		init.SetAttribute(genesisAttr, true) // a body, even when empty
		files[initAt].Decls = append(files[initAt].Decls, init)
	}
	if !quiet { // init still owes the invariant, from an unknown start
		return
	}
	var starts []genesisStart
	var trees, zeros, assigned []string
	objSpec := ""
	for _, lines := range srcs {
		for _, line := range lines {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @"); ok {
				objSpec += rest + "\n"
			}
		}
	}
	if !strings.Contains(objSpec, `use "avl/objects"`) {
		objSpec = ""
	}
	for i, fn := range files {
		for _, d := range fn.Decls {
			vd, ok := d.(*gnolang.ValueDecl)
			if !ok || vd.Const {
				continue
			}
			if i != initAt || !slices.ContainsFunc(vd.NameExprs, func(n gnolang.NameExpr) bool { return named(n.Name) }) {
				continue
			}
			if n, ok := emptyTreeDecl(vd, tis[i], objSpec); ok {
				trees = append(trees, n)
				continue
			}
			if zeroForeignStruct(vd, tis[i]) {
				zeros = append(zeros, string(vd.NameExprs[0].Name))
				continue // its fields are the other package's: it starts unknown
			}
			if slices.ContainsFunc(vd.Values, func(v gnolang.Expr) bool { return callsOtherFile(v, inl, i) }) {
				return
			}
			if len(vd.Values) > 0 {
				inlined := *vd
				inlined.Values = nil
				for _, v := range vd.Values {
					inlined.Values = append(inlined.Values, inlineCalls(v, inl, i, tis[i]))
				}
				vd = &inlined
			}
			starts = append(starts, genesisStarts(vd, tis[i])...)
			for i, n := range vd.NameExprs {
				if i < len(vd.Values) {
					if _, call := vd.Values[i].(*gnolang.CallExpr); call {
						assigned = append(assigned, string(n.Name))
					}
				}
			}
		}
	}
	head, ok := dependencyOrder(starts)
	if !ok {
		return
	}
	init.Body = append(head, init.Body...)
	init.SetAttribute(genesisTreesAttr, trees)
	init.SetAttribute(genesisZerosAttr, zeros)
	init.SetAttribute(genesisAssignedAttr, assigned)
}

// genesisAssignedAttr: the globals init assigns from a call's result.
const genesisAssignedAttr gnolang.GnoAttribute = "gnoprove:genesisAssigned"

// genesisZerosAttr: the globals declared as a foreign struct's zero value.
const genesisZerosAttr gnolang.GnoAttribute = "gnoprove:genesisZeros"

// zeroForeignStruct: vd declares one variable as `T{}` for a struct type
// another package declares. Its fields are opaque here, so assigning it
// models nothing; it starts unknown, and a predicate on it is a premise.
func zeroForeignStruct(vd *gnolang.ValueDecl, ti *typeIndex) bool {
	if len(vd.NameExprs) != 1 || len(vd.Values) != 1 || ti == nil || ti.pkg == nil {
		return false
	}
	lit, ok := vd.Values[0].(*gnolang.CompositeLitExpr)
	if !ok || len(lit.Elts) != 0 {
		return false
	}
	v, ok := ti.pkg.Scope().Lookup(string(vd.NameExprs[0].Name)).(*types.Var)
	if !ok {
		return false
	}
	n, ok := types.Unalias(v.Type()).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg() == ti.pkg {
		return false
	}
	_, isStruct := n.Underlying().(*types.Struct)
	return isStruct
}

// crossingLit reports whether x is a Gno 0.9 crossing function literal whose
// first parameter has type `realm` (`func(cur realm, ...)`, `func(_ realm, ...)`,
// or `func(r realm, ...)`): every call of it is an entry, as a door back in is.
func (t *translator) crossingLit(x *gnolang.FuncLitExpr) bool {
	ps := x.Type.Params
	if len(ps) == 0 || ps[0].Type == nil {
		return false
	}
	if t.ti != nil {
		if typ := t.ti.at(ps[0].Type.GetSpan()); typ != nil {
			return isRealmType(typ)
		}
	}
	n, ok := ps[0].Type.(*gnolang.NameExpr)
	return ok && n.Name == "realm"
}

// genesisTreesAttr: the objects trees that start empty, on the init.
const genesisTreesAttr gnolang.GnoAttribute = "gnoprove:genesisTrees"

// emptyTreeDecl: vd declares one objects tree as the zero avl.Tree or as
// avl.NewTree(), so it starts holding no key; init inhales that instead of
// assigning it, which would make the tree's location a written one.
func emptyTreeDecl(vd *gnolang.ValueDecl, ti *typeIndex, objSpec string) (string, bool) {
	if objSpec == "" || len(vd.NameExprs) != 1 || ti == nil || ti.pkg == nil {
		return "", false
	}
	name := string(vd.NameExprs[0].Name)
	v, ok := ti.pkg.Scope().Lookup(name).(*types.Var)
	if !ok || !isAvlTree(v.Type()) || !(&translator{}).namesObjectTree(objSpec, name) {
		return "", false
	}
	if len(vd.Values) == 0 {
		_, ptr := v.Type().(*types.Pointer) // a nil *avl.Tree is no tree
		return name, !ptr
	}
	call, ok := vd.Values[0].(*gnolang.CallExpr)
	if !ok || len(call.Args) != 0 {
		return "", false
	}
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || sel.Sel != "NewTree" {
		return name, false
	}
	pn, ok := ti.objectAt(sel.X.GetSpan()).(*types.PkgName)
	return name, ok && avlPathRe.MatchString(pn.Imported().Path())
}

// genesisStart is one starting assignment: the names it sets and its value.
type genesisStart struct {
	names  []gnolang.Name
	values gnolang.Exprs
	stmts  []gnolang.Stmt
}

// genesisStarts splits `var a, b = x, y` into one start a name, as the VM does.
func genesisStarts(vd *gnolang.ValueDecl, ti *typeIndex) []genesisStart {
	var out []genesisStart
	add := func(names gnolang.NameExprs, values gnolang.Exprs) {
		one := *vd
		one.NameExprs, one.Values = names, values
		s := genesisStart{values: values, stmts: genesisAssigns(&one, ti)}
		for _, n := range names {
			s.names = append(s.names, n.Name)
		}
		out = append(out, s)
	}
	if len(vd.Values) != 0 && len(vd.Values) != len(vd.NameExprs) {
		add(vd.NameExprs, vd.Values)
		return out
	}
	for i := range vd.NameExprs {
		add(vd.NameExprs[i:i+1], vd.Values[min(i, len(vd.Values)):min(i+1, len(vd.Values))])
	}
	return out
}

// dependencyOrder puts each start after those of the variables it names, the
// order the VM runs them in. Names are compared by spelling, which can only
// ask for more order; false when that goes round in a circle.
func dependencyOrder(starts []genesisStart) ([]gnolang.Stmt, bool) {
	at := map[gnolang.Name]int{}
	for i, s := range starts {
		for _, n := range s.names {
			at[n] = i
		}
	}
	var out []gnolang.Stmt
	state := make([]int, len(starts)) // 0 new, 1 on the way, 2 done
	var visit func(i int) bool
	visit = func(i int) bool {
		if state[i] != 0 {
			return state[i] == 2
		}
		state[i] = 1
		ok := true
		for _, v := range starts[i].values {
			gnolang.Transcribe(cloneExpr(v), func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				if x, is := n.(*gnolang.NameExpr); is && stage == gnolang.TRANS_ENTER {
					if j, known := at[x.Name]; known && j != i {
						ok = visit(j) && ok
					}
				}
				return n, gnolang.TRANS_CONTINUE
			})
		}
		state[i] = 2
		out = append(out, starts[i].stmts...)
		return ok
	}
	for i := range starts {
		if !visit(i) {
			return nil, false
		}
	}
	return out, true
}

// genesisAssigns is vd as assignments: its values, or the zero value of a
// name of integer, bool, string, pointer or slice type declared without one.
func genesisAssigns(vd *gnolang.ValueDecl, ti *typeIndex) []gnolang.Stmt {
	lhs := func(n gnolang.NameExpr) gnolang.Expr {
		c := &gnolang.NameExpr{Name: n.Name}
		c.Span = n.GetSpan()
		return c
	}
	// The statements keep a zero span: at the declaration's line they would
	// read the `// @` lines above it as ghost statements.
	var out []gnolang.Stmt
	if len(vd.Values) > 0 {
		as := &gnolang.AssignStmt{Op: gnolang.ASSIGN, Rhs: vd.Values}
		for _, n := range vd.NameExprs {
			as.Lhs = append(as.Lhs, lhs(n))
		}
		return append(out, as)
	}
	for _, n := range vd.NameExprs {
		var zero gnolang.Expr
		if ti == nil || ti.pkg == nil {
			continue
		}
		v, ok := ti.pkg.Scope().Lookup(string(n.Name)).(*types.Var)
		if !ok {
			continue
		}
		typ := v.Type()
		switch u := types.Unalias(typ).Underlying().(type) {
		case *types.Basic:
			switch {
			case u.Info()&types.IsInteger != 0:
				zero = &gnolang.BasicLitExpr{Kind: gnolang.INT, Value: "0"}
			case u.Info()&types.IsBoolean != 0:
				zero = &gnolang.NameExpr{Name: "false"}
			case u.Info()&types.IsString != 0:
				zero = &gnolang.BasicLitExpr{Kind: gnolang.STRING, Value: `""`}
			}
		case *types.Pointer:
			zero = &gnolang.NameExpr{Name: "nil"}
		case *types.Slice:
			// []T(nil): the empty header `var x []T` gets in a body.
			if vd.Type != nil {
				c := &gnolang.CallExpr{Func: vd.Type, Args: []gnolang.Expr{&gnolang.NameExpr{Name: "nil"}}}
				c.Span = vd.Type.GetSpan()
				zero = c
			}
		}
		if zero == nil {
			continue
		}
		as := &gnolang.AssignStmt{Op: gnolang.ASSIGN, Lhs: []gnolang.Expr{lhs(n)}, Rhs: []gnolang.Expr{zero}}
		out = append(out, as)
	}
	return out
}

// pureBuiltins are the builtins that write nothing.
var pureBuiltins = map[gnolang.Name]bool{"len": true, "cap": true, "make": true, "new": true,
	"min": true, "max": true, "complex": true, "real": true, "imag": true}

// effectFree: evaluating initializer e writes no package state, judged on
// its syntax alone. A call is a conversion, a pure builtin, or an imported
// function whose arguments are stateFree: no global, no package function.
func effectFree(e gnolang.Expr, pkgFuncs map[gnolang.Name]bool, ti *typeIndex, stateFree bool, inl inlineSet) bool {
	ok := func(x gnolang.Expr) bool { return x == nil || effectFree(x, pkgFuncs, ti, stateFree, inl) }
	switch x := e.(type) {
	case *gnolang.BasicLitExpr, *gnolang.ConstExpr:
		return true
	case *gnolang.NameExpr:
		return !stateFree || (!pkgFuncs[x.Name] && !ti.isGlobal(x.GetSpan()))
	case *gnolang.BinaryExpr:
		return ok(x.Left) && ok(x.Right)
	case *gnolang.UnaryExpr:
		return ok(x.X)
	case *gnolang.RefExpr:
		return ok(x.X)
	case *gnolang.StarExpr:
		return ok(x.X)
	case *gnolang.IndexExpr:
		return ok(x.X) && ok(x.Index)
	case *gnolang.SliceExpr:
		return ok(x.X) && ok(x.Low) && ok(x.High) && ok(x.Max)
	case *gnolang.SelectorExpr:
		return ti.isPackage(x.X.GetSpan()) || ok(x.X)
	case *gnolang.CompositeLitExpr:
		for _, kv := range x.Elts {
			if !ok(kv.Key) || !ok(kv.Value) {
				return false
			}
		}
		return true
	case *gnolang.FuncLitExpr:
		return !stateFree // a value, not run; never handed to a call
	case *gnolang.CallExpr:
		args := func(free bool) bool {
			for _, a := range x.Args {
				if !effectFree(a, pkgFuncs, ti, stateFree || free, inl) {
					return false
				}
			}
			return true
		}
		switch f := x.Func.(type) {
		case *gnolang.NameExpr:
			if pureBuiltins[f.Name] && !pkgFuncs[f.Name] && !ti.isGlobal(f.GetSpan()) || ti.denotesType(f.GetSpan()) {
				return args(false)
			}
			// A package function returning one effect-free expression that
			// calls no package code is inlined at genesis (geninline.go).
			if fn := inl.fns[f.Name]; fn != nil && pkgFuncs[f.Name] && fn.safeForArgs(x.Args) && fn.takes(x.Args, ti) && !x.Varg {
				return effectFree(fn.ret, pkgFuncs, fn.ti, stateFree, inlineSet{}) && args(false)
			}
		case *gnolang.SelectorExpr:
			if ti.isPackage(f.X.GetSpan()) {
				// An imported callee may call back through any argument whose
				// type has methods or is an interface: only basic-typed
				// arguments are known to carry no package code.
				if !ti.denotesType(f.GetSpan()) && !basicArgs(x.Args, ti) {
					return false
				}
				return args(!ti.denotesType(f.GetSpan()))
			}
		case *gnolang.ArrayTypeExpr, *gnolang.SliceTypeExpr, *gnolang.MapTypeExpr:
			return args(false)
		case *gnolang.StarExpr: // (*T)(x) converts, (*f)() runs what f points to
			return ti.denotesType(f.X.GetSpan()) && args(false)
		default:
			unlisted(f, 0) // false: the call may write package state
		}
	default:
		unlisted(x, 0) // false: it may write package state
	}
	return false
}

// basicArgs reports whether every argument has a basic (unnamed bool,
// numeric or string) type: nothing with a method set, no interface.
func basicArgs(args []gnolang.Expr, ti *typeIndex) bool {
	for _, a := range args {
		if _, ok := ti.at(a.GetSpan()).(*types.Basic); !ok {
			return false
		}
	}
	return true
}

// litAppendsTo reports whether the function literal x calls `append(name, ...)`
// on a captured variable `name`.
func (ti *typeIndex) litAppendsTo(x *gnolang.FuncLitExpr, name string) bool {
	found := false
	gnolang.Transcribe(x, func(_ []gnolang.Node, _ gnolang.TransField, _ int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if found || stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		// Do not descend into nested function literals.
		if fl, ok := n.(*gnolang.FuncLitExpr); ok && fl != x {
			return n, gnolang.TRANS_SKIP
		}
		if call, ok := n.(*gnolang.CallExpr); ok && len(call.Args) >= 1 {
			if ti.builtin(call.Func) == "append" {
				found = found || ti.heldName(call.Args[0]) == name
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}
