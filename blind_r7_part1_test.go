package main

import (
	"strings"
	"testing"
)

// TestBlindR7_Part1_DataModelAndMangling pins fixes for Round-2 Challenger #1
// (C-01, C-02, C-03, C-07, C-08, C-11, H-02, H-03, H-04 pure) and Challenger #4
// (CRIT-01, CRIT-02, CRIT-03, CRIT-04).
func TestBlindR7_Part1_DataModelAndMangling(t *testing.T) {
	t.Run("C01_refStruct_without_pointer_methods_refuses_value_copy_and_nested", func(t *testing.T) {
		src := `package p
type Inner struct { x int }
type Outer struct { in Inner }
type Grand struct { out Outer }
func CopyAlias() int {
	var a Outer
	a.in.x = 1
	b := a
	p := &b.in
	p.x = 99
	return a.in.x
}
func CopyNested() int {
	var g Grand
	g2 := g
	_ = g2
	return g.out.in.x
}
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "cannot be used by value") {
			t.Errorf("expected refusal for value copy of struct holding refStruct field without pointer methods, got: %v", tr.refusals())
		}
	})

	t.Run("C02_cross_field_heapArray_struct_lit_copies_source_hdr", func(t *testing.T) {
		src := `package p
type Dual struct {
	a [2]int
	b [2]int
}
func CrossCopy() int {
	s1 := &Dual{a: [2]int{7, 8}}
	_ = s1.a[:]
	s2 := &Dual{b: s1.a}
	_ = s2.b[:]
	return s2.b[0]
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method CrossCopy(")
		if idx < 0 {
			t.Fatalf("CrossCopy not emitted")
		}
		body := vpr[idx:]
		if !strings.Contains(body, "s1.Dual_a.slice_arr") {
			t.Errorf("expected CrossCopy to copy elements from s1.Dual_a into s2.Dual_b, got:\n%s", body)
		}
	})

	t.Run("C03_arrayZero_used_across_map_new_slice_boxed_and_spec", func(t *testing.T) {
		src := `package p
// @ requires len(m[1]) == 3
func SpecMapArr(m map[int][3]int) int {
	v := m[1]
	v2, _ := m[2]
	p := new([3]int)
	s := [][3]int{1: {1, 2, 3}}
	var a [2][3]int
	_ = a[:]
	return v[0] + v2[0] + (*p)[0] + s[0][0] + a[0][0]
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method SpecMapArr(")
		if idx < 0 {
			t.Fatalf("SpecMapArr not emitted")
		}
		meth := vpr[idx:]
		if strings.Contains(meth, "Seq[Int]()") {
			t.Errorf("SpecMapArr emitted length-0 Seq[Int]() instead of Seq(0, 0, 0) for [3]int:\n%s", meth)
		}
		if strings.Count(meth, "Seq(0, 0, 0)") < 5 {
			t.Errorf("expected Seq(0, 0, 0) at all 5 array-zero sites (spec map, code map, comma-ok map, new, keyed slice, boxed nested):\n%s", meth)
		}
	})

	t.Run("C07_whole_array_redefinition_via_multi_define_refused", func(t *testing.T) {
		src := `package p
func getArrAndInt() ([2]int, int) { return [2]int{9, 9}, 1 }
func RedefineBoxed() int {
	a := [2]int{1, 2}
	s := a[:]
	a, y := getArrAndInt()
	_ = y
	return s[0]
}
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "assigning a whole array") {
			t.Errorf("expected whole-array assignment refusal on multi-value := redefinition, got: %v", tr.refusals())
		}
	})

	t.Run("C08_H04_pure_func_boxes_typed_nil_and_scalar_to_any", func(t *testing.T) {
		src := `package p
type S struct { x int }
// @ pure
func PureNil(p *S) any { return p }
// @ pure
func PureInt(x int) any { return x }
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "nilBox_") {
			t.Errorf("PureNil must box typed-nil *S via nilBox_*, got:\n%s", vpr)
		}
		if !strings.Contains(vpr, "boxInt(x)") {
			t.Errorf("PureInt must box scalar int via boxInt(x), got:\n%s", vpr)
		}
	})

	t.Run("C11_any_conversion_boxes_nil_map_and_slice", func(t *testing.T) {
		src := `package p
func ConvMap() bool {
	var m map[int]int
	return any(m) == nil
}
func ConvSlice() bool {
	var s []int
	return any(s) == nil
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Count(vpr, "nilBox_") < 2 {
			t.Errorf("expected any(m) and any(s) to box via nilBox_*, got:\n%s", vpr)
		}
	})

	t.Run("H02_box_and_unbox_non_float_array_in_interface", func(t *testing.T) {
		src := `package p
func BoxArr() int {
	var a any = [2]int{3, 4}
	v := a.([2]int)
	return v[0]
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "box_arr_") || !strings.Contains(vpr, "unbox_arr_") {
			t.Errorf("expected box_arr_/unbox_arr_ bridge for [2]int in any, got:\n%s", vpr)
		}
		if err := selfCheck(vpr); err != nil {
			t.Fatalf("selfCheck failed: %v", err)
		}
	})

	t.Run("H03_zero_init_addressed_struct_with_nested_struct", func(t *testing.T) {
		src := `package p
type Inner struct { x int }
type Outer struct { in Inner }
func ZeroNested() int {
	var o Outer
	p := &o
	return p.in.x
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, ":= \n") {
			t.Errorf("empty RHS emitted for nested struct zero init:\n%s", vpr)
		}
		if !strings.Contains(vpr, "Inner_v_mk(0)") {
			t.Errorf("expected Inner_v_mk(0) zero init for o_c.Outer_in:\n%s", vpr)
		}
	})

	t.Run("CRIT01_bijective_mangleNonASCII_no_collision", func(t *testing.T) {
		cases := [][2]string{
			{"α", "u_3b1_"},
			{"α", "gnoU_3b1_"},
			{"gnoU_3b1_", "gnoU__3b1_"},
			{"café", "cafgnoU_e9_"},
		}
		for _, pair := range cases {
			a, b := mangleNonASCII(pair[0]), mangleNonASCII(pair[1])
			if a == b {
				t.Errorf("mangleNonASCII collision: %q and %q both mapped to %q", pair[0], pair[1], a)
			}
		}
		src := `package p
func Distinct() int {
	α := 1
	u_3b1_ := 2
	gnoU_3b1_ := 4
	return α + u_3b1_ + gnoU_3b1_
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if err := selfCheck(vpr); err != nil {
			t.Fatalf("selfCheck failed: %v", err)
		}
		idx := strings.Index(vpr, "method Distinct(")
		body := vpr[idx:]
		if strings.Count(body, "var ") < 3 {
			t.Errorf("expected 3 distinct local declarations in Distinct:\n%s", body)
		}
	})

	t.Run("CRIT02_blankCanon_zeroes_second_and_third_blank_fields", func(t *testing.T) {
		src := `package p
type S struct {
	_ int
	_ int
	x int
}
func MapBlank() int {
	m := map[S]int{}
	m[S{0, 1, 7}] = 42
	return m[S{0, 2, 7}]
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if strings.Contains(vpr, ".S_v__1") {
			t.Errorf("blankCanon failed to zero 2nd blank field _1:\n%s", vpr)
		}
	})

	t.Run("CRIT03_empty_struct_zero_is_unitValue_and_deref_store_uses_ptr_Ref", func(t *testing.T) {
		src := `package p
func EmptyZero() bool {
	var s struct{}
	return s == struct{}{}
}
func EmptyPtrStore() bool {
	p := new(struct{})
	*p = struct{}{}
	return *p == struct{}{}
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "s := unitValue()") {
			t.Errorf("expected var s struct{} to initialize to unitValue():\n%s", vpr)
		}
		if !strings.Contains(vpr, "p.ptr_Ref := unitValue()") {
			t.Errorf("expected *p = struct{}{} to write p.ptr_Ref := unitValue():\n%s", vpr)
		}
	})

	t.Run("CRIT04_comma_ok_assigns_target_before_ok_on_duplicate_lhs", func(t *testing.T) {
		src := `package p
func MapDup() bool {
	m := map[int]bool{1: false}
	var b bool
	b, b = m[1]
	return b
}
func AssertDup() bool {
	var x any = false
	var b bool
	b, b = x.(bool)
	return b
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		for _, fn := range []string{"method MapDup(", "method AssertDup("} {
			idx := strings.Index(vpr, fn)
			if idx < 0 {
				t.Fatalf("%s not found", fn)
			}
			body := vpr[idx:]
			if end := strings.Index(body, "\n}\n"); end >= 0 {
				body = body[:end]
			}
			// Last assignment to b before `res0 := b` must be `b := tmp...` (ok), not `b := (tmp ? ... : false)`.
			lastTern := strings.LastIndex(body, "b := (")
			lastOk := strings.LastIndex(body, "b := tmp")
			if lastTern < 0 || lastOk < 0 || lastOk < lastTern {
				t.Errorf("%s must write target before okName when b, b = ...:\n%s", fn, body)
			}
		}
	})
}
