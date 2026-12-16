package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWave6StructValueUnboxInSpec verifies that specexpr.go's specTrans.unbox
// handles struct-value type assertions (e.g. v.(Info).Bps) using the same
// structTag + unbox_<Name> bridge as translate.go.
func TestWave6StructValueUnboxInSpec(t *testing.T) {
	src := `package p

type Info struct {
	Bps int64
}

// @ requires v != nil && v.(Info).Bps >= 0
// @ ensures  result >= 0
func ReadBps(v any) int64 {
	return v.(Info).Bps
}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if !strings.Contains(vpr, "unbox_Info(") {
		t.Fatalf("expected unbox_Info in emitted Viper:\n%s", vpr)
	}
}

// TestWave6AdtDestructorSkippedInSliceBasesFirst ensures sliceBasesFirst
// never emits a value-struct ADT destructor (`<Type>_v_<field>`) as a heap
// location (which would emit illegal `perm(cs.S_v_items)` and crash Viper).
func TestWave6AdtDestructorSkippedInSliceBasesFirst(t *testing.T) {
	plain := []string{"cs.customSorter_v_coins.slice_arr", "cs.customSorter_v_coins.slice_len"}
	got := sliceBasesFirst(plain)
	for _, p := range got {
		if p == "cs.customSorter_v_coins" {
			t.Fatalf("sliceBasesFirst must not emit ADT destructor %q as a heap cell; got %v", p, got)
		}
	}
}

// TestWave6AccAllLetBindingForConditionalSlice verifies that ownsAll/readsAll
// binds a Viper `let` variable whenever the slice expression contains a
// conditional `? :` (e.g. from pointer unboxing), avoiding an illegal trigger.
func TestWave6AccAllLetBindingForConditionalSlice(t *testing.T) {
	src := `package p

type List struct {
	ids []string
}

// @ requires v != nil && v.(*List) != nil && readsAll(v.(*List).ids, 1/2)
// @ ensures  result >= 0
func Count(v any) int {
	return len(v.(*List).ids)
}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if !strings.Contains(vpr, "(let ") || !strings.Contains(vpr, ".slice_arr") {
		t.Fatalf("expected let-bound trigger for conditional slice expression:\n%s", vpr)
	}
}

