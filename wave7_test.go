package main

import (
	"go/types"
	"strings"
	"testing"
)

// TestWave7NamedArrayLengths verifies that named array types (`type u256 [4]uint64`)
// get exact sequence length invariants in parameters, receivers, results, and locals.
func TestWave7NamedArrayLengths(t *testing.T) {
	src := `package p

type u256 [4]uint64

// @ ensures result == 4
func (x u256) Width() int {
	var y u256
	return len(x) + len(y) - 4
}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if !strings.Contains(vpr, "|x| == 4") {
		t.Fatalf("expected named array receiver length invariant |x| == 4:\n%s", vpr)
	}
}

// TestWave7ConfinedReadOnlyGlobalSlice verifies that an unexported, freshly
// initialized, read-only basic-slice package global does not trigger a false
// parameter-aliasing refusal when an entry function also owns a slice parameter,
// while an exported or escaping slice global MUST still be refused.
func TestWave7ConfinedReadOnlyGlobalSlice(t *testing.T) {
	okSrc := `package p

var table = []int{1, 2, 3}

// @ requires ownsAll(xs)
// @ ensures  ownsAll(xs)
func Pick(xs []int, i int) int {
	if i < 0 || i >= len(table) || len(xs) == 0 {
		return 0
	}
	return table[i] + xs[0]
}
`
	if _, errs := translateSrc(t, okSrc); len(errs) > 0 {
		t.Fatalf("confined read-only basic slice global should translate: %v", errs)
	}

	// Soundness: an exported global slice may be passed as xs by a caller and MUST still be refused.
	exportedSrc := `package p

var Table = []int{1, 2, 3}

// @ requires ownsAll(xs) && readsAll(Table, 1/2)
func Pick(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	return Table[0] + xs[0]
}
`
	if _, errs := translateSrc(t, exportedSrc); len(errs) == 0 {
		t.Fatal("exported global slice aliasing parameter must remain refused")
	}

	// Soundness: an unexported global slice that escapes via return may be passed back as xs and MUST still be refused.
	leakedSrc := `package p

var table = []int{1, 2, 3}

func Leak() []int { return table }

// @ requires ownsAll(xs) && readsAll(table, 1/2)
func Pick(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	return table[0] + xs[0]
}
`
	if _, errs := translateSrc(t, leakedSrc); len(errs) == 0 {
		t.Fatal("leaked global slice aliasing parameter must remain refused")
	}
}

// TestWave7ShadowedCapturedCells verifies that sibling switch/if branches
// declaring distinct mutated captured variables with the same name each
// allocate a fresh cell (rather than reusing the first branch's cell).
func TestWave7ShadowedCapturedCells(t *testing.T) {
	src := `package p

func apply(f func() int) int { return f() }

func Select(k int) int {
	switch k {
	case 1:
		v := 10
		return apply(func() int { v++; return v })
	default:
		v := 20
		return apply(func() int { v++; return v })
	}
}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if strings.Count(vpr, "new(ptr_Int)") < 2 {
		t.Fatalf("expected two distinct cell allocations for shadowed captured locals:\n%s", vpr)
	}
}

