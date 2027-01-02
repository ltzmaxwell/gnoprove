package main

// Slices, arrays, maps and the literals that build them. A slice is a
// header over a backing array, so two slices can share one; an array is a
// sequence, which is a value, except where the package slices a field and
// the field has to go on the heap for the alias to be real.

import (
	"fmt"
	"go/ast"
	"go/types"
	"hash/fnv"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// index translates s[i]: a sequence lookup for an array or a string, and an
// element location of the backing array for a slice.
func (t *translator) index(x *gnolang.IndexExpr, pre *[]string, indent string) string {
	// T287c refuses the index row in a nopanic body. A map read does not
	// panic on a nil map, so it is not part of the row.
	if t.nopanicOn() && !isMapType(t.ti.at(x.X.GetSpan())) {
		what := "index"
		if p, ok := types.Unalias(nonNil(t.ti.at(x.X.GetSpan()))).(*types.Pointer); ok {
			if _, isArr := p.Elem().Underlying().(*types.Array); isArr {
				what = "array pointer"
			}
		}
		t.nopanicRefuse(x.GetSpan(), what)
		return "0"
	}
	if hdr, ba, ok := t.arrBox(x.X); ok {
		idx := t.expr(x.Index, pre, indent)
		if t.safety {
			*pre = append(*pre, fmt.Sprintf("%sassert 0 <= %s && %s < %d // safety: index", indent, idx, idx, ba.n))
		}
		return fmt.Sprintf("aloc(%s.slice_arr, %s.slice_off + %s).%s", hdr, hdr, idx, ba.field)
	}
	base := t.expr(x.X, pre, indent)
	idx := t.expr(x.Index, pre, indent)

	if t.isArrayExpr(x.X) || t.viperTypeAt(x.X) == "Seq[Int]" {
		// A sequence carries its own length, so the bound is checkable
		// without any permission from the caller.
		if t.safety {
			*pre = append(*pre, fmt.Sprintf("%sassert 0 <= %s && %s < |%s| // safety: index", indent, idx, idx, base))
		}
		return fmt.Sprintf("%s[%s]", base, idx)
	}

	// A map read that misses gives Gno the zero value and gives Viper an
	// error, so the test is part of the translation rather than an
	// assumption that the key is there.
	if mapType := nonNil(t.ti.at(x.X.GetSpan())); isMapType(mapType) {
		if t.floatMapKey(mapType, x.GetSpan()) {
			return "0"
		}
		if t.nopanicOn() {
			if what := t.nopanicMapKey(mapType); what != "" {
				t.nopanicRefuse(x.GetSpan(), what)
				return "0"
			}
		}
		field := t.mapField(mapType)
		if field == "" {
			t.errorf(x.GetSpan(), "a map with this key or value type is unsupported")
			return "0"
		}
		zero := t.zeroOfType(mapType.(*types.Map).Elem())
		if k, ok := t.mapKey(mapType, t.heldValue(x.Index, idx), x.GetSpan()); ok {
			idx = k
		} else {
			return "0"
		}
		if zero == "" {
			t.errorf(x.GetSpan(), "no zero value for this map's values")
			return "0"
		}
		return fmt.Sprintf("(%s in domain(%s.%s) ? %s.%s[%s] : %s)", idx, base, field, base, field, idx, zero)
	}

	field := t.sliceElem(t.ti.at(x.X.GetSpan()))
	if field == "" {
		field = t.elemField(t.gnoTypeOf(x.X))
	}
	if field == "" {
		t.errorf(x.GetSpan(), "indexing %s is unsupported", describeIndexed(t.ti.at(x.X.GetSpan())))
		return "0"
	}
	if t.safety {
		*pre = append(*pre, fmt.Sprintf("%sassert 0 <= %s && %s < %s.slice_len // safety: index", indent, idx, idx, base))
	}
	return fmt.Sprintf("aloc(%s.slice_arr, %s.slice_off + %s).%s", base, base, idx, field)
}

// reslice translates s[lo:hi] into a fresh header over the same array.
func (t *translator) reslice(x *gnolang.SliceExpr, pre *[]string, indent string) string {
	if t.nopanicOn() {
		t.nopanicRefuse(x.GetSpan(), "slice")
		return "0"
	}
	if t.isArrayExpr(x.X) {
		// A sliced array field or local lives in a header and never reaches
		// here; what does is a value a slice could not write back to.
		if n, ok := x.X.(*gnolang.NameExpr); ok && t.arrWhy[string(n.Name)] != "" {
			t.errorf(x.GetSpan(), "%s", t.arrWhy[string(n.Name)])
			return "0"
		}
		switch n := x.X.(type) {
		case *gnolang.NameExpr:
			if t.ti.isGlobal(n.GetSpan()) {
				t.errorf(x.GetSpan(), "slicing the package-level array %s is unsupported: it is a value here, and no box holds it", n.Name)
				return "0"
			}
		case *gnolang.IndexExpr:
			t.errorf(x.GetSpan(), "slicing an array element, xs[i][lo:hi], is unsupported: the element is a value here, and no box holds it")
			return "0"
		case *gnolang.SelectorExpr:
			t.errorf(x.GetSpan(), "slicing the array field .%s of a struct used by value is unsupported: every copy of the struct would need its own buffer", n.Sel)
			return "0"
		default:
			unlisted(x.X, 0) // refused just below
		}
		t.errorf(x.GetSpan(), "slicing a local array is unsupported: it is a value here, so the slice could not write back to it (an array FIELD the package slices does live on the heap)")
		return "0"
	}
	base, isStr := "", false
	if hdr, _, ok := t.arrBox(x.X); ok {
		base = hdr
	} else {
		base = t.expr(x.X, pre, indent)
		isStr = t.viperTypeAt(x.X) == "Seq[Int]"
	}
	low := "0"
	if x.Low != nil {
		low = t.expr(x.Low, pre, indent)
	}
	high := fmt.Sprintf("%s.slice_len", base)
	if isStr {
		high = fmt.Sprintf("|%s|", base)
	}
	if x.High != nil {
		high = t.expr(x.High, pre, indent)
	}
	if x.Max != nil {
		t.errorf(x.GetSpan(), "three-index slicing is unsupported")
	}
	// A string is a sequence, not a header over memory, so slicing one is
	// Viper's own subsequence. Sending it down the header path read the
	// sequence as if it had an array and an offset.
	if isStr {
		if t.safety {
			*pre = append(*pre, fmt.Sprintf("%sassert 0 <= %s && %s <= %s && %s <= |%s| // safety: index", indent, low, low, high, high, base))
		}
		return fmt.Sprintf("%s[%s..%s]", base, low, high)
	}
	if t.safety {
		*pre = append(*pre, fmt.Sprintf("%sassert 0 <= %s && %s <= %s && %s <= %s.slice_cap // safety: index", indent, low, low, high, high, base))
	}
	tmp := t.fresh("Ref")
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Ref", indent, tmp),
		fmt.Sprintf("%s%s := new(slice_arr, slice_off, slice_len, slice_cap)", indent, tmp),
		fmt.Sprintf("%s%s.slice_arr := %s.slice_arr", indent, tmp, base),
		fmt.Sprintf("%s%s.slice_off := %s.slice_off + %s", indent, tmp, base, low),
		fmt.Sprintf("%s%s.slice_len := %s - %s", indent, tmp, high, low),
		fmt.Sprintf("%s%s.slice_cap := %s.slice_cap - %s", indent, tmp, base, low))
	// The header is new but the array is the base's: it carries the base's
	// stamp, which is the fact the write check reads.
	if t.stampMode() != "" && !noStamps && t.subValueRealm() {
		t.declareRlm()
		*pre = append(*pre, fmt.Sprintf("%sinhale rlm(%s) == rlm(%s)", indent, tmp, base))
	}
	if t.needsNilSlice {
		t.nilSliceHelper()
		if _, _, isArr := t.arrBox(x.X); isArr {
			*pre = append(*pre, fmt.Sprintf("%sinhale !isNilSlice(%s)", indent, tmp))
		} else {
			*pre = append(*pre, fmt.Sprintf("%sinhale isNilSlice(%s) == isNilSlice(%s)", indent, tmp, base))
		}
	}
	return tmp
}

// makeSlice allocates: a fresh header, and permission to its elements. The
// permissions are inhaled because the memory is fresh, which is how any
// separation-logic front-end models allocation.
func (t *translator) makeSlice(call *gnolang.CallExpr, pre *[]string, indent string) string {
	if t.checkConstruct(call.GetSpan(), t.ti.at(call.Args[0].GetSpan()), true) {
		return "0"
	}
	// make(map[K]V) and make(map[K]V, n): the hint says nothing a proof can
	// use, so both give the same empty map.
	if _, isMap := nonNil(t.ti.at(call.Args[0].GetSpan())).(*types.Map); isMap {
		return t.makeMap(t.ti.at(call.Args[0].GetSpan()), call, pre, indent)
	}
	// A negative length or a capacity below it panics; T287c refuses the
	// row (18a) until its assert lands.
	if t.nopanicOn() {
		t.nopanicRefuse(call.GetSpan(), "make")
		return "0"
	}
	if len(call.Args) < 2 {
		t.errorf(call.GetSpan(), "make without a length is unsupported")
		return "0"
	}
	// Prefer the resolved type: a slice of struct values needs an element
	// field of its own ADT type, which the spelling alone cannot say.
	field := t.sliceElem(t.ti.at(call.GetSpan()))
	if field == "" {
		field = t.elemField(gnoTypeString(call.Args[0]))
	}
	if field == "" {
		t.errorf(call.GetSpan(), "make of a non-slice is unsupported")
		return "0"
	}
	length := t.expr(call.Args[1], pre, indent)
	// make([]T, n, c) reserves c, and the memory is fresh all the way to it:
	// that spare room is exactly what append may write into.
	capacity := length
	if len(call.Args) > 2 {
		capacity = t.expr(call.Args[2], pre, indent)
	}
	tmp := t.allocSlice(length, capacity, field, pre, indent)
	t.inhaleSliceTag(tmp, t.ti.at(call.GetSpan()), pre, indent)
	return tmp
}