// TestWave6ZeroSliceStructFieldHeader verifies that omitting a slice field in
// a struct literal `&List{}` allocates an empty 0-len/0-cap slice header
// rather than leaving it `null`.
func TestWave6ZeroSliceStructFieldHeader(t *testing.T) {
	src := `package p

type List struct {
	ids []string
}

// @ ensures result == 0
func EmptyLen() int {
	l := &List{}
	return len(l.ids)
}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	if !strings.Contains(vpr, ".slice_len := 0") || !strings.Contains(vpr, ".slice_cap := 0") {
		t.Fatalf("expected zero-initialized slice header in &List{}:\n%s", vpr)
	}
}

// TestWave6ImmutableStructFieldReentrancy verifies that an unexported,
// never-written, never-addressed pointer field of a local struct is not
// TestWave6ImmutableStructFieldReentrancy verifies that an unexported, never-
// written, never-addressed field of an unexported, externally unaddressable
// struct is NOT havocked across a re-entering call, while a written field (and
// any field of an exported struct, which callers can zero via `*h = p.Holder{}`)
// IS havocked.
func TestWave6ImmutableStructFieldReentrancy(t *testing.T) {
	src := `package p

type Hook interface {
	Ping()
}

type inner struct {
	fixed *int
	mut   int
}

type Holder struct {
	st *inner
}

// @ requires h != nil && reads(h.st, 1/2) && h.st != nil && reads(h.st.fixed, 1/2) && h.st.fixed != nil && acc(h.st.mut)
// @ ensures  reads(h.st, 1/2) && h.st != nil && reads(h.st.fixed, 1/2) && h.st.fixed != nil && acc(h.st.mut)
func (h *Holder) Call(k Hook) {
	k.Ping()
}

// @ requires h != nil && reads(h.st, 1/2) && h.st != nil && acc(h.st.mut)
// @ ensures  reads(h.st, 1/2) && acc(h.st.mut)
func (h *Holder) Bump() {
	h.st.mut = h.st.mut + 1
}
`
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Fatalf("unexpected translator errors: %v", errs)
	}
	idx := strings.Index(vpr, "method Holder_Call(")
	if idx < 0 {
		t.Fatalf("missing Holder_Call in:\n%s", vpr)
	}
	end := strings.Index(vpr[idx+1:], "\nmethod ")
	body := vpr[idx:]
	if end > 0 {
		body = vpr[idx : idx+1+end]
	}
	const reentryComment = "// a call through an interface can re-enter and change this"
	var fixedReentered, mutReentered, holderStReentered bool
	for _, line := range strings.Split(body, "\n") {
		if !strings.Contains(line, reentryComment) {
			continue
		}
		if strings.Contains(line, ".inner_fixed,") || strings.Contains(line, ".inner_fixed)") {
			fixedReentered = true
		}
		if strings.Contains(line, ".inner_mut") {
			mutReentered = true
		}
		if strings.Contains(line, "h.Holder_st") {
			holderStReentered = true
		}
	}
	if fixedReentered {
		t.Fatalf("immutable unexported field of unaddressable inner struct must not be havocked on re-entry:\n%s", body)
	}
	if !mutReentered {
		t.Fatalf("written field inner.mut must still be havocked on re-entry:\n%s", body)
	}
	if !holderStReentered {
		t.Fatalf("field of exported struct Holder must be havocked on re-entry (*h = p.Holder{}):\n%s", body)
	}
}

// TestWave6FreshTreeConstructorGlobalAlias verifies that two globals each
// initialized with bptree.NewBPTree32() (and never reassigned or addressed)
// are recognized as distinct fresh pointers, while aliasing them is refused.
func TestWave6FreshTreeConstructorGlobalAlias(t *testing.T) {
	setGnoRoot(t)
	okSrc := `package p

import "gno.land/p/nt/bptree/v0"

// @ use "bptree/map"

var (
	a = bptree.NewBPTree32()
	b = bptree.NewBPTree32()
)

// @ requires a != nil && b != nil && reads(BTree(a), 1/2) && owns(BTree(b))
// @ ensures  reads(BTree(a), 1/2) && owns(BTree(b))
func Update(k string) {
	if a.Has(k) {
		b.Set(k, true)
	}
}
`
	if _, errs := translateSrc(t, okSrc); len(errs) > 0 {
		t.Fatalf("expected distinct bptree.NewBPTree32() globals to translate cleanly, got: %v", errs)
	}

	aliasSrc := `package p

import "gno.land/p/nt/bptree/v0"

// @ use "bptree/map"

var (
	a = bptree.NewBPTree32()
	b = bptree.NewBPTree32()
)

func Alias() { a = b }

// @ requires a != nil && b != nil && reads(BTree(a), 1/2) && owns(BTree(b))
// @ ensures  reads(BTree(a), 1/2) && owns(BTree(b))
func Update(k string) {
	if a.Has(k) {
		b.Set(k, true)
	}
}
`
	_, errs := translateSrc(t, aliasSrc)
	if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), "the package may make them the same object") {
		t.Fatalf("expected aliased globals to still be refused, got: %v", errs)
	}
}

// TestWave6SidecarPkgMapAndMultiFileGhostNames verifies that `// @ use "avl/pkgmap"`
// in a sidecar spec sets pkgHasValueMap (preventing duplicate predicate Tree)
// and that ghost names declared via a sidecar module resolve in sibling files.
func TestWave6SidecarPkgMapAndMultiFileGhostNames(t *testing.T) {
	setGnoRoot(t)
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.gno")
	f2 := filepath.Join(dir, "b.gno")
	spec := filepath.Join(dir, "p.spec.gno")
	if err := os.WriteFile(f1, []byte(`package p

import "gno.land/p/nt/avl/v0"

var store = avl.NewTree()

func Put(k string, v string) { store.Set(k, v) }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte(`package p

import "gno.land/p/nt/avl/v0"

var _ = avl.NewTree

func HasKey(k string) bool { return store.Has(k) }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spec, []byte(`package p

// @ use "avl/pkgmap"

// @ requires store != nil && owns(Tree(store))
// @ ensures  owns(Tree(store)) && treeStored(store, k) == any(v)
func Put(k string, v string)

// @ requires store != nil && reads(Tree(store), 1/2)
// @ ensures  reads(Tree(store), 1/2) && result == (treeStored(store, k) != nil)
func HasKey(k string) bool
`), 0o644); err != nil {
		t.Fatal(err)
	}
	oldSpec := sidecarSpecFlag
	sidecarSpecFlag = spec
	defer func() { sidecarSpecFlag = oldSpec }()

	vpr, tr, err := translatePackage([]string{f1, f2}, false)
	if err != nil {
		t.Fatalf("translatePackage: %v", err)
	}
	if r := tr.refusals(); len(r) > 0 {
		t.Fatalf("unexpected refusals: %v", r)
	}
	if strings.Count(vpr, "predicate Tree(") != 1 {
		t.Fatalf("expected exactly 1 predicate Tree declaration, got %d", strings.Count(vpr, "predicate Tree("))
	}
}
