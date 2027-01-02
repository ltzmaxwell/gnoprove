package main

import (
	"fmt"
	"github.com/gnolang/gno/gnovm/pkg/gnolang"
	"go/types"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const slotReentry = "slot_reentry"

// fnvalueArgLocs is what an opaque call through a function value may write
// through its arguments: each Ref (or slice/map) argument's reachable cells,
// which the handler receives and may change.
func (t *translator) fnvalueArgLocs(name string, call *gnolang.CallExpr) ([]string, []capRef) {
	if !strings.HasPrefix(name, "fnvalue_") {
		return nil, nil
	}
	t.reachSpan = call.GetSpan()
	t.resetIfaceSteps()
	sig, ok := nonNil(t.ti.at(call.Func.GetSpan())).(*types.Signature)
	if !ok {
		return nil, nil
	}
	args := t.callArgs[call]
	unboxed := t.argExprs[call]
	var out []string
	var caps []capRef
	for i := 0; i < sig.Params().Len() && i+1 < len(args); i++ {
		typ := sig.Params().At(i).Type()
		expr := args[i+1]
		if _, isIface := nonNil(typ).(*types.Interface); isIface && i < len(call.Args) {
			at := t.ti.at(call.Args[i].GetSpan())
			if at != nil && !types.IsInterface(nonNil(at)) {
				if i+1 < len(unboxed) {
					expr = unboxed[i+1]
				}
				typ = at
			} else if t.ifaceRefuses(typ) {
				if i+1 < len(unboxed) {
					expr = unboxed[i+1]
				}
				if at != nil {
					typ = at
				}
			}
		}
		out = t.reachOf(out, expr, typ, nil, &caps, false)
	}
	return slices.DeleteFunc(out, func(l string) bool { return l == "" }), caps
}

// foreignArgLocs is what a contract-less foreign call may write through its
// arguments: the same reachable cells, with the receiver (if any) first. The
// full signature (receiver included) comes from the callee's declaration, not
// the method-value type of the call expression, which binds the receiver away.
func (t *translator) foreignArgLocs(call *gnolang.CallExpr, foreign bool) ([]string, []capRef) {
	t.reachSpan = call.GetSpan()
	t.resetIfaceSteps()
	var fn *types.Func
	switch f := call.Func.(type) {
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(f.X.GetSpan()) {
			fn = t.ti.externFuncAt(f.GetSpan(), string(f.Sel))
		} else {
			fn = t.ti.methodOf(f.GetSpan(), string(f.Sel))
		}
	case *gnolang.NameExpr:
		fn = t.ti.externFuncAt(f.GetSpan(), string(f.Name))
	default:
		unlisted(call.Func, kAny) // callTarget refuses a call of anything else
	}
	// A boxed struct value's reference field is read through a pure unbox with
	// no permission cell to guard: a foreign call through it cannot be bounded.
	refuseBoxed := func(typ types.Type) bool {
		if !foreign {
			return false
		}
		iface, ok := nonNil(typ).(*types.Interface)
		if !ok || !t.ifaceRefuses(typ) {
			return false
		}
		for _, c := range t.ifaceCandidates(iface) {
			if t.reachBlocked(c) || t.sealedType(c) {
				continue
			}
			if st, ok := nonNil(c).(*types.Struct); ok {
				for i := 0; i < st.NumFields(); i++ {
					if isReference(st.Field(i).Type()) {
						t.refuseReach(typ)
						return true
					}
				}
			}
		}
		return false
	}
	if _, isPrint := t.isPrintBuiltin(call); isPrint {
		args := t.callArgs[call]
		var out []string
		var caps []capRef
		for j, a := range call.Args {
			if j >= len(args) || !t.printArgCallsMethod(a) {
				continue
			}
			at := t.ti.at(a.GetSpan())
			if refuseBoxed(at) {
				return nil, nil
			}
			out = t.reachOf(out, args[j], at, nil, &caps, false)
		}
		return slices.DeleteFunc(out, func(l string) bool { return l == "" }), caps
	}
	if fn == nil {
		return nil, nil
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return nil, nil
	}
	args := t.callArgs[call]
	var out []string
	var caps []capRef
	i := 0
	// The receiver precedes the arguments and has the declared receiver type.
	if recv := sig.Recv(); recv != nil && i < len(args) {
		if refuseBoxed(recv.Type()) {
			return nil, nil
		}
		out = t.reachOf(out, args[i], recv.Type(), nil, &caps, false)
		i++
	}
	// f(g()) with several results: call.Args is one tuple, but each result is
	// passed by its declared parameter type, which the tuple type would hide.
	if inner, _ := t.multiArg(call); inner != nil {
		for j := 0; j < sig.Params().Len() && i < len(args); j++ {
			if refuseBoxed(sig.Params().At(j).Type()) {
				return nil, nil
			}
			out = t.reachOf(out, args[i], sig.Params().At(j).Type(), nil, &caps, false)
			i++
		}
		return slices.DeleteFunc(out, func(l string) bool { return l == "" }), caps
	}
	// Each argument's type comes from its declared parameter. A variadic
	// parameter is declared []T but the call site passes flattened T values
	// (unless it spreads a slice), so those remaining arguments take T.
	params := sig.Params()
	for j := 0; j < params.Len() && i < len(args); j++ {
		typ := params.At(j).Type()
		expr := args[i]
		// A boxed argument (any, a local interface, or a foreign interface like
		// sort.Interface whose contract mutates its argument) holds the argument's
		// concrete value: what a write through it reaches is that concrete type,
		// not the ternary box expression, so use the unboxed expression and the
		// argument's static type whenever the argument is concrete.
		if _, isIface := nonNil(typ).(*types.Interface); isIface {
			at := t.ti.at(call.Args[j].GetSpan())
			if at != nil && !types.IsInterface(nonNil(at)) {
				if ae := t.argExprs[call]; i < len(ae) {
					expr = ae[i]
				}
				typ = at
			} else if t.ifaceRefuses(typ) {
				if ae := t.argExprs[call]; i < len(ae) {
					expr = ae[i]
				}
				if at != nil {
					typ = at
				}
			}
		}
		if sig.Variadic() && j == params.Len()-1 {
			if call.Varg {
				if refuseBoxed(typ) {
					return nil, nil
				}
				out = t.reachOf(out, expr, typ, nil, &caps, false)
				i++
				continue
			}
			elem := typ
			if sl, ok := typ.(*types.Slice); ok {
				elem = sl.Elem()
			}
			// Flattened variadic args take the ELEMENT type. An interface
			// element boxes each concrete value, so unbox it per argument
			// exactly as the non-variadic loop does (att_var1 ...any); a
			// foreign named interface is opaque, so it stays un-unboxed.
			first := params.Len() - 1
			for k := 0; k < len(call.Args)-first && i < len(args); k++ {
				etyp, eexpr := elem, args[i]
				if _, isIface := nonNil(etyp).(*types.Interface); isIface && t.ifaceRefuses(etyp) {
					if ae := t.argExprs[call]; i < len(ae) {
						eexpr = ae[i]
					}
					if at := t.ti.at(call.Args[first+k].GetSpan()); at != nil {
						etyp = at
					}
				}
				out = t.reachOf(out, eexpr, etyp, nil, &caps, false)
				i++
			}
			continue
		}
		if refuseBoxed(typ) {
			return nil, nil
		}
		out = t.reachOf(out, expr, typ, nil, &caps, false)
		i++
	}
	return slices.DeleteFunc(out, func(l string) bool { return l == "" }), caps
}

// capRef captures a reference that is both forgotten and read through for a
// deeper reach: the deeper locs read through tmp (the pre-havoc value) so
// forgetting the reference does not re-aim them at an arbitrary new target.
type capRef struct {
	ref   string // the reference expression, e.g. w.h_W_S
	tmp   string // a fresh local holding its value before the havoc
	typ   string // the Viper type of tmp, e.g. "Ref" or "Seq[Ref]"
	val   bool   // true: a pure value, always readable; skip the perm() guard
	guard string // the heap cell a pure value is read through, if any
}

// cap returns the expression a deeper reach reads through: ref unchanged when
// caps is nil (no capture wanted), else a fresh local the caller must assign
// ref into before the havoc.
func (t *translator) cap(ref string, caps *[]capRef) string {
	return t.capTyped(ref, "Ref", caps)
}

// capTyped is cap for a value whose Viper type is not Ref (an array's Seq).
func (t *translator) capTyped(ref, typ string, caps *[]capRef) string {
	if caps == nil {
		return ref
	}
	tmp := t.fresh(typ)
	*caps = append(*caps, capRef{ref, tmp, typ, false, ""})
	return tmp
}

// capValue captures a pure ADT value (a struct value's reference field). A
// value read through a heap field needs that cell's permission first (T223).
func (t *translator) capValue(ref string, caps *[]capRef) string {
	if caps == nil {
		return ref
	}
	tmp := t.fresh("Ref")
	guard := ""
	if i := strings.LastIndexByte(ref, '.'); i > 0 {
		if parent := ref[:i]; strings.Contains(parent, ".") && !strings.ContainsAny(parent, "()") &&
			!strings.Contains(parent, "_v_") {
			guard = parent
		}
	}
	*caps = append(*caps, capRef{ref, tmp, "Ref", true, guard})
	return tmp
}

// emitCaps writes the capture assignments `tmp := ref` before a havoc, so a
// deeper reach reads the pre-havoc reference value. The read is guarded on
// holding ref, so an unheld reference captures null and its reach is vacuous.
func emitCaps(pre *[]string, indent string, caps []capRef) {
	for _, c := range caps {
		if c.val && c.guard == "" {
			*pre = append(*pre,
				indent+"var "+c.tmp+": "+c.typ,
				indent+c.tmp+" := "+c.ref)
			continue
		}
		cell := c.guard
		if cell == "" {
			cell = c.ref
		}
		empty := "null"
		if strings.HasPrefix(c.typ, "Seq[") {
			empty = c.typ + "()"
		}
		*pre = append(*pre,
			indent+"var "+c.tmp+": "+c.typ,
			indent+"if (perm("+cell+") > none) {",
			indent+"  "+c.tmp+" := "+c.ref,
			indent+"} else {",
			indent+"  "+c.tmp+" := "+empty,
			indent+"}")
	}
}

// reachBlocked reports whether a write through an argument of type typ reaches
// nothing this model owns: a realm value is an identity marker in any mode (in
// frame mode `chain/runtime`.Realm is the same value), and an opaque imported
// object's fields belong to its own package.
func (t *translator) reachBlocked(typ types.Type) bool {
	d := deref(typ)
	if isRealmType(d) || t.frameMode() && isRuntimeRealmType(d) {
		return true
	}
	m := t.objModelAt(d)
	return m != nil && m.opaque
}

// refuseReach rejects the whole package: a contract-less call may write
// through an argument of type typ whose reach the model cannot bound, so the
// package is refused by name rather than the argument framed. Framing an
// unbounded reach is the unsound direction; refusing loses only completeness.
func (t *translator) refuseReach(typ types.Type) {
	name := t.typeNameOf(typ)
	if name == "" && typ != nil {
		name = typ.String()
	}
	t.errorf(t.reachSpan, "unsupported: a contract-less call may write through its %s argument, whose reach the model cannot bound", name)
}

// sealedType reports whether typ names a foreign struct this output cannot
// open: every field unexported, no declaration naming one, no special model.
// Its reach stops there, self-reference included (T235 S1).
func (t *translator) sealedType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(deref(typ))
	named, ok := typ.(*types.Named)
	if !ok || t.isLocalPkg(named.Obj().Pkg()) {
		return false
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok || t.reachBlocked(typ) {
		return false
	}
	text := ""
	if t.ti != nil {
		text = t.ti.declText
	}
	if text == "" {
		return false // no declaration text: do not guess sealed
	}
	key := t.structKeyOf(named)
	if key == "" {
		return false
	}
	// An embedded field is promoted: the package can name its cells (T235r2 A).
	// A field the body selects is likewise nameable, in any translated file.
	if t.fieldSel != nil && t.fieldSel[identityTypeString(named)] {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Embedded() || f.Exported() || strings.Contains(text, key+"_"+f.Name()) {
			return false
		}
	}
	if t.sealedSaid == nil {
		t.sealedSaid = map[string]bool{}
	}
	t.sealedSaid[identityTypeString(named)] = true
	return true
}

// hiddenField says why a rule may not read the hidden field name of the library
// type typ, or "": the promises of the library's functions say nothing of what
// they do to it, unless a shipped model of that type is about its fields.
func (t *translator) hiddenField(typ types.Type, name string) string {
	named, ok := types.Unalias(deref(typ)).(*types.Named)
	if ok && t.ti != nil && t.ti.shares != nil {
		key, all := identityTypeString(named), t.ti.shares
		if t.inModel {
			if all.modelled == nil {
				all.modelled = map[string]bool{}
			}
			all.modelled[key] = true
		}
		if all.modelled[key] {
			if t.ti.fieldReceiver == nil {
				t.ti.fieldReceiver = map[string]bool{}
			}
			t.ti.fieldReceiver[key] = true // an unpromised call may change it
			return ""
		}
	}
	return fmt.Sprintf("unsupported: %s is a hidden field of %s, which its own package may change at any call", name, types.TypeString(deref(typ), nil))
}

// refuseSealedNamed refuses a package where a call left a library object as it
// was although a rule reads its hidden fields: no earlier pass saw that rule.
func (t *translator) refuseSealedNamed(tis []*typeIndex) {
	named := fieldSelectedTypes(tis)
	for typ := range t.sealedSaid {
		if named[typ] {
			t.errorf(noSpan, "unsupported: a rule reads a hidden field of %s, which a call here may change", typ)
		}
	}
}

// ifaceRefuses reports whether a write through an interface value reaches
// heap the model cannot bound: `any`, `error` and a local interface can box a
// tracked value, so they refuse; a named interface from another package is
// opaque (its implementations live there and the caller holds no permission),
// so it reaches nothing.
func (t *translator) ifaceRefuses(typ types.Type) bool {
	named, ok := types.Unalias(typ).(*types.Named)
	return !ok || t.isLocalPkg(named.Obj().Pkg())
}

// reachOf appends to out the cells a callee may write through one argument of
// the given type held in expr, transitively: a pointer's pointee fields, a
// slice's backing elements, a map's contents, a struct value's reference
// fields, and the referent of a pointer to a non-struct. Shared by
// fnvalueArgLocs and foreignArgLocs. path holds the types seen on the chain:
// a repeat is a self-referring type, refused. caps collects captured refs.
func (t *translator) reachOf(out []string, expr string, typ types.Type, path []string, caps *[]capRef, union bool) []string {
	if t.reachBlocked(typ) || expr == "null" {
		return out // a nil literal reaches nothing
	}
	switch ty := nonNil(typ).(type) {
	case *types.Pointer:
		return append(out, t.argFieldLocs(expr, ty, path, caps, union)...)
	case *types.Slice:
		if r := t.sliceArgReach(expr, ty, path, union); r != "" {
			out = append(out, r)
		}
		if e := t.sliceArgElem(expr, ty, union); e != "" {
			out = append(out, e)
		}
		return out
	case *types.Map:
		m := t.mapField(ty)
		if m == "" {
			return out
		}
		if r := t.mapArgReach(expr, expr+"."+m, ty, path, union); r != "" {
			out = append(out, r)
		}
		return append(out, expr+"."+m)
	case *types.Struct:
		if isEmptyStruct(typ) {
			return out // empty struct has zero fields and cannot reach mutable heap
		}
		return t.structValueReach(out, expr, typ, path, caps, union)
	case *types.Array:
		// An array is copied by value, but its elements may alias the
		// caller's heap: reach through each of the fixed number. The field is
		// re-aimed, so an element ref read through the re-aimed seq would
		// point at an arbitrary target; capture the whole value first, and
		// reach the elements through it (an alias like p == a[0] survives).
		out = append(out, arrayLenPrefix+strconv.FormatInt(ty.Len(), 10)+":"+expr)
		deep := expr
		// Capture only a re-aimed heap field (a field access); a local array
		// passed by value is not re-aimed and has no readable permission, and
		// an element of an already-captured array is frozen by that capture.
		if caps != nil && !t.reachValue && strings.Contains(expr, ".") && !strings.Contains(expr, "[") {
			if vt := t.viperOf(typ); vt != "" {
				deep = t.capTyped(expr, vt, caps)
			}
		}
		for i := 0; i < int(ty.Len()); i++ {
			out = t.reachOf(out, fmt.Sprintf("%s[%d]", deep, i), ty.Elem(), path, caps, union)
		}
		return out
	case *types.Interface:
		// An interface value's static type names no cell: forget the union of
		// what every candidate implementer reaches (T223, R1-R10).
		return t.ifaceUnion(out, expr, typ, ty, path, caps)
	case *types.Basic:
		return out // a scalar value reaches nothing mutable
	case *types.Signature:
		// A function value, wherever reached, is the escape model's job
		// (mayRunLiteral, lendEnv, escapeScan): it adds no cell here (C45).
		return out
	default:
		// A channel or unresolved type reaches heap the model cannot
		// enumerate: refuse, never frame.
		t.refuseReach(typ)
		return out
	}
}

// ifaceUnion appends the reach of an interface-typed location: the union over
// every candidate implementer (T223). A repeated type on the path, or a
// candidate the walk cannot bound, refuses the function.
func (t *translator) ifaceUnion(out []string, expr string, typ types.Type, iface *types.Interface, path []string, caps *[]capRef) []string {
	key := "iface:" + identityTypeString(typ)
	if slices.Contains(path, key) {
		t.noteWide(typ)
		return out
	}
	path = append(slices.Clone(path), key)
	if t.invalidTypeAt(typ) {
		t.refuseReach(typ)
		return out
	}
	for _, cand := range t.ifaceCandidates(iface) {
		if t.invalidTypeAt(cand) {
			t.refuseReach(cand)
			continue
		}
		fn := false
		if why := t.strictBlocked(cand, map[types.Type]bool{}, &fn); why != "" {
			t.refuseReach(cand)
			continue
		}
		if t.sealedType(cand) {
			continue // a sealed implementer contributes no cell and no refusal (T235)
		}
		n := len(t.errs)
		out = t.ifaceCandidateReach(out, expr, cand, path, caps, true)
		if len(t.errs) > n {
			return out // one refusal reason is enough
		}
		if len(out) > ifaceTermsMax {
			t.refuseReach(typ) // more cells than any honest forget names
			return out
		}
	}
	return out
}

const ifaceTermsMax = 4000

// ifaceStep charges one candidate walk against the current forget's budget.
// Exceeding it refuses: a union whose expansion is this large is not bounded.
func (t *translator) ifaceStep() bool {
	if t.ti == nil {
		return true
	}
	t.ti.ifaceSteps++
	return t.ti.ifaceSteps <= 5000
}

// resetIfaceSteps starts a fresh budget for one call's or variable's reach.
func (t *translator) resetIfaceSteps() {
	if t.ti != nil {
		t.ti.ifaceSteps = 0
	}
}

// ifaceCandidates lists every type that implements iface, from the package
// scope and every recorded type, each as T and *T (T223 R2). Deterministic.
func (t *translator) ifaceCandidates(iface *types.Interface) []types.Type {
	if t.ti == nil {
		return nil
	}
	ck := identityTypeString(iface)
	if c, ok := t.ti.ifaceCands[ck]; ok {
		return c
	}
	type entry struct {
		key string
		typ types.Type
	}
	var entries []entry
	seen := map[string]bool{}
	add := func(typ types.Type) {
		if typ == nil {
			return
		}
		if _, isIface := nonNil(typ).(*types.Interface); isIface {
			return // an interface is not a concrete implementer
		}
		switch nonNil(typ).(type) {
		case *types.Tuple, *types.TypeParam, *types.Union:
			return // not a type a value can have
		case *types.Basic:
			if typ.Underlying().(*types.Basic).Info()&types.IsUntyped != 0 {
				return // an untyped constant is not a dynamic type
			}
		case *types.Pointer:
			switch e := nonNil(typ.Underlying().(*types.Pointer).Elem()).(type) {
			case *types.Tuple, *types.TypeParam, *types.Union:
				return // a pointer to something no value can have
			case *types.Basic:
				if e.Info()&types.IsUntyped != 0 {
					return
				}
			}
		}
		if !types.Implements(typ, iface) {
			return
		}
		k := identityTypeString(typ)
		if seen[k] {
			return
		}
		seen[k] = true
		entries = append(entries, entry{k, typ})
	}
	addBoth := func(typ types.Type) {
		add(typ)
		switch nonNil(typ).(type) {
		case *types.Interface:
			return // *I is the same union one cell down: do not recurse into it
		case *types.Pointer:
			return // *(*N) is a pointer to a pointer: the pointer itself is enough
		}
		add(types.NewPointer(typ))
	}
	if t.ti.pkg != nil {
		for _, name := range t.ti.pkg.Scope().Names() {
			if t.ti.builtinTypes[name] {
				continue
			}
			if tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName); ok {
				addBoth(tn.Type())
			}
		}
	}
	for _, typ := range t.ti.candidates {
		addBoth(typ)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
	out := make([]types.Type, len(entries))
	for i := range entries {
		out[i] = entries[i].typ
	}
	if t.ti.ifaceCands == nil {
		t.ti.ifaceCands = map[string][]types.Type{}
	}
	t.ti.ifaceCands[ck] = out
	return out
}

// invalidTypeAt memoizes invalidType per type: the union asks it of every
// candidate at every interface it meets (T223 R7).
func (t *translator) invalidTypeAt(typ types.Type) bool {
	if t.ti == nil {
		return invalidType(typ, map[types.Type]bool{})
	}
	if v, ok := t.ti.invalid[typ]; ok {
		return v
	}
	v := invalidType(typ, map[types.Type]bool{})
	if t.ti.invalid == nil {
		t.ti.invalid = map[types.Type]bool{}
	}
	t.ti.invalid[typ] = v
	return v
}

// ifaceCandidateReach walks one candidate the way T223 R3 says: a pointer to a
// struct like a *N variable, a struct value through its box, and a named
// slice, map or pointer as that type. Anything else refuses.
func (t *translator) ifaceCandidateReach(out []string, expr string, cand types.Type, path []string, caps *[]capRef, union bool) []string {
	if !t.ifaceStep() {
		t.refuseReach(cand)
		return out
	}
	switch u := nonNil(cand).(type) {
	case *types.Pointer:
		if _, ok := u.Elem().Underlying().(*types.Array); ok {
			t.refuseReach(cand) // a pointer to an array: no cell the model can name
			return out
		}
		if _, ok := nonNil(u.Elem()).(*types.Pointer); ok {
			t.refuseReach(cand) // **T is not a case the walk bounds
			return out
		}
		target := expr
		if _, retagged := t.retagBox(cand); retagged {
			target = fmt.Sprintf("gnoUnretag(%s)", expr)
		}
		return t.reachOf(out, target, cand, path, caps, union)
	case *types.Struct:
		adt := t.adtFor(cand)
		if adt == "" {
			t.refuseReach(cand) // no value encoding for it
			return out
		}
		name := strings.TrimSuffix(adt, "_v")
		t.boxDomain(name, adt)
		return t.structValueReach(out, "unbox_"+name+"("+expr+")", cand, path, caps, union)
	case *types.Slice, *types.Map:
		target := expr
		if _, retagged := t.retagBox(cand); retagged {
			target = fmt.Sprintf("gnoUnretag(%s)", expr)
		}
		return t.reachOf(out, target, cand, path, caps, union)
	case *types.Signature:
		return out // function values are the escape model's (C45)
	case *types.Basic:
		if u.Kind() == types.Invalid {
			t.refuseReach(cand)
		}
		return out
	default:
		t.refuseReach(cand) // a boxed array, a channel, an unresolved type
	}
	return out
}

// invalidType reports whether typ is or contains an Invalid type: an import
// the checker could not load, which no walk can bound (T223 R7).
func invalidType(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return false
	}
	seen[typ] = true
	switch x := typ.(type) {
	case *types.Alias:
		return invalidType(types.Unalias(x), seen)
	case *types.Named:
		return invalidType(x.Underlying(), seen)
	case *types.Basic:
		return x.Kind() == types.Invalid
	case *types.Pointer:
		return invalidType(x.Elem(), seen)
	case *types.Slice:
		return invalidType(x.Elem(), seen)
	case *types.Array:
		return invalidType(x.Elem(), seen)
	case *types.Chan:
		return invalidType(x.Elem(), seen)
	case *types.Map:
		return invalidType(x.Key(), seen) || invalidType(x.Elem(), seen)
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if invalidType(x.Field(i).Type(), seen) {
				return true
			}
		}
	case *types.Interface:
		for i := 0; i < x.NumMethods(); i++ {
			if invalidType(x.Method(i).Type(), seen) {
				return true
			}
		}
	case *types.Signature:
		return invalidType(x.Params(), seen) || invalidType(x.Results(), seen)
	case *types.Tuple:
		for i := 0; i < x.Len(); i++ {
			if invalidType(x.At(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// ifaceElemReach is the union reach of an interface read as a slice element,
// array element, map value or pointee: the candidate formulas conjoined, so a
// quantified forget covers every implementer (T223 R5).
func (t *translator) ifaceElemReach(expr string, typ types.Type, path []string) string {
	iface, ok := nonNil(typ).(*types.Interface)
	if !ok {
		return ""
	}
	key := "iface:" + identityTypeString(typ)
	if slices.Contains(path, key) {
		t.noteWide(typ)
		return ""
	}
	path = append(slices.Clone(path), key)
	if t.invalidTypeAt(typ) {
		t.refuseReach(typ)
		return ""
	}
	var parts []string
	for _, cand := range t.ifaceCandidates(iface) {
		if t.invalidTypeAt(cand) {
			t.refuseReach(cand)
			continue
		}
		if t.sealedType(cand) {
			continue // a sealed implementer contributes no cell and no refusal (T235)
		}
		fn := false
		n := len(t.errs)
		if why := t.strictBlocked(cand, map[types.Type]bool{}, &fn); why != "" {
			t.refuseReach(cand)
			return ""
		}
		if r := t.ifaceCandidateElemReach(expr, cand, path); r != "" {
			parts = append(parts, "("+r+")")
		}
		if len(t.errs) > n {
			return "" // one refusal reason is enough
		}
	}
	return strings.Join(parts, " && ")
}

// ifaceCandidateElemReach is ifaceCandidateReach as a permission formula (the
// nested walk used under a quantifier), not a list of locations.
func (t *translator) ifaceCandidateElemReach(expr string, cand types.Type, path []string) string {
	if !t.ifaceStep() {
		t.refuseReach(cand)
		return ""
	}
	switch u := nonNil(cand).(type) {
	case *types.Pointer:
		if _, ok := u.Elem().Underlying().(*types.Array); ok {
			t.refuseReach(cand) // a pointer to an array: no cell the model can name
			return ""
		}
		_, isStruct := u.Elem().Underlying().(*types.Struct)
		_, isNamed := types.Unalias(cand).(*types.Named)
		if isStruct || isNamed {
			if t.elemProbe {
				return t.ptrReach(expr, u, path) // what the nested probe refused on base
			}
			// Two slots may hold the same pointer, so a per-slot permission on
			// the pointee is not injective: keep the refusals, forget type-wide (T333).
			n := len(t.errs)
			t.ptrReach(expr, u, path)
			if len(t.errs) > n {
				return ""
			}
			t.noteNestedWide(cand)
			return ""
		}
		// A pointer to a pointer, slice or map: its reach reads through the
		// cell this term re-aims, so forget the candidate type-wide (T247).
		t.noteNestedWide(cand)
	case *types.Struct:
		adt := t.adtFor(cand)
		if adt == "" {
			t.refuseReach(cand)
			return ""
		}
		name := strings.TrimSuffix(adt, "_v")
		t.boxDomain(name, adt)
		return t.elemReach("unbox_"+name+"("+expr+")", cand, path)
	case *types.Slice, *types.Map:
		target := expr
		if _, retagged := t.retagBox(cand); retagged {
			target = fmt.Sprintf("gnoUnretag(%s)", expr)
		}
		return t.elemReach(target, cand, path)
	case *types.Signature:
		return ""
	case *types.Basic:
		if u.Kind() == types.Invalid {
			t.refuseReach(cand)
		}
		return ""
	default:
		t.refuseReach(cand)
	}
	return ""
}

// structValueReach is what a struct passed by value shares with the caller:
// its reference-typed fields' referents. The struct itself is copied, but a
// pointer, slice or map field's target is not, so it must be forgotten too.
func (t *translator) structValueReach(out []string, expr string, typ types.Type, path []string, caps *[]capRef, union bool) []string {
	if t.sealedType(typ) {
		return out // a sealed value's fields are not cells this file can name (T235)
	}
	key := t.structKeyOf(typ)
	if key == "" {
		return out
	}
	// A struct value's fields are pure ADT values (copied by value), so an
	// array field must never be captured with a perm()-guard: it holds no
	// permission. Mark the subtree so reachOf skips the re-aimed capture.
	old := t.reachValue
	t.reachValue = true
	defer func() { t.reachValue = old }()
	if t.fields[key] == nil {
		t.adtFor(typ)
	}
	if t.fields[key] == nil {
		return out
	}
	if slices.Contains(path, key) {
		t.noteWide(typ)
		return out
	}
	path = append(slices.Clone(path), key)
	for _, f := range t.fields[key] {
		loc := expr + "." + destructor(key, f.name)
		deep := loc
		// A reference field of a struct value is a pure ADT value, copied with
		// the struct: capture it (always readable) so a deeper reach reads the
		// pre-havoc referent after the enclosing field is re-aimed.
		if isReference(f.goTyp) {
			deep = t.capValue(loc, caps)
		}
		out = t.reachOf(out, deep, f.goTyp, path, caps, union)
	}
	return out
}

// sliceArgElem is the quantified element permission a handler holding a
// slice argument may write through: the header is copied but the backing
// array is shared, so its elements must be forgotten after an opaque call.
func (t *translator) sliceArgElem(expr string, typ types.Type, union bool) string {
	f := t.sliceElem(typ)
	if f == "" {
		return ""
	}
	if t.loopQuant == 0 && t.widePending[f] {
		return "" // the type-wide forget already takes every element cell
	}
	// A nil slice reaches nothing: the guard keeps a null header (a slice
	// field) from being read for its slice_arr/slice_off, which it has not.
	q := t.havocBound('q')
	body := fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> acc(aloc(%s.slice_arr, %s).%s))",
		q, expr, q, expr, q, q, expr, expr, expr, q, f)
	if union {
		body = "(" + sliceHeaderGuard(expr) + " ==> " + body + ")"
	} else if t.reachValue || t.reachPkgVar {
		// A slice in a struct value, or in a package variable an earlier call
		// may have re-aimed, can have no held header: then it reaches nothing
		// held. A header held in part (arr/off/len, no cap) still fails safe.
		body = sliceAnyHeaderGuard(expr) + " ==> " + body
	}
	return quantPrefix + fmt.Sprintf("(%s != null ==> %s)", expr, body)
}

// sliceHeaderGuard is the permission to the header cells a candidate's slice
// term reads: a union candidate the caller does not hold reaches nothing (T223).
func sliceHeaderGuard(expr string) string {
	return fmt.Sprintf("perm(%s.slice_arr) > none && perm(%s.slice_off) > none && perm(%s.slice_len) > none && perm(%s.slice_cap) > none",
		expr, expr, expr, expr)
}

// sliceAnyHeaderGuard holds when at least one cell of a slice header is held.
// Used on slices of a struct value or a package variable, where the function
// may hold no permission to the slice at all: those are skipped, while partial
// headers (e.g. arr/off/len without cap) still hit the fail-safe exhale.
func sliceAnyHeaderGuard(expr string) string {
	return fmt.Sprintf("(perm(%s.slice_arr) > none || perm(%s.slice_off) > none || perm(%s.slice_len) > none || perm(%s.slice_cap) > none)",
		expr, expr, expr, expr)
}

// sliceArgReach is the quantified permission to the cells a slice's elements
// reach: a pointer element's pointee, a slice element's backing array. It is
// forgotten before the elements, while each element still equals the caller's
// alias, and taken straight back so the caller keeps its own structure with
// unknown values. "" when the elements reach nothing mutable.
func (t *translator) sliceArgReach(expr string, typ types.Type, path []string, union bool) string {
	elem := elemTypeOf(typ)
	f := t.sliceElem(typ)
	if elem == nil || f == "" {
		return ""
	}
	q := t.havocBound('q')
	reach := t.elemReach(fmt.Sprintf("aloc(%s.slice_arr, %s).%s", expr, q, f), elem, path)
	if reach == "" {
		return ""
	}
	body := fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> %s)",
		q, expr, q, expr, q, q, expr, expr, reach)
	if union {
		body = "(" + sliceHeaderGuard(expr) + " ==> " + body + ")"
	} else if t.reachValue || t.reachPkgVar {
		body = sliceAnyHeaderGuard(expr) + " ==> " + body
	}
	return keepPrefix + fmt.Sprintf("(%s != null ==> %s)", expr, body)
}