// TestWave7SliceTypeAssertionTagAndSpec verifies that slice literals/make
// inhale their dynamic typeOf tag when asserted from `any`, and that specs can
// write ownsAll/readsAll over `v.([]T)`, `s[i]` (`[][]T`), and `m[k]` (`map[K][]T`).
func TestWave7SliceTypeAssertionTagAndSpec(t *testing.T) {
	src := `package p

// @ requires v != nil && readsAll(v.([]int), 1/2)
// @ ensures  result >= 0
func FromAny(v any) int {
	xs := v.([]int)
	return len(xs)
}

// @ ensures result != nil
func MakeBoxed() any {
	return make([]int, 2)
}

// @ requires readsAll(rows, 1/4) && len(rows) > 0 && readsAll(rows[0], 1/4)
// @ ensures  result >= 0
func FirstRowLen(rows [][]string) int {
	return len(rows[0])
}

// @ requires reads(m, 1/2) && has(m, "k") && m["k"] != nil && readsAll(m["k"], 1/2)
// @ ensures  result >= 0
func MapSliceLen(m map[string][]string) int {
	return len(m["k"])
}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if !strings.Contains(vpr, "typeOf(") {
		t.Fatalf("expected typeOf tag emission for slice type assertion:\n%s", vpr)
	}
	if strings.Count(vpr, "(let ") < 2 {
		t.Fatalf("expected let-bound inner slice triggers for rows[0] and m[\"k\"]:\n%s", vpr)
	}
}

// TestWave7RangeSnapshotTiedUnderExplicitInvariant verifies that a `for range`
// over a struct-field slice with an explicit permission invariant ties its
// compiler-generated snapshot temp and frozen length back to the ranged field,
// and omits that tie when the loop body reassigns the ranged field.
func TestWave7RangeSnapshotTiedUnderExplicitInvariant(t *testing.T) {
	readonlySrc := `package p

type Box struct {
	items []int
}

// @ requires b != nil && readsAll(b.items, 1/2)
// @ ensures  readsAll(b.items, 1/2)
func Scan(b *Box) int {
	sum := 0
	// @ invariant readsAll(b.items, 1/4)
	for _, x := range b.items {
		sum += x
	}
	return sum
}
`
	vpr, errs := translateSrc(t, readonlySrc)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if !strings.Contains(vpr, "== b.Box_items") {
		t.Fatalf("expected snapshot temp tied to b.Box_items in loop invariant:\n%s", vpr)
	}

	reassignedSrc := `package p

type Box struct {
	items []int
}

// @ requires b != nil && ownsAll(b.items)
// @ ensures  ownsAll(b.items)
func Reassign(b *Box) {
	// @ invariant ownsAll(b.items)
	for range b.items {
		b.items = append(b.items, 1)
	}
}
`
	vpr2, errs2 := translateSrc(t, reassignedSrc)
	if len(errs2) > 0 {
		t.Fatalf("unexpected translator errors on reassigned range: %v", errs2)
	}
	if strings.Contains(vpr2, "== b.Box_items") {
		t.Fatalf("must NOT tie snapshot temp to b.Box_items when loop body reassigns b.items:\n%s", vpr2)
	}
}

// TestWave7ClauselessVariadicInertSoundness verifies that clauselessVariadicSigInert
// accepts pure basic-value variadic functions (like md.Link) and rejects
// pointer, method-receiver, or non-variadic signatures.
func TestWave7ClauselessVariadicInertSoundness(t *testing.T) {
	strT := types.Typ[types.String]
	intT := types.Typ[types.Int]
	okSig := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(0, nil, "a", strT), types.NewVar(0, nil, "rest", types.NewSlice(strT))),
		types.NewTuple(types.NewVar(0, nil, "", strT)),
		true)
	if !clauselessVariadicSigInert(okSig) {
		t.Fatal("expected pure basic variadic function to be inert")
	}
	// Pointer parameter could mutate caller heap: must NOT be marked inert.
	ptrSig := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(0, nil, "p", types.NewPointer(intT)), types.NewVar(0, nil, "rest", types.NewSlice(strT))),
		types.NewTuple(types.NewVar(0, nil, "", strT)),
		true)
	if clauselessVariadicSigInert(ptrSig) {
		t.Fatal("variadic function taking pointer must NOT be marked inert")
	}
	// Method receiver could mutate receiver heap: must NOT be marked inert.
	recvSig := types.NewSignatureType(types.NewVar(0, nil, "r", types.NewPointer(intT)), nil, nil,
		types.NewTuple(types.NewVar(0, nil, "rest", types.NewSlice(strT))),
		types.NewTuple(types.NewVar(0, nil, "", strT)),
		true)
	if clauselessVariadicSigInert(recvSig) {
		t.Fatal("variadic method with receiver must NOT be marked inert")
	}
}

// TestWave7QuantifiedLoopPredAutoFold verifies that applyAutoFold inserts
// matching unfold/fold around a range-loop element variable when the loop
// invariant holds a quantified bodied predicate over the ranged collection.
func TestWave7QuantifiedLoopPredAutoFold(t *testing.T) {
	vpr := `predicate RowSlice(r: Ref) {
  acc(r.slice_len, 1/4)
}

method Scan(rows: Ref) returns (res0: Int)
{
  var i: Int
  var row: Ref
  i := 0
  while (i < rows.slice_len)
    invariant (forall k: Int :: {viewRef(rows)[k]} (0 <= k && k < |viewRef(rows)| ==> acc(RowSlice(viewRef(rows)[k]), 1/2)))
  {
    row := aloc(rows.slice_arr, rows.slice_off + i).elem_Ref
    if (row.slice_len == 0) {
      res0 := -1
      goto ret_end
    }
    i := i + 1
  }
  res0 := 0
  label ret_end
}
`
	got := applyAutoFold(vpr)
	if !strings.Contains(got, "unfold acc(RowSlice(row), 1/2)") {
		t.Fatalf("expected auto-unfold of RowSlice(row):\n%s", got)
	}
	if strings.Count(got, "  fold acc(RowSlice(row), 1/2)") != 2 {
		t.Fatalf("expected two folds (early exit + loop end) of RowSlice(row):\n%s", got)
	}
}

// TestWave7InitOnlyGlobalSoundness verifies that isInitOnlyGlobal returns true
// only for unexported, unaddressed package variables written exclusively by
// init() in a package with zero refused functions, and returns false in every
// unsound case (exported, addressed, non-init write, or refused function).
func TestWave7InitOnlyGlobalSoundness(t *testing.T) {
	tr := &translator{
		globalWrit: map[string]map[string]bool{
			"init": {"router": true, "Router": true, "addr": true, "mut": true},
			"Set":  {"mut": true},
		},
		globalAddressed: map[string]bool{"addr": true},
		globalCell:      map[string]string{},
	}
	if !tr.isInitOnlyGlobal("router") {
		t.Fatal("unexported, unaddressed, init-only global should satisfy isInitOnlyGlobal")
	}
	if tr.isInitOnlyGlobal("Router") {
		t.Fatal("exported global must NOT satisfy isInitOnlyGlobal")
	}
	if tr.isInitOnlyGlobal("addr") {
		t.Fatal("addressed global must NOT satisfy isInitOnlyGlobal")
	}
	if tr.isInitOnlyGlobal("mut") {
		t.Fatal("global written outside init() must NOT satisfy isInitOnlyGlobal")
	}
	tr.pkgRefused = true
	if tr.isInitOnlyGlobal("router") {
		t.Fatal("package with refused functions must NOT mark any global init-only")
	}
}

// TestWave7PredSliceBounds verifies that accAll(r, ...) inside a ghost
// predicate emits the slice header bounds (slice_off >= 0, 0 <= slice_len <= slice_cap)
// alongside the header/element permissions.
func TestWave7PredSliceBounds(t *testing.T) {
	src := `package p

/*@
predicate RowSlice(r []string) { accAll(r, 1/4) }
@*/

// @ requires acc(RowSlice(r))
// @ ensures  acc(RowSlice(r))
func Keep(r []string) {}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if !strings.Contains(vpr, "r.slice_off >= 0 && 0 <= r.slice_len && r.slice_len <= r.slice_cap") {
		t.Fatalf("expected slice bounds in predicate RowSlice body:\n%s", vpr)
	}
}