// inhaleSliceTag records the dynamic type tag of a freshly allocated slice
// header when that slice type appears in a type assertion in this package.
func (t *translator) inhaleSliceTag(tmp string, typ types.Type, pre *[]string, indent string) {
	if typ == nil || t.ti == nil {
		return
	}
	if t.sliceAssertTags == nil {
		t.sliceAssertTags = map[string]bool{}
		for _, gf := range t.ti.goFiles {
			ast.Inspect(gf, func(n ast.Node) bool {
				ta, ok := n.(*ast.TypeAssertExpr)
				if !ok || ta.Type == nil {
					return true
				}
				if ty := t.ti.goInfo.TypeOf(ta.Type); ty != nil {
					if _, isSl := ty.Underlying().(*types.Slice); isSl {
						if k := t.tagKey(ty); k != "" {
							t.sliceAssertTags[k] = true
						}
					}
				}
				return true
			})
		}
	}
	if k := t.tagKey(typ); k != "" && t.sliceAssertTags[k] {
		*pre = append(*pre, fmt.Sprintf("%sinhale typeOf(%s) == %d", indent, tmp, t.tagOf(k)))
	}
}

// makeMap allocates an empty map: an object holding Viper's own Map, so
// that two Gno variables naming it see each other's writes.
func (t *translator) makeMap(typ types.Type, call *gnolang.CallExpr, pre *[]string, indent string) string {
	if t.floatMapKey(typ, call.GetSpan()) {
		return "0"
	}
	if t.nopanicOn() {
		if what := t.nopanicMapKey(typ); what != "" {
			t.nopanicRefuse(call.GetSpan(), what)
			return "0"
		}
	}
	if len(call.Args) >= 2 {
		// Evaluate the capacity hint for side effects and nopanic checks (e.g. 1/n).
		t.expr(call.Args[1], pre, indent)
	}
	field := t.mapField(typ)
	if field == "" {
		t.errorf(call.GetSpan(), "a map with this key or value type is unsupported")
		return "0"
	}
	tmp := t.fresh("Ref")
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Ref", indent, tmp),
		fmt.Sprintf("%s%s := new(%s)", indent, tmp, field),
		fmt.Sprintf("%s%s.%s := %s()", indent, tmp, field, t.mapTypeOf(typ)))
	*pre = append(*pre, t.stamp(tmp, indent)...)
	return tmp
}

// deleteMap translates delete(m, k). A nil map is a no-op; a non-nil map
// checks realm write ownership and calls a per-type Viper helper method whose
// postconditions remove k from domain(m.<field>) while preserving all other
// entries and updating |m.<field>|.
func (t *translator) deleteMap(call *gnolang.CallExpr, pre *[]string, indent string) string {
	if len(call.Args) != 2 {
		t.errorf(call.GetSpan(), "delete takes a map and a key")
		return ""
	}
	mt := nonNil(t.ti.at(call.Args[0].GetSpan()))
	if !isMapType(mt) {
		t.errorf(call.GetSpan(), "delete takes a map")
		return ""
	}
	if t.floatMapKey(mt, call.GetSpan()) {
		return ""
	}
	if t.nopanicOn() {
		if what := t.nopanicMapKey(mt); what != "" {
			t.nopanicRefuse(call.GetSpan(), what)
			return ""
		}
	}
	field := t.mapField(mt)
	if field == "" {
		t.errorf(call.GetSpan(), "a map with this key or value type is unsupported")
		return ""
	}
	t.noteGlobalWriteTo(call.Args[0])
	m := t.expr(call.Args[0], pre, indent)
	k := t.valueExpr(call.Args[1], pre, indent)
	k, ok := t.mapKey(mt, k, call.Args[1].GetSpan())
	if !ok {
		return ""
	}
	*pre = append(*pre, t.sliceWriteCheck(call.Args[0], m, m+" != null", indent)...)
	name := t.mapDeleteHelper(mt, field)
	*pre = append(*pre, fmt.Sprintf("%s%s(%s, %s)", indent, name, m, k))
	return ""
}

// mapDeleteHelper declares the model of delete(m, k) for one map field type,
// once. Viper's Map has no built-in removal operator, so an abstract method
// specifies the exact domain, value, and cardinality postconditions.
func (t *translator) mapDeleteHelper(typ types.Type, field string) string {
	name := "mapDelete_" + strings.TrimPrefix(field, "map_")
	if t.helpers[name] != "" {
		return name
	}
	mt := nonNil(typ).(*types.Map)
	ktype := t.viperOf(mt.Key())
	t.helpers[name] = fmt.Sprintf(`
// %s models Gno's delete(m, k) on %s. A nil map is a no-op; otherwise k
// leaves the domain, every other key keeps its presence and value, and the
// map length drops by 1 iff k was present.
method %s(m: Ref, k: %s)
  requires m != null ==> acc(m.%s)
  ensures  m != null ==> acc(m.%s)
  ensures  m != null ==> !(k in domain(m.%s))
  ensures  m != null ==> (forall j: %s :: { j in domain(m.%s) } j != k ==> (j in domain(m.%s)) == (j in domain(old(m.%s))))
  ensures  m != null ==> (forall j: %s :: { m.%s[j] } j != k && (j in domain(m.%s)) ==> m.%s[j] == old(m.%s)[j])
  ensures  m != null ==> |m.%s| == |old(m.%s)| - (k in domain(old(m.%s)) ? 1 : 0)
`, name, field, name, ktype, field, field, field, ktype, field, field, field, ktype, field, field, field, field, field, field, field)
	t.helperOrder = append(t.helperOrder, name)
	return name
}

// nilSliceHelper declares the pure NilSlice domain tracking whether a slice
// header Ref represents a Go nil slice (`var s []T`, `[]T(nil)`, zero struct
// slice field, or `nil`) versus an allocated non-nil slice (`[]T{}`, `make`).
func (t *translator) nilSliceHelper() {
	const name = "isNilSlice"
	if t.helpers[name] != "" {
		return
	}
	t.helpers[name] = `
// A Go nil slice has length/capacity 0 (so it gets a zero header Ref) yet
// compares == nil, whereas []T{} and make([]T, 0) compare != nil.
domain NilSlice {
  function isNilSlice(s: Ref): Bool
  axiom nilSliceNull { isNilSlice(null) }
}
`
	t.helperOrder = append(t.helperOrder, name)
}

// allocSlice emits a fresh header over fresh backing memory, and the
// permission to every cell up to the capacity. The permissions are inhaled
// because the memory is new: nobody else can be holding them.
func (t *translator) allocSlice(length, capacity, field string, pre *[]string, indent string) string {
	tmp := t.fresh("Ref")
	// A bound variable shares the method's namespace in Viper, so a plain
	// `i` collides with a Gno local of that name.
	q := t.bound()
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Ref", indent, tmp),
		fmt.Sprintf("%s%s := new(slice_arr, slice_off, slice_len, slice_cap)", indent, tmp),
		fmt.Sprintf("%s%s.slice_off := 0", indent, tmp),
		fmt.Sprintf("%s%s.slice_len := %s", indent, tmp, length),
		fmt.Sprintf("%s%s.slice_cap := %s", indent, tmp, capacity),
		// Gno panics on a negative length or a capacity below it, so past
		// this point the bounds hold -- the same reading panic gets.
		fmt.Sprintf("%sinhale 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap", indent, tmp, tmp, tmp),
		fmt.Sprintf("%sinhale forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < %s ==> acc(aloc(%s.slice_arr, %s).%s)",
			indent, q, tmp, q, q, q, capacity, tmp, q, field))
	*pre = append(*pre, t.stamp(tmp, indent)...)
	if t.needsNilSlice {
		t.nilSliceHelper()
		*pre = append(*pre, fmt.Sprintf("%sinhale !isNilSlice(%s)", indent, tmp))
	}
	return tmp
}