// mapArgReach is the quantified permission to the cells a map's values and
// keys reach, forgotten before the map field itself and taken straight back
// so the caller keeps its own structure with unknown values. The map is
// total, so a key is read only where it is in the domain. "" when nothing.
func (t *translator) mapArgReach(ref, field string, typ types.Type, path []string, union bool) string {
	m, ok := nonNil(typ).(*types.Map)
	if !ok {
		return ""
	}
	ktype := t.viperOf(m.Key())
	if ktype == "" {
		return ""
	}
	k := t.havocBound('k')
	var conds []string
	vr := t.elemReach(field+"["+k+"]", m.Elem(), path)
	// A key's reach reads the caller's own cells through the key value. It is
	// part of this keep term, exhaled and inhaled whole before the map field is
	// re-aimed, so it need not be re-read afterwards.
	kr := t.elemReach(k, m.Key(), path)
	switch {
	case kr != "":
		// Both are implications, so each needs its own parentheses.
		if vr != "" {
			conds = append(conds, "("+vr+")")
		}
		conds = append(conds, "("+kr+")")
	case vr != "":
		conds = append(conds, vr)
	}
	if len(conds) == 0 {
		return ""
	}
	// A nil map reaches nothing: guard on the reference, not the Map field.
	body := fmt.Sprintf("(forall %s: %s :: { %s[%s] } %s in domain(%s) ==> %s)", k, ktype, field, k, k, field, strings.Join(conds, " && "))
	if union {
		body = "(perm(" + field + ") > none ==> " + body + ")"
	}
	return keepPrefix + fmt.Sprintf("(%s != null ==> %s)", ref, body)
}

