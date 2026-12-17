package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlindR11_Part2_ReentrancyAndEscape(t *testing.T) {
	t.Run("C04_havocReachable_covers_slice_map_ptr_addressed_nested_closure", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "gnomod.toml"), []byte("module = \"gno.land/r/test/reentersort\"\ngno = \"0.9\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "reenter_sort.gno")
		src := `package reentersort

import "sort"

// @ use "sort/sort"

type Box struct { x int }
type Wrap struct { b *Box }

var heldSlice []int
var heldMap map[int]int
var heldPtr *int
var heldBox *Box

// @ requires heldSlice != nil && ownsAll(heldSlice) && owned(heldSlice)
func MutateSlice() {
	s := heldSlice
	if len(s) > 0 { s[0] = 999 }
}

// @ requires heldMap != nil && owns(heldMap) && owned(heldMap)
func MutateMap() {
	if heldMap != nil { heldMap[0] = 999 }
}

// @ requires heldPtr != nil ==> (owns(*heldPtr) && owned(heldPtr))
func MutatePtr() {
	if heldPtr != nil { *heldPtr = 999 }
}

// @ requires heldBox != nil ==> (owns(heldBox.x) && owned(heldBox))
func MutateBox() {
	if heldBox != nil { heldBox.x = 999 }
}

// @ requires d != nil
func EscapeSliceSort(d sort.Interface) int {
	s := []int{10}
	heldSlice = s
	sort.Sort(d)
	return s[0]
}

// @ requires d != nil
func EscapeMapSort(d sort.Interface) int {
	m := map[int]int{0: 10}
	heldMap = m
	sort.Sort(d)
	return m[0]
}

// @ requires d != nil
func EscapeIntPtrSort(d sort.Interface) int {
	p := new(int)
	*p = 10
	heldPtr = p
	sort.Sort(d)
	return *p
}

// @ requires d != nil
func EscapeAddressedBoxSort(d sort.Interface) int {
	b := &Box{x: 10}
	_ = &b
	heldBox = b
	sort.Sort(d)
	return b.x
}

// @ requires d != nil
func EscapeWrappedBoxSort(d sort.Interface) int {
	w := &Wrap{b: &Box{x: 10}}
	heldBox = w.b
	sort.Sort(d)
	return w.b.x
}

// @ requires d != nil
func EscapeClosureBoxSort(d sort.Interface) int {
	fn := func() int {
		b := &Box{x: 10}
		heldBox = b
		if d != nil { sort.Sort(d) }
		return b.x
	}
	return fn()
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v\n%s", faults, vpr)
		}
		checks := []struct {
			head, want string
		}{
			{"method EscapeSliceSort(", "elem_Int"},
			{"method EscapeMapSort(", "m.map_Int_Int"},
			{"method EscapeIntPtrSort(", "p.ptr_Int"},
			{"method EscapeAddressedBoxSort(", "Box_x"},
			{"method EscapeWrappedBoxSort(", "Box_x"},
			{"method lit1(", "b.Box_x"},
		}
		for _, c := range checks {
			b := extractMethodBody(t, vpr, c.head)
			if !strings.Contains(b, "exhale") || !strings.Contains(b, c.want) {
				t.Errorf("%s missing expected havoc on %q:\n%s", c.head, c.want, b)
			}
		}
	})

	t.Run("C10_contracted_callback_in_realm_havocs_exposed_closure_methodval_ref", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "gnomod.toml"), []byte("module = \"gno.land/r/test/escr\"\ngno = \"0.9\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "poc.gno")
		src := `package escr

/*@
contract Runner(fn func())
  ensures true
contract PtrRunner(p *int)
  ensures true
@*/

type box struct { x int }

// @ requires owned(b)
func (b *box) mutate() { b.x = 999 }

// @ requires run is Runner
func DirectClosureInRealm(run func(func())) int {
	x := 10
	run(func() { x = 999 })
	return x
}

// @ requires run is Runner
func DirectMethodValInRealm(run func(func())) int {
	b := &box{x: 10}
	run(b.mutate)
	return b.x
}

// @ requires run is PtrRunner
func DirectRefInRealm(run func(*int)) int {
	x := 10
	run(&x)
	return x
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		for _, c := range []struct{ head, want string }{
			{"method DirectClosureInRealm(", "exhale ClosureEnv("},
			{"method DirectMethodValInRealm(", "exhale acc(b.box_x"},
			{"method DirectRefInRealm(", "exhale acc(x_c.ptr_Int"},
		} {
			b := extractMethodBody(t, vpr, c.head)
			if !strings.Contains(b, c.want) {
				t.Errorf("%s missing %q across callback:\n%s", c.head, c.want, b)
			}
		}
	})

	t.Run("C11_p_package_without_invariant_scans_closure_escape", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "gnomod.toml"), []byte("module = \"gno.land/p/test/escp\"\ngno = \"0.9\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "poc.gno")
		src := `package escp

import "sort"

// @ use "sort/sort"

type evilClosure struct { fn func() }

func (e *evilClosure) Len() int { return 2 }
func (e *evilClosure) Less(i, j int) bool {
	if e.fn != nil { e.fn() }
	return false
}
func (e *evilClosure) Swap(i, j int) {}

func ClosureEscapeSortInP() int {
	x := 10
	e := &evilClosure{fn: func() { x = 999 }}
	sort.Sort(e)
	return x
}
`
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if faults := selfCheck(vpr); len(faults) > 0 {
			t.Fatalf("selfCheck failed: %v", faults)
		}
		b := extractMethodBody(t, vpr, "method ClosureEscapeSortInP(")
		if !strings.Contains(b, "exhale ClosureEnv(") {
			t.Fatalf("expected ClosureEscapeSortInP to exhale ClosureEnv across sort.Sort:\n%s", b)
		}
	})
}