// allocNilSlice emits a zero-length, zero-capacity header representing a Go
// nil slice (such as `[]T(nil)`), marking isNilSlice(tmp) when tracked.
func (t *translator) allocNilSlice(field string, pre *[]string, indent string) string {
	tmp := t.fresh("Ref")
	q := t.bound()
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Ref", indent, tmp),
		fmt.Sprintf("%s%s := new(slice_arr, slice_off, slice_len, slice_cap)", indent, tmp),
		fmt.Sprintf("%s%s.slice_off := 0", indent, tmp),
		fmt.Sprintf("%s%s.slice_len := 0", indent, tmp),
		fmt.Sprintf("%s%s.slice_cap := 0", indent, tmp),
		fmt.Sprintf("%sinhale 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap", indent, tmp, tmp, tmp),
		fmt.Sprintf("%sinhale forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < 0 ==> acc(aloc(%s.slice_arr, %s).%s)",
			indent, q, tmp, q, q, q, tmp, q, field))
	*pre = append(*pre, t.stamp(tmp, indent)...)
	if t.needsNilSlice {
		t.nilSliceHelper()
		*pre = append(*pre, fmt.Sprintf("%sinhale isNilSlice(%s)", indent, tmp))
	}
	return tmp
}

// allocStruct emits the statements that make target a fresh object of the
// named struct, with the given field values in declaration order.
func (t *translator) allocStruct(target, name string, values []string, indent string) []string {
	if t.refusedStructs[name] || t.siblingValueFieldRefused(name) {
		return nil // the use is refused; do not name fields nothing declares
	}
	owner := t.heapOwner(name)
	bare := t.bareStruct(name)
	t.heapFieldsFor(owner, t.structType[name], noSpan)
	fields := t.fields[name]
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = owner + "_" + f.name
	}
	out := []string{
		fmt.Sprintf("%s%s := new(%s)", indent, target, strings.Join(names, ", ")),
		fmt.Sprintf("%sinhale typeOf(%s) == %d", indent, target, t.tagOf("*"+structTag(name))),
	}
	out = append(out, t.stamp(target, indent)...)
	for i, f := range fields {
		slot := fmt.Sprintf("%s.%s_%s", target, owner, f.name)
		// A sliced array field owns a buffer from the moment the struct
		// exists: Go's zero value for [4]uint64 is four zeroes, not nil,
		// and a header pointing nowhere makes every read unprovable.
		// heapArray is keyed by the BARE type name, the one the selector
		// pass records under; only the field declarations are qualified.
		if n, heap := t.heapArray[bare+"_"+f.name]; heap {
			src, hdr := "", ""
			if i < len(values) && strings.HasPrefix(t.types[values[i]], "Seq[") {
				src = values[i] // a literal's array value, snapshotted by literalValues
			} else if i < len(values) && values[i] != "" && values[i] != "null" && values[i] != f.viper+"()" {
				hdr = values[i] // a copy from another heapArray header (same or different field/struct)
			}
			field, zero := t.arrayFieldElem(bare + "_" + f.name)
			out = append(out, t.allocArrayField(slot, n, src, hdr, field, zero, indent)...)
			continue
		}
		if i >= len(values) {
			continue
		}
		// A zero placeholder from a caller that knew only the sort (an
		// addressed `var t T`): an [N]T with N > 0 is never empty.
		val := values[i]
		if z := t.fieldZero(f); val == f.viper+"()" && z != "" {
			val = z
		}
		// A zero field of a type with pointer methods is a fresh object, as
		// Go's zero value is a usable one; null would be no location at all.
		if val == "null" {
			if lines, obj := t.zeroObject(bare, f.name, indent); obj != "" {
				out = append(out, lines...)
				out = append(out, fmt.Sprintf("%s%s := %s", indent, slot, obj))
				continue
			}
			if f.goTyp != nil {
				if _, isPtr := f.goTyp.(*types.Pointer); !isPtr && isAvlTree(f.goTyp) && t.assumedLib["avl_NewTree"] {
					obj := t.fresh("Ref")
					out = append(out,
						fmt.Sprintf("%svar %s: Ref", indent, obj),
						fmt.Sprintf("%s%s := avl_NewTree()", indent, obj),
						fmt.Sprintf("%sinhale typeOf(%s) == %d", indent, obj, t.tagOf("*avl.Tree")),
					)
					out = append(out, t.stamp(obj, indent)...)
					out = append(out, fmt.Sprintf("%s%s := %s", indent, slot, obj))
					continue
				}
			}
			// A zero slice field has length and capacity zero (like stmt.go's
			// `var s []T`), so `len(x.s)` and `append(x.s, v)` have a header.
			if f.goTyp != nil && isSliceType(f.goTyp) && f.cell == "" {
				obj := t.fresh("Ref")
				out = append(out,
					fmt.Sprintf("%svar %s: Ref", indent, obj),
					fmt.Sprintf("%s%s := new(slice_arr, slice_off, slice_len, slice_cap)", indent, obj),
					fmt.Sprintf("%s%s.slice_off := 0", indent, obj),
					fmt.Sprintf("%s%s.slice_len := 0", indent, obj),
					fmt.Sprintf("%s%s.slice_cap := 0", indent, obj))
				out = append(out, t.stamp(obj, indent)...)
				if t.needsNilSlice {
					t.nilSliceHelper()
					out = append(out, fmt.Sprintf("%sinhale isNilSlice(%s)", indent, obj))
				}
				out = append(out, fmt.Sprintf("%s%s := %s", indent, slot, obj))
				continue
			}
		}
		// An addressed field holds a cell of its own, allocated here so that
		// a later &x.f has something to name.
		if f.cell != "" {
			out = append(out,
				fmt.Sprintf("%s%s := new(%s)", indent, slot, f.cell),
				fmt.Sprintf("%s%s.%s := %s", indent, slot, f.cell, val))
			continue
		}
		out = append(out, fmt.Sprintf("%s%s := %s", indent, slot, val))
	}
	return out
}

// bareStruct is the unqualified name heapArray is keyed by.
func (t *translator) bareStruct(name string) string {
	if bare := t.structOwner(t.structType[name]); bare != "" {
		return bare
	}
	return name
}

// heapOwner is the one name a type's heap fields are declared and read
// under. It is the qualified name, not the bare one: p/sunspirit/md
// declares its own Builder and imports strings.Builder, so the bare name
// collides and one of the two would silently take the other's fields.
func (t *translator) heapOwner(key string) string { return key }

// compositeLit builds whatever the literal names. A struct is a value, an
// array is a value, and a slice is fresh memory with a header over it --
// three different things, so the kind is decided here rather than guessed
// at further down.
func (t *translator) compositeLit(x *gnolang.CompositeLitExpr, pre *[]string, indent string) string {
	if t.checkConstruct(x.GetSpan(), t.ti.at(x.GetSpan()), true) {
		return "0"
	}
	if t.refuseSiblingUse(t.ti.at(x.GetSpan()), x.GetSpan(), false) {
		return "null"
	}
	switch typ := nonNil(t.ti.at(x.GetSpan())).(type) {
	case *types.Array:
		return t.arrayLit(x, typ, pre, indent)
	case *types.Slice:
		return t.sliceLit(x, typ, pre, indent)
	case *types.Map:
		return t.mapLit(x, pre, indent)
	case *types.Pointer:
		// Only an elided element of a []*T, [N]*T or map[K]*T literal has a
		// pointer type: Go reads it as &T{...}.
		if isStructValue(typ.Elem()) {
			return t.elidedAddr(x, typ.Elem(), pre, indent)
		}
	}
	return t.structLit(x, pre, indent)
}

// elidedAddr is &T{...} for an elided element. The slot-field marking that
// &T{...} gets keys on the literal's own type, which is *T here, so a struct
// with a function field is refused rather than stored unchecked.
func (t *translator) elidedAddr(x *gnolang.CompositeLitExpr, elem types.Type, pre *[]string, indent string) string {
	if st, ok := elem.Underlying().(*types.Struct); ok {
		for i := 0; i < st.NumFields(); i++ {
			if _, fn := st.Field(i).Type().Underlying().(*types.Signature); fn {
				t.errorf(x.GetSpan(), "an elided &%s{...} element is unsupported: %s has a function field", structNameOfGo(elem), structNameOfGo(elem))
				return "null"
			}
		}
	}
	return t.structLitAddr(x, x.GetSpan(), elem, pre, indent)
}

// mapLit builds map[K]V{...}: a fresh object, then one entry at a time.
// Later keys win, as they do in Gno.
func (t *translator) mapLit(x *gnolang.CompositeLitExpr, pre *[]string, indent string) string {
	typ := t.ti.at(x.GetSpan())
	if t.floatMapKey(typ, x.GetSpan()) {
		return "0"
	}
	tmp := t.makeMap(typ, &gnolang.CallExpr{}, pre, indent)
	if tmp == "0" {
		return tmp
	}
	field := t.mapField(typ)
	for _, kv := range x.Elts {
		if kv.Key == nil {
			t.errorf(x.GetSpan(), "a map literal needs a key for every value")
			return "null"
		}
		k := t.valueExpr(kv.Key, pre, indent)
		v := t.valueExpr(kv.Value, pre, indent)
		if mt, ok := typ.Underlying().(*types.Map); ok {
			k, v = t.boxTo(mt.Key(), kv.Key, k), t.boxTo(mt.Elem(), kv.Value, v)
		}
		k, ok := t.mapKey(typ, k, kv.Key.GetSpan())
		if !ok {
			return "null"
		}
		*pre = append(*pre, fmt.Sprintf("%s%s.%s := %s.%s[%s := %s]", indent, tmp, field, tmp, field, k, v))
	}
	return tmp
}