// isNilable reports whether a value of type typ can be nil in Go, so its
// Viper form is a Ref that may be null: a pointer, slice, map, interface,
// function or channel. A struct or array value is never null.
func isNilable(typ types.Type) bool {
	switch nonNil(typ).(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface, *types.Signature, *types.Chan:
		return true
	}
	return false
}

// isReference reports whether a value of type typ is a heap-reaching reference
// the model tracks: a pointer, slice or map. Its reach reads through a cell the
// caller may hold, and through an escaped local slot it may be re-aimed.
func isReference(typ types.Type) bool {
	switch nonNil(typ).(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	}
	return false
}

// ptrReach is the forget formula for a pointer element or value: the pointer's
// pointee cells and what those cells' reference values reach, each nilable hop
// guarded, so the formula nests under the caller's quantifier. Unlike
// argFieldLocs it emits no grant or capture term: a nested reach cannot re-aim
// the referent (there is nowhere to re-inhale the grant), so the pointee is
// reached through the re-aimed cell directly and each hop is guarded. "" when
// the pointee reaches nothing mutable.
func (t *translator) ptrReach(expr string, ptr *types.Pointer, path []string) string {
	s := ptr.Elem()
	if t.sealedType(s) {
		return "" // no cell below a sealed object is nameable here (T235)
	}
	key := t.structKeyOf(s)
	if key == "" {
		cell := ptrField(t.viperOf(s))
		if cell == "" {
			t.refuseReach(ptr) // *float, *[N]bool, *[N]*T: no cell the model can name
			return ""
		}
		ref := expr + "." + cell
		inner := []string{"acc(" + ref + ")"}
		switch nonNil(s).(type) {
		case *types.Pointer, *types.Slice, *types.Map:
			// The pointee is itself a reference: its reach reads through ref,
			// which this term re-aims, so those cells cannot be re-read after
			// the exhale. Forget the pointer's own cell and closure (T247).
			t.noteNestedWide(ptr)
			return ""
		case *types.Array:
			// Only a scalar-element array reaches here (ptrField names no
			// other Seq), and its elements reach nothing: the cell is the
			// whole pointee.
		case *types.Interface:
			if r := t.ifaceElemReach(ref, s, path); r != "" {
				inner = append(inner, "("+r+")")
			}
		case *types.Basic, *types.Signature:
			// the cell is the whole pointee; a function value is the escape model's
		default:
			t.refuseReach(s) // chan, unresolved
			return ""
		}
		return strings.Join(inner, " && ")
	}
	if slices.Contains(path, key) {
		t.noteWide(ptr)
		return ""
	}
	path = append(slices.Clone(path), key)
	if t.fields[key] == nil {
		t.adtFor(s)
	}
	if t.fields[key] == nil {
		return ""
	}
	t.heapFieldsFor(t.heapOwner(key), t.structType[key], noSpan)
	var parts []string
	for _, f := range t.fields[key] {
		loc := expr + "." + t.heapOwner(key) + "_" + f.name
		if f.cell != "" {
			loc += "." + f.cell
		}
		parts = append(parts, "acc("+loc+")")
		if fp, isPtr := nonNil(f.goTyp).(*types.Pointer); isPtr {
			// The pointee is read through the field's value, which a nested
			// reach cannot capture: it may alias an escaped local slot re-aimed
			// separately, so the deeper cells cannot be re-read. Refuse.
			if t.ptrReach(loc, fp, path) != "" {
				t.refuseReach(f.goTyp)
				return ""
			}
			continue
		}
		switch nonNil(f.goTyp).(type) {
		case *types.Slice, *types.Map:
			// A slice or map field's elements read through its header value,
			// the same un-capturable alias: refuse, never frame.
			if t.elemReach(loc, f.goTyp, path) != "" {
				t.refuseReach(f.goTyp)
				return ""
			}
		case *types.Array, *types.Struct:
			if r := t.elemReach(loc, f.goTyp, path); r != "" {
				parts = append(parts, "("+r+")")
			}
		case *types.Interface:
			if r := t.ifaceElemReach(loc, f.goTyp, path); r != "" {
				parts = append(parts, "("+r+")")
			}
		case *types.Basic, *types.Signature:
			// a scalar field needs nothing beyond the field itself; a function
			// value is the escape model's
		default:
			t.refuseReach(f.goTyp) // chan, unresolved
		}
	}
	return strings.Join(parts, " && ")
}