// TestWave7BoxedStructLocalInLoopInvariant verifies that a loop invariant
// naming a field of an addressed struct local (`acc(b.n)`) resolves to the
// local's cell (`b_c.Box_n`) and passes structural selfcheck.
func TestWave7BoxedStructLocalInLoopInvariant(t *testing.T) {
	src := `package p

type Box struct {
	n int
}

// @ requires b != nil && acc(b.n)
// @ ensures  acc(b.n) && b.n == old(b.n) + 1
func (b *Box) Inc() {
	b.n++
}

// @ requires k >= 0
// @ ensures  result == k
func Count(k int) int {
	b := Box{n: 0}
	// @ invariant 0 <= i && i <= k && acc(b.n) && b.n == i
	for i := 0; i < k; i++ {
		b.Inc()
	}
	return b.n
}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if !strings.Contains(vpr, "acc(b_c.Box_n)") {
		t.Fatalf("expected loop invariant to resolve boxed struct local to b_c.Box_n:\n%s", vpr)
	}
	if sc := selfCheck(vpr); len(sc) > 0 {
		t.Fatalf("selfCheck failed on boxed struct local invariant: %v", sc)
	}
}

// TestWave7RangeVarTypeInSpec verifies that a nested loop invariant can name
// the element variable declared by an enclosing `for _, row := range rows`.
func TestWave7RangeVarTypeInSpec(t *testing.T) {
	src := `package p

// @ requires readsAll(rows, 1/4)
func Scan(rows [][]string) int {
	n := 0
	for _, row := range rows {
		// @ invariant readsAll(row, 1/4)
		for _, c := range row {
			n += len(c)
		}
	}
	return n
}
`
	if _, errs := translateSrc(t, src); len(errs) > 0 {
		t.Fatalf("nested loop invariant naming outer range var should translate: %v", errs)
	}
}
