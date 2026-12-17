package main

import (
	"strings"
	"testing"
)

// TestBlindR7_Part2_ScopingDeferNopanicShortCircuit pins fixes for Round-2
// Challenger #1 findings C-04, C-05, C-06, C-09, C-10, C-12, H-01, H-04 (spec),
// L-01, and L-02.
func TestBlindR7_Part2_ScopingDeferNopanicShortCircuit(t *testing.T) {
	t.Run("C04_shadowed_var_in_map_literal_key_renamed", func(t *testing.T) {
		src := `package p
func MapShadow(x int) int {
	if true {
		x := 2
		m := map[int]int{x: 99}
		return m[1]
	}
	return 0
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "[x_s := 99]") {
			t.Errorf("map literal key must use shadowed x_s, not outer param x:\n%s", vpr)
		}
	})

	t.Run("C05_defer_func_lit_with_results_refused", func(t *testing.T) {
		src := `package p
func DeferNamedRes() (r int) {
	r = 1
	defer func() (r int) {
		r = 99
		return
	}()
	return
}
`
		_, tr := translateR2(t, src)
		if !strings.Contains(strings.Join(tr.refusals(), "\n"), "result parameters") {
			t.Errorf("expected refusal for defer func() (r int) { ... }(), got: %v", tr.refusals())
		}
	})

	t.Run("C06_addressed_named_struct_result_wired_across_defer", func(t *testing.T) {
		src := `package p
type S struct { x int }
func DeferNamedStruct() (r S) {
	p := &r
	defer func() {
		p.x = 99
	}()
	return S{x: 1}
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method DeferNamedStruct(")
		if idx < 0 {
			t.Fatalf("DeferNamedStruct not emitted")
		}
		body := vpr[idx:]
		// Return writes into r_c.S_x and exit reads r_c.S_x back into r.
		if !strings.Contains(body, "r_c.S_x :=") || !strings.Contains(body, "r := S_v_mk(r_c.S_x)") {
			t.Errorf("expected DeferNamedStruct to write return into r_c and read back into r after defer:\n%s", body)
		}
		if err := selfCheck(vpr); err != nil {
			t.Fatalf("selfCheck failed: %v", err)
		}
	})

	t.Run("C09_nopanic_detects_recursion_through_promoted_embedded_method", func(t *testing.T) {
		src := `package p
type Inner struct{}
type Outer struct{ Inner }

// @ nopanic
func (Inner) Loop(o Outer, n int) int {
	return o.Loop(o, n)
}
`
		_, tr := translateR2(t, src)
		joined := strings.Join(tr.refusals(), "\n")
		if !strings.Contains(joined, "decreases") {
			t.Errorf("expected nopanic recursive promoted method to require decreases, got refusals=%v", tr.refusals())
		}
	})

	t.Run("C10_nopanic_if_interface_equality_uses_ifaceRefEq", func(t *testing.T) {
		src := `package p
// @ nopanic if flag || a != a
func CrashOnNaN(a any, flag bool) int {
	if !flag {
		return 1 / 0
	}
	return 1
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "ifaceRefEq(a, a)") {
			t.Errorf("nopanic if `a != a` must translate via non-reflexive ifaceRefEq(a, a):\n%s", vpr)
		}
	})

	t.Run("C12_nested_short_circuit_inside_guarded_call_and_slice_lit", func(t *testing.T) {
		src := `package p
func id(b bool) bool { return b }
func set99(p *int) bool { *p = 99; return true }
func NestedCall() int {
	x := 1
	_ = true && id(false && set99(&x))
	return x
}
func NestedSliceLit() int {
	x := 1
	_ = true && len([]bool{false && set99(&x)}) > 0
	return x
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		for _, fn := range []string{"method NestedCall(", "method NestedSliceLit("} {
			idx := strings.Index(vpr, fn)
			if idx < 0 {
				t.Fatalf("%s not emitted", fn)
			}
			body := vpr[idx:]
			if end := strings.Index(body, "\n}\n"); end >= 0 {
				body = body[:end]
			}
			if !strings.Contains(body, "if (false)") {
				t.Errorf("%s must guard inner `false && set99(&x)` with `if (false)`:\n%s", fn, body)
			}
		}
	})

	t.Run("H01_min_max_on_strings_uses_strLt", func(t *testing.T) {
		src := `package p
func MinMaxStr(a, b string) (string, string) {
	return min(a, b), max(a, b)
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "strLt(a, b)") || !strings.Contains(vpr, "strLt(b, a)") {
			t.Errorf("min/max on strings must use strLt:\n%s", vpr)
		}
		if strings.Contains(vpr, "a < b") || strings.Contains(vpr, "a > b") {
			t.Errorf("min/max on strings must not emit < or > on Seq[Int]:\n%s", vpr)
		}
	})

	t.Run("H04_spec_interface_eq_concrete_boxes_scalar", func(t *testing.T) {
		src := `package p
// @ requires a == 1
func SpecEq(a any) int {
	return a.(int)
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		if !strings.Contains(vpr, "a == boxInt(1)") {
			t.Errorf("spec `a == 1` must box scalar via boxInt(1):\n%s", vpr)
		}
		if err := selfCheck(vpr); err != nil {
			t.Fatalf("selfCheck failed: %v", err)
		}
	})

	t.Run("L01_switch_fallthrough_into_labeled_clause_refused_cleanly", func(t *testing.T) {
		src := `package p
func FallLabel(x int) int {
	switch x {
	case 1:
		fallthrough
	case 2:
	done:
		return 2
	}
	goto done
}
`
		_, tr := translateR2(t, src)
		if !strings.Contains(strings.Join(tr.refusals(), "\n"), "fallthrough") {
			t.Errorf("expected clean refusal for fallthrough into labeled clause, got: %v", tr.refusals())
		}
	})

	t.Run("L02_nopanicNilGuard_handles_untyped_nil_and_tuple_method_expr_recv", func(t *testing.T) {
		src := `package p
type Empty struct{}
// @ nopanic
func (Empty) Ping() int { return 1 }
// @ nopanic
func CallNil() int {
	return (*Empty).Ping(nil)
}
`
		vpr, tr := translateR2(t, src)
		if len(tr.refusals()) > 0 {
			t.Fatalf("unexpected refusals: %v", tr.refusals())
		}
		idx := strings.Index(vpr, "method CallNil(")
		if idx < 0 {
			t.Fatalf("CallNil not emitted")
		}
		body := vpr[idx:]
		if !strings.Contains(body, "assert null != null") {
			t.Errorf("(*Empty).Ping(nil) under nopanic must emit nil assert:\n%s", body)
		}
	})
}