// elemProbeReach reports whether a nested container's element reach is a
// per-slot permission under the pre-T331 walk: a nested container is not
// injective, so it still refuses where the type-wide forget does not apply.
func (t *translator) elemProbeReach(expr string, elem types.Type, path []string) bool {
	old := t.elemProbe
	t.elemProbe = true
	defer func() { t.elemProbe = old }()
	return t.elemReach(expr, elem, path) != ""
}

// elemReach is the cells an element or map value of type elem reaches when
// read through expr, as a permission formula: a pointer's pointee fields, a
// slice's backing-array elements (quantified over r, so it nests under the
// caller's q or k), a map's contents and value referents, a struct value's
// reference fields, an array's elements. "" when elem reaches nothing mutable.
func (t *translator) elemReach(expr string, elem types.Type, path []string) string {
	if t.sealedType(elem) {
		return "" // no cell below a sealed object is nameable here (T235)
	}
	if n, ok := types.Unalias(elem).(*types.Named); ok {
		key := t.structKeyOf(n)
		if key == "" {
			key = "type:" + n.String()
		}
		if slices.Contains(path, key) {
			t.noteWide(elem)
			return ""
		}
		path = append(slices.Clone(path), key)
	}
	var body string
	switch e := nonNil(elem).(type) {
	case *types.Pointer:
		if t.elemProbe {
			body = t.ptrReach(expr, e, path) // what the nested probe refused on base
			break
		}
		// Keep every refusal the per-slot walk made, then forget type-wide:
		// two slots may hold the same pointer, so a per-slot permission on
		// the pointee is not injective (T331).
		n := len(t.errs)
		t.ptrReach(expr, e, path)
		if len(t.errs) > n {
			return ""
		}
		t.noteNestedWide(e)
		return ""
	case *types.Slice:
		f := t.sliceElem(elem)
		if f == "" {
			return ""
		}
		r := t.havocBound('r')
		loc := fmt.Sprintf("aloc(%s.slice_arr, %s).%s", expr, r, f)
		// A nested slice's elements read through loc, re-aimed by this very
		// term, so their deeper reach cannot be re-read after the exhale:
		// refuse, never frame.
		n := len(t.errs)
		if t.elemProbeReach(loc, elemTypeOf(elem), path) {
			t.refuseReach(elem)
			return ""
		}
		if t.elemProbe {
			body = fmt.Sprintf("(forall %s: Int :: { aloc(%s.slice_arr, %s) } %s.slice_off <= %s && %s < %s.slice_off + %s.slice_cap ==> acc(%s))",
				r, expr, r, expr, r, r, expr, expr, loc)
			break
		}
		if len(t.errs) > n {
			return ""
		}
		// Like nested pointers above, two map keys or outer slice slots may
		// alias one inner slice, and inner slices may sit inside folded
		// predicates (e.g. map[string][]string). Forget the inner slice's
		// fields type-wide with perm(...) instead of non-injective per-slot write.
		t.noteNestedWide(elem)
		return ""
	case *types.Map:
		m := t.mapField(elem)
		if m == "" {
			return ""
		}
		if t.viperOf(e.Key()) == "" {
			return ""
		}
		fld := expr + "." + m
		k := t.havocBound('m')
		// The value and key reach read through fld, re-aimed by this very
		// term (acc(fld)), so they cannot be re-read after the exhale:
		// refuse, never frame.
		if t.elemProbeReach(fld+"["+k+"]", e.Elem(), path) ||
			t.elemProbeReach(k, e.Key(), path) {
			t.refuseReach(elem)
			return ""
		}
		body = "acc(" + fld + ")"
	case *types.Struct:
		key := t.structKeyOf(elem)
		if key == "" {
			return ""
		}
		if t.fields[key] == nil {
			t.adtFor(elem)
		}
		if t.fields[key] == nil {
			return ""
		}
		var parts []string
		for _, f := range t.fields[key] {
			if r := t.elemReach(expr+"."+destructor(key, f.name), f.goTyp, path); r != "" {
				parts = append(parts, "("+r+")")
			}
		}
		body = strings.Join(parts, " && ")
	case *types.Array:
		var parts []string
		for i := 0; i < int(e.Len()); i++ {
			if r := t.elemReach(fmt.Sprintf("%s[%d]", expr, i), e.Elem(), path); r != "" {
				parts = append(parts, "("+r+")")
			}
		}
		body = strings.Join(parts, " && ")
	case *types.Interface:
		body = t.ifaceElemReach(expr, elem, path)
	case *types.Basic, *types.Signature:
		return "" // a scalar reaches nothing mutable; a function value is the escape model's
	default:
		t.refuseReach(elem) // chan, unresolved
		return ""
	}
	if body == "" {
		return ""
	}
	// A nil element or value is a null Ref with no cells: the guard keeps the
	// exhale from reading a field of null, which the caller holds no permission
	// for (a nil slice header or nil pointer reaches nothing a handler can write).
	// A struct or array value is never null, so no guard.
	if isNilable(elem) {
		return fmt.Sprintf("%s != null ==> (%s)", expr, body)
	}
	return body
}