// arrayLit builds [N]T{...}. An array is a value here, so the literal is a
// sequence; Go fills what the literal leaves out with the zero value, and
// a keyed element sets the index it names.
// maxLitArrayLen bounds constant array/slice literal expansion so adversarial
// sizes like `[1<<62]int{}` or `[]int{1<<62: 1}` fail cleanly instead of
// triggering a makeslice panic or OOM.
const maxLitArrayLen = 65536

func (t *translator) arrayLit(x *gnolang.CompositeLitExpr, typ *types.Array, pre *[]string, indent string) string {
	if typ.Len() < 0 || typ.Len() > maxLitArrayLen {
		t.errorf(x.GetSpan(), "array literal of length %d is unsupported (max %d)", typ.Len(), maxLitArrayLen)
		return "Seq()"
	}
	n := int(typ.Len())
	zero := t.zeroOfType(typ.Elem())
	if zero == "" {
		t.errorf(x.GetSpan(), "no zero value for the elements of %s", describeLit(x))
		return "Seq()"
	}
	at, ok := litIndices(x)
	if !ok {
		t.errorf(x.GetSpan(), "an array literal needs constant indices")
		return "Seq()"
	}
	values := make([]string, n)
	for i := range values {
		values[i] = zero
	}
	for i, kv := range x.Elts {
		if at[i] < 0 || at[i] >= n {
			t.errorf(x.GetSpan(), "index %d is outside %s", at[i], describeLit(x))
			return "Seq()"
		}
		values[at[i]] = t.elemValue(kv.Value, typ.Elem(), pre, indent)
	}
	if n == 0 {
		return fmt.Sprintf("Seq[%s]()", t.viperOf(typ.Elem()))
	}
	if n > longArray {
		return t.arrayConst(x.GetSpan(), values, zero, t.viperOf(typ.Elem()))
	}
	return fmt.Sprintf("Seq(%s)", strings.Join(values, ", "))
}

// longArray is the length past which an array literal becomes a declared
// function stating each element: Silicon stalls on a 128-element Seq(...)
// held across a loop (isaac's New) and not on one ensures per element.
const longArray = 16

// arrayConst declares the literal's helper, once per shape: a constant
// element is stated in it, any other is passed in as an argument.
func (t *translator) arrayConst(span gnolang.Span, values []string, zero, elem string) string {
	var params, args, ens []string
	for i, v := range values {
		if v != zero && !isConstArg(v) {
			p := fmt.Sprintf("e%d", i)
			params = append(params, p+": "+elem)
			args = append(args, v)
			v = p
		}
		ens = append(ens, fmt.Sprintf("  ensures result[%d] == %s\n", i, v))
	}
	h := fnv.New64a()
	h.Write([]byte(elem + "\n" + strings.Join(params, ",") + "\n" + strings.Join(ens, "")))
	name := fmt.Sprintf("arrLit_%016x", h.Sum64())
	decl := fmt.Sprintf("\n// a %d-element array literal\nfunction %s(%s): Seq[%s]\n  ensures |result| == %d\n%s",
		len(values), name, strings.Join(params, ", "), elem, len(values), strings.Join(ens, ""))
	switch t.helpers[name] {
	case "":
		t.helpers[name] = decl
		t.helperOrder = append(t.helperOrder, name)
	case decl:
	default:
		t.errorf(span, "two different array literals hash to %s; refusing rather than give one the other's elements", name)
	}
	return name + "(" + strings.Join(args, ", ") + ")"
}

// sliceLit builds []T{...}: fresh backing memory of exactly the literal's
// length, a header over it, and one write per element. Unlike an array it
// is not a value, so two literals are two distinct slices.
func (t *translator) sliceLit(x *gnolang.CompositeLitExpr, typ *types.Slice, pre *[]string, indent string) string {
	field := t.sliceElem(typ)
	if field == "" {
		t.errorf(x.GetSpan(), "no element field for %s", describeLit(x))
		return "null"
	}
	if n := len(x.Elts); n > 0 {
		keyed := 0
		for _, kv := range x.Elts {
			if kv.Key != nil {
				keyed++
			}
		}
		if keyed != 0 && keyed != n {
			t.errorf(x.GetSpan(), "a slice literal with indices on only some elements panics on the GnoVM: write all the indices or none")
			return "null"
		}
	}
	at, ok := litIndices(x)
	if !ok {
		t.errorf(x.GetSpan(), "a slice literal needs constant indices")
		return "null"
	}
	// The length is the highest index reached, which a key can push past
	// the number of elements written: []int{5: 1} has six.
	n := 0
	for _, i := range at {
		if i < 0 || i >= maxLitArrayLen {
			t.errorf(x.GetSpan(), "slice literal index %d is unsupported (max %d)", i, maxLitArrayLen-1)
			return "null"
		}
		if i+1 > n {
			n = i + 1
		}
	}
	zero := t.zeroOfType(typ.Elem())
	if zero == "" {
		t.errorf(x.GetSpan(), "no zero value for the elements of %s", describeLit(x))
		return "null"
	}
	values := make([]string, n)
	for i := range values {
		values[i] = zero
	}
	for i, kv := range x.Elts {
		values[at[i]] = t.elemValue(kv.Value, typ.Elem(), pre, indent)
	}

	size := strconv.Itoa(n)
	tmp := t.allocSlice(size, size, field, pre, indent)
	litType := t.ti.at(x.GetSpan())
	if litType == nil {
		litType = typ
	}
	t.inhaleSliceTag(tmp, litType, pre, indent)
	structVal := isStructValue(elemTypeOf(typ))
	for i, v := range values {
		if structVal {
			// A value-struct element records its value on the exact term a
			// callee's precondition reads: aloc(s.slice_arr, s.slice_off + i).
			*pre = append(*pre, fmt.Sprintf("%sinhale aloc(%s.slice_arr, %s.slice_off + %d).%s == %s", indent, tmp, tmp, i, field, v))
			continue
		}
		*pre = append(*pre, fmt.Sprintf("%saloc(%s.slice_arr, %d).%s := %s", indent, tmp, i, field, v))
	}
	if gnoTypeString(x.Type) == "chain.Coins" {
		eltAt := make([]gnolang.Expr, n)
		for i, kv := range x.Elts {
			eltAt[at[i]] = kv.Value
		}
		t.coinDenomFacts(x, typ, tmp, eltAt, values, pre, indent)
		if fact := t.coinAmountFact(tmp, x, typ, eltAt, values); fact != "" {
			*pre = append(*pre, fmt.Sprintf("%sinhale %s", indent, fact))
		}
	}
	return tmp
}

// fieldTermFromADT extracts the Viper expression for field idx of an already
// evaluated struct ADT value without re-evaluating any Gno AST expression.
func (t *translator) fieldTermFromADT(val, key string, idx int, fieldName string) string {
	ctor := ctorName(key)
	if rest, ok := strings.CutPrefix(val, ctor+"("); ok && strings.HasSuffix(rest, ")") {
		inner := rest[:len(rest)-1]
		args := splitTopLevelCommas(inner)
		if idx >= 0 && idx < len(args) {
			return strings.TrimSpace(args[idx])
		}
	}
	return fmt.Sprintf("(%s).%s", val, destructor(key, fieldName))
}