// argFieldLocs is every field of the object a Ref argument names, and the
// fields reachable through its pointer fields. path carries the struct keys
// seen along the current chain. A chain with no repeated key is acyclic and is
// followed to its leaves, however deep; a repeated key is a self-referring
// type, whose reach no fixed walk covers: the call is refused.
func (t *translator) argFieldLocs(expr string, typ types.Type, path []string, caps *[]capRef, union bool) []string {
	ptr, ok := nonNil(typ).(*types.Pointer)
	if !ok {
		return nil
	}
	if t.sealedType(ptr.Elem()) {
		return nil // no cell below a sealed object is nameable here (T235)
	}
	// Reaching through a pointer lands on heap fields, re-aimed by a lend;
	// clear any value marker an enclosing struct-value walk set.
	old := t.reachValue
	t.reachValue = false
	defer func() { t.reachValue = old }()
	key := t.structKeyOf(ptr.Elem())
	if key == "" {
		cell := ptrField(t.viperOf(ptr.Elem()))
		if cell == "" {
			t.refuseReach(typ) // *float, *[N]bool, *[N]*T: no cell the model can name
			return nil
		}
		ref := expr + "." + cell
		out := []string{ref}
		// A pointer to another pointer, slice or map reaches what its referent
		// reaches too (**T, *[]int, *map[..]): follow it. The reach is followed
		// twice: once through the captured old value, forgotten and taken back
		// (an alias like `t := s` still reads the old referent), and once granted
		// again through the re-aimed cell (a direct read reads the new referent).
		switch nonNil(ptr.Elem()).(type) {
		case *types.Pointer, *types.Slice, *types.Map:
			deep := t.cap(ref, caps)
			out = t.reachOf(out, deep, ptr.Elem(), path, caps, union)
		case *types.Array:
			out = t.reachOf(out, ref, ptr.Elem(), path, caps, union)
		case *types.Interface:
			out = t.reachOf(out, t.cap(ref, caps), ptr.Elem(), path, caps, union)
		case *types.Basic, *types.Signature:
			// the pointee's cell is already out; a function value is the escape model's
		default:
			t.refuseReach(ptr.Elem()) // chan, unresolved
		}
		return out
	}
	if slices.Contains(path, key) {
		t.noteWide(typ)
		return nil
	}
	path = append(slices.Clone(path), key)
	if t.fields[key] == nil {
		t.adtFor(ptr.Elem())
	}
	if t.fields[key] == nil {
		return nil
	}
	t.heapFieldsFor(t.heapOwner(key), t.structType[key], noSpan)
	var out []string
	for _, f := range t.fields[key] {
		loc := expr + "." + t.heapOwner(key) + "_" + f.name
		if f.cell != "" {
			loc += "." + f.cell
		}
		out = append(out, loc)
		// A pointer field's pointee is read through its value, so capture it
		// first: forgetting the field must not re-aim the pointee read.
		if _, isPtr := nonNil(f.goTyp).(*types.Pointer); isPtr {
			deep := t.cap(loc, caps)
			out = append(out, t.argFieldLocs(deep, f.goTyp, path, caps, union)...)
			continue
		}
		// A slice or map field's elements are read through its header value, so
		// capture that before the havoc; a struct value's reference fields follow.
		deep := loc
		if f.viper == "Ref" {
			deep = t.cap(loc, caps)
		}
		switch nonNil(f.goTyp).(type) {
		case *types.Slice, *types.Map, *types.Struct, *types.Array, *types.Interface:
			out = t.reachOf(out, deep, f.goTyp, path, caps, union)
		case *types.Basic, *types.Signature:
			// the field itself is already out; a function value is the escape model's
		default:
			t.refuseReach(f.goTyp) // chan, unresolved
		}
	}
	return out
}

// sameHavoc reports whether two forget terms are one term built twice: equal
// once the binders are erased. Comparison only; the emitted term is never
// rewritten.
var reHavocBinder = regexp.MustCompile(`\(forall ([A-Za-z_]\w*):`)
var reHavocTemp = regexp.MustCompile(`\b(tmp|held)\d+\b`)

func sameHavoc(a, b string) bool {
	return normalizeHavoc(a) == normalizeHavoc(b)
}

// sameHavocTerm also matches a copy the opaque forget wraps in a null or
// permission guard. Each capture is resolved to the expression it names:
// two captures of one base agree, two bases of one shape do not.
func sameHavocTerm(a, b string, capExpr map[string]string) bool {
	// Expand freezeQuant's captures first, but leave tmp/held names so the
	// next check still sees which read each side captured (A99).
	ea := expandOpq(strings.TrimPrefix(strings.TrimPrefix(a, quantPrefix), keepPrefix), capExpr)
	eb := expandOpq(strings.TrimPrefix(strings.TrimPrefix(b, quantPrefix), keepPrefix), capExpr)
	// Two different captures are not one value: a saved read and the live
	// site may be different objects. Only a shared capture (or a live
	// expression on one side) may be merged (A99).
	if ta, tb := reHavocTemp.FindAllString(ea, -1), reHavocTemp.FindAllString(eb, -1); !sameTempSet(ta, tb) {
		return false
	}
	na := normalizeHavoc(unfreezeQuant(uncapture(ea, capExpr)))
	nb := normalizeHavoc(unfreezeQuant(uncapture(eb, capExpr)))
	if na == nb {
		return true
	}
	return strings.HasPrefix(na, "(") && strings.HasSuffix(na, " ==> "+nb+")")
}

// expandOpq substitutes freezeQuant's opqh captures for the expression they
// hold, so a frozen term can be compared with the plain term it was built
// from. tmp and held captures are left named.
func expandOpq(s string, capExpr map[string]string) string {
	return reOpqCapture.ReplaceAllStringFunc(s, func(m string) string {
		if e, ok := capExpr[m]; ok {
			return e
		}
		return m
	})
}

var reOpqCapture = regexp.MustCompile(`\bopqh\d+\b`)

// unfreezeQuant drops the per-run snapshot amount freezeQuant wraps a
// quantified element permission in, so a frozen term compares equal to the
// plain term the opaque forget still holds. Only an opqP_ amount is dropped.
func unfreezeQuant(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "acc(")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		open := i + len("acc(")
		shut := closeParen(s, open)
		if shut <= open {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:open])
		inner := s[open : shut-1]
		if k := topComma(inner); k >= 0 && strings.HasPrefix(strings.TrimSpace(inner[k+1:]), "opqP_") {
			b.WriteString(inner[:k])
		} else {
			b.WriteString(inner)
		}
		b.WriteByte(')')
		s = s[shut:]
	}
}

// sameTempSet: one term names no capture and may match anything; otherwise
// both must name exactly the same captures, in any order.
func sameTempSet(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	sa, sb := map[string]bool{}, map[string]bool{}
	for _, x := range a {
		sa[x] = true
	}
	for _, x := range b {
		sb[x] = true
	}
	if len(sa) != len(sb) {
		return false
	}
	for x := range sa {
		if !sb[x] {
			return false
		}
	}
	return true
}

// uncapture substitutes every capture name with the expression it captured,
// following a capture of a capture until the text stops changing.
func uncapture(s string, capExpr map[string]string) string {
	for i := 0; i < 16; i++ {
		next := reCaptureRef.ReplaceAllStringFunc(s, func(m string) string {
			if e, ok := capExpr[m]; ok {
				return e
			}
			return m
		})
		if next == s {
			break
		}
		s = next
	}
	return s
}