func splitTopLevelCommas(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

// coinAmountFact pins chain_Coins_AmountOf for a chain.Coins literal whose
// elements occupy contiguous runtime slots with distinct constant denoms.
// Duplicate denoms panic in GnoVM Coins.AmountOf, and sparse zero slots are
// invalid, so both cases emit no AmountOf fact.
func (t *translator) coinAmountFact(tmp string, x *gnolang.CompositeLitExpr, typ *types.Slice, eltAt []gnolang.Expr, values []string) string {
	if gnoTypeString(x.Type) != "chain.Coins" || !t.pure["chain_Coins_AmountOf"] {
		return ""
	}
	st, ok := nonNil(typ.Elem()).Underlying().(*types.Struct)
	if !ok {
		return ""
	}
	coinKey := t.structKeyOf(typ.Elem())
	if coinKey == "" {
		return ""
	}
	denomIdx, amountIdx := -1, -1
	for i := 0; i < st.NumFields(); i++ {
		switch st.Field(i).Name() {
		case "Denom":
			denomIdx = i
		case "Amount":
			amountIdx = i
		}
	}
	if denomIdx < 0 || amountIdx < 0 {
		return ""
	}
	type coinGroup struct{ d, sum string }
	var groups []coinGroup
	seen := map[string]bool{}
	for idx, el := range eltAt {
		if el == nil {
			// Sparse zero Coin{"", 0} in a keyed literal: do not pin AmountOf.
			return ""
		}
		d, ok := coinAmountDenom(el, denomIdx, amountIdx)
		if !ok {
			return ""
		}
		if seen[d] {
			// GnoVM Coins.AmountOf panics on duplicate denoms; never sum them.
			return ""
		}
		seen[d] = true
		a := t.fieldTermFromADT(values[idx], coinKey, amountIdx, "Amount")
		groups = append(groups, coinGroup{d, a})
	}
	if len(groups) == 0 {
		return ""
	}
	sum := "0"
	for i := len(groups) - 1; i >= 0; i-- {
		sum = fmt.Sprintf("(d == %s ? %s : %s)", groups[i].d, groups[i].sum, sum)
	}
	return fmt.Sprintf("forall d: Seq[Int] :: {chain_Coins_AmountOf(%s, d)} chain_Coins_AmountOf(%s, d) == %s", tmp, tmp, sum)
}

// coinAmountDenom checks that e is a chain.Coin literal with a constant string
// denom and returns its Viper string literal encoding without re-evaluating any
// side-effecting subexpression.
func coinAmountDenom(e gnolang.Expr, denomIdx, amountIdx int) (string, bool) {
	cv, ok := e.(*gnolang.CompositeLitExpr)
	if !ok {
		return "", false
	}
	denom := ""
	haveDenom, haveAmount := false, false
	next := 0
	for _, kv := range cv.Elts {
		idx := next
		if kv.Key != nil {
			name, ok := kv.Key.(*gnolang.NameExpr)
			if !ok {
				return "", false
			}
			switch string(name.Name) {
			case "Denom":
				idx = denomIdx
			case "Amount":
				idx = amountIdx
			default:
				return "", false
			}
		}
		switch {
		case idx == denomIdx && !haveDenom:
			lit, ok := kv.Value.(*gnolang.BasicLitExpr)
			if !ok {
				return "", false
			}
			denom = stringLiteral(lit.Value)
			haveDenom = true
		case idx == amountIdx && !haveAmount:
			haveAmount = true
		default:
			return "", false
		}
		next++
	}
	if !haveDenom || !haveAmount {
		return "", false
	}
	return denom, true
}

// elemValue translates one element of a slice or array literal. An
// interface element holds a reference, so a basic or struct value is boxed.
func (t *translator) elemValue(e gnolang.Expr, elem types.Type, pre *[]string, indent string) string {
	v := t.valueExpr(e, pre, indent)
	if types.IsInterface(elem) {
		v = t.box(v, t.ti.at(e.GetSpan()))
	}
	return v
}

// litIndices places each element of a composite literal. Go keeps a running
// index: a key sets it, and every element lands at it and moves it on. So
// in []int{5: 1, 2} the 2 is at index 6, not at index 1.
func litIndices(x *gnolang.CompositeLitExpr) ([]int, bool) {
	out := make([]int, len(x.Elts))
	next := 0
	for i, kv := range x.Elts {
		if kv.Key != nil {
			k, ok := constIndex(kv.Key)
			if !ok {
				return nil, false
			}
			next = k
		}
		out[i] = next
		next++
	}
	return out, true
}

// constIndex reads a keyed element's index, which Go requires to be a
// constant.
func constIndex(e gnolang.Expr) (int, bool) {
	switch k := e.(type) {
	case *gnolang.BasicLitExpr:
		n, err := strconv.ParseInt(strings.TrimSpace(k.Value), 0, 0) // 010 is eight
		return int(n), err == nil
	case *gnolang.ConstExpr:
		n, err := strconv.ParseInt(strings.TrimSpace(k.Source.String()), 0, 0)
		return int(n), err == nil
	default:
		unlisted(e, 0) // false: the caller refuses it
	}
	return 0, false
}

// structLit builds a struct value: T{a, b} and T{F: v} become constructor
// calls, with Go's zero value for whatever the literal leaves out.
func (t *translator) structLit(x *gnolang.CompositeLitExpr, pre *[]string, indent string) string {
	name := strings.TrimSuffix(t.adtFor(t.ti.at(x.GetSpan())), "_v")
	if name == "" {
		name = dblUnderscore(gnoTypeString(x.Type))
	}
	fields, ok := t.fields[name]
	if !ok {
		// struct{}{} has exactly one value and carries no information. It
		// is how a tree is used as a set, so it earns a value of its own:
		// a constant, distinct from nil, equal to every other occurrence.
		if isEmptyStruct(t.ti.at(x.GetSpan())) {
			return t.unitValue()
		}
		t.errorf(x.GetSpan(), "composite literal of %s is unsupported", describeLit(x))
		return "0"
	}
	if t.refuseShared(x.GetSpan(), t.ti.at(x.GetSpan())) {
		return "0"
	}
	values := t.literalValues(x, name, fields, pre, indent)
	return fmt.Sprintf("%s(%s)", ctorName(name), strings.Join(values, ", "))
}

// literalValues resolves a composite literal's fields, keyed or positional,
// filling in Go's zero value for whatever is omitted.
func (t *translator) literalValues(x *gnolang.CompositeLitExpr, owner string, fields []structField, pre *[]string, indent string) []string {
	// Ensure every struct literal path (including addressed local structs via
	// defineBoxedStruct) binds any `// @ slot C` field values to their fit checks.
	t.markSlotLit(x)
	values := make([]string, len(fields))
	for i, f := range fields {
		values[i] = t.fieldZero(f)
		if values[i] == "" {
			t.errorf(x.GetSpan(), "no zero value for field %s", f.name)
			values[i] = "null"
		}
	}
	for i, kv := range x.Elts {
		idx := i
		if kv.Key != nil {
			key, ok := kv.Key.(*gnolang.NameExpr)
			if !ok {
				t.errorf(x.GetSpan(), "unsupported literal key")
				continue
			}
			idx = -1
			for j, f := range fields {
				if f.name == string(key.Name) {
					idx = j
					break
				}
			}
			if idx < 0 {
				t.errorf(x.GetSpan(), "unknown field %s", key.Name)
				continue
			}
		}
		if idx < len(values) {
			values[idx] = t.expr(kv.Value, pre, indent)
			// An interface field holds a reference: a value is boxed, as on assignment.
			values[idx] = t.boxTo(fields[idx].goTyp, kv.Value, values[idx])
			// A sliced array field copies the value's elements into its buffer.
			if _, heap := t.heapArray[t.bareStruct(owner)+"_"+fields[idx].name]; heap {
				if vt := t.viperTypeAt(kv.Value); strings.HasPrefix(vt, "Seq[") {
					snap := t.fresh(vt)
					*pre = append(*pre, fmt.Sprintf("%svar %s: %s", indent, snap, vt),
						fmt.Sprintf("%s%s := %s", indent, snap, values[idx]))
					values[idx] = snap
				}
			}
			// A field whose address is taken somewhere holds a reference to
			// a heap object, so a VALUE written into it needs one allocated
			// -- as assignment already does. Storing the ADT put a
			// uint256_Uint_v where a Ref was declared, which cost
			// p/onbloc/int256 the whole file.
			if key := t.refStruct[owner+"_"+fields[idx].name]; key != "" &&
				fields[idx].viper == "Ref" && isStructValue(t.ti.at(kv.Value.GetSpan())) {
				fresh := t.fresh("Ref")
				*pre = append(*pre, fmt.Sprintf("%svar %s: Ref", indent, fresh))
				*pre = append(*pre, t.allocStruct(fresh, key, t.fieldsOfValue(values[idx], key, false), indent)...)
				values[idx] = fresh
			}
		}
	}
	return values
}

func describeLit(x *gnolang.CompositeLitExpr) string {
	if name := gnoTypeString(x.Type); name != "" {
		return name
	}
	return "a non-struct type"
}

// newObject translates new(T): a fresh zeroed object. A struct is its
// fields, so the reference is the object; anything else is the one-cell
// object a pointer to a non-struct already points at.
func (t *translator) newObject(call *gnolang.CallExpr, pre *[]string, indent string) string {
	if len(call.Args) != 1 {
		t.errorf(call.GetSpan(), "new needs one type")
		return "0"
	}
	ptr, ok := nonNil(t.ti.at(call.GetSpan())).(*types.Pointer)
	if !ok {
		t.errorf(call.GetSpan(), "new of this type is unsupported")
		return "0"
	}
	if t.checkConstruct(call.GetSpan(), ptr.Elem(), true) {
		return "0"
	}
	if t.refuseSiblingUse(ptr.Elem(), call.GetSpan(), true) {
		return "null"
	}
	tmp := t.fresh("Ref")
	*pre = append(*pre, fmt.Sprintf("%svar %s: Ref", indent, tmp))

	name := t.typeNameOf(ptr.Elem())
	if name != "" && t.fields[name] == nil {
		t.adtFor(ptr.Elem()) // a foreign struct: declare its fields before using them
	}
	if name != "" && t.fields[name] != nil {
		values := make([]string, len(t.fields[name]))
		for i, f := range t.fields[name] {
			if values[i] = t.fieldZero(f); values[i] == "" {
				t.errorf(call.GetSpan(), "new(%s): no zero value for field %s", name, f.name)
				return "0"
			}
		}
		*pre = append(*pre, t.allocStruct(tmp, name, values, indent)...)
		return tmp
	}
	field := ptrField(t.viperOf(ptr.Elem()))
	if field == "" {
		t.errorf(call.GetSpan(), "new of this type is unsupported")
		return "0"
	}
	zero := t.zeroOfType(ptr.Elem())
	if zero == "" {
		t.errorf(call.GetSpan(), "new of this type is unsupported: no zero value")
		return "0"
	}
	*pre = append(*pre,
		fmt.Sprintf("%s%s := new(%s)", indent, tmp, field),
		fmt.Sprintf("%s%s.%s := %s", indent, tmp, field, zero))
	*pre = append(*pre, t.stamp(tmp, indent)...)
	return tmp
}

// copySlice translates copy(dst, src). Requiring write on the destination
// and a read share of the source makes the two ranges disjoint, so Go's
// overlapping copy is refused rather than modelled as if it were not.
func (t *translator) copySlice(call *gnolang.CallExpr, pre *[]string, indent string) string {
	if len(call.Args) != 2 {
		t.errorf(call.GetSpan(), "copy needs a destination and a source")
		return "0"
	}
	if v := t.realmValueIn(call.Args[1]); v != nil {
		t.markRealmTainted(t.localRootName(call.Args[0]))
		t.markRealmTainted(anyLocal) // another name may hold the same list
		if t.persists(call.Args[0]) || t.persistsRef(call.Args[0]) || t.realmTainted[keptLocal] {
			t.errorf(call.GetSpan(), "unsupported: copying the realm value %s into %s: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(v), exprSrc(call.Args[0]))
			return "0"
		}
	} else {
		t.noteFromKept(call.Args[1], t.ti.at(call.Args[1].GetSpan()))
	}
	if t.chainCoinsPureActive() && t.ti != nil && isChainCoinsOrCoinSlice(t.ti.at(call.Args[0].GetSpan())) {
		t.errorf(call.GetSpan(), "mutating an element of chain.Coins via copy is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice")
		return "0"
	}
	field := t.sliceElem(t.ti.at(call.Args[0].GetSpan()))
	if field == "" {
		t.errorf(call.GetSpan(), "copying into this value is unsupported")
		return "0"
	}
	srcTyp := t.ti.at(call.Args[1].GetSpan())
	if t.sliceElem(srcTyp) != field {
		if field == "elem_Int" && isStringy(srcTyp) {
			name := t.copyFromStrHelper()
			dst := t.expr(call.Args[0], pre, indent)
			src := t.expr(call.Args[1], pre, indent)
			tmp := t.fresh("Int")
			*pre = append(*pre, t.sliceWriteCheck(call.Args[0], dst,
				fmt.Sprintf("%s.slice_len > 0 && |%s| > 0", dst, src), indent)...)
			*pre = append(*pre,
				fmt.Sprintf("%svar %s: Int", indent, tmp),
				fmt.Sprintf("%s%s := %s(%s, %s)", indent, tmp, name, dst, src))
			return tmp
		}
		t.errorf(call.GetSpan(), "copy from %v into %s is unsupported", srcTyp, field)
		return "0"
	}
	name := t.copyHelper(field)
	dst := t.expr(call.Args[0], pre, indent)
	src := t.expr(call.Args[1], pre, indent)
	tmp := t.fresh("Int")
	*pre = append(*pre, t.sliceWriteCheck(call.Args[0], dst,
		fmt.Sprintf("%s.slice_len > 0 && %s.slice_len > 0", dst, src), indent)...)
	*pre = append(*pre,
		fmt.Sprintf("%svar %s: Int", indent, tmp),
		fmt.Sprintf("%s%s := %s(%s, %s)", indent, tmp, name, dst, src))
	return tmp
}

// copyHelper declares the model of copy for one element type, once.
func (t *translator) copyHelper(field string) string {
	elem := strings.TrimPrefix(field, "elem_")
	name := "copy" + elem
	if t.helpers[name] != "" {
		return name
	}
	t.viewHelper(elem) // its postconditions read the view, as append's do
	t.helpers[name] = fmt.Sprintf(`
// %s models Gno's copy on slices of %s. The destination is held for
// writing and the source for reading, so the two cannot overlap: an
// overlapping copy is refused rather than modelled as a disjoint one.
method %s(d: Ref, s: Ref) returns (n: Int)
  requires acc(d.slice_arr) && acc(d.slice_off) && acc(d.slice_len) && acc(d.slice_cap)
  requires acc(s.slice_arr, 1/2) && acc(s.slice_off, 1/2) && acc(s.slice_len, 1/2) && acc(s.slice_cap, 1/2)
  requires d.slice_len >= 0 && s.slice_len >= 0
  requires forall k: Int :: { aloc(d.slice_arr, k) } d.slice_off <= k && k < d.slice_off + d.slice_len ==>
             acc(aloc(d.slice_arr, k).%s)
  requires forall k: Int :: { aloc(s.slice_arr, k) } s.slice_off <= k && k < s.slice_off + s.slice_len ==>
             acc(aloc(s.slice_arr, k).%s, 1/2)
  ensures  acc(d.slice_arr) && acc(d.slice_off) && acc(d.slice_len) && acc(d.slice_cap)
  ensures  acc(s.slice_arr, 1/2) && acc(s.slice_off, 1/2) && acc(s.slice_len, 1/2) && acc(s.slice_cap, 1/2)
  ensures  d.slice_arr == old(d.slice_arr) && d.slice_off == old(d.slice_off)
  ensures  d.slice_len == old(d.slice_len) && d.slice_cap == old(d.slice_cap)
  ensures  s.slice_arr == old(s.slice_arr) && s.slice_off == old(s.slice_off)
  ensures  s.slice_len == old(s.slice_len) && s.slice_cap == old(s.slice_cap)
  ensures  forall k: Int :: { aloc(d.slice_arr, k) } d.slice_off <= k && k < d.slice_off + d.slice_len ==>
             acc(aloc(d.slice_arr, k).%s)
  ensures  forall k: Int :: { aloc(s.slice_arr, k) } s.slice_off <= k && k < s.slice_off + s.slice_len ==>
             acc(aloc(s.slice_arr, k).%s, 1/2)
  ensures  n == (d.slice_len < s.slice_len ? d.slice_len : s.slice_len)
  ensures  view%s(s) == old(view%s(s))
  ensures  view%s(d) == old(view%s(s))[..n] ++ old(view%s(d))[n..]
`, name, elem, name, field, field, field, field, elem, elem, elem, elem, elem)
	t.helperOrder = append(t.helperOrder, name)
	return name
}

// copyFromStrHelper declares Gno's copy(dst []byte, src string) model once.
// Strings are immutable Seq[Int] values, so they never alias dst.
func (t *translator) copyFromStrHelper() string {
	const name = "copyFromStr"
	if t.helpers[name] != "" {
		return name
	}
	t.viewHelper("Int")
	t.helpers[name] = `
// copyFromStr models Gno's copy(dst []byte, src string). Because strings are
// immutable byte sequences (Seq[Int]), src cannot alias dst.
method copyFromStr(d: Ref, s: Seq[Int]) returns (n: Int)
  requires acc(d.slice_arr) && acc(d.slice_off) && acc(d.slice_len) && acc(d.slice_cap)
  requires d.slice_len >= 0
  requires forall k: Int :: { aloc(d.slice_arr, k) } d.slice_off <= k && k < d.slice_off + d.slice_len ==>
             acc(aloc(d.slice_arr, k).elem_Int)
  ensures  acc(d.slice_arr) && acc(d.slice_off) && acc(d.slice_len) && acc(d.slice_cap)
  ensures  d.slice_arr == old(d.slice_arr) && d.slice_off == old(d.slice_off)
  ensures  d.slice_len == old(d.slice_len) && d.slice_cap == old(d.slice_cap)
  ensures  forall k: Int :: { aloc(d.slice_arr, k) } d.slice_off <= k && k < d.slice_off + d.slice_len ==>
             acc(aloc(d.slice_arr, k).elem_Int)
  ensures  n == (d.slice_len < |s| ? d.slice_len : |s|)
  ensures  viewInt(d) == s[..n] ++ old(viewInt(d))[n..]
`
	t.helperOrder = append(t.helperOrder, name)
	return name
}

// globalSliceWF states the header bounds of a package slice before a write
// reads them. appendInt's precondition asks for the bounds, and the global's
// entry permissions grant the fields but not the facts (T123 round 2).
func (t *translator) globalSliceWF(dstExpr gnolang.Expr, dst, indent string) []string {
	n, ok := dstExpr.(*gnolang.NameExpr)
	if !ok || t.locals[string(n.Name)] || t.ti == nil || !t.ti.isGlobal(dstExpr.GetSpan()) {
		return nil
	}
	return []string{fmt.Sprintf("%sinhale %s.slice_off >= 0 && 0 <= %s.slice_len && %s.slice_len <= %s.slice_cap", indent, dst, dst, dst, dst)}
}

// isUnaliasedAppendCoinsLocal reports whether arg is a local chain.Coins
// variable declared inside t.curFD that is only initialized from nil/make(..., 0, ...),
// self-updated via `x = append(x, ...)`, or returned — never aliased, resliced,
// or passed to pure AmountOf/validCoins before append.
func (t *translator) isUnaliasedAppendCoinsLocal(arg gnolang.Expr) bool {
	nm, ok := arg.(*gnolang.NameExpr)
	if !ok || t.curFD == nil || t.curFD.Body == nil || t.ti == nil {
		return false
	}
	name := string(nm.Name)
	if !t.locals[name] || t.ti.isGlobal(nm.GetSpan()) {
		return false
	}
	if t.curFD.IsMethod && string(t.curFD.Recv.Name) == name {
		return false
	}
	for _, p := range t.curFD.Type.Params {
		if string(p.Name) == name {
			return false
		}
	}
	safe := true
	gnolang.Transcribe(&gnolang.BlockStmt{Body: t.curFD.Body}, func(ns []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if !safe || stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		id, ok := n.(*gnolang.NameExpr)
		if !ok || string(id.Name) != name {
			return n, gnolang.TRANS_CONTINUE
		}
		if len(ns) == 0 {
			safe = false
			return n, gnolang.TRANS_CONTINUE
		}
		parent := ns[len(ns)-1]
		switch p := parent.(type) {
		case *gnolang.ValueDecl:
			if len(p.Values) == 0 {
				return n, gnolang.TRANS_CONTINUE
			}
		case *gnolang.ReturnStmt:
			return n, gnolang.TRANS_CONTINUE
		case *gnolang.AssignStmt:
			if len(p.Lhs) == 1 && len(p.Rhs) == 1 && p.Lhs[0] == id {
				switch r := p.Rhs[0].(type) {
				case *gnolang.NameExpr:
					if t.ti.isUniverse(r, "nil") {
						return n, gnolang.TRANS_CONTINUE
					}
				case *gnolang.CallExpr:
					if fn, ok := r.Func.(*gnolang.NameExpr); ok && t.ti.isBuiltin(fn.GetSpan()) && (fn.Name == "make" || fn.Name == "append") {
						return n, gnolang.TRANS_CONTINUE
					}
				default:
					unlisted(p.Rhs[0], 0) // not safe, just below
				}
			}
		case *gnolang.CallExpr:
			if fn, ok := p.Func.(*gnolang.NameExpr); ok && t.ti.isBuiltin(fn.GetSpan()) && fn.Name == "append" && len(p.Args) >= 1 && p.Args[0] == id {
				if len(ns) >= 2 {
					if as, ok := ns[len(ns)-2].(*gnolang.AssignStmt); ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 && as.Rhs[0] == p {
						if lhs, ok := as.Lhs[0].(*gnolang.NameExpr); ok && string(lhs.Name) == name {
							return n, gnolang.TRANS_CONTINUE
						}
					}
				}
			}
			if fn, ok := p.Func.(*gnolang.NameExpr); ok && t.ti.isBuiltin(fn.GetSpan()) && (fn.Name == "len" || fn.Name == "cap") {
				return n, gnolang.TRANS_CONTINUE
			}
		default:
			unlisted(parent, 0) // not safe, just below
		}
		safe = false
		return n, gnolang.TRANS_CONTINUE
	})
	return safe
}

// appendSlice translates append(s, x). Gno's append either writes into the
// slice's spare capacity or moves the elements to fresh storage, and which
// one it did is observable only through another slice over the same backing
// array. The helper consumes the whole range up to the capacity, so no such
// slice can exist and the two cases cannot be told apart.
func (t *translator) appendSlice(call *gnolang.CallExpr, pre *[]string, indent string) string {
	for _, elem := range call.Args[1:] {
		if v := t.realmValueIn(elem); v != nil {
			t.markRealmTainted(anyLocal) // another name may hold the same list
			if t.persists(call.Args[0]) || t.persistsRef(call.Args[0]) || t.realmTainted[keptLocal] {
				t.errorf(call.GetSpan(), "unsupported: appending the realm value %s into %s: realm values are ephemeral (\"cannot persist realm value\")", exprSrc(v), exprSrc(call.Args[0]))
				return "0"
			}
		}
	}
	if t.chainCoinsPureActive() && t.ti != nil && len(call.Args) >= 1 && isChainCoinsOrCoinSlice(t.ti.at(call.Args[0].GetSpan())) && !t.isUnaliasedAppendCoinsLocal(call.Args[0]) {
		t.errorf(call.GetSpan(), "appending to an aliased or existing chain.Coins slice is unsupported while chain/banker or chain/origsend models AmountOf/validCoins as pure over the slice")
		return "0"
	}
	if call.Varg {
		if len(call.Args) != 2 {
			t.errorf(call.GetSpan(), "append with ... takes one slice")
			return "0"
		}
		field := t.sliceElem(t.ti.at(call.Args[0].GetSpan()))
		if field == "" || t.sliceElem(t.ti.at(call.Args[1].GetSpan())) != field {
			t.errorf(call.GetSpan(), "appending these two values is unsupported")
			return "0"
		}
		name := t.appendAllHelper(field)
		dst := t.expr(call.Args[0], pre, indent)
		src := t.expr(call.Args[1], pre, indent)
		tmp := t.fresh("Ref")
		*pre = append(*pre, t.sliceWriteCheck(call.Args[0], dst,
			fmt.Sprintf("%s.slice_len + %s.slice_len <= %s.slice_cap && %s.slice_len > 0", dst, src, dst, src), indent)...)
		*pre = append(*pre, t.globalSliceWF(call.Args[0], dst, indent)...)
		*pre = append(*pre,
			fmt.Sprintf("%svar %s: Ref", indent, tmp),
			fmt.Sprintf("%s%s := %s(%s, %s)", indent, tmp, name, dst, src))
		*pre = append(*pre, t.appendAllStamp(tmp, dst, src, indent)...)
		if t.needsNilSlice {
			t.nilSliceHelper()
			*pre = append(*pre, fmt.Sprintf("%sinhale isNilSlice(%s) == (isNilSlice(%s) && %s.slice_len == 0)", indent, tmp, dst, src))
		}
		return tmp
	}
	if len(call.Args) < 2 {
		t.errorf(call.GetSpan(), "append with nothing to append is unsupported")
		return "0"
	}
	field := t.sliceElem(t.ti.at(call.Args[0].GetSpan()))
	if field == "" {
		t.errorf(call.GetSpan(), "appending to this value is unsupported")
		return "0"
	}
	name := t.appendHelper(field)
	cur := t.expr(call.Args[0], pre, indent)
	slElem := elemTypeOf(t.ti.at(call.Args[0].GetSpan()))
	// append(s, a, b) is append(append(s, a), b).
	for i, a := range call.Args[1:] {
		arg := t.valueExpr(a, pre, indent)
		if slElem != nil {
			arg = t.boxTo(slElem, a, arg)
		}
		tmp := t.fresh("Ref")
		if i == 0 {
			*pre = append(*pre, t.sliceWriteCheck(call.Args[0], cur,
				fmt.Sprintf("%s.slice_len < %s.slice_cap", cur, cur), indent)...)
			*pre = append(*pre, t.globalSliceWF(call.Args[0], cur, indent)...)
		}
		*pre = append(*pre,
			fmt.Sprintf("%svar %s: Ref", indent, tmp),
			fmt.Sprintf("%s%s := %s(%s, %s)", indent, tmp, name, cur, arg))
		*pre = append(*pre, t.appendStamp(tmp, indent)...)
		if t.needsNilSlice {
			t.nilSliceHelper()
			*pre = append(*pre, fmt.Sprintf("%sinhale !isNilSlice(%s)", indent, tmp))
		}
		cur = tmp
	}
	return cur
}

// appendAllHelper models append(s, x...). The source is held for reading
// while the destination is held for writing, so the two cannot be the same
// slice: append(s, s...) is refused rather than modelled as if it were not.
func (t *translator) appendAllHelper(field string) string {
	elem := strings.TrimPrefix(field, "elem_")
	name := "appendAll" + elem
	if t.helpers[name] != "" {
		return name
	}
	t.viewHelper(elem)
	t.helpers[name] = fmt.Sprintf(`
// %s models Gno's append(s, x...) on slices of %s.
method %s(s: Ref, x: Ref) returns (r: Ref)
  requires acc(s.slice_arr) && acc(s.slice_off) && acc(s.slice_len) && acc(s.slice_cap)
  requires acc(x.slice_arr, 1/2) && acc(x.slice_off, 1/2) && acc(x.slice_len, 1/2) && acc(x.slice_cap, 1/2)
  requires s.slice_off >= 0 && 0 <= s.slice_len && s.slice_len <= s.slice_cap
  requires x.slice_off >= 0 && 0 <= x.slice_len
  requires forall k: Int :: { aloc(s.slice_arr, k) } s.slice_off <= k && k < s.slice_off + s.slice_cap ==>
             acc(aloc(s.slice_arr, k).%s)
  requires forall k: Int :: { aloc(x.slice_arr, k) } x.slice_off <= k && k < x.slice_off + x.slice_len ==>
             acc(aloc(x.slice_arr, k).%s, 1/2)
  ensures  r != null
  ensures  acc(r.slice_arr) && acc(r.slice_off) && acc(r.slice_len) && acc(r.slice_cap)
  ensures  acc(x.slice_arr, 1/2) && acc(x.slice_off, 1/2) && acc(x.slice_len, 1/2) && acc(x.slice_cap, 1/2)
  ensures  x.slice_arr == old(x.slice_arr) && x.slice_off == old(x.slice_off)
  ensures  x.slice_len == old(x.slice_len) && x.slice_cap == old(x.slice_cap)
  ensures  forall k: Int :: { aloc(x.slice_arr, k) } x.slice_off <= k && k < x.slice_off + x.slice_len ==>
             acc(aloc(x.slice_arr, k).%s, 1/2)
  ensures  r.slice_off >= 0 && r.slice_len == old(s.slice_len) + old(x.slice_len)
  ensures  r.slice_len <= r.slice_cap
  ensures  forall k: Int :: { aloc(r.slice_arr, k) } r.slice_off <= k && k < r.slice_off + r.slice_cap ==>
             acc(aloc(r.slice_arr, k).%s)
  ensures  view%s(x) == old(view%s(x))
  ensures  view%s(r) == old(view%s(s)) ++ old(view%s(x))
`, name, elem, name, field, field, field, field, elem, elem, elem, elem, elem)
	t.helperOrder = append(t.helperOrder, name)
	return name
}

// viewHelper declares the ghost view for an element type the prelude does
// not cover, which is every slice of struct values. Same shape as viewInt:
// bodyless, pinned by its postconditions.
func (t *translator) viewHelper(elem string) {
	name := "view" + elem
	if t.helpers[name] != "" {
		return
	}
	switch elem {
	case "Int", "Bool", "Str", "Ref":
		return // declared in the prelude
	}
	t.helpers[name] = fmt.Sprintf(`
// %s is the contents of a slice of %s, as a sequence.
function %s(s: Ref): Seq[%s]
  requires acc(s.slice_arr, wildcard) && acc(s.slice_off, wildcard) && acc(s.slice_len, wildcard)
  requires forall k: Int :: { aloc(s.slice_arr, k) } s.slice_off <= k && k < s.slice_off + s.slice_len ==>
             acc(aloc(s.slice_arr, k).elem_%s, 1/4)
  ensures  |result| == (s.slice_len > 0 ? s.slice_len : 0)
  ensures  forall k: Int :: { result[k] } 0 <= k && k < s.slice_len ==>
             result[k] == aloc(s.slice_arr, s.slice_off + k).elem_%s
`, name, elem, name, t.elemViper(elem), elem, elem)
	t.helperOrder = append(t.helperOrder, name)
}

// appendHelper declares the model of append for one element type, once.
func (t *translator) appendHelper(field string) string {
	elem := strings.TrimPrefix(field, "elem_")
	name := "append" + elem
	if t.helpers[name] != "" {
		return name
	}
	t.viewHelper(elem)
	viper := t.elemViper(elem)
	t.helpers[name] = fmt.Sprintf(`
// %s models Gno's append on a slice of %s. It consumes the slice it is
// given -- the header and the whole backing range up to the capacity -- and
// returns the result. Demanding all of it is what makes "wrote into the
// spare room" and "moved to fresh storage" indistinguishable, which is the
// only honest model without tracking who else can see that room.
method %s(s: Ref, x: %s) returns (r: Ref)
  requires acc(s.slice_arr) && acc(s.slice_off) && acc(s.slice_len) && acc(s.slice_cap)
  requires s.slice_off >= 0 && 0 <= s.slice_len && s.slice_len <= s.slice_cap
  requires forall k: Int :: { aloc(s.slice_arr, k) } s.slice_off <= k && k < s.slice_off + s.slice_cap ==>
             acc(aloc(s.slice_arr, k).%s)
  ensures  r != null
  ensures  acc(r.slice_arr) && acc(r.slice_off) && acc(r.slice_len) && acc(r.slice_cap)
  ensures  r.slice_off >= 0 && r.slice_len == old(s.slice_len) + 1
  ensures  r.slice_len <= r.slice_cap
  ensures  forall k: Int :: { aloc(r.slice_arr, k) } r.slice_off <= k && k < r.slice_off + r.slice_cap ==>
             acc(aloc(r.slice_arr, k).%s)
  ensures  view%s(r) == old(view%s(s)) ++ Seq(x)
`, name, viper, name, viper, field, field, elem, elem)
	t.helperOrder = append(t.helperOrder, name)
	return name
}

// allocArrayField builds the header and buffer for an array field the
// package slices, and fills it from the array value src, from the buffer
// under the header hdr, or with zeroes as Go does when both are empty.
func (t *translator) allocArrayField(slot string, n int64, src, hdr, field, zero, indent string) []string {
	q := t.bound()
	val := zero
	switch {
	case src != "":
		val = fmt.Sprintf("%s[%s]", src, q)
	case hdr != "":
		val = fmt.Sprintf("aloc(%s.slice_arr, %s.slice_off + %s).%s", hdr, hdr, q, field)
	}
	out := []string{
		fmt.Sprintf("%s%s := new(slice_arr, slice_off, slice_len, slice_cap)", indent, slot),
		fmt.Sprintf("%s%s.slice_off := 0", indent, slot),
		fmt.Sprintf("%s%s.slice_len := %d", indent, slot, n),
		fmt.Sprintf("%s%s.slice_cap := %d", indent, slot, n),
		fmt.Sprintf("%sinhale forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < %d ==> acc(aloc(%s.slice_arr, %s).%s)",
			indent, q, slot, q, q, q, n, slot, q, field),
	}
	if val == "" {
		return out // no zero to state: the elements stay unknown
	}
	return append(out, fmt.Sprintf("%sinhale forall %s: Int :: { aloc(%s.slice_arr, %s) } 0 <= %s && %s < %d ==> aloc(%s.slice_arr, %s).%s == %s",
		indent, q, slot, q, q, q, n, slot, q, field, val))
}

// arrayFieldElem is the element field and zero of a sliced array field:
// the element type says which, as it does for any slice.
func (t *translator) arrayFieldElem(key string) (field, zero string) {
	if elem := t.heapArrayElem[key]; elem != nil {
		if field = t.sliceElem(types.NewSlice(elem)); field != "" {
			return field, t.zeroOfType(elem)
		}
	}
	return "elem_Int", "0"
}

// boxArr is a local array something slices: it lives from its declaration
// in a header over a fresh buffer of n elements, so `a[lo:hi]` and `a` are
// one memory. field and zero are its element's, as for a slice.
type boxArr struct {
	n           int64
	field, zero string
}

// arrBox is the header a boxed array local lives in, when e names one.
func (t *translator) arrBox(e gnolang.Expr) (string, boxArr, bool) {
	n, ok := e.(*gnolang.NameExpr)
	if !ok {
		return "", boxArr{}, false
	}
	ba, boxed := t.boxedArr[string(n.Name)]
	if !boxed || !isArrayType(t.ti.at(e.GetSpan())) || t.ti.isGlobal(e.GetSpan()) {
		return "", boxArr{}, false
	}
	if loc, captured := t.arrCell[string(n.Name)]; captured {
		return loc, ba, true
	}
	return t.cellName(string(n.Name)), ba, true
}

// arrView is a boxed array read as a value: a snapshot of its buffer.
func (t *translator) arrView(hdr string, ba boxArr) string {
	elem := strings.TrimPrefix(ba.field, "elem_")
	t.viewHelper(elem)
	return fmt.Sprintf("view%s(%s)", elem, hdr)
}

// boxArrShape is the box an array type gets, or false when its elements
// have no slice field to live in.
func (t *translator) boxArrShape(typ types.Type) (boxArr, bool) {
	arr, ok := nonNil(typ).Underlying().(*types.Array)
	if !ok {
		return boxArr{}, false
	}
	field := t.sliceElem(types.NewSlice(arr.Elem()))
	if field == "" {
		return boxArr{}, false
	}
	return boxArr{n: arr.Len(), field: field, zero: t.zeroOfType(arr.Elem())}, true
}

// defineBoxedArr gives a boxed array its value: a fresh buffer at its
// declaration, or the new elements written into the one it has. src is a
// sequence variable, or "" for Go's zero value.
func (t *translator) defineBoxedArr(b *strings.Builder, indent, name string, ba boxArr, src string, fresh bool) {
	hdr := t.cellName(name)
	if loc, captured := t.arrCell[name]; captured {
		hdr, fresh = loc, false
	}
	if fresh || !t.locals[hdr] {
		if !t.locals[hdr] {
			t.locals[hdr], t.types[hdr] = true, "Ref"
			fmt.Fprintf(b, "%svar %s: Ref\n", indent, hdr)
		}
		writeAll(b, t.allocArrayField(hdr, ba.n, src, "", ba.field, ba.zero, indent))
		return
	}
	q := t.bound()
	loc := fmt.Sprintf("aloc(%s.slice_arr, %s)", hdr, q)
	rng := fmt.Sprintf("forall %s: Int :: { %s } %s.slice_off <= %s && %s < %s.slice_off + %d ==>", q, loc, hdr, q, q, hdr, ba.n)
	val := ba.zero
	if src != "" {
		val = fmt.Sprintf("%s[%s - %s.slice_off]", src, q, hdr)
	}
	fmt.Fprintf(b, "%sexhale %s acc(%s.%s)\n", indent, rng, loc, ba.field)
	if val == "" {
		fmt.Fprintf(b, "%sinhale %s acc(%s.%s)\n", indent, rng, loc, ba.field)
		return
	}
	fmt.Fprintf(b, "%sinhale %s acc(%s.%s) && %s.%s == %s\n", indent, rng, loc, ba.field, loc, ba.field, val)
}

// boxedArrValue evaluates the value bound for a boxed array into a sequence
// variable, the snapshot defineBoxedArr copies from.
func (t *translator) boxedArrValue(b *strings.Builder, rhs gnolang.Expr, pre *[]string, indent string) string {
	v := t.expr(rhs, pre, indent)
	typ := t.viperOf(t.ti.at(rhs.GetSpan()))
	if typ == "" {
		typ = "Seq[Int]"
	}
	tmp := t.fresh(typ)
	*pre = append(*pre, fmt.Sprintf("%svar %s: %s", indent, tmp, typ), fmt.Sprintf("%s%s := %s", indent, tmp, v))
	writeAll(b, *pre)
	*pre = nil
	return tmp
}