// capturedExprs maps every capture emitted into pre so far to the expression
// it holds, so two copies of one base captured at different times agree. A
// value read before a call that may change it has a name of plain.go's (pg1),
// which is not a capture (A90).
func capturedExprs(pre []string) map[string]string {
	out := map[string]string{}
	for _, chunk := range pre {
		for _, l := range strings.Split(chunk, "\n") {
			m := reCaptured.FindStringSubmatch(l)
			if m == nil || strings.Contains(m[2], " ") || strings.HasPrefix(m[2], "null") || m[2] == "0" {
				continue
			}
			out[m[1]] = m[2]
		}
	}
	return out
}

// reCaptured also reads freezeQuant's opqh captures, so a frozen quantifier
// compares equal to the live base (an assignment of 0 is the null branch).
var reCaptured = regexp.MustCompile(`^\s*((?:tmp|opqh)\d+) := (\S.*)$`)

// reCaptureRef is uncapture's name set: the same, plus freezeQuant's token.
var reCaptureRef = regexp.MustCompile(`\b(tmp|held|opqh)\d+\b`)

func eraseHavocBinders(s string) string {
	for _, m := range reHavocBinder.FindAllStringSubmatch(s, -1) {
		s = regexp.MustCompile(`\b`+m[1]+`\b`).ReplaceAllString(s, "_")
	}
	return s
}

func normalizeHavoc(s string) string {
	return eraseHavocBinders(s)
}

// emittedHavocTerms reads back the quantified forget terms just emitted into
// pre, so the opaque forget can drop the copies they already took.
func emittedHavocTerms(pre []string, from int) []string {
	var out []string
	for _, line := range pre[from:] {
		s := strings.TrimSpace(line)
		if !strings.HasPrefix(s, "exhale ") {
			continue
		}
		s = strings.TrimPrefix(s, "exhale ")
		if i := strings.Index(s, " // "); i >= 0 {
			s = s[:i]
		}
		if strings.Contains(s, "forall") {
			out = append(out, s)
		}
	}
	return out
}

// emittedExhaledPreds returns the set of predicate instances (e.g.
// `Ledger(globals().glob_privateLedger)`) that were exhaled in pre[from:] and
// not inhaled back yet (because invAfter will re-establish them after the call).
func emittedExhaledPreds(pre []string, from int) map[string]bool {
	out := map[string]bool{}
	for _, line := range pre[from:] {
		s := strings.TrimSpace(line)
		if i := strings.Index(s, " // "); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
		if rest, ok := strings.CutPrefix(s, "exhale acc("); ok {
			if pred := predFromAccCall(rest); pred != "" {
				out[pred] = true
			}
			continue
		}
		if idx := strings.Index(s, "inhale acc("); idx >= 0 {
			if pred := predFromAccCall(s[idx+len("inhale acc("):]); pred != "" {
				delete(out, pred)
			}
		}
	}
	return out
}

// predFromAccCall extracts the predicate expression `P(args...)` from the tail
// of `acc(P(args...), perm)` or `acc(P(args...))`. Returns "" for field accesses.
func predFromAccCall(rest string) string {
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				cand := strings.TrimSpace(rest[:i])
				if rePredInst.MatchString(cand) && strings.HasSuffix(cand, ")") && !strings.HasPrefix(cand, "globals()") {
					return cand
				}
				return ""
			}
			depth--
		case ',':
			if depth == 0 {
				cand := strings.TrimSpace(rest[:i])
				if rePredInst.MatchString(cand) && strings.HasSuffix(cand, ")") && !strings.HasPrefix(cand, "globals()") {
					return cand
				}
				return ""
			}
		}
	}
	return ""
}

// havocAfter is what follows a call that may re-enter: the havoc, with each
// slot's env given up before its value is forgotten and taken back after.
func (t *translator) havocAfter(name string, call *gnolang.CallExpr, pre *[]string, indent string) {
	// callee keeps the original name: the contract-less, function-value and
	// sibling tests are about the callee, not the re-entry stub (T226).
	callee := name
	opaque := t.opaqueCall(callee) && !t.isPrimitiveUfmtCall(callee, call)
	t.invHanded = t.handsInvariant(callee, call)
	defer func() { t.invHanded = false }()
	if t.invHanded {
		for _, c := range t.loops {
			c.noInv = true
		}
		t.opqNoInv = true
	}
	// the opaque forget's captures come first: each nested forget then acts
	// on the object its path named when the call returned
	var opqOthers, opqFlat [][]string
	var opqCaps map[string]string
	if opaque {
		// A deferred call forgets again at the exit, when every local exists
		// (T229): record what the forget at the defer statement cannot see.
		if d := t.deferState; d != nil {
			d.opaqueCall, d.opaqueCallee, d.opaquePre = call, callee, slices.Clone(*pre)
		}
		groups := t.opaqueForget(call.GetSpan(), callee, *pre, indent)
		if t.noContract[callee] || t.sibling[callee] || t.assumedSib[callee] || t.mutatesArgs[callee] {
			// the argument forget below already takes these, pointees first (K1):
			// again after its element forget they would read havocked elements
			argLocs := t.argLocs[call]
			for i, g := range groups {
				groups[i] = slices.DeleteFunc(g, func(l string) bool {
					return strings.Contains(l, "forall") &&
						slices.ContainsFunc(argLocs, func(a string) bool { return sameHavoc(l, a) })
				})
			}
		}
		// only the new kind: a pre-existing opaque forget is never removed
		if t.localIface[callee] {
			t.dropInvCovered(groups, callee)
		}
		opqOthers, opqFlat, opqCaps = t.captureOpaque(groups, pre, indent)
	}
	dynFrom := len(*pre)
	if opaque || t.reenterCalls[call] || t.passesOwnFunc(call) || t.callsIntoFor(name, call) != "" ||
		t.reContract[strings.TrimSuffix(name, "_call")] && strings.HasSuffix(name, "_call") {
		if !t.declared[slotReentry] {
			t.extern[slotReentry] = "// a call through a package-level slot may re-enter: whatever an\n" +
				"// exported function can reach is forgotten after it\nmethod " + slotReentry + "()\n"
			t.externOrder = append(t.externOrder, slotReentry)
			t.declared[slotReentry], t.dynamic[slotReentry], t.results[slotReentry] = true, true, 0
		}
		*pre = append(*pre, indent+slotReentry+"()")
		name = slotReentry
	}
	t.refuseCoinsHanded(callee, call, opaque || t.dynamic[name])
	// A loop holding such a call lets facts outside its invariant survive:
	// each enclosing loop forgets again after it (T235r2 D).
	if opaque || t.dynamic[name] {
		t.markLoopOpaque(callee)
	}
	// A contract-less foreign or sibling-file call promises nothing, so its
	// pointer, slice and map arguments may be written through: forget what
	// each reaches (T205).
	t.havocSpan = call.GetSpan()
	if t.noContract[callee] || t.sibling[callee] || t.assumedSib[callee] || t.mutatesArgs[callee] {
		if locs := t.argLocs[call]; len(locs) > 0 {
			t.havocLocList(locs, map[string]bool{}, pre, indent, "a call with no contract can change this")
		}
	}
	// W3 for a call with no re-entry: the opaque forget groups below are not
	// emitted, so its self-referring fields still have to go type-wide.
	if opaque && !t.dynamic[name] {
		t.emitWideForget(pre, indent, "opaque call: only private locals keep their facts")
	}
	if !t.dynamic[name] {
		if t.assumedSib[callee] {
			t.havocGlobals(pre, indent)
		}
		return
	}
	var slots []string
	for _, loc := range t.reentrantHavoc[t.inMethod] {
		if t.slotLoc(loc) != "" {
			slots = append(slots, loc)
		}
	}
	for _, loc := range slots {
		g := t.fresh("Bool")
		*pre = append(*pre, fmt.Sprintf("%svar %s: Bool", indent, g),
			fmt.Sprintf("%s%s := perm(%s) > none && %s != null", indent, g, loc, loc),
			fmt.Sprintf("%sif (%s) {\n%s  exhale ClosureEnv(%s)\n%s}", indent, g, indent, loc, indent))
	}
	fvLocs, fvCaps := t.fnvalueArgLocs(callee, call)
	emitCaps(pre, indent, fvCaps)
	t.havocReachable(name, callee, fvLocs, pre, indent, opqCaps, opaque)
	// The argument forget and the opaque forget can build the same reach twice;
	// the second exhale would read what the first already re-aimed, so drop it.
	// Likewise, drop any predicate instance that havocReachable already exhaled
	// (and left exhaled until invAfter re-inhales the package invariant), so
	// emitOpaqueForget never tries to exhale an already-exhaled predicate.
	exhaledPreds := emittedExhaledPreds(*pre, dynFrom)
	if dyn := emittedHavocTerms(*pre, dynFrom); len(dyn) > 0 || len(exhaledPreds) > 0 {
		capExpr := capturedExprs(*pre)
		for i := range opqOthers {
			opqOthers[i] = slices.DeleteFunc(opqOthers[i], func(l string) bool {
				if exhaledPreds[l] {
					return true
				}
				return len(dyn) > 0 && strings.Contains(l, "forall") &&
					slices.ContainsFunc(dyn, func(d string) bool { return sameHavocTerm(l, d, capExpr) })
			})
		}
	}
	t.objectsHavoc(call, pre, indent)
	if opaque {
		why := "opaque call: only private locals keep their facts"
		if t.assumedSib[callee] {
			why = "an assumed same-package call may write any global"
		}
		t.emitOpaqueForget(opqOthers, opqFlat, pre, indent, why, call.GetSpan())
	} else {
		t.emitPredForget(pre, indent, call.GetSpan())
	}
	// A sibling's function is proved in its own file, which owes nothing
	// here: the invariant is not given back after it, nor after a value.
	if !t.noInvBack(callee) {
		t.invAfter(pre, indent)
	}
	*pre = append(*pre, t.pendingShapes...)
	t.pendingShapes = nil
	for _, loc := range slots {
		*pre = append(*pre, fmt.Sprintf("%sif (perm(%s) > none && %s != null) { inhale ClosureEnv(%s) }",
			indent, loc, loc, loc))
	}
}

// globalRoot is the package-level variable a selector chain starts from,
// or "" (a package-level slot itself is its own place, not a root).
func (t *translator) globalRoot(e gnolang.Expr) string {
	sel, ok := e.(*gnolang.SelectorExpr)
	if !ok {
		return ""
	}
	for {
		switch x := sel.X.(type) {
		case *gnolang.SelectorExpr:
			sel = x
			continue
		case *gnolang.NameExpr:
			if !t.locals[string(x.Name)] && t.ti.isGlobal(x.GetSpan()) {
				return string(x.Name)
			}
		default:
			unlisted(sel.X, 0) // "": less is known of the variable, and its ticket is missing
		}
		return ""
	}
}

// globalVar names a package-level variable read as a bare name, or "".
func (t *translator) globalVar(e gnolang.Expr) string {
	if n, ok := e.(*gnolang.NameExpr); ok && !t.locals[string(n.Name)] && t.ti.isGlobal(n.GetSpan()) {
		return string(n.Name)
	}
	return t.globalRoot(e)
}

// iterMethod says whether a routed method name is one of the four tree
// walks: their callback may not write the tree it is walking.
func iterMethod(name string) bool {
	for _, base := range []string{
		"Tree_Iterate", "Tree_ReverseIterate",
		"Tree_IterateByOffset", "Tree_ReverseIterateByOffset",
	} {
		if strings.Contains(name, base) {
			return true
		}
	}
	return false
}

// objectsRoute sends a call on a tree of objects to avl/objects' contract
// for it, named after the value type; any other call keeps its name.
func (t *translator) objectsRoute(fn *gnolang.SelectorExpr, call *gnolang.CallExpr, name string) (string, bool) {
	x, ok := fn.X.(*gnolang.NameExpr)
	if !ok || !t.ti.isGlobal(x.GetSpan()) || !isAvlTree(t.ti.at(x.GetSpan())) {
		return name, true
	}
	m := t.tinv.objTrees[string(x.Name)]
	if m == nil {
		return name, true
	}
	routed := strings.TrimSuffix(name, ident(string(fn.Sel))) + string(fn.Sel) + "_" + m.suffix
	if !t.declared[routed] {
		t.errorf(call.GetSpan(), "calling %s on %s, a tree of *%s objects, is unsupported: avl/objects models Set, Get, Remove, Has, Size and the four Iterate methods", fn.Sel, x.Name, m.arg)
		return "", false
	}
	if fn.Sel == "Set" && len(call.Args) == 2 {
		if t.objModelAt(t.ti.at(call.Args[1].GetSpan())) == m {
			return routed, true
		}
		t.errorf(call.GetSpan(), "storing a value that is not statically a *%s in %s is unsupported: avl/objects holds *%s objects only", m.arg, x.Name, m.arg)
		return "", false
	}
	return routed, true
}

// mapRoute sends a call on an avl/map struct's tree field to avl/map's
// contract for it; any other call keeps its name.
func (t *translator) mapRoute(fn *gnolang.SelectorExpr, call *gnolang.CallExpr, name string) (string, bool) {
	sel, ok := fn.X.(*gnolang.SelectorExpr)
	if !ok || !t.avlMapField(t.ti.at(sel.X.GetSpan()), string(sel.Sel)) {
		return name, true
	}
	routed := strings.TrimSuffix(name, ident(string(fn.Sel))) + string(fn.Sel) + "_" + t.tinv.mapStruct
	if !t.declared[routed] {
		t.errorf(call.GetSpan(), "calling %s on %s, a tree of the avl/map struct %s, is unsupported: avl/map models Get, Set, Remove, Has and Size", fn.Sel, sel.Sel, t.tinv.mapStruct)
		return "", false
	}
	return routed, true
}

// opaqueFieldValue is a fresh value for a field of an opaque imported T
// object: the field is not in Mem_T, so it is read as anything.
func (t *translator) opaqueFieldValue(fn *gnolang.SelectorExpr, pre *[]string, indent string) string {
	m := t.objModelAt(t.ti.at(fn.X.GetSpan()))
	if m == nil {
		return ""
	}
	st := m.structType()
	if st == nil {
		return ""
	}
	if f := fieldNamed(st, string(fn.Sel)); f == nil || !m.opaque {
		return ""
	}
	v := t.fresh("Ref")
	*pre = append(*pre, indent+"var "+v+": Ref")
	return v
}

// retagBox is the tag a pointer of type typ takes in an interface when its
// object may have been made under another pointer type with the same struct
// underneath: the VM boxes the static type, so (*B)(pa) is a *B there (C7-5).
func (t *translator) retagBox(typ types.Type) (int, bool) {
	if t.retagClass == nil {
		t.retagClass = retagClasses([]*typeIndex{t.ti})
	}
	key, ok := ptrStructIdent(typ)
	if !ok || !t.retagClass[key] {
		return 0, false
	}
	k := t.tagKey(typ)
	if k == "" {
		return 0, false
	}
	if t.extern["retag"] == "" {
		t.extern["retag"] = `// a pointer in an interface, under the pointer type it was boxed as: the box
// carries that type, and gnoUnretag gives back the very object (C7-5)
domain GnoRetag {
  function gnoRetag(r: Ref, g: Int): Ref
  function gnoUnretag(b: Ref): Ref
  axiom { forall r: Ref, g: Int :: { gnoRetag(r, g) } r != null ==> gnoRetag(r, g) != null && typeOf(gnoRetag(r, g)) == g && gnoUnretag(gnoRetag(r, g)) == r }
}
`
		t.externOrder = append(t.externOrder, "retag")
	}
	return t.tagOf(k), true
}

// ptrStructIdent groups reference-encoded Go types (pointers, slices, maps)
// that share an underlying representation and may therefore be converted or
// assigned between distinct named/unnamed Go types: *A vs *B, MySlice vs []int,
// MyMap vs map[K]V. When two distinct Go types share a key, boxPtr/unboxPtr
// wraps them in gnoRetag/gnoUnretag so dynamic type assertions distinguish them.
func ptrStructIdent(typ types.Type) (string, bool) {
	u := nonNil(typ).Underlying()
	switch x := u.(type) {
	case *types.Pointer:
		if st, ok := x.Elem().Underlying().(*types.Struct); ok {
			return "ptr:" + identityTypeString(st), true
		}
		return "ptr:" + identityTypeString(x.Elem().Underlying()), true
	case *types.Slice:
		return "slice:" + identityTypeString(x.Elem()), true
	case *types.Map:
		return "map:" + identityTypeString(x.Key()) + "->" + identityTypeString(x.Elem()), true
	}
	return "", false
}

// retagClasses marks each struct identity that two distinct pointer types
// in these files point to: only a pointer of such a type can be converted.
func retagClasses(tis []*typeIndex) map[string]bool {
	seen, class := map[string]string{}, map[string]bool{}
	note := func(ty types.Type) {
		key, ok := ptrStructIdent(ty)
		if !ok {
			return
		}
		id := identityTypeString(types.Unalias(ty))
		if prev, ok := seen[key]; !ok {
			seen[key] = id
		} else if prev != id {
			class[key] = true
		}
	}
	for _, ti := range tis {
		if ti == nil {
			continue
		}
		for _, ty := range ti.bySpan {
			note(ty)
		}
		for _, ty := range ti.narrowest {
			note(ty)
		}
	}
	return class
}
